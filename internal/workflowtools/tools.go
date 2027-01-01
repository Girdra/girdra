// Package workflowtools adapts generic productivity and Inbox services to the
// workflow tool registry. It deliberately contains no persistence or transport code.
package workflowtools

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/notification"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/tools"
	"go.girdra.dev/girdra/internal/workflow"
)

const (
	ItemFieldMutation      = "item.field.update"
	ItemStatusChange       = "item.status.change"
	ItemAssigneesChange    = "item.assignees.change"
	ItemArchive            = "item.archive"
	ItemRestore            = "item.restore"
	InboxNotify            = "inbox.notify"
	GitHubCloseLinkedItems = "github.item.close-linked"
)

// ItemService is the owner-scoped application service; implementations must
// delegate to productivity.OrganizationService.
type ItemService interface {
	GetItem(context.Context, string, string) (productivity.Item, error)
	UpdateItem(context.Context, productivity.Item) (productivity.Item, error)
	ArchiveItem(context.Context, string, string, uint64, bool) (productivity.Item, error)
	GetList(context.Context, string, string) (productivity.OrganizationList, error)
	ListFields(context.Context, string, string, productivity.OrganizationFilter) ([]productivity.FieldDefinition, error)
}

type InboxService interface {
	Notify(context.Context, notification.Notification, bool) (notification.Notification, error)
}

// ResultStore must atomically claim a key before the callback is run, and retain
// its completed result. This prevents concurrent retries from applying another
// item version; a completed key is always replayed before reading/mutating again.
type ResultStore interface {
	Do(context.Context, Key, time.Duration, time.Time, func() (any, error)) (any, error)
}

type Key struct {
	OwnerID, WorkspaceID, WorkflowID, OccurrenceKey string
	ActionIndex                                     int
	ParametersHash                                  string
}

type Registry struct {
	items        ItemService
	inbox        InboxService
	results      ResultStore
	now          func() time.Time
	claimTimeout time.Duration
	githubIssues *github.IssueLinkService
	githubPulls  *github.PullRequestLinkService
}

func (r Registry) WithGitHub(
	issues *github.IssueLinkService,
	pulls *github.PullRequestLinkService,
) Registry {
	r.githubIssues = issues
	r.githubPulls = pulls

	return r
}

const DefaultClaimTimeout = 2 * time.Minute

func New(items ItemService, inbox InboxService, results ResultStore) Registry {
	return NewWithClockAndTimeout(
		items,
		inbox,
		results,
		func() time.Time { return time.Now().UTC() },
		DefaultClaimTimeout,
	)
}

func NewWithClock(items ItemService, inbox InboxService, results ResultStore, now func() time.Time) Registry {
	return NewWithClockAndTimeout(items, inbox, results, now, DefaultClaimTimeout)
}

func NewWithClockAndTimeout(
	items ItemService,
	inbox InboxService,
	results ResultStore,
	now func() time.Time,
	timeout time.Duration,
) Registry {
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}

	return Registry{items: items, inbox: inbox, results: results, now: now, claimTimeout: timeout}
}

const (
	toolScopeWrite   = "girdra.write"
	schemaKeyType    = "type"
	schemaTypeObject = "object"
)

// Tools returns an allow-list containing only the generic tools configured
// with the existing application services.
func (r Registry) Tools() tools.Registry {
	definitions := []tools.Definition{}
	if r.items != nil {
		definitions = append(definitions,
			definition(ItemFieldMutation, "Change a field of an item", toolFunc(r.updateField)),
			definition(ItemStatusChange, "Change the status of an item", toolFunc(r.changeStatus)),
			definition(ItemAssigneesChange, "Assign an item to members", toolFunc(r.changeAssignees)),
			definition(ItemArchive, "Archive an item", toolFunc(r.archive)),
			definition(ItemRestore, "Restore an item", toolFunc(r.restore)),
		)
	}

	if r.inbox != nil {
		definitions = append(
			definitions,
			definition(InboxNotify, "Create a notification", toolFunc(r.notify)),
		)
	}

	if r.githubIssues != nil && r.githubPulls != nil {
		definitions = append(
			definitions,
			definition(
				GitHubCloseLinkedItems,
				"Complete the items linked to a GitHub pull request",
				toolFunc(r.closeGitHubLinkedItems),
			),
		)
	}

	result, _ := tools.New(definitions...)

	return result
}

func definition(name, description string, tool workflow.Tool) tools.Definition {
	return tools.Definition{
		Contract: tools.Contract{
			Name:        name,
			Scope:       toolScopeWrite,
			Description: description,
			Input: map[string]any{
				schemaKeyType: "object",
				"required":    []string{"workspaceId", "idempotencyKey", "parameters"},
				"properties": map[string]any{
					"workspaceId":    map[string]any{schemaKeyType: "string"},
					"idempotencyKey": map[string]any{schemaKeyType: "string"},
					"parameters":     map[string]any{schemaKeyType: schemaTypeObject, "additionalProperties": true},
				},
			},
			Output: map[string]any{schemaKeyType: schemaTypeObject, "additionalProperties": true},
		},
		Execute: tool.Execute,
	}
}

type toolFunc func(context.Context, workflow.ToolRequest) (any, error)

func (f toolFunc) Execute(ctx context.Context, request workflow.ToolRequest) (any, error) {
	return f(ctx, request)
}

func (r Registry) run(ctx context.Context, req workflow.ToolRequest, operation func() (any, error)) (any, error) {
	if r.items == nil && r.inbox == nil || r.results == nil ||
		strings.TrimSpace(req.OwnerID) == "" ||
		strings.TrimSpace(req.WorkspaceID) == "" ||
		req.IdempotencyKey == "" {
		return nil, errors.New("workflow tool execution scope and idempotency store are required")
	}

	if strings.TrimSpace(req.WorkflowID) == "" || strings.TrimSpace(req.OccurrenceKey) == "" || req.ActionIndex < 0 {
		return nil, errors.New("workflow, occurrence and action scope are required")
	}

	return r.results.Do(ctx, Key{
		OwnerID: req.OwnerID, WorkspaceID: req.WorkspaceID, WorkflowID: req.WorkflowID,
		OccurrenceKey: req.OccurrenceKey, ActionIndex: req.ActionIndex,
		ParametersHash: parametersHash(req.Parameters),
	}, r.claimTimeout, r.now().UTC(), operation)
}

func parametersHash(parameters map[string]any) string {
	raw, err := json.Marshal(parameters)
	if err != nil {
		return "invalid:" + err.Error()
	}

	sum := sha256.Sum256(raw)

	return hex.EncodeToString(sum[:])
}

func (r Registry) updateField(ctx context.Context, req workflow.ToolRequest) (any, error) {
	itemID, ok := stringParam(req.Parameters, "itemId")

	field, fieldOK := stringParam(req.Parameters, "field")
	if !ok || !fieldOK {
		return nil, errors.New("itemId and field are required")
	}

	value, exists := req.Parameters["value"]
	if !exists {
		return nil, errors.New("value is required")
	}

	expected, err := versionParam(req.Parameters)
	if err != nil {
		return nil, err
	}

	return r.run(ctx, req, func() (any, error) {
		item, err := r.items.GetItem(ctx, req.OwnerID, itemID)
		if err != nil {
			return nil, err
		}

		if item.Version != expected {
			return nil, errors.New("item version conflict")
		}

		if item.Fields == nil {
			item.Fields = map[string]productivity.CustomValue{}
		}

		if err := r.verifyWorkspace(ctx, req, item); err != nil {
			return nil, err
		}

		definitionType, err := r.fieldType(ctx, req.OwnerID, item.ListID, field)
		if err != nil {
			return nil, err
		}

		converted, err := customValue(definitionType, value)
		if err != nil {
			return nil, err
		}

		item.Fields[field] = converted

		return r.items.UpdateItem(ctx, item)
	})
}

type FieldDefinitions interface {
	ListFields(context.Context, string, string, productivity.OrganizationFilter) ([]productivity.FieldDefinition, error)
}

func (r Registry) fieldType(ctx context.Context, owner, listID, field string) (productivity.FieldType, error) {
	definitions, err := r.items.ListFields(ctx, owner, listID, productivity.OrganizationFilter{})
	if err != nil {
		return "", err
	}

	for _, definition := range definitions {
		if definition.ID == field {
			return definition.Type, nil
		}
	}

	return "", errors.New("item field not found")
}

func (r Registry) verifyWorkspace(ctx context.Context, req workflow.ToolRequest, item productivity.Item) error {
	list, err := r.items.GetList(ctx, req.OwnerID, item.ListID)
	if err != nil {
		return err
	}

	if list.OwnerID != req.OwnerID || list.SpaceID != req.WorkspaceID {
		return errors.New("item is outside the workflow workspace")
	}

	return nil
}

func customValue(kind productivity.FieldType, value any) (productivity.CustomValue, error) {
	switch kind {
	case productivity.FieldText:
		v, ok := value.(string)
		if ok {
			return productivity.CustomValue{Type: kind, Text: v}, nil
		}
	case productivity.FieldCheckbox:
		v, ok := value.(bool)
		if ok {
			return productivity.CustomValue{Type: kind, Checkbox: &v}, nil
		}
	case productivity.FieldNumber:
		if v, ok := value.(float64); ok {
			return productivity.CustomValue{Type: kind, Number: &v}, nil
		}
	case productivity.FieldAmount:
		switch v := value.(type) {
		case int64:
			return productivity.CustomValue{Type: kind, Amount: &v}, nil
		case float64:
			if v == float64(int64(v)) {
				amount := int64(v)

				return productivity.CustomValue{Type: kind, Amount: &amount}, nil
			}
		}
	case productivity.FieldSelect:
		if v, ok := value.(string); ok {
			return productivity.CustomValue{Type: kind, Option: v}, nil
		}
	case productivity.FieldMultiSelect, productivity.FieldTags:
		if v, ok := value.([]string); ok {
			return productivity.CustomValue{Type: kind, Options: v}, nil
		}

		if values, ok := value.([]any); ok {
			options := make([]string, len(values))
			for i, value := range values {
				item, ok := value.(string)
				if !ok {
					return productivity.CustomValue{}, fmt.Errorf("multi-value fields must contain strings")
				}

				options[i] = item
			}

			return productivity.CustomValue{Type: kind, Options: options}, nil
		}
	}

	return productivity.CustomValue{}, fmt.Errorf("value does not match item field type %q", kind)
}

func (r Registry) changeStatus(ctx context.Context, req workflow.ToolRequest) (any, error) {
	itemID, ok := stringParam(req.Parameters, "itemId")
	status, statusOK := stringParam(req.Parameters, "status")

	expected, err := versionParam(req.Parameters)
	if !ok || !statusOK || err != nil {
		return nil, errors.New("itemId, status, and version are required")
	}

	return r.mutateItem(ctx, req, itemID, expected, func(item *productivity.Item) { item.Status = status })
}

// mutateItem changes one item of the workflow workspace at the expected
// version, once per idempotency key.
func (r Registry) mutateItem(
	ctx context.Context,
	req workflow.ToolRequest,
	itemID string,
	expected uint64,
	change func(*productivity.Item),
) (any, error) {
	return r.run(ctx, req, func() (any, error) {
		item, err := r.items.GetItem(ctx, req.OwnerID, itemID)
		if err != nil {
			return nil, err
		}

		if err := r.verifyWorkspace(ctx, req, item); err != nil {
			return nil, err
		}

		if item.Version != expected {
			return nil, errors.New("item version conflict")
		}

		change(&item)

		return r.items.UpdateItem(ctx, item)
	})
}

// changeAssignees replaces the members assigned to an item (parameter
// assignees: member IDs, owner for the owner; empty to unassign).
func (r Registry) changeAssignees(ctx context.Context, req workflow.ToolRequest) (any, error) {
	itemID, ok := stringParam(req.Parameters, "itemId")

	assignees, assigneesOK := stringsParam(req.Parameters, "assignees")

	expected, err := versionParam(req.Parameters)
	if !ok || !assigneesOK || err != nil {
		return nil, errors.New("itemId, assignees, and version are required")
	}

	return r.mutateItem(ctx, req, itemID, expected, func(item *productivity.Item) { item.Assignees = assignees })
}

// stringsParam reads a list of texts; an empty list is valid.
func stringsParam(parameters map[string]any, name string) ([]string, bool) {
	switch value := parameters[name].(type) {
	case []string:
		return append([]string{}, value...), true
	case []any:
		result := make([]string, 0, len(value))

		for _, entry := range value {
			text, ok := entry.(string)
			if !ok {
				return nil, false
			}

			result = append(result, text)
		}

		return result, true
	default:
		return nil, false
	}
}

func (r Registry) archive(ctx context.Context, req workflow.ToolRequest) (any, error) {
	return r.archiveState(ctx, req, false)
}

func (r Registry) restore(ctx context.Context, req workflow.ToolRequest) (any, error) {
	return r.archiveState(ctx, req, true)
}

func (r Registry) archiveState(ctx context.Context, req workflow.ToolRequest, restore bool) (any, error) {
	id, ok := stringParam(req.Parameters, "itemId")

	version, err := versionParam(req.Parameters)
	if !ok || err != nil {
		return nil, errors.New("itemId and version are required")
	}

	return r.run(ctx, req, func() (any, error) {
		item, err := r.items.GetItem(ctx, req.OwnerID, id)
		if err != nil {
			return nil, err
		}

		if err := r.verifyWorkspace(ctx, req, item); err != nil {
			return nil, err
		}

		return r.items.ArchiveItem(ctx, req.OwnerID, id, version, restore)
	})
}

func (r Registry) notify(ctx context.Context, req workflow.ToolRequest) (any, error) {
	title, ok := stringParam(req.Parameters, "title")

	body, bodyOK := stringParam(req.Parameters, "body")
	if !ok || !bodyOK || r.inbox == nil {
		return nil, errors.New("inbox title and body are required")
	}

	return r.run(ctx, req, func() (any, error) {
		return r.inbox.Notify(ctx, notification.Notification{
			UserID: req.OwnerID, WorkspaceID: req.WorkspaceID,
			Type: "workflow", Severity: notification.SeverityInfo,
			Title: title, Body: body, SourceEventID: req.IdempotencyKey,
		}, false)
	})
}

func (r Registry) closeGitHubLinkedItems(
	ctx context.Context,
	req workflow.ToolRequest,
) (any, error) {
	repository, repositoryOK := stringParam(req.Parameters, "repository")
	status, statusOK := stringParam(req.Parameters, "status")

	number, numberOK := numberParam(req.Parameters, "pullRequestNumber")
	if !repositoryOK || !statusOK || !numberOK || r.githubIssues == nil || r.githubPulls == nil {
		return nil, errors.New("repository, pullRequestNumber and status are required")
	}

	return r.run(ctx, req, func() (any, error) {
		links, err := r.githubPulls.ListByPullRequest(
			ctx,
			req.OwnerID,
			req.WorkspaceID,
			repository,
			number,
		)
		if err != nil {
			return nil, err
		}

		updated := 0

		for _, pullLink := range links {
			issueLink, err := r.githubIssues.GetByID(ctx, req.OwnerID, pullLink.IssueLinkID)
			if err != nil {
				return nil, err
			}

			item, err := r.items.GetItem(ctx, req.OwnerID, issueLink.ItemID)
			if err != nil {
				return nil, err
			}

			if err := r.verifyWorkspace(ctx, req, item); err != nil {
				return nil, err
			}

			if item.Status == status {
				continue
			}

			item.Status = status
			if _, err := r.items.UpdateItem(ctx, item); err != nil {
				return nil, err
			}

			updated++
		}

		return map[string]any{"updated": updated}, nil
	})
}

func stringParam(params map[string]any, name string) (string, bool) {
	value, ok := params[name].(string)

	return strings.TrimSpace(value), ok && strings.TrimSpace(value) != ""
}

func numberParam(params map[string]any, name string) (int, bool) {
	switch value := params[name].(type) {
	case int:
		return value, value > 0
	case int64:
		return int(value), value > 0
	case float64:
		if value >= 1 && value == float64(int(value)) {
			return int(value), true
		}
	}

	return 0, false
}

func versionParam(params map[string]any) (uint64, error) {
	switch value := params["version"].(type) {
	case int:
		if value > 0 {
			return uint64(value), nil
		}
	case int64:
		if value > 0 {
			return uint64(value), nil
		}
	case float64:
		if value >= 1 && value == float64(uint64(value)) {
			return uint64(value), nil
		}
	}

	return 0, errors.New("positive version is required")
}
