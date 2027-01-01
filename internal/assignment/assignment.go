// Package assignment checks the household members assigned to an item and
// tells them in their Inbox.
//
// A member can only be assigned an item they can see: an administrator always
// can, a member through what is shared with them. The owner, who has no member
// document, is assigned as productivity.OwnerAssignee.
package assignment

import (
	"context"
	"errors"
	"strconv"

	"go.girdra.dev/girdra/internal/access"
	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/household"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/notification"
	"go.girdra.dev/girdra/internal/ownerscope"
	"go.girdra.dev/girdra/internal/productivity"
)

// Members reads the members of the household of the context's owner.
type Members interface {
	Get(ctx context.Context, id string) (household.Member, error)
	List(ctx context.Context) ([]household.Member, error)
}

// Scopes resolves what a person of the household may see.
type Scopes interface {
	ScopeForActor(ctx context.Context, owner string, person actor.Actor) (*access.Scope, error)
}

// Items reads the parent of a new item and the space of its list.
type Items interface {
	GetItem(ctx context.Context, owner, id string) (productivity.Item, error)
	GetList(ctx context.Context, owner, id string) (productivity.OrganizationList, error)
}

// Inbox tells a person.
type Inbox interface {
	NotifyInboxEvent(ctx context.Context, event notification.InboxEvent) (notification.Notification, error)
}

// Service implements productivity.ItemAssignees.
type Service struct {
	members Members
	scopes  Scopes
	items   Items
	inbox   Inbox
}

var (
	_ productivity.ItemAssignees           = (*Service)(nil)
	_ productivity.CommentMentionsNotifier = (*Service)(nil)
)

func NewService(members Members, scopes Scopes, items Items, inbox Inbox) *Service {
	return &Service{members: members, scopes: scopes, items: items, inbox: inbox}
}

// CheckAssignees refuses a member that does not exist, was revoked, or cannot
// see the item.
func (s *Service) CheckAssignees(ctx context.Context, item productivity.Item, added []string) error {
	ctx = ownerscope.WithOwner(ctx, item.OwnerID)

	for _, id := range added {
		if id == productivity.OwnerAssignee {
			continue
		}

		member, err := s.members.Get(ctx, id)
		if errors.Is(err, domain.ErrNotFound) {
			return message.MemberUnknown.As(domain.ErrInvalid)
		}

		if err != nil {
			return err
		}

		if member.IsArchived() {
			return message.MemberRevoked.As(domain.ErrInvalid, "member", displayName(member))
		}

		visible, err := s.canSee(ctx, item, member.Actor())
		if err != nil {
			return err
		}

		if !visible {
			return message.MemberWithoutAccess.As(domain.ErrInvalid, "member", displayName(member))
		}
	}

	return nil
}

// Candidate is a member who may be assigned an item, with whether they can
// already see it.
type Candidate struct {
	Member household.Member
	Access bool
}

// Candidates lists the members of the household who could be assigned the
// item (not the owner, whom the caller adds), and whether each one can see it.
// Revoked members are left out.
func (s *Service) Candidates(ctx context.Context, item productivity.Item) ([]Candidate, error) {
	ctx = ownerscope.WithOwner(ctx, item.OwnerID)

	members, err := s.members.List(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]Candidate, 0, len(members))

	for _, member := range members {
		if member.IsArchived() {
			continue
		}

		visible, err := s.canSee(ctx, item, member.Actor())
		if err != nil {
			return nil, err
		}

		result = append(result, Candidate{Member: member, Access: visible})
	}

	return result, nil
}

// canSee reports whether a person may see the item; a new sub-item is seen
// through its parent.
func (s *Service) canSee(ctx context.Context, item productivity.Item, person actor.Actor) (bool, error) {
	if person.IsAdmin() {
		return true, nil
	}

	scope, err := s.scopes.ScopeForActor(ctx, item.OwnerID, person)
	if err != nil {
		return false, err
	}

	if scope.ItemPermission(item) != access.PermissionNone {
		return true, nil
	}

	if item.ParentID == "" {
		return false, nil
	}

	parent, err := s.items.GetItem(ctx, item.OwnerID, item.ParentID)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return scope.ItemPermission(parent) != access.PermissionNone, nil
}

// AssigneesAdded tells each newly assigned member, but not the person who
// assigned them. A failure to notify never fails the change.
func (s *Service) AssigneesAdded(ctx context.Context, item productivity.Item, added []string) {
	s.tell(ctx, item, added, func(by string) notification.InboxEvent {
		code, params := textBy("assigned", by, item)

		return notification.InboxEvent{
			SourceEventID: "assigned/" + item.ID + "/" + strconv.FormatUint(item.Version, 10),
			Type:          "task.assigned", Code: code, Params: params,
		}
	})
}

// CheckMentions refuses to mention a member who could not read the comment,
// as for an assignment.
func (s *Service) CheckMentions(ctx context.Context, item productivity.Item, added []string) error {
	return s.CheckAssignees(ctx, item, added)
}

// MembersMentioned tells each newly mentioned member, but not the author of
// the comment. A failure to notify never fails the comment.
func (s *Service) MembersMentioned(
	ctx context.Context,
	item productivity.Item,
	comment productivity.ItemComment,
	added []string,
) {
	s.tell(ctx, item, added, func(by string) notification.InboxEvent {
		code, params := textBy("mentioned", by, item)

		return notification.InboxEvent{
			SourceEventID: "mentioned/" + comment.ID + "/" + strconv.FormatUint(comment.Version, 10),
			Type:          "mention", Code: code, Params: params,
			Context: map[string]string{"commentId": comment.ID},
		}
	})
}

// textBy returns the text code that names the person who acted, when known.
func textBy(code, by string, item productivity.Item) (string, map[string]string) {
	if by == "" {
		return code, map[string]string{"item": item.Title}
	}

	return code + "_by", map[string]string{"item": item.Title, "member": by}
}

// tell sends the event built by event to each member of ids but the person
// acting, in the space of the item, opening the item.
func (s *Service) tell(
	ctx context.Context,
	item productivity.Item,
	ids []string,
	event func(by string) notification.InboxEvent,
) {
	ctx = ownerscope.WithOwner(ctx, item.OwnerID)
	person, _ := actor.From(ctx)
	self := person.MemberID

	if person.Role == actor.RoleOwner {
		self = productivity.OwnerAssignee
	}

	workspace := "default"
	if list, err := s.items.GetList(ctx, item.OwnerID, item.ListID); err == nil && list.SpaceID != "" {
		workspace = list.SpaceID
	}

	by := person.Name
	if by == "" {
		by = person.Email
	}

	template := event(by)
	template.WorkspaceID = workspace
	template.ItemID = item.ID

	if item.PublicID != "" {
		template.Route = productivity.ItemPath(item.PublicID)
	}

	for _, id := range ids {
		if id == self {
			continue
		}

		email := item.OwnerID

		if id != productivity.OwnerAssignee {
			member, err := s.members.Get(ctx, id)
			if err != nil || member.IsArchived() {
				continue
			}

			email = member.Email
		}

		sent := template
		sent.UserID = email
		sent.Context = map[string]string{"listId": item.ListID, "publicId": item.PublicID}

		for key, value := range template.Context {
			sent.Context[key] = value
		}

		_, _ = s.inbox.NotifyInboxEvent(ctx, sent)
	}
}

func displayName(member household.Member) string {
	if member.Name != "" {
		return member.Name
	}

	return member.Email
}
