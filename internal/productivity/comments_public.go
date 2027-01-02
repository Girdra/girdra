package productivity

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
)

const (
	maxVisitorCommentLength = 2000
	maxPublicThreadSize     = 500
	// VisitorEditWindow is how long a visitor can edit or delete their comment.
	VisitorEditWindow = 15 * time.Minute
)

// PublicCommentRepository reads the public thread of an item. It returns the
// comments that are explicitly public and not archived, oldest first, and
// nothing else: the portal has no other way to reach a comment.
type PublicCommentRepository interface {
	ListPublicItemComments(ctx context.Context, owner, itemID string, limit int) ([]ItemComment, error)
}

// checkCommentParent makes sure that a reply answers a comment of the same item
// and of the same thread, so that an answer can never move a comment across.
func (s *OrganizationService) checkCommentParent(
	ctx context.Context,
	repository ItemCommentRepository,
	owner, itemID, parentID string,
	visibility CommentVisibility,
) error {
	if parentID == "" {
		return nil
	}

	parent, err := repository.GetItemComment(ctx, owner, parentID)
	if err != nil || parent.ItemID != itemID || parent.IsArchived() || parent.Visibility != visibility ||
		parent.ParentID != "" {
		return message.CommentInvalid.As(domain.ErrInvalid)
	}

	return nil
}

// ListPublicComments returns the public thread of an item.
func (s *OrganizationService) ListPublicComments(ctx context.Context, owner, itemID string) ([]ItemComment, error) {
	repository, ok := s.repository.(PublicCommentRepository)
	if !ok {
		return nil, domain.ErrNotFound
	}

	if err := s.ensureActiveCommentParent(ctx, owner, itemID); err != nil {
		return nil, err
	}

	return repository.ListPublicItemComments(ctx, owner, itemID, maxPublicThreadSize)
}

// CreateVisitorComment writes a comment of a portal visitor. It is always public,
// and the text is plain: the author cannot mention a member or reach anything else.
func (s *OrganizationService) CreateVisitorComment(
	ctx context.Context,
	owner, itemID, body, parentID string,
	visitor CommentVisitor,
) (ItemComment, error) {
	repository, err := s.itemCommentRepository()
	if err != nil {
		return ItemComment{}, err
	}

	if err = s.ensureActiveCommentParent(ctx, owner, itemID); err != nil {
		return ItemComment{}, err
	}

	body = cleanVisitorText(body)
	if body == "" || utf8.RuneCountInString(body) > maxVisitorCommentLength || visitor.ID == "" {
		return ItemComment{}, message.CommentInvalid.As(domain.ErrInvalid)
	}

	if err = s.checkCommentParent(ctx, repository, owner, itemID, parentID, CommentPublic); err != nil {
		return ItemComment{}, err
	}

	now := s.clock.Now().UTC()
	comment := ItemComment{
		ID: uuid.NewV7().String(), OwnerID: owner, ItemID: itemID, Body: body, Author: "portal:" + visitor.ID,
		Visibility: CommentPublic, ParentID: parentID, Visitor: &visitor, Version: 1, CreatedAt: now, UpdatedAt: now,
	}

	return comment, repository.CreateItemComment(ctx, comment)
}

// cleanVisitorText trims the text and drops the control characters that a
// person never types.
func cleanVisitorText(value string) string {
	value = strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\n' && r != '\t' {
			return -1
		}

		return r
	}, value)

	return strings.TrimSpace(value)
}

func (s *OrganizationService) ownVisitorComment(
	ctx context.Context,
	repository ItemCommentRepository,
	owner, itemID, commentID, visitorID string,
) (ItemComment, error) {
	comment, err := repository.GetItemComment(ctx, owner, commentID)
	if err != nil {
		return ItemComment{}, err
	}

	if comment.ItemID != itemID || !comment.IsPublic() || comment.IsArchived() || comment.Visitor == nil ||
		comment.Visitor.ID != visitorID {
		return ItemComment{}, domain.ErrNotFound
	}

	if s.clock.Now().Sub(comment.CreatedAt) > VisitorEditWindow {
		return ItemComment{}, message.CommentEditWindowClosed.As(domain.ErrForbidden)
	}

	return comment, nil
}

// UpdateVisitorComment lets a visitor edit their comment, for a short time.
func (s *OrganizationService) UpdateVisitorComment(
	ctx context.Context,
	owner, itemID, commentID, visitorID, body string,
) (ItemComment, error) {
	repository, err := s.itemCommentRepository()
	if err != nil {
		return ItemComment{}, err
	}

	comment, err := s.ownVisitorComment(ctx, repository, owner, itemID, commentID, visitorID)
	if err != nil {
		return ItemComment{}, err
	}

	body = cleanVisitorText(body)
	if body == "" || utf8.RuneCountInString(body) > maxVisitorCommentLength {
		return ItemComment{}, message.CommentInvalid.As(domain.ErrInvalid)
	}

	comment.Body = body
	comment.Version++
	comment.UpdatedAt = s.clock.Now().UTC()

	return comment, repository.UpdateItemComment(ctx, comment)
}

// ArchiveVisitorComment lets a visitor delete their comment, for a short time.
// The comment is archived, never erased.
func (s *OrganizationService) ArchiveVisitorComment(
	ctx context.Context,
	owner, itemID, commentID, visitorID string,
) error {
	repository, err := s.itemCommentRepository()
	if err != nil {
		return err
	}

	comment, err := s.ownVisitorComment(ctx, repository, owner, itemID, commentID, visitorID)
	if err != nil {
		return err
	}

	now := s.clock.Now().UTC()
	comment.ArchivedAt = &now
	comment.Version++
	comment.UpdatedAt = now

	return repository.UpdateItemComment(ctx, comment)
}
