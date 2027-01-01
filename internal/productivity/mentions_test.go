package productivity

import (
	"context"
	"errors"
	"slices"
	"testing"

	"go.girdra.dev/girdra/internal/domain"
)

func TestCommentMentionsAreReadByID(t *testing.T) {
	body := "Merci @[Camille](member:m-1) et @[Nico](member:owner), cc @[Camille R.](member:m-1) " +
		"[lien](member:m-2) @[Lea](member:bad id)"

	if got := CommentMentions(body); !slices.Equal(got, []string{"m-1", "owner"}) {
		t.Fatalf("mentions = %v", got)
	}
}

type mentionsRecorder struct {
	refused   string
	checked   [][]string
	mentioned [][]string
}

func (r *mentionsRecorder) CheckMentions(_ context.Context, _ Item, added []string) error {
	r.checked = append(r.checked, added)
	if slices.Contains(added, r.refused) {
		return domain.ErrInvalid
	}

	return nil
}

func (r *mentionsRecorder) MembersMentioned(_ context.Context, _ Item, _ ItemComment, added []string) {
	r.mentioned = append(r.mentioned, added)
}

func TestOnlyNewMentionsOfACommentAreChecked(t *testing.T) {
	ctx := context.Background()
	repository := &commentMemory{
		organizationMemory: &organizationMemory{
			lists: map[string]OrganizationList{}, fields: map[string]FieldDefinition{},
			items: map[string]Item{"item": {ID: "item", OwnerID: "owner", ListID: "list", Version: 1}},
		},
		comments: map[string]ItemComment{},
	}
	recorder := &mentionsRecorder{refused: "lea"}
	service := NewOrganizationService(repository, organizationTestClock{}).WithMentions(recorder)

	comment, err := service.CreateItemComment(ctx, "owner", "item", "Pour @[Camille](member:camille)")
	if err != nil {
		t.Fatal(err)
	}

	if _, err = service.UpdateItemComment(
		ctx, "owner", "item", comment.ID, "Pour @[Camille](member:camille) et @[Alex](member:alex)", 1,
	); err != nil {
		t.Fatal(err)
	}

	if !slices.EqualFunc(recorder.mentioned, [][]string{{"camille"}, {"alex"}}, slices.Equal) {
		t.Fatalf("mentioned = %v", recorder.mentioned)
	}

	if _, err = service.CreateItemComment(ctx, "owner", "item", "@[Lea](member:lea)"); !errors.Is(
		err, domain.ErrInvalid,
	) {
		t.Fatalf("a refused mention must fail the comment: %v", err)
	}

	if len(repository.comments) != 1 || len(recorder.mentioned) != 2 {
		t.Fatalf("a refused comment is neither stored nor announced: %v", recorder.mentioned)
	}
}
