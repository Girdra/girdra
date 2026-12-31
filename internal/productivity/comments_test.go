package productivity

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"girdra.dev/girdra/internal/domain"
)

type commentMemory struct {
	*organizationMemory
	comments map[string]ItemComment
}

func (m *commentMemory) CreateItemComment(_ context.Context, v ItemComment) error {
	m.comments[v.ID] = v

	return nil
}

func (m *commentMemory) GetItemComment(_ context.Context, owner, id string) (ItemComment, error) {
	value, ok := m.comments[id]
	if !ok || value.OwnerID != owner {
		return ItemComment{}, domain.ErrNotFound
	}

	return value, nil
}

func (m *commentMemory) ListItemComments(
	_ context.Context, owner, itemID, query string, archived bool, cursor string, limit int,
) (ItemCommentPage, error) {
	result := []ItemComment{}

	for _, comment := range m.comments {
		if comment.OwnerID != owner || comment.ItemID != itemID || comment.IsArchived() != archived {
			continue
		}

		if query != "" && !strings.Contains(strings.ToLower(comment.Body), strings.ToLower(query)) {
			continue
		}

		result = append(result, comment)
	}

	if cursor != "" {
		return ItemCommentPage{}, nil
	}

	nextCursor := ""
	if len(result) > limit {
		nextCursor = "next-page"
		result = result[:limit]
	}

	return ItemCommentPage{Items: result, NextCursor: nextCursor}, nil
}

func (m *commentMemory) UpdateItemComment(_ context.Context, v ItemComment) error {
	current, ok := m.comments[v.ID]
	if !ok || current.OwnerID != v.OwnerID {
		return domain.ErrNotFound
	}

	if v.Version != current.Version+1 {
		return domain.ErrConflict
	}

	m.comments[v.ID] = v

	return nil
}

func TestItemCommentsCRUDSearchAndOptimisticArchive(t *testing.T) {
	ctx := context.Background()
	repository := &commentMemory{
		organizationMemory: &organizationMemory{
			lists: map[string]OrganizationList{}, fields: map[string]FieldDefinition{},
			items: map[string]Item{"item": {ID: "item", OwnerID: "owner", ListID: "list", Version: 1}},
		},
		comments: map[string]ItemComment{},
	}
	service := NewOrganizationService(repository, organizationTestClock{})

	comment, err := service.CreateItemComment(ctx, "owner", "item", "  **Bonjour**  ")
	if err != nil {
		t.Fatal(err)
	}

	if comment.Body != "**Bonjour**" || comment.Version != 1 || comment.Author != "owner" {
		t.Fatalf("commentaire créé invalide : %#v", comment)
	}

	found, err := service.ListItemComments(ctx, "owner", "item", "bonjour", false)
	if err != nil || len(found) != 1 {
		t.Fatalf("recherche de commentaire : %#v, %v", found, err)
	}

	updated, err := service.UpdateItemComment(ctx, "owner", "item", comment.ID, "Texte modifié", 1)
	if err != nil || updated.Version != 2 {
		t.Fatalf("mise à jour : %#v, %v", updated, err)
	}

	if _, err = service.UpdateItemComment(
		ctx,
		"owner",
		"item",
		comment.ID,
		"obsolète",
		1,
	); !errors.Is(
		err,
		domain.ErrConflict,
	) {
		t.Fatalf("la version périmée doit être refusée, erreur=%v", err)
	}

	archived, err := service.ArchiveItemComment(ctx, "owner", "item", comment.ID, 2, false)
	if err != nil || archived.ArchivedAt == nil || archived.Version != 3 {
		t.Fatalf("archivage logique : %#v, %v", archived, err)
	}

	active, _ := service.ListItemComments(ctx, "owner", "item", "", false)

	history, _ := service.ListItemComments(ctx, "owner", "item", "", true)
	if len(active) != 0 || len(history) != 1 {
		t.Fatalf("archivage/rétention incohérents : actifs=%d historique=%d", len(active), len(history))
	}

	restored, err := service.ArchiveItemComment(ctx, "owner", "item", comment.ID, 3, true)
	if err != nil || restored.ArchivedAt != nil || restored.Version != 4 {
		t.Fatalf("restauration : %#v, %v", restored, err)
	}

	if !restored.UpdatedAt.After(time.Time{}) {
		t.Fatalf("date UTC de mise à jour absente: %v", restored.UpdatedAt)
	}
}

func TestItemCommentCannotCrossOwnerOrItem(t *testing.T) {
	ctx := context.Background()
	repository := &commentMemory{
		organizationMemory: &organizationMemory{
			lists: map[string]OrganizationList{}, fields: map[string]FieldDefinition{},
			items: map[string]Item{"item": {ID: "item", OwnerID: "owner", ListID: "list", Version: 1}},
		},
		comments: map[string]ItemComment{"comment": {
			ID: "comment", OwnerID: "owner", ItemID: "item", Body: "texte", Version: 1,
		}},
	}

	service := NewOrganizationService(repository, organizationTestClock{})
	if _, err := service.ListItemComments(ctx, "intrus", "item", "", false); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("lecture item d’un autre owner acceptée: %v", err)
	}

	if _, err := service.UpdateItemComment(
		ctx,
		"owner",
		"other-item",
		"comment",
		"texte",
		1,
	); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("commentaire d’un autre item modifiable: %v", err)
	}
}

func TestItemCommentSearchBoundsPagesAndRejectsArchivedParents(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	repository := &commentMemory{
		organizationMemory: &organizationMemory{
			lists: map[string]OrganizationList{}, fields: map[string]FieldDefinition{},
			items: map[string]Item{
				"item": {ID: "item", OwnerID: "owner", ListID: "list", Version: 1},
				"archived": {
					ID: "archived", OwnerID: "owner", ListID: "list", Version: 1,
					Archive: domain.Archive{ArchivedAt: &now},
				},
			},
		},
		comments: map[string]ItemComment{},
	}

	for index := range defaultItemCommentPageSize + 1 {
		id := fmt.Sprintf("comment-%03d", index)
		repository.comments[id] = ItemComment{
			ID: id, OwnerID: "owner", ItemID: "item", Body: "comment", Version: 1,
		}
	}

	service := NewOrganizationService(repository, organizationTestClock{})

	page, err := service.SearchItemComments(ctx, "owner", "item", "", false, "", 0)
	if err != nil || len(page.Items) != defaultItemCommentPageSize || page.NextCursor == "" {
		t.Fatalf("page=%+v, err=%v; want bounded first page with cursor", page, err)
	}

	if _, err = service.SearchItemComments(ctx, "owner", "item", "", false, "", maxItemCommentPageSize+1); !errors.Is(
		err,
		domain.ErrInvalid,
	) {
		t.Fatalf("oversized page limit must be rejected, err=%v", err)
	}

	if _, err = service.CreateItemComment(ctx, "owner", "archived", "comment"); !errors.Is(
		err,
		domain.ErrNotFound,
	) {
		t.Fatalf("comment creation on archived item must be rejected, err=%v", err)
	}
}
