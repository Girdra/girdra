package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"go.girdra.dev/girdra/internal/access"
	"go.girdra.dev/girdra/internal/assignment"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
)

// ConfigureAssignment wires the members who may be assigned an item.
func ConfigureAssignment(h *Handler, service *assignment.Service) { h.assignment = service }

type assigneeCandidateBody struct {
	MemberID string `json:"memberId"`
	Access   bool   `json:"access"   doc:"The member already sees the item; otherwise share it before you assign it."`
}

type assigneeCandidatesOutput struct {
	Body struct {
		Candidates []assigneeCandidateBody `json:"candidates"`
	}
}

// listAssigneeCandidates lists the members who could be assigned the item,
// the owner first, and whether each one can already see it.
func (h *Handler) listAssigneeCandidates(ctx context.Context, in *idInput) (*assigneeCandidatesOutput, error) {
	if h.assignment == nil {
		return nil, problem(domain.ErrNotFound)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	item, _, err := h.requireItemPermission(ctx, owner, in.ID, access.PermissionRead)
	if err != nil {
		return nil, problem(err)
	}

	candidates, err := h.assignment.Candidates(ctx, item)
	if err != nil {
		return nil, problem(err)
	}

	output := &assigneeCandidatesOutput{}

	output.Body.Candidates = append(
		make([]assigneeCandidateBody, 0, len(candidates)+1),
		assigneeCandidateBody{MemberID: productivity.OwnerAssignee, Access: true},
	)

	for _, candidate := range candidates {
		output.Body.Candidates = append(output.Body.Candidates, assigneeCandidateBody{
			MemberID: candidate.Member.ID, Access: candidate.Access,
		})
	}

	return output, nil
}

func (h *Handler) registerAssignment(api huma.API) {
	reg(api, http.MethodGet, "/api/v1/items/{id}/assignees", "list-item-assignee-candidates", h.listAssigneeCandidates)
}
