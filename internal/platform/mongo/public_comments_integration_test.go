package mongo

import (
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/productivity"
)

// The public thread is opt-in: a comment without a visibility, an internal one
// and an archived public one never come out of the public read.
func TestPublicCommentReadNeverReturnsAnInternalComment(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	repo := NewProductivityRepository(db)
	now := time.Now().UTC()
	ownerID, listID, itemID := "public-thread-owner", "public-thread-list", "public-thread-item"

	if _, err := repo.organizationLists.InsertOne(ctx, organizationListDTO{
		ID: listID, OwnerID: ownerID, SpaceID: "public-thread-space",
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := repo.items.InsertOne(ctx, itemDTO(productivity.Item{
		ID: itemID, ListID: listID, OwnerID: ownerID, Type: "task", Title: "Item",
		Version: 1, CreatedAt: now, UpdatedAt: now,
	})); err != nil {
		t.Fatal(err)
	}

	archived := now
	comments := []productivity.ItemComment{
		{ID: "c-internal", Body: "INTERNAL-NOTE", Visibility: productivity.CommentInternal},
		{ID: "c-legacy", Body: "LEGACY-NOTE"},
		{
			ID: "c-public", Body: "public answer", Visibility: productivity.CommentPublic,
			Visitor: &productivity.CommentVisitor{ID: "v1", Login: "octocat"},
		},
		{ID: "c-hidden", Body: "HIDDEN", Visibility: productivity.CommentPublic, ArchivedAt: &archived},
	}

	for i, comment := range comments {
		comment.OwnerID, comment.ItemID, comment.Author = ownerID, itemID, ownerID
		comment.Version, comment.CreatedAt = 1, now.Add(time.Duration(i)*time.Second)
		comment.UpdatedAt = comment.CreatedAt

		if err := repo.CreateItemComment(ctx, comment); err != nil {
			t.Fatal(err)
		}
	}

	public, err := repo.ListPublicItemComments(ctx, ownerID, itemID, 100)
	if err != nil {
		t.Fatal(err)
	}

	if len(public) != 1 || public[0].ID != "c-public" || public[0].Visitor == nil ||
		public[0].Visitor.Login != "octocat" {
		t.Fatalf("public thread = %+v, want only the public comment of the visitor", public)
	}

	page, err := repo.ListItemComments(ctx, ownerID, itemID, "", false, "", 100)
	if err != nil {
		t.Fatal(err)
	}

	visibility := map[string]productivity.CommentVisibility{}
	for _, comment := range page.Items {
		visibility[comment.ID] = comment.Visibility
	}

	if visibility["c-legacy"] != productivity.CommentInternal ||
		visibility["c-internal"] != productivity.CommentInternal {
		t.Fatalf("a stored comment without visibility must read as internal: %v", visibility)
	}
}
