package portal

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
)

type memoryThread struct{ comments []productivity.ItemComment }

func (m *memoryThread) ListPublicComments(_ context.Context, _, itemID string) ([]productivity.ItemComment, error) {
	var out []productivity.ItemComment

	for _, comment := range m.comments {
		if comment.ItemID == itemID {
			out = append(out, comment)
		}
	}

	return out, nil
}

func (m *memoryThread) CreateVisitorComment(
	_ context.Context,
	_, itemID, body, parentID string,
	visitor productivity.CommentVisitor,
) (productivity.ItemComment, error) {
	comment := productivity.ItemComment{
		ID: "c" + strconv.Itoa(len(m.comments)), ItemID: itemID, Body: body, ParentID: parentID,
		Author: "portal:" + visitor.ID, Visibility: productivity.CommentPublic, Visitor: &visitor,
		Version: 1, CreatedAt: time.Now(),
	}
	m.comments = append(m.comments, comment)

	return comment, nil
}

func (m *memoryThread) UpdateVisitorComment(
	context.Context,
	string, string, string, string, string,
) (productivity.ItemComment, error) {
	return productivity.ItemComment{}, domain.ErrNotFound
}

func (m *memoryThread) ArchiveVisitorComment(context.Context, string, string, string, string) error {
	return domain.ErrNotFound
}

func threadService(t *testing.T, accept bool) (*Service, *memoryThread) {
	t.Helper()

	service, _ := fixture()
	thread := &memoryThread{comments: []productivity.ItemComment{
		{
			ID: "team", ItemID: "i1", Body: "We are on it", Author: "team-member@example.org",
			Visibility: productivity.CommentPublic, Version: 1,
		},
		{ID: "private", ItemID: "i1", Body: "SECRET", Author: "team-member@example.org", Version: 1},
	}}
	service.EnableComments(thread)

	if _, err := service.Save(context.Background(), "owner", Publication{
		Kind: KindList, ID: "l1", Published: true, AcceptComments: accept,
	}); err != nil {
		t.Fatal(err)
	}

	return service, thread
}

func TestThePublicThreadShowsOnlyPublicCommentsWithoutTheEmailOfTheTeam(t *testing.T) {
	service, _ := threadService(t, true)

	comments, err := service.Comments(context.Background(), "owner", "i1")
	if err != nil || len(comments) != 1 || comments[0].ID != "team" {
		t.Fatalf("comments = %+v, %v: an internal comment must not be public", comments, err)
	}

	if !comments[0].Team || comments[0].Login != "" {
		t.Fatalf("a comment of the team is only marked as such: %+v", comments[0])
	}
}

func TestThePublicThreadIsNotReadOnAnItemThatIsNotPublished(t *testing.T) {
	service, _ := threadService(t, true)

	for _, id := range []string{"i2", "i4", "unknown"} {
		if _, err := service.Comments(context.Background(), "owner", id); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("thread of %s: %v, want not found", id, err)
		}
	}
}

func TestVisitorsWriteOnlyWhereTheSettingAllowsIt(t *testing.T) {
	ctx := context.Background()
	who := Commenter{ID: "v1", Login: "octocat"}

	closed, _ := threadService(t, false)
	if _, err := closed.PostComment(ctx, "owner", who, "i1", "hi", ""); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("writing where comments are closed: %v", err)
	}

	open, thread := threadService(t, true)

	posted, err := open.PostComment(ctx, "owner", who, "i1", "hi", "")
	if err != nil || posted.Login != "octocat" || posted.Team || len(thread.comments) != 3 {
		t.Fatalf("posted = %+v, %v", posted, err)
	}

	for _, id := range []string{"i2", "i4"} {
		if _, err = open.PostComment(ctx, "owner", who, id, "hi", ""); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("writing on %s: %v, want not found", id, err)
		}
	}
}

func TestCommentsAreRateLimitedPerVisitor(t *testing.T) {
	service, _ := threadService(t, true)
	ctx := context.Background()
	who := Commenter{ID: "v1", Login: "octocat"}

	var err error

	for range commentsPerHour + 1 {
		_, err = service.PostComment(ctx, "owner", who, "i1", "hi", "")
	}

	if !errors.Is(err, domain.ErrRateLimited) {
		t.Fatalf("error = %v, want rate limited", err)
	}

	if _, err = service.PostComment(ctx, "owner", Commenter{ID: "v2", Login: "other"}, "i1", "hi", ""); err != nil {
		t.Fatalf("another visitor is not limited: %v", err)
	}
}
