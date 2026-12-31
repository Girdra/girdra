package productivity

import (
	"context"
	"fmt"
	"strings"
	"time"
	"uuid"

	"girdra.dev/girdra/internal/actor"
	"girdra.dev/girdra/internal/domain"
)

// ItemComment is a Markdown comment attached to a canonical organization item.
// Comments are independently versioned and archived; removing one never erases
// its history from storage.
type ItemComment struct {
	ID         string     `json:"id"`
	OwnerID    string     `json:"ownerId"`
	ItemID     string     `json:"itemId"`
	Body       string     `json:"body"`
	Author     string     `json:"author"`
	Version    uint64     `json:"version"`
	ArchivedAt *time.Time `json:"archivedAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

func (c ItemComment) IsArchived() bool { return c.ArchivedAt != nil }

type ItemCommentPage struct {
	Items      []ItemComment `json:"items"`
	NextCursor string        `json:"nextCursor,omitempty"`
}

const (
	defaultItemCommentPageSize = 50
	maxItemCommentPageSize     = 100
	maxItemCommentQueryLength  = 200
)

type ItemCommentRepository interface {
	CreateItemComment(context.Context, ItemComment) error
	GetItemComment(context.Context, string, string) (ItemComment, error)
	ListItemComments(
		context.Context,
		string,
		string,
		string,
		bool,
		string,
		int,
	) (ItemCommentPage, error)
	UpdateItemComment(context.Context, ItemComment) error
}

// CreateItemComment validates item ownership before delegating to the shared
// repository. The owner is supplied by the authenticated API/MCP context.
func (s *OrganizationService) CreateItemComment(
	ctx context.Context,
	owner, itemID, body string,
) (ItemComment, error) {
	repository, err := s.itemCommentRepository()
	if err != nil {
		return ItemComment{}, err
	}

	item, err := s.activeCommentParent(ctx, owner, itemID)
	if err != nil {
		return ItemComment{}, err
	}

	body = strings.TrimSpace(body)
	if body == "" || len(body) > 20000 {
		return ItemComment{}, fmt.Errorf("%w: commentaire vide ou trop long", domain.ErrInvalid)
	}

	mentioned, err := s.checkMentions(ctx, item, "", body)
	if err != nil {
		return ItemComment{}, err
	}

	now := s.clock.Now().UTC()

	// The author is the connected person: the owner, or an invited member.
	author := owner
	if person, ok := actor.From(ctx); ok {
		author = person.Email
	}

	comment := ItemComment{
		ID: uuid.NewV7().String(), OwnerID: owner, ItemID: itemID, Body: body,
		Author: author, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err = repository.CreateItemComment(ctx, comment); err != nil {
		return ItemComment{}, err
	}

	s.announceMentions(ctx, item, comment, mentioned)

	return comment, nil
}

func (s *OrganizationService) ListItemComments(
	ctx context.Context,
	owner, itemID, query string,
	archived bool,
) ([]ItemComment, error) {
	page, err := s.SearchItemComments(ctx, owner, itemID, query, archived, "", maxItemCommentPageSize)

	return page.Items, err
}

func (s *OrganizationService) SearchItemComments(
	ctx context.Context,
	owner, itemID, query string,
	archived bool,
	cursor string,
	limit int,
) (ItemCommentPage, error) {
	if err := s.ensureActiveCommentParent(ctx, owner, itemID); err != nil {
		return ItemCommentPage{}, err
	}

	query = strings.TrimSpace(query)
	if len(query) > maxItemCommentQueryLength {
		return ItemCommentPage{}, fmt.Errorf("%w: recherche de commentaires trop longue", domain.ErrInvalid)
	}

	if limit == 0 {
		limit = defaultItemCommentPageSize
	}

	if limit < 1 || limit > maxItemCommentPageSize {
		return ItemCommentPage{}, fmt.Errorf("%w: limite de commentaires invalide", domain.ErrInvalid)
	}

	repository, err := s.itemCommentRepository()
	if err != nil {
		return ItemCommentPage{}, err
	}

	return repository.ListItemComments(ctx, owner, itemID, query, archived, cursor, limit)
}

func (s *OrganizationService) ensureActiveCommentParent(
	ctx context.Context,
	owner, itemID string,
) error {
	_, err := s.activeCommentParent(ctx, owner, itemID)

	return err
}

func (s *OrganizationService) activeCommentParent(ctx context.Context, owner, itemID string) (Item, error) {
	item, err := s.GetItem(ctx, owner, itemID)
	if err != nil {
		return Item{}, err
	}

	if item.IsArchived() {
		return Item{}, domain.ErrNotFound
	}

	return item, nil
}

func (s *OrganizationService) UpdateItemComment(
	ctx context.Context,
	owner, itemID, commentID, body string,
	version uint64,
) (ItemComment, error) {
	item, err := s.activeCommentParent(ctx, owner, itemID)
	if err != nil {
		return ItemComment{}, err
	}

	repository, err := s.itemCommentRepository()
	if err != nil {
		return ItemComment{}, err
	}

	comment, err := repository.GetItemComment(ctx, owner, commentID)
	if err != nil {
		return ItemComment{}, err
	}

	if comment.ItemID != itemID {
		return ItemComment{}, domain.ErrNotFound
	}

	if comment.ArchivedAt != nil || version == 0 || comment.Version != version {
		return ItemComment{}, domain.ErrConflict
	}

	body = strings.TrimSpace(body)
	if body == "" || len(body) > 20000 {
		return ItemComment{}, fmt.Errorf("%w: commentaire vide ou trop long", domain.ErrInvalid)
	}

	mentioned, err := s.checkMentions(ctx, item, comment.Body, body)
	if err != nil {
		return ItemComment{}, err
	}

	comment.Body = body
	comment.Version++

	comment.UpdatedAt = s.clock.Now().UTC()
	if err = repository.UpdateItemComment(ctx, comment); err != nil {
		return ItemComment{}, err
	}

	s.announceMentions(ctx, item, comment, mentioned)

	return comment, nil
}

func (s *OrganizationService) ArchiveItemComment(
	ctx context.Context,
	owner, itemID, commentID string,
	version uint64,
	restore bool,
) (ItemComment, error) {
	if err := s.ensureActiveCommentParent(ctx, owner, itemID); err != nil {
		return ItemComment{}, err
	}

	repository, err := s.itemCommentRepository()
	if err != nil {
		return ItemComment{}, err
	}

	comment, err := repository.GetItemComment(ctx, owner, commentID)
	if err != nil {
		return ItemComment{}, err
	}

	if comment.ItemID != itemID {
		return ItemComment{}, domain.ErrNotFound
	}

	if version == 0 || comment.Version != version {
		return ItemComment{}, domain.ErrConflict
	}

	if restore {
		comment.ArchivedAt = nil
	} else if comment.ArchivedAt == nil {
		now := s.clock.Now().UTC()
		comment.ArchivedAt = &now
	}

	comment.Version++

	comment.UpdatedAt = s.clock.Now().UTC()
	if err = repository.UpdateItemComment(ctx, comment); err != nil {
		return ItemComment{}, err
	}

	return comment, nil
}

func (s *OrganizationService) itemCommentRepository() (ItemCommentRepository, error) {
	repository, ok := s.repository.(ItemCommentRepository)
	if !ok {
		return nil, fmt.Errorf("%w: commentaires indisponibles", domain.ErrInvalid)
	}

	return repository, nil
}
