package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type registeredTool struct {
	name        string
	description string
	readOnly    bool
	destructive bool
	inputSchema *jsonschema.Schema
	invoke      func(context.Context, *sdk.CallToolRequest, json.RawMessage) (any, error)
}

type aggregateToolInput struct {
	Operation string         `json:"operation"`
	Input     map[string]any `json:"input"`
}

const (
	jsonSchemaType   = "type"
	jsonSchemaObject = "object"
)

// toolGroups are the public, typed entry points. The legacy tools remain
// callable during migration, but are omitted from tools/list.
var toolGroups = map[string][]string{
	"girdra_spaces": {
		"girdra_list_spaces", "girdra_create_space", "girdra_update_space",
		"girdra_archive_space", "girdra_restore_space",
	},
	"girdra_folders": {
		"girdra_list_folders", "girdra_create_folder", "girdra_update_folder",
		"girdra_archive_folder", "girdra_restore_folder",
	},
	"girdra_lists": {
		"girdra_list_lists", "girdra_create_list", "girdra_update_list",
		"girdra_archive_list", "girdra_restore_list", "girdra_move_list",
	},
	"girdra_items": {
		"girdra_list_items", "girdra_get_item", "girdra_create_item",
		"girdra_update_item", "girdra_set_item_parent", "girdra_archive_item",
		"girdra_restore_item",
	},
	"girdra_item_comments": {
		"girdra_create_item_comment", "girdra_list_item_comments",
		"girdra_update_item_comment", "girdra_archive_item_comment",
	},
	"girdra_item_links": {
		"girdra_list_item_links", "girdra_list_item_link_badges", "girdra_create_item_link",
		"girdra_update_item_link", "girdra_archive_item_link",
	},
	"girdra_fields": {
		"girdra_list_fields", "girdra_get_field", "girdra_create_field",
		"girdra_update_field", "girdra_archive_field", "girdra_restore_field",
	},
	"girdra_task_types": {
		"girdra_list_task_types", "girdra_get_task_type", "girdra_create_task_type",
		"girdra_update_task_type", "girdra_duplicate_task_type",
		"girdra_archive_task_type", "girdra_restore_task_type",
	},
	"girdra_item_templates": {
		"girdra_list_item_templates", "girdra_get_item_template",
		"girdra_create_item_template", "girdra_update_item_template",
		"girdra_duplicate_item_template", "girdra_archive_item_template",
		"girdra_restore_item_template",
	},
	"girdra_saved_views": {
		"girdra_list_saved_views", "girdra_get_saved_view", "girdra_create_saved_view",
		"girdra_update_saved_view", "girdra_archive_saved_view",
		"girdra_restore_saved_view",
	},
	"girdra_follow_up_lists": {
		"girdra_list_follow_up_lists", "girdra_get_follow_up_list",
		"girdra_create_follow_up_list", "girdra_update_follow_up_list",
		"girdra_archive_follow_up_list", "girdra_restore_follow_up_list",
	},
	"girdra_productivity_dashboards": {
		"girdra_list_productivity_dashboards", "girdra_get_productivity_dashboard",
		"girdra_create_productivity_dashboard", "girdra_update_productivity_dashboard",
		"girdra_archive_productivity_dashboard",
		"girdra_restore_productivity_dashboard",
	},
	"girdra_options": {
		"girdra_list_options", "girdra_get_option", "girdra_create_option",
		"girdra_update_option", "girdra_archive_option", "girdra_restore_option",
	},
	"girdra_attachments": {
		"girdra_list_attachments", "girdra_upload_attachment",
		"girdra_archive_attachment", "girdra_restore_attachment",
		"girdra_rename_attachment",
	},
	"girdra_notifications": {
		"girdra_get_inbox_preferences", "girdra_update_inbox_preferences",
		"girdra_list_notifications", "girdra_mark_notification_read",
		"girdra_mark_notification_unread", "girdra_clear_notification",
		"girdra_restore_notification", "girdra_snooze_notification",
	},
}

var hiddenSharedToolNames = map[string]struct{}{
	"item.field.update":     {},
	"item.status.change":    {},
	"item.assignees.change": {},
	"item.archive":          {},
	"item.restore":          {},
}

func (s *Services) registerTool(tool registeredTool) {
	if s.registeredTools == nil {
		s.registeredTools = map[string]registeredTool{}
	}

	s.registeredTools[tool.name] = tool
}

type capturedResponse struct {
	header http.Header
	status int
	body   []byte
}

func (w *capturedResponse) Header() http.Header { return w.header }

func (w *capturedResponse) WriteHeader(status int) { w.status = status }

func (w *capturedResponse) Write(body []byte) (int, error) {
	w.body = append(w.body, body...)

	return len(body), nil
}

func (w *capturedResponse) Flush() {}

func (s *Services) serveFilteredToolList(w http.ResponseWriter, r *http.Request, next http.Handler) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body), r.Body))
		next.ServeHTTP(w, r)

		return
	}

	r.Body = io.NopCloser(bytes.NewReader(body))

	var request struct {
		Method string `json:"method"`
	}
	if err := json.Unmarshal(body, &request); err != nil || request.Method != "tools/list" {
		next.ServeHTTP(w, r)

		return
	}

	captured := &capturedResponse{header: make(http.Header)}
	next.ServeHTTP(captured, r)

	for name, values := range captured.header {
		for _, value := range values {
			w.Header().Add(name, value)
		}
	}

	if captured.status != 0 {
		w.WriteHeader(captured.status)
	}

	var response map[string]any
	if err := json.Unmarshal(captured.body, &response); err != nil {
		_, _ = w.Write(captured.body)

		return
	}

	result, ok := response["result"].(map[string]any)
	if !ok {
		_, _ = w.Write(captured.body)

		return
	}

	tools, ok := result["tools"].([]any)
	if !ok {
		_, _ = w.Write(captured.body)

		return
	}

	hidden := make(map[string]struct{}, len(hiddenSharedToolNames)+len(s.registeredTools))
	for name := range hiddenSharedToolNames {
		hidden[name] = struct{}{}
	}

	for _, names := range toolGroups {
		for _, name := range names {
			if _, registered := s.registeredTools[name]; registered {
				hidden[name] = struct{}{}
			}
		}
	}

	filtered := make([]any, 0, len(tools))
	for _, entry := range tools {
		tool, ok := entry.(map[string]any)
		if !ok {
			filtered = append(filtered, entry)

			continue
		}

		name, _ := tool["name"].(string)
		if _, omit := hidden[name]; !omit {
			filtered = append(filtered, entry)
		}
	}

	result["tools"] = filtered

	filteredBody, err := json.Marshal(response)
	if err != nil {
		_, _ = w.Write(captured.body)

		return
	}

	w.Header().Set("Content-Length", strconv.Itoa(len(filteredBody)))
	_, _ = w.Write(filteredBody)
}

func (s *Services) installAggregateTools() {
	aggregateNames := make([]string, 0, len(toolGroups))
	for name := range toolGroups {
		aggregateNames = append(aggregateNames, name)
	}

	sort.Strings(aggregateNames)

	for _, aggregateName := range aggregateNames {
		operations := toolGroups[aggregateName]

		registrations := make([]registeredTool, 0, len(operations))
		for _, name := range operations {
			if registration, ok := s.registeredTools[name]; ok {
				registrations = append(registrations, registration)
			}
		}

		if len(registrations) == 0 {
			continue
		}

		sort.Slice(registrations, func(i, j int) bool {
			return registrations[i].name < registrations[j].name
		})

		schema, err := aggregateInputSchema(registrations)
		if err != nil {
			panic(fmt.Errorf("schéma MCP agrégé %s : %w", aggregateName, err))
		}

		operationNames := make([]string, 0, len(registrations))
		readOnly := true
		destructive := false

		for _, registration := range registrations {
			operationNames = append(operationNames, strings.TrimPrefix(registration.name, "girdra_"))
			readOnly = readOnly && registration.readOnly
			destructive = destructive || registration.destructive
		}

		tool := &sdk.Tool{
			Name: aggregateName,
			Description: "Outil groupé. Choisir une opération parmi : " + strings.Join(
				operationNames,
				", ",
			) + ". Les validations et permissions de chaque opération restent appliquées.",
			InputSchema: schema,
			Annotations: annotations(readOnly, destructive),
		}
		sdk.AddTool[aggregateToolInput, out](
			s.server,
			tool,
			func(ctx context.Context, request *sdk.CallToolRequest, input aggregateToolInput) (*sdk.CallToolResult, out, error) {
				operation := "girdra_" + input.Operation
				for _, registration := range registrations {
					if registration.name != operation {
						continue
					}

					raw, err := json.Marshal(input.Input)
					if err != nil {
						return nil, out{}, fmt.Errorf("encoder les arguments de %s : %w", operation, err)
					}

					result, err := registration.invoke(ctx, request, raw)

					return nil, out{result}, err
				}

				return nil, out{}, fmt.Errorf("opération inconnue pour %s", aggregateName)
			},
		)
	}
}

func aggregateInputSchema(registrations []registeredTool) (map[string]any, error) {
	branches := make([]any, 0, len(registrations))
	definitions := map[string]any{}

	for _, registration := range registrations {
		raw, err := json.Marshal(registration.inputSchema)
		if err != nil {
			return nil, fmt.Errorf("encoder le schéma %s : %w", registration.name, err)
		}

		var operationSchema map[string]any
		if err := json.Unmarshal(raw, &operationSchema); err != nil {
			return nil, fmt.Errorf("décoder le schéma %s : %w", registration.name, err)
		}

		if defs, ok := operationSchema["$defs"].(map[string]any); ok {
			for name, definition := range defs {
				if previous, exists := definitions[name]; exists {
					previousJSON, _ := json.Marshal(previous)

					definitionJSON, _ := json.Marshal(definition)
					if string(previousJSON) != string(definitionJSON) {
						return nil, fmt.Errorf("définition JSON Schema conflictuelle %q", name)
					}

					continue
				}

				definitions[name] = definition
			}

			delete(operationSchema, "$defs")
		}

		branches = append(branches, map[string]any{
			jsonSchemaType: jsonSchemaObject,
			"properties": map[string]any{
				"operation": map[string]any{
					jsonSchemaType: "string",
					"const":        strings.TrimPrefix(registration.name, "girdra_"),
					"description":  registration.description,
				},
				"input": operationSchema,
			},
			"required":             []string{"operation", "input"},
			"additionalProperties": false,
		})
	}

	schema := map[string]any{
		jsonSchemaType: jsonSchemaObject,
		"oneOf":        branches,
	}
	if len(definitions) > 0 {
		schema["$defs"] = definitions
	}

	return schema, nil
}
