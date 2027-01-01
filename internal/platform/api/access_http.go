package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"go.girdra.dev/girdra/internal/access"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
)

// ConfigureAccess wires the sharing of the household with its members.
func ConfigureAccess(h *Handler, service *access.Service) { h.access = service }

// accessScope resolves what the connected person may see. Without the
// sharing service (tests, tools) the whole household is open, as for the owner.
func (h *Handler) accessScope(ctx context.Context) (*access.Scope, error) {
	if h.access == nil {
		return access.FullScope(), nil
	}

	return h.access.ScopeFor(ctx)
}

// requireItemPermission reads an item and refuses it when the person lacks
// the permission. A hidden item reads as missing, so its existence leaks not.
func (h *Handler) requireItemPermission(
	ctx context.Context,
	owner, id string,
	needed access.Permission,
) (productivity.Item, *access.Scope, error) {
	scope, err := h.accessScope(ctx)
	if err != nil {
		return productivity.Item{}, nil, err
	}

	item, err := h.organization.GetItem(ctx, owner, id)
	if err != nil {
		return productivity.Item{}, nil, err
	}

	if !scope.Full() {
		permission := scope.ItemPermission(item)
		if permission == access.PermissionNone && !scope.IsPath(item) {
			return productivity.Item{}, nil, domain.ErrNotFound
		}

		if access.Widest(permission, needed) != permission {
			return productivity.Item{}, nil, domain.ErrForbidden
		}
	}

	return item, scope, nil
}

// presentItem shapes an item body for the person, with their permission.
func presentItem(scope *access.Scope, item productivity.Item) organizationItemBody {
	presented, _ := scope.Present(item)
	body := organizationItemBodyOf(presented)

	if !scope.Full() {
		body.AccessPath = scope.IsPath(item)
		body.Access = string(scope.ItemPermission(item))
	}

	return body
}

type accessGrantBody struct {
	ID         string     `json:"id"`
	MemberID   string     `json:"memberId"`
	Level      string     `json:"level"                enum:"space,folder,list,item,view"`
	ResourceID string     `json:"resourceId"`
	Permission string     `json:"permission"           enum:"read,edit"`
	GrantedBy  string     `json:"grantedBy,omitempty"`
	Inherited  bool       `json:"inherited"`
	SourceName string     `json:"sourceName,omitempty"                                    doc:"Name of the resource that is shared."`
	Version    uint64     `json:"version"`
	ArchivedAt *time.Time `json:"archivedAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

func accessGrantResponse(value access.Grant) accessGrantBody {
	return accessGrantBody{
		ID: value.ID, MemberID: value.MemberID, Level: string(value.Level), ResourceID: value.ResourceID,
		Permission: string(value.Permission), GrantedBy: value.GrantedBy, Version: value.Version,
		ArchivedAt: value.ArchivedAt, CreatedAt: value.CreatedAt, UpdatedAt: value.UpdatedAt,
	}
}

type accessGrantsQuery struct {
	Level      string `query:"level"      enum:"space,folder,list,item,view" required:"false"`
	ResourceID string `query:"resourceId"                                    required:"false"`
	MemberID   string `query:"memberId"                                      required:"false"`
}

type accessGrantsOutput struct {
	Body struct {
		Grants []accessGrantBody `json:"grants"`
	}
}

type accessGrantOutput struct{ Body accessGrantBody }

type accessGrantCreateInput struct {
	Body struct {
		MemberID   string `json:"memberId"`
		Level      string `json:"level"      enum:"space,folder,list,item,view"`
		ResourceID string `json:"resourceId"`
		Permission string `json:"permission" enum:"read,edit"`
	}
}

type accessGrantUpdateInput struct {
	ID   string `path:"id"`
	Body struct {
		Permission string `json:"permission" enum:"read,edit"`
		Version    uint64 `json:"version"    minimum:"1"`
	}
}

func (h *Handler) listAccessGrants(ctx context.Context, in *accessGrantsQuery) (*accessGrantsOutput, error) {
	if h.access == nil {
		return nil, problem(domain.ErrNotFound)
	}

	output := &accessGrantsOutput{}
	output.Body.Grants = []accessGrantBody{}

	switch {
	case in.ResourceID != "" && in.Level != "":
		entries, err := h.access.ListForResource(ctx, access.Level(in.Level), in.ResourceID)
		if err != nil {
			return nil, problem(err)
		}

		for _, entry := range entries {
			body := accessGrantResponse(entry.Grant)
			body.Inherited, body.SourceName = entry.Inherited, entry.SourceName
			output.Body.Grants = append(output.Body.Grants, body)
		}
	case in.MemberID != "":
		grants, err := h.access.ListForMember(ctx, in.MemberID)
		if err != nil {
			return nil, problem(err)
		}

		for _, grant := range grants {
			output.Body.Grants = append(output.Body.Grants, accessGrantResponse(grant))
		}
	default:
		return nil, problem(domain.ErrInvalid)
	}

	return output, nil
}

func (h *Handler) createAccessGrant(ctx context.Context, in *accessGrantCreateInput) (*accessGrantOutput, error) {
	if h.access == nil {
		return nil, problem(domain.ErrNotFound)
	}

	value, err := h.access.Share(ctx, access.GrantInput{
		MemberID: in.Body.MemberID, Level: access.Level(in.Body.Level), ResourceID: in.Body.ResourceID,
		Permission: access.Permission(in.Body.Permission),
	})
	if err != nil {
		return nil, problem(err)
	}

	return &accessGrantOutput{Body: accessGrantResponse(value)}, nil
}

func (h *Handler) updateAccessGrant(ctx context.Context, in *accessGrantUpdateInput) (*accessGrantOutput, error) {
	if h.access == nil {
		return nil, problem(domain.ErrNotFound)
	}

	value, err := h.access.Update(ctx, in.ID, access.Permission(in.Body.Permission), in.Body.Version)
	if err != nil {
		return nil, problem(err)
	}

	return &accessGrantOutput{Body: accessGrantResponse(value)}, nil
}

func (h *Handler) revokeAccessGrant(ctx context.Context, in *versionInput) (*accessGrantOutput, error) {
	if h.access == nil {
		return nil, problem(domain.ErrNotFound)
	}

	value, err := h.access.Revoke(ctx, in.ID, in.Body.Version)
	if err != nil {
		return nil, problem(err)
	}

	return &accessGrantOutput{Body: accessGrantResponse(value)}, nil
}

func (h *Handler) registerAccess(api huma.API) {
	reg(api, http.MethodGet, "/api/v1/access/grants", "list-access-grants", h.listAccessGrants)
	reg(api, http.MethodPost, "/api/v1/access/grants", "create-access-grant", h.createAccessGrant)
	reg(api, http.MethodPut, "/api/v1/access/grants/{id}", "update-access-grant", h.updateAccessGrant)
	reg(api, http.MethodPost, "/api/v1/access/grants/{id}/revoke", "revoke-access-grant", h.revokeAccessGrant)
}

// requireCreatePermission refuses to add an item where the person may not edit.
func (h *Handler) requireCreatePermission(ctx context.Context, owner, listID, parentID string) error {
	scope, err := h.accessScope(ctx)
	if err != nil || scope.Full() {
		return err
	}

	var parent *productivity.Item

	if parentID != "" {
		value, getErr := h.organization.GetItem(ctx, owner, parentID)
		if getErr != nil {
			return getErr
		}

		parent = &value
	}

	if scope.CanCreateIn(listID, parent) {
		return nil
	}

	if !scope.ListVisible(listID) {
		return domain.ErrNotFound
	}

	return domain.ErrForbidden
}

type scopeCheck func(*access.Scope, string) bool

var (
	scopeCheckSpace  scopeCheck = (*access.Scope).SpaceVisible
	scopeCheckFolder scopeCheck = (*access.Scope).FolderVisible
)

// requireVisible reads a hidden space or folder as missing.
func (h *Handler) requireVisible(ctx context.Context, visible scopeCheck, id string) error {
	scope, err := h.accessScope(ctx)
	if err != nil {
		return err
	}

	if !visible(scope, id) {
		return domain.ErrNotFound
	}

	return nil
}
