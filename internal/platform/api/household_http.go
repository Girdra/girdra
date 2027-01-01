package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/household"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/oidcclient"
	"go.girdra.dev/girdra/internal/productivity"
)

// ConfigureHousehold wires the members of the household.
func ConfigureHousehold(h *Handler, service *household.Service) { h.household = service }

type householdMemberBody struct {
	ID                       string                               `json:"id"`
	Email                    string                               `json:"email"`
	Name                     string                               `json:"name"`
	Picture                  string                               `json:"picture,omitempty"`
	Role                     string                               `json:"role"                               enum:"owner,admin,member,reader"`
	Apps                     []string                             `json:"apps"`
	ApplicationRoleOverrides map[string]string                    `json:"applicationRoleOverrides,omitempty"`
	ResolvedApplicationRoles map[string]oidcclient.RoleResolution `json:"resolvedApplicationRoles,omitempty"`
	Status                   string                               `json:"status"                             enum:"invited,active"`
	InvitedBy                string                               `json:"invitedBy,omitempty"`
	InvitedAt                time.Time                            `json:"invitedAt"`
	AcceptedAt               *time.Time                           `json:"acceptedAt,omitempty"`
	LastLoginAt              *time.Time                           `json:"lastLoginAt,omitempty"`
	Version                  uint64                               `json:"version"`
	ArchivedAt               *time.Time                           `json:"archivedAt,omitempty"`
}

type householdApplicationBody struct {
	Key              string            `json:"key"`
	Name             string            `json:"name"`
	ApplicationRoles []string          `json:"applicationRoles"`
	RoleMappings     map[string]string `json:"roleMappings"`
}

type householdMembersOutput struct {
	Body struct {
		Members []householdMemberBody `json:"members"`
	}
}

type householdMemberOutput struct{ Body householdMemberBody }

type householdInviteInput struct {
	Body struct {
		Email string `json:"email"                   maxLength:"254"`
		Role  string `json:"role"                    enum:"admin,member,reader"`
	}
}

type householdInviteOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         struct {
		Member     householdMemberBody `json:"member"`
		MailSent   bool                `json:"mailSent"`
		MailDetail string              `json:"mailDetail,omitempty" doc:"Why the e-mail was not sent, in English."`
		MailError  *message.Detail     `json:"mailError,omitempty" doc:"Same reason, with its code."`
		Link       string              `json:"link"`
		// LinkExpiresAt is set when the link lets the member choose a password.
		LinkExpiresAt *time.Time `json:"linkExpiresAt,omitempty"`
	}
}

type householdUpdateInput struct {
	ID   string `path:"id"`
	Body struct {
		Role                     string            `json:"role"          enum:"admin,member,reader"`
		Apps                     []string          `json:"apps,omitempty" required:"false"`
		ApplicationRoleOverrides map[string]string `json:"applicationRoleOverrides,omitempty" required:"false"`
		Version                  uint64            `json:"version"       minimum:"1"`
	}
}

func householdMemberResponse(value household.Member, applications ...oidcclient.Client) householdMemberBody {
	name := value.Name
	if name == "" {
		name = strings.Split(value.Email, "@")[0]
	}

	resolved := make(map[string]oidcclient.RoleResolution, len(applications))
	for _, application := range applications {
		if application.ArchivedAt == nil {
			resolved[application.Key] = oidcclient.ResolveRole(
				application, value.Role, value.ApplicationRoleOverrides,
			)
		}
	}

	return householdMemberBody{
		ID: value.ID, Email: value.Email, Name: name, Picture: value.Picture, Role: string(value.Role),
		Apps:                     append([]string{}, value.Apps...),
		ApplicationRoleOverrides: cloneHouseholdRoleMappings(value.ApplicationRoleOverrides),
		ResolvedApplicationRoles: resolved,
		Status:                   string(value.Status), InvitedBy: value.InvitedBy, InvitedAt: value.InvitedAt,
		AcceptedAt: value.AcceptedAt, LastLoginAt: value.LastLoginAt, Version: value.Version,
		ArchivedAt: value.ArchivedAt,
	}
}

// publicOrigin is the Girdra address put in invitation links, empty when no
// domain is configured.
func (h *Handler) publicOrigin() string {
	if h.settings != nil {
		if snapshot := h.settings.Current(); snapshot != nil {
			return snapshot.State.Settings.PublicOrigin()
		}
	}

	return ""
}

func householdInviteResponse(result household.InviteResult, applications []oidcclient.Client) *householdInviteOutput {
	output := &householdInviteOutput{CacheControl: cacheControlNoStore}
	output.Body.Member = householdMemberResponse(result.Member, applications...)
	output.Body.MailSent = result.MailSent

	if result.MailProblem != nil {
		detail := message.DetailOf(result.MailProblem)
		output.Body.MailDetail, output.Body.MailError = detail.Message, codedDetail(detail)
	}

	output.Body.Link = result.Link

	if !result.LinkExpiresAt.IsZero() {
		output.Body.LinkExpiresAt = &result.LinkExpiresAt
	}

	return output
}

func (h *Handler) listHouseholdMembers(ctx context.Context, _ *struct{}) (*householdMembersOutput, error) {
	if h.household == nil {
		return nil, problem(domain.ErrNotFound)
	}

	values, err := h.household.List(ctx)
	if err != nil {
		return nil, problem(err)
	}

	person, _ := actor.From(ctx)
	applications := h.applicationCatalog(ctx)
	output := &householdMembersOutput{}
	output.Body.Members = make([]householdMemberBody, 0, len(values))

	hasOwner := false

	for _, value := range values {
		// Only administrators see revoked members and pending invitations.
		if !person.IsAdmin() && (value.IsArchived() || value.Status != household.StatusActive) {
			continue
		}

		hasOwner = hasOwner || value.Role == actor.RoleOwner

		body := householdMemberResponse(value, applications...)
		if value.Role == actor.RoleOwner {
			body.Apps = h.activeApplicationKeys(ctx)
		}

		output.Body.Members = append(output.Body.Members, body)
	}

	if !hasOwner {
		if owner, ownerErr := h.currentUserID(); ownerErr == nil {
			entry := household.Member{
				ID: productivity.OwnerAssignee, Email: owner, Role: actor.RoleOwner, Status: household.StatusActive,
			}
			if person.Role == actor.RoleOwner {
				entry.Name, entry.Picture = person.Name, person.Picture
			}

			body := householdMemberResponse(entry, applications...)
			body.Apps = h.activeApplicationKeys(ctx)
			output.Body.Members = append([]householdMemberBody{body}, output.Body.Members...)
		}
	}

	return output, nil
}

func (h *Handler) inviteHouseholdMember(
	ctx context.Context,
	input *householdInviteInput,
) (*householdInviteOutput, error) {
	if h.household == nil {
		return nil, problem(domain.ErrNotFound)
	}

	origin := h.publicOrigin()

	result, err := h.household.Invite(ctx, household.InviteInput{
		Email: input.Body.Email, Role: actor.Role(input.Body.Role),
		Link: origin + "/login", Origin: origin,
	})
	if err != nil {
		return nil, problem(err)
	}

	return householdInviteResponse(result, h.applicationCatalog(ctx)), nil
}

type householdMemberIDInput struct {
	ID string `path:"id"`
}

// renewHouseholdPasswordLink returns a new link to copy, for an invitation
// that expired or a member who lost their password.
func (h *Handler) renewHouseholdPasswordLink(
	ctx context.Context,
	input *householdMemberIDInput,
) (*householdInviteOutput, error) {
	if h.household == nil {
		return nil, problem(domain.ErrNotFound)
	}

	member, err := h.household.Get(ctx, input.ID)
	if err != nil {
		return nil, problem(err)
	}

	events := []memberApplicationAuditEvent{{
		action: "household.password_link.create", resource: member.Email,
	}}
	if err = h.recordMemberApplicationAudit(ctx, events, "started"); err != nil {
		return nil, problem(err)
	}

	result, err := h.household.RenewLink(ctx, input.ID, h.publicOrigin())
	if err != nil {
		_ = h.recordMemberApplicationAudit(ctx, events, auditOutcomeFailure)

		return nil, problem(err)
	}

	if err = h.recordMemberApplicationAudit(ctx, events, auditOutcomeSuccess); err != nil {
		return nil, problem(err)
	}

	return householdInviteResponse(result, h.applicationCatalog(ctx)), nil
}

func (h *Handler) updateHouseholdMember(
	ctx context.Context,
	input *householdUpdateInput,
) (*householdMemberOutput, error) {
	if h.household == nil {
		return nil, problem(domain.ErrNotFound)
	}

	apps, err := h.memberAppGrants(ctx, input.Body.Apps)
	if err != nil {
		return nil, problem(err)
	}

	roleOverrides, err := h.memberApplicationRoleOverrides(ctx, input.Body.ApplicationRoleOverrides)
	if err != nil {
		return nil, problem(err)
	}

	events, err := h.memberApplicationAuditEvents(ctx, input.ID, apps, input.Body.Apps != nil)
	if err != nil {
		return nil, problem(err)
	}

	roleEvents, err := h.memberRoleAuditEvents(
		ctx, input.ID, roleOverrides, input.Body.ApplicationRoleOverrides != nil,
	)
	if err != nil {
		return nil, problem(err)
	}

	events = append(events, roleEvents...)

	if err = h.recordMemberApplicationAudit(ctx, events, "started"); err != nil {
		return nil, problem(err)
	}

	value, err := h.household.Update(ctx, household.UpdateInput{
		ID: input.ID, Role: actor.Role(input.Body.Role),
		Apps: apps, ApplicationRoleOverrides: roleOverrides, Version: input.Body.Version,
	})
	if err != nil {
		_ = h.recordMemberApplicationAudit(ctx, events, "failure")

		return nil, problem(err)
	}

	if err = h.recordMemberApplicationAudit(ctx, events, "success"); err != nil {
		return nil, problem(err)
	}

	return &householdMemberOutput{
		Body: householdMemberResponse(value, h.applicationCatalog(ctx)...),
	}, nil
}

type memberApplicationAuditEvent struct {
	action   string
	resource string
}

func (h *Handler) memberAppGrants(ctx context.Context, requested []string) ([]string, error) {
	if requested == nil {
		return nil, nil
	}

	if h.oidcApplications == nil {
		return nil, domain.ErrNotFound
	}

	registered, err := h.oidcApplications.List(ctx)
	if err != nil {
		return nil, err
	}

	active := make(map[string]bool, len(registered))
	for _, application := range registered {
		if application.ArchivedAt == nil {
			active[application.Key] = true
		}
	}

	seen := make(map[string]bool, len(requested))

	apps := make([]string, 0, len(requested))
	for _, key := range requested {
		if !active[key] || seen[key] {
			return nil, domain.ErrInvalid
		}

		seen[key] = true
		apps = append(apps, key)
	}

	return apps, nil
}

func (h *Handler) applicationCatalog(ctx context.Context) []oidcclient.Client {
	if h.oidcApplications == nil {
		return nil
	}

	applications, err := h.oidcApplications.List(ctx)
	if err != nil {
		return nil
	}

	active := make([]oidcclient.Client, 0, len(applications))
	for _, application := range applications {
		if application.ArchivedAt == nil {
			active = append(active, application)
		}
	}

	return active
}

func (h *Handler) memberApplicationRoleOverrides(
	ctx context.Context,
	requested map[string]string,
) (map[string]string, error) {
	if requested == nil {
		return nil, nil
	}

	if h.oidcApplications == nil {
		return nil, domain.ErrNotFound
	}

	applications, err := h.oidcApplications.List(ctx)
	if err != nil {
		return nil, err
	}

	active := make(map[string]oidcclient.Client, len(applications))
	for _, application := range applications {
		if application.ArchivedAt == nil {
			active[application.Key] = application
		}
	}

	overrides := make(map[string]string, len(requested))
	for key, role := range requested {
		application, ok := active[key]
		if !ok {
			return nil, domain.ErrInvalid
		}

		if role == "none" {
			role = ""
		}

		if role != "" && !slices.Contains(application.ApplicationRoles, role) {
			return nil, domain.ErrInvalid
		}

		overrides[key] = role
	}

	return overrides, nil
}

func (h *Handler) memberRoleAuditEvents(
	ctx context.Context,
	memberID string,
	overrides map[string]string,
	replace bool,
) ([]memberApplicationAuditEvent, error) {
	if !replace {
		return nil, nil
	}

	previous, err := h.household.Get(ctx, memberID)
	if err != nil {
		return nil, err
	}

	keys := make(map[string]bool, len(previous.ApplicationRoleOverrides)+len(overrides))
	for key := range previous.ApplicationRoleOverrides {
		keys[key] = true
	}

	for key := range overrides {
		keys[key] = true
	}

	ordered := make([]string, 0, len(keys))
	for key := range keys {
		if previous.ApplicationRoleOverrides[key] != overrides[key] ||
			hasOverride(previous.ApplicationRoleOverrides, key) != hasOverride(overrides, key) {
			ordered = append(ordered, key)
		}
	}

	slices.Sort(ordered)

	events := make([]memberApplicationAuditEvent, 0, len(ordered))
	for _, key := range ordered {
		events = append(events, memberApplicationAuditEvent{
			action:   "household.application_role.override",
			resource: previous.Email + ":" + key,
		})
	}

	return events, nil
}

func hasOverride(values map[string]string, key string) bool {
	_, ok := values[key]

	return ok
}

func (h *Handler) memberApplicationAuditEvents(
	ctx context.Context,
	memberID string,
	apps []string,
	replace bool,
) ([]memberApplicationAuditEvent, error) {
	if !replace {
		return nil, nil
	}

	previous, err := h.household.Get(ctx, memberID)
	if err != nil {
		return nil, err
	}

	oldApps := make(map[string]bool, len(previous.Apps))
	newApps := make(map[string]bool, len(apps))

	for _, key := range previous.Apps {
		oldApps[key] = true
	}

	for _, key := range apps {
		newApps[key] = true
	}

	removed, added := make([]string, 0), make([]string, 0)

	for key := range oldApps {
		if !newApps[key] {
			removed = append(removed, key)
		}
	}

	for key := range newApps {
		if !oldApps[key] {
			added = append(added, key)
		}
	}

	slices.Sort(removed)
	slices.Sort(added)

	events := make([]memberApplicationAuditEvent, 0, len(removed)+len(added))
	for _, key := range removed {
		events = append(events, memberApplicationAuditEvent{
			action: "household.application.revoke", resource: previous.Email + ":" + key,
		})
	}

	for _, key := range added {
		events = append(events, memberApplicationAuditEvent{
			action: "household.application.grant", resource: previous.Email + ":" + key,
		})
	}

	return events, nil
}

func (h *Handler) recordMemberApplicationAudit(
	ctx context.Context,
	events []memberApplicationAuditEvent,
	outcome string,
) error {
	if len(events) == 0 {
		return nil
	}

	if h.securityAudit == nil {
		return errors.New("audit unavailable")
	}

	owner, err := h.currentUserID()
	if err != nil {
		return err
	}

	person, _ := actor.From(ctx)
	for _, event := range events {
		if err = h.securityAudit.Record(ctx, owner, person.Email, event.action, event.resource, outcome); err != nil {
			return err
		}
	}

	return nil
}

func (h *Handler) revokeHouseholdMember(ctx context.Context, input *versionInput) (*householdMemberOutput, error) {
	if h.household == nil {
		return nil, problem(domain.ErrNotFound)
	}

	member, err := h.household.Get(ctx, input.ID)
	if err != nil {
		return nil, problem(err)
	}

	events := make([]memberApplicationAuditEvent, 0, len(member.Apps))
	for _, key := range member.Apps {
		events = append(events, memberApplicationAuditEvent{
			action: "household.application.revoke", resource: member.Email + ":" + key,
		})
	}

	slices.SortFunc(events, func(left, right memberApplicationAuditEvent) int {
		return strings.Compare(left.resource, right.resource)
	})

	if err = h.recordMemberApplicationAudit(ctx, events, "started"); err != nil {
		return nil, problem(err)
	}

	value, err := h.household.Revoke(ctx, input.ID, input.Body.Version)
	if err != nil {
		_ = h.recordMemberApplicationAudit(ctx, events, "failure")

		return nil, problem(err)
	}

	if err = h.recordMemberApplicationAudit(ctx, events, "success"); err != nil {
		return nil, problem(err)
	}

	return &householdMemberOutput{
		Body: householdMemberResponse(value, h.applicationCatalog(ctx)...),
	}, nil
}

func (h *Handler) registerHousehold(api huma.API) {
	reg(
		api,
		http.MethodGet,
		"/api/v1/household/applications",
		"list-household-oidc-applications",
		h.listHouseholdOIDCApplications,
	)
	reg(api, http.MethodGet, "/api/v1/household/members", "list-household-members", h.listHouseholdMembers)
	reg(api, http.MethodPost, "/api/v1/household/members", "invite-household-member", h.inviteHouseholdMember)
	reg(api, http.MethodPut, "/api/v1/household/members/{id}", "update-household-member", h.updateHouseholdMember)
	reg(
		api, http.MethodPost, "/api/v1/household/members/{id}/revoke", "revoke-household-member",
		h.revokeHouseholdMember,
	)
	reg(
		api, http.MethodPost, "/api/v1/household/members/{id}/password-link", "renew-household-password-link",
		h.renewHouseholdPasswordLink,
	)
}

type householdOIDCApplicationsOutput struct {
	Body struct {
		Applications []householdApplicationBody `json:"applications"`
	}
}

func (h *Handler) listHouseholdOIDCApplications(
	ctx context.Context,
	_ *struct{},
) (*householdOIDCApplicationsOutput, error) {
	person, ok := actor.From(ctx)
	if !ok || !person.IsAdmin() {
		return nil, problem(domain.ErrForbidden)
	}

	if h.oidcApplications == nil {
		return nil, problem(domain.ErrNotFound)
	}

	applications, err := h.oidcApplications.List(ctx)
	if err != nil {
		return nil, problem(err)
	}

	active := make([]householdApplicationBody, 0, len(applications))
	for _, application := range applications {
		if application.ArchivedAt == nil {
			active = append(active, householdApplicationBody{
				Key: application.Key, Name: application.Name,
				ApplicationRoles: append([]string{}, application.ApplicationRoles...),
				RoleMappings:     cloneHouseholdRoleMappings(application.RoleMappings),
			})
		}
	}

	output := &householdOIDCApplicationsOutput{}
	output.Body.Applications = active

	return output, nil
}

func cloneHouseholdRoleMappings(values map[string]string) map[string]string {
	if values == nil {
		return map[string]string{}
	}

	result := make(map[string]string, len(values))
	for key, value := range values {
		result[key] = value
	}

	return result
}

func (h *Handler) activeApplicationKeys(ctx context.Context) []string {
	if h.oidcApplications == nil {
		return []string{}
	}

	applications, err := h.oidcApplications.List(ctx)
	if err != nil {
		return []string{}
	}

	keys := make([]string, 0, len(applications))
	for _, application := range applications {
		if application.ArchivedAt == nil {
			keys = append(keys, application.Key)
		}
	}

	return keys
}
