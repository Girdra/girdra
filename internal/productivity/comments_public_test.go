package productivity

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
)

type publicThreadMemory struct{ *commentMemory }

func (m publicThreadMemory) ListPublicItemComments(
	_ context.Context,
	owner, itemID string,
	_ int,
) ([]ItemComment, error) {
	var out []ItemComment

	for _, comment := range m.comments {
		if comment.OwnerID == owner && comment.ItemID == itemID && comment.Visibility == CommentPublic &&
			!comment.IsArchived() {
			out = append(out, comment)
		}
	}

	return out, nil
}

type movingClock struct{ at time.Time }

func (c *movingClock) Now() time.Time { return c.at }

func publicThreadFixture() (*OrganizationService, *movingClock) {
	repository := publicThreadMemory{&commentMemory{
		organizationMemory: &organizationMemory{
			lists: map[string]OrganizationList{}, fields: map[string]FieldDefinition{},
			items: map[string]Item{"item": {ID: "item", OwnerID: "owner", ListID: "list", Version: 1}},
		},
		comments: map[string]ItemComment{},
	}}
	clock := &movingClock{at: time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)}

	return NewOrganizationService(repository, clock), clock
}

var octocat = CommentVisitor{ID: "v1", Login: "octocat", AvatarURL: "https://avatars.example/1"}

func TestCommentsAreInternalUnlessTheTeamChoosesPublic(t *testing.T) {
	service, _ := publicThreadFixture()
	ctx := context.Background()

	internal, err := service.CreateItemComment(ctx, "owner", "item", "internal note")
	if err != nil || internal.Visibility != CommentInternal {
		t.Fatalf("a plain comment must be internal: %+v, %v", internal, err)
	}

	public, err := service.CreateThreadComment(ctx, "owner", "item", "hello everybody", CommentPublic, "")
	if err != nil || public.Visibility != CommentPublic {
		t.Fatalf("public comment = %+v, %v", public, err)
	}

	thread, err := service.ListPublicComments(ctx, "owner", "item")
	if err != nil || len(thread) != 1 || thread[0].ID != public.ID {
		t.Fatalf("public thread = %+v, %v: the internal note must stay out", thread, err)
	}
}

func TestAReplyStaysInTheThreadOfItsParent(t *testing.T) {
	service, _ := publicThreadFixture()
	ctx := context.Background()

	internal, _ := service.CreateItemComment(ctx, "owner", "item", "internal note")
	public, _ := service.CreateThreadComment(ctx, "owner", "item", "public", CommentPublic, "")

	if _, err := service.CreateVisitorComment(ctx, "owner", "item", "reply", internal.ID, octocat); !errors.Is(
		err, domain.ErrInvalid,
	) {
		t.Fatalf("a visitor answered an internal comment: %v", err)
	}

	if _, err := service.CreateThreadComment(ctx, "owner", "item", "reply", CommentInternal, public.ID); !errors.Is(
		err, domain.ErrInvalid,
	) {
		t.Fatalf("an internal reply to a public comment: %v", err)
	}

	reply, err := service.CreateVisitorComment(ctx, "owner", "item", "reply", public.ID, octocat)
	if err != nil || reply.ParentID != public.ID || reply.Visibility != CommentPublic {
		t.Fatalf("reply = %+v, %v", reply, err)
	}

	if _, err = service.CreateVisitorComment(ctx, "owner", "item", "deeper", reply.ID, octocat); !errors.Is(
		err, domain.ErrInvalid,
	) {
		t.Fatalf("replies are one level deep: %v", err)
	}
}

func TestVisitorCommentsAreValidatedAndPlain(t *testing.T) {
	service, _ := publicThreadFixture()
	ctx := context.Background()

	for _, body := range []string{"   ", string(make([]rune, maxVisitorCommentLength+1))} {
		if _, err := service.CreateVisitorComment(ctx, "owner", "item", body, "", octocat); !errors.Is(
			err, domain.ErrInvalid,
		) {
			t.Fatalf("body of %d characters: %v", len(body), err)
		}
	}

	created, err := service.CreateVisitorComment(ctx, "owner", "item", "a\x00b\x07 <script>x</script>", "", octocat)
	if err != nil || created.Body != "ab <script>x</script>" || created.Author != "portal:v1" {
		t.Fatalf("created = %+v, %v", created, err)
	}

	if created.Visitor == nil || created.Visitor.Login != "octocat" {
		t.Fatalf("the public identity is missing: %+v", created)
	}
}

func TestAVisitorEditsAndDeletesOnlyTheirOwnCommentForAShortTime(t *testing.T) {
	service, clock := publicThreadFixture()
	ctx := context.Background()

	created, _ := service.CreateVisitorComment(ctx, "owner", "item", "first", "", octocat)

	if _, err := service.UpdateVisitorComment(ctx, "owner", "item", created.ID, "someone-else", "hack"); !errors.Is(
		err, domain.ErrNotFound,
	) {
		t.Fatalf("editing the comment of another: %v", err)
	}

	edited, err := service.UpdateVisitorComment(ctx, "owner", "item", created.ID, "v1", "second")
	if err != nil || edited.Body != "second" || edited.Version != 2 {
		t.Fatalf("edited = %+v, %v", edited, err)
	}

	clock.at = clock.at.Add(VisitorEditWindow + time.Minute)

	if _, err = service.UpdateVisitorComment(ctx, "owner", "item", created.ID, "v1", "late"); !errors.Is(
		err, domain.ErrForbidden,
	) {
		t.Fatalf("editing after the window: %v", err)
	}

	if err = service.ArchiveVisitorComment(
		ctx,
		"owner",
		"item",
		created.ID,
		"v1",
	); !errors.Is(
		err,
		domain.ErrForbidden,
	) {
		t.Fatalf("deleting after the window: %v", err)
	}

	fresh, _ := service.CreateVisitorComment(ctx, "owner", "item", "fresh", "", octocat)
	if err = service.ArchiveVisitorComment(ctx, "owner", "item", fresh.ID, "v1"); err != nil {
		t.Fatal(err)
	}

	thread, _ := service.ListPublicComments(ctx, "owner", "item")
	for _, comment := range thread {
		if comment.ID == fresh.ID {
			t.Fatalf("a deleted comment is still public: %+v", thread)
		}
	}
}
