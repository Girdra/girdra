package api

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/portal"
	"go.girdra.dev/girdra/internal/productivity"
)

type httpThread struct{ comments []productivity.ItemComment }

func (t *httpThread) ListPublicComments(_ context.Context, _, itemID string) ([]productivity.ItemComment, error) {
	var out []productivity.ItemComment

	for _, comment := range t.comments {
		if comment.ItemID == itemID {
			out = append(out, comment)
		}
	}

	return out, nil
}

func (t *httpThread) CreateVisitorComment(
	_ context.Context,
	_, itemID, body, parentID string,
	visitor productivity.CommentVisitor,
) (productivity.ItemComment, error) {
	comment := productivity.ItemComment{
		ID: "new", ItemID: itemID, Body: body, ParentID: parentID, Visibility: productivity.CommentPublic,
		Visitor: &visitor, Version: 1, CreatedAt: time.Now(),
	}
	t.comments = append(t.comments, comment)

	return comment, nil
}

func (t *httpThread) UpdateVisitorComment(
	context.Context,
	string, string, string, string, string,
) (productivity.ItemComment, error) {
	return productivity.ItemComment{}, domain.ErrNotFound
}

func (t *httpThread) ArchiveVisitorComment(context.Context, string, string, string, string) error {
	return nil
}

func TestPublicThreadIsReadByAnyoneAndWrittenByASignedInVisitor(t *testing.T) {
	h := newVisitorHarness(t, "the-client")
	thread := &httpThread{comments: []productivity.ItemComment{{
		ID: "team", ItemID: "i1", Body: "We are on it", Author: "team-member@example.org",
		Visibility: productivity.CommentPublic, Version: 1,
	}}}
	h.portal.EnableComments(thread)
	h.pubs.values = []portal.Publication{{Kind: portal.KindList, ID: "pub", Published: true, AcceptComments: true}}

	read := h.get(visitorAppHost, "/api/public/v1/items/i1/comments")
	body, _ := io.ReadAll(read.Body)

	if read.StatusCode != http.StatusOK || !strings.Contains(string(body), "We are on it") ||
		strings.Contains(string(body), "team-member@example.org") {
		t.Fatalf("thread = %d %s: it must not carry the address of a member", read.StatusCode, body)
	}

	if status := h.get(visitorAppHost, "/api/public/v1/items/i9/comments").StatusCode; status != http.StatusNotFound {
		t.Fatalf("thread of an item that is not published = %d, want 404", status)
	}

	post := `{"body":"Me too"}`

	if status := h.do(
		http.MethodPost,
		visitorPortalHost,
		"/api/public/v1/items/i1/comments",
		post,
	).StatusCode; status != http.StatusUnauthorized {
		t.Fatalf("anonymous comment = %d, want 401", status)
	}

	session := h.signIn()

	if status := h.do(
		http.MethodPost,
		visitorAppHost,
		"/api/public/v1/items/i1/comments",
		post,
		session,
	).StatusCode; status != http.StatusNotFound {
		t.Fatalf("comment from the application host = %d, want 404", status)
	}

	if status := h.do(
		http.MethodPost,
		visitorPortalHost,
		"/api/public/v1/items/i9/comments",
		post,
		session,
	).StatusCode; status != http.StatusNotFound {
		t.Fatalf("comment on an item that is not published = %d, want 404", status)
	}

	created := h.do(http.MethodPost, visitorPortalHost, "/api/public/v1/items/i1/comments", post, session)
	answer, _ := io.ReadAll(created.Body)

	if created.StatusCode != http.StatusCreated || !strings.Contains(string(answer), `"login":"octocat"`) ||
		len(thread.comments) != 2 {
		t.Fatalf("created = %d %s", created.StatusCode, answer)
	}

	if status := h.do(
		http.MethodDelete,
		visitorPortalHost,
		"/api/public/v1/items/i1/comments/new",
		"",
		session,
	).StatusCode; status != http.StatusNoContent {
		t.Fatalf("delete = %d, want 204", status)
	}
}
