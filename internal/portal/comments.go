package portal

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/productivity"
)

const (
	commentsPerHour = 20
	// commentLimiterPrefix keeps the limits of comments apart from those of requests.
	commentLimiterPrefix = "comment:"
)

// CommentStore is the part of the backlog service that holds the public thread.
// It is the only way the portal reaches a comment: there is no call that lists
// the internal thread.
type CommentStore interface {
	ListPublicComments(ctx context.Context, owner, itemID string) ([]productivity.ItemComment, error)
	CreateVisitorComment(
		ctx context.Context,
		owner, itemID, body, parentID string,
		visitor productivity.CommentVisitor,
	) (productivity.ItemComment, error)
	UpdateVisitorComment(
		ctx context.Context,
		owner, itemID, commentID, visitorID, body string,
	) (productivity.ItemComment, error)
	ArchiveVisitorComment(ctx context.Context, owner, itemID, commentID, visitorID string) error
}

// Commenter is the portal identity that writes.
type Commenter struct {
	ID        string
	Login     string
	AvatarURL string
}

// PublicComment is a comment of the public thread as visitors read it. It never
// carries the address of a member: a comment of the team is only marked as such.
type PublicComment struct {
	ID        string
	ParentID  string
	Body      string
	Login     string
	AvatarURL string
	Team      bool
	CreatedAt time.Time
	Edited    bool
}

// EnableComments turns the public thread on.
func (s *Service) EnableComments(store CommentStore) {
	s.comments = store
	if s.addresses == nil {
		s.addresses = &addressLimiter{}
	}
}

func publicCommentOf(value productivity.ItemComment) PublicComment {
	comment := PublicComment{
		ID: value.ID, ParentID: value.ParentID, Body: value.Body, Team: value.Visitor == nil,
		CreatedAt: value.CreatedAt, Edited: value.Version > 1,
	}

	if value.Visitor != nil {
		comment.Login, comment.AvatarURL = value.Visitor.Login, value.Visitor.AvatarURL
	}

	return comment
}

// Comments returns the public thread of a published item.
func (s *Service) Comments(ctx context.Context, owner, itemID string) ([]PublicComment, error) {
	if s.comments == nil {
		return nil, domain.ErrNotFound
	}

	if _, err := s.Item(ctx, owner, itemID); err != nil {
		return nil, err
	}

	values, err := s.comments.ListPublicComments(ctx, owner, itemID)
	if err != nil {
		return nil, err
	}

	out := make([]PublicComment, 0, len(values))

	for _, value := range values {
		if value.IsPublic() && !value.IsArchived() {
			out = append(out, publicCommentOf(value))
		}
	}

	return out, nil
}

// commentableItem finds the item of a thread that accepts visitors.
func (s *Service) commentableItem(ctx context.Context, owner, itemID string) error {
	if s.comments == nil {
		return domain.ErrNotFound
	}

	item, err := s.catalog.GetItem(ctx, owner, itemID)
	if err != nil {
		return domain.ErrNotFound
	}

	_, setting, err := s.published(ctx, owner, item.ListID)
	if err != nil {
		return err
	}

	list, err := s.catalog.GetList(ctx, owner, item.ListID)
	if err != nil || !setting.itemVisible(list, item) {
		return domain.ErrNotFound
	}

	if !setting.AcceptComments {
		return message.PortalCommentsClosed.As(domain.ErrNotFound)
	}

	return nil
}

// PostComment writes a comment of a visitor in the public thread of an item.
func (s *Service) PostComment(
	ctx context.Context,
	owner string,
	who Commenter,
	itemID, body, parentID string,
) (PublicComment, error) {
	if err := s.commentableItem(ctx, owner, itemID); err != nil {
		return PublicComment{}, err
	}

	if !s.addresses.allow(commentLimiterPrefix+who.ID, s.now().UTC(), commentsPerHour) {
		return PublicComment{}, message.PortalRateLimited.As(domain.ErrRateLimited)
	}

	value, err := s.comments.CreateVisitorComment(
		ctx, owner, itemID, body, parentID,
		productivity.CommentVisitor{ID: who.ID, Login: who.Login, AvatarURL: who.AvatarURL},
	)
	if err != nil {
		return PublicComment{}, err
	}

	return publicCommentOf(value), nil
}

// EditComment lets a visitor change their own comment, for a short time.
func (s *Service) EditComment(
	ctx context.Context,
	owner string,
	who Commenter,
	itemID, commentID, body string,
) (PublicComment, error) {
	if err := s.commentableItem(ctx, owner, itemID); err != nil {
		return PublicComment{}, err
	}

	value, err := s.comments.UpdateVisitorComment(ctx, owner, itemID, commentID, who.ID, body)
	if err != nil {
		return PublicComment{}, err
	}

	return publicCommentOf(value), nil
}

// DeleteComment lets a visitor remove their own comment, for a short time.
func (s *Service) DeleteComment(ctx context.Context, owner string, who Commenter, itemID, commentID string) error {
	if err := s.commentableItem(ctx, owner, itemID); err != nil {
		return err
	}

	return s.comments.ArchiveVisitorComment(ctx, owner, itemID, commentID, who.ID)
}
