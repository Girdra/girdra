package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/workflow"
)

type workflowDTO struct {
	ID          string               `json:"id"`
	OwnerID     string               `json:"ownerId"`
	WorkspaceID string               `json:"workspaceId"`
	Name        string               `json:"name"`
	Version     uint64               `json:"version"`
	Active      bool                 `json:"active"`
	ArchivedAt  *time.Time           `json:"archivedAt,omitempty"`
	Triggers    []workflow.Trigger   `json:"triggers"`
	Variables   []workflow.Variable  `json:"variables"`
	Actions     []workflow.Action    `json:"actions"`
	Retry       workflow.RetryPolicy `json:"retry"`
}

func workflowView(w workflow.Workflow) workflowDTO {
	return workflowDTO{
		w.ID,
		w.OwnerID,
		w.WorkspaceID,
		w.Name,
		w.Version,
		w.Active,
		w.ArchivedAt,
		w.Triggers,
		w.Variables,
		w.Actions,
		w.Retry,
	}
}

type wfWorkspace struct {
	Workspace string `query:"workspaceId"`
	Archived  bool   `query:"archived"`
}
type wfMutation struct {
	ID        string `path:"id"`
	Workspace string `          query:"workspaceId"`
	Body      struct {
		Version uint64 `json:"version" minimum:"1"`
	}
}
type wfBody struct {
	Workspace string               `json:"workspaceId"`
	Name      string               `json:"name"`
	Triggers  []workflow.Trigger   `json:"triggers"`
	Variables []workflow.Variable  `json:"variables"`
	Actions   []workflow.Action    `json:"actions"`
	Retry     workflow.RetryPolicy `json:"retry"`
	Version   uint64               `json:"version"`
}
type wfCreateInput struct {
	Body wfBody
}
type (
	wfOut      struct{ Body workflowDTO }
	wfListOut  struct{ Body []workflowDTO }
	wfRunInput struct {
		ID        string `path:"id"`
		Workspace string `          query:"workspaceId"`
		Body      struct {
			OccurrenceKey string                    `json:"occurrenceKey"`
			Variables     map[string]workflow.Value `json:"variables"`
		}
	}
)
type wfExecutionOut struct{ Body workflow.Execution }

func (h *Handler) registerWorkflows(api huma.API) {
	huma.Register(
		api,
		huma.Operation{
			Method:        http.MethodGet,
			Path:          "/api/v1/workflows",
			OperationID:   "list-workflows",
			DefaultStatus: http.StatusOK,
			Tags:          []string{workflowTag},
		},
		h.listWorkflows,
	)
	huma.Register(
		api,
		huma.Operation{
			Method:        http.MethodPost,
			Path:          "/api/v1/workflows",
			OperationID:   "create-workflow",
			DefaultStatus: http.StatusCreated,
			Tags:          []string{workflowTag},
		},
		h.createWorkflow,
	)
	huma.Register(
		api,
		huma.Operation{
			Method:        http.MethodPut,
			Path:          "/api/v1/workflows/{id}",
			OperationID:   "update-workflow",
			DefaultStatus: http.StatusOK,
			Tags:          []string{workflowTag},
		},
		h.updateWorkflow,
	)
	huma.Register(
		api,
		huma.Operation{
			Method:        http.MethodPost,
			Path:          "/api/v1/workflows/{id}/activate",
			OperationID:   "activate-workflow",
			DefaultStatus: http.StatusOK,
			Tags:          []string{workflowTag},
		},
		func(ctx context.Context, in *wfMutation) (*wfOut, error) {
			return h.workflowState(ctx, in.ID, in.Workspace, in.Body.Version, true)
		},
	)
	huma.Register(
		api,
		huma.Operation{
			Method:        http.MethodPost,
			Path:          "/api/v1/workflows/{id}/pause",
			OperationID:   "pause-workflow",
			DefaultStatus: http.StatusOK,
			Tags:          []string{workflowTag},
		},
		func(ctx context.Context, in *wfMutation) (*wfOut, error) {
			return h.workflowState(ctx, in.ID, in.Workspace, in.Body.Version, false)
		},
	)
	huma.Register(
		api,
		huma.Operation{
			Method:        http.MethodPost,
			Path:          "/api/v1/workflows/{id}/archive",
			OperationID:   "archive-workflow",
			DefaultStatus: http.StatusOK,
			Tags:          []string{workflowTag},
		},
		func(ctx context.Context, in *wfMutation) (*wfOut, error) {
			return h.workflowArchive(ctx, in.ID, in.Workspace, in.Body.Version, false)
		},
	)
	huma.Register(
		api,
		huma.Operation{
			Method:        http.MethodPost,
			Path:          "/api/v1/workflows/{id}/restore",
			OperationID:   "restore-workflow",
			DefaultStatus: http.StatusOK,
			Tags:          []string{workflowTag},
		},
		func(ctx context.Context, in *wfMutation) (*wfOut, error) {
			return h.workflowArchive(ctx, in.ID, in.Workspace, in.Body.Version, true)
		},
	)
	huma.Register(
		api,
		huma.Operation{
			Method:        http.MethodPost,
			Path:          "/api/v1/workflows/{id}/run",
			OperationID:   "run-workflow",
			DefaultStatus: http.StatusOK,
			Tags:          []string{workflowTag},
		},
		h.runWorkflow,
	)
}

func (h *Handler) listWorkflows(ctx context.Context, in *wfWorkspace) (*wfListOut, error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	if err = h.validateWorkflowWorkspace(ctx, owner, in.Workspace); err != nil {
		return nil, workflowProblem(err)
	}

	values, err := h.workflows.List(ctx, owner, in.Workspace, in.Archived)
	if err != nil {
		return nil, workflowProblem(err)
	}

	out := make([]workflowDTO, 0, len(values))
	for _, v := range values {
		out = append(out, workflowView(v))
	}

	return &wfListOut{Body: out}, nil
}

func (h *Handler) createWorkflow(ctx context.Context, in *wfCreateInput) (*wfOut, error) {
	body := in.Body

	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	if h.organization != nil {
		if _, err = h.organization.GetSpace(ctx, owner, body.Workspace); err != nil {
			return nil, workflowProblem(workflow.ErrNotFound)
		}
	}

	if err = h.validateWorkflowTriggerLocations(ctx, owner, body.Workspace, body.Triggers); err != nil {
		return nil, workflowProblem(err)
	}

	v, err := h.workflows.Create(
		ctx,
		workflow.Workflow{
			OwnerID:     owner,
			WorkspaceID: body.Workspace,
			Name:        body.Name,
			Triggers:    body.Triggers,
			Variables:   body.Variables,
			Actions:     body.Actions,
			Retry:       body.Retry,
		},
	)
	if err != nil {
		return nil, workflowProblem(err)
	}

	return &wfOut{Body: workflowView(v)}, nil
}

func (h *Handler) updateWorkflow(ctx context.Context, in *wfIDBody) (*wfOut, error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	if err = h.validateWorkflowWorkspace(ctx, owner, in.Workspace); err != nil {
		return nil, workflowProblem(err)
	}

	if err = h.validateWorkflowTriggerLocations(ctx, owner, in.Workspace, in.Body.Triggers); err != nil {
		return nil, workflowProblem(err)
	}

	v, err := h.workflows.Update(
		ctx,
		owner,
		in.Workspace,
		in.ID,
		in.Body.Version,
		workflow.Workflow{
			Name:      in.Body.Name,
			Triggers:  in.Body.Triggers,
			Variables: in.Body.Variables,
			Actions:   in.Body.Actions,
			Retry:     in.Body.Retry,
		},
	)
	if err != nil {
		return nil, workflowProblem(err)
	}

	return &wfOut{Body: workflowView(v)}, nil
}

type wfIDBody struct {
	ID        string `path:"id"`
	Workspace string `          query:"workspaceId"`
	Body      wfBody
}

func (h *Handler) workflowState(
	ctx context.Context,
	id, workspace string,
	version uint64,
	active bool,
) (*wfOut, error) {
	owner, e := h.currentUserID()
	if e != nil {
		return nil, e
	}

	if e = h.validateWorkflowWorkspace(ctx, owner, workspace); e != nil {
		return nil, workflowProblem(e)
	}

	v, e := h.workflows.SetActive(ctx, owner, workspace, id, version, active)
	if e != nil {
		return nil, workflowProblem(e)
	}

	return &wfOut{Body: workflowView(v)}, nil
}

func (h *Handler) workflowArchive(
	ctx context.Context,
	id, workspace string,
	version uint64,
	restore bool,
) (*wfOut, error) {
	owner, e := h.currentUserID()
	if e != nil {
		return nil, e
	}

	if e = h.validateWorkflowWorkspace(ctx, owner, workspace); e != nil {
		return nil, workflowProblem(e)
	}

	v, e := h.workflows.Archive(ctx, owner, workspace, id, version, restore)
	if e != nil {
		return nil, workflowProblem(e)
	}

	return &wfOut{Body: workflowView(v)}, nil
}

func (h *Handler) runWorkflow(ctx context.Context, in *wfRunInput) (*wfExecutionOut, error) {
	owner, e := h.currentUserID()
	if e != nil {
		return nil, e
	}

	if e = h.validateWorkflowWorkspace(ctx, owner, in.Workspace); e != nil {
		return nil, workflowProblem(e)
	}

	v, e := h.workflows.Run(ctx, owner, in.Workspace, in.ID, in.Body.OccurrenceKey, in.Body.Variables)
	if e != nil {
		return nil, workflowProblem(e)
	}

	return &wfExecutionOut{Body: v}, nil
}

func workflowProblem(err error) error {
	switch {
	case errors.Is(err, workflow.ErrNotFound):
		return httpproblem.New(http.StatusNotFound, message.WorkflowNotFound)
	case errors.Is(err, workflow.ErrConflict):
		return httpproblem.New(http.StatusConflict, message.WorkflowConflict)
	case errors.Is(err, workflow.ErrInvalid):
		return httpproblem.New(http.StatusUnprocessableEntity, message.WorkflowInvalid)
	default:
		return httpproblem.New(http.StatusInternalServerError, message.InternalError)
	}
}

func (h *Handler) validateWorkflowWorkspace(ctx context.Context, owner, workspace string) error {
	if workspace == "" {
		return workflow.ErrInvalid
	}

	if h.organization == nil {
		return workflow.ErrNotFound
	}

	if _, err := h.organization.GetSpace(ctx, owner, workspace); err != nil {
		return workflow.ErrNotFound
	}

	return nil
}

func (h *Handler) validateWorkflowTriggerLocations(
	ctx context.Context,
	owner, workspace string,
	triggers []workflow.Trigger,
) error {
	if h.organization == nil {
		return workflow.ErrNotFound
	}

	for _, trigger := range triggers {
		if trigger.Kind != workflow.StatusAge {
			continue
		}

		if err := h.validateStatusAgeTriggerLocation(ctx, owner, workspace, trigger); err != nil {
			return err
		}
	}

	return nil
}

func (h *Handler) validateStatusAgeTriggerLocation(
	ctx context.Context,
	owner, workspace string,
	trigger workflow.Trigger,
) error {
	list, err := h.organization.GetList(ctx, owner, trigger.LocationID)
	if err != nil || list.SpaceID != workspace || list.IsArchived() {
		return workflow.ErrInvalid
	}

	if !listHasWorkflowStatus(list, trigger.Status) {
		return workflow.ErrInvalid
	}

	fields, err := h.organization.ListFields(ctx, owner, trigger.LocationID, productivity.OrganizationFilter{})
	if err != nil {
		return workflow.ErrInvalid
	}

	return validateStatusAgeConditions(trigger.Conditions, fields)
}

func listHasWorkflowStatus(list productivity.OrganizationList, name string) bool {
	if len(list.Statuses) == 0 {
		return true
	}

	for _, status := range list.Statuses {
		if status.Name == name {
			return true
		}
	}

	return false
}

func validateStatusAgeConditions(conditions []workflow.Condition, fields []productivity.FieldDefinition) error {
	for _, condition := range conditions {
		if workflowBuiltInCondition(condition.Field) {
			continue
		}

		if !hasActiveWorkflowField(fields, condition.Field) {
			return workflow.ErrInvalid
		}
	}

	return nil
}

func hasActiveWorkflowField(fields []productivity.FieldDefinition, fieldID string) bool {
	for _, field := range fields {
		if field.ID == fieldID && !field.IsArchived() {
			return true
		}
	}

	return false
}

func workflowBuiltInCondition(field string) bool {
	switch field {
	case "id", "publicId", "listId", "title", "type", "status", "owner":
		return true
	default:
		return false
	}
}
