package assignment_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.girdra.dev/girdra/internal/access"
	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/assignment"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/household"
	"go.girdra.dev/girdra/internal/notification"
	"go.girdra.dev/girdra/internal/productivity"
)

const owner = "owner@girdra.test"

type members map[string]household.Member

func (m members) List(context.Context) ([]household.Member, error) {
	return []household.Member{m["admin"], m["camille"], m["lea"]}, nil
}

func (m members) Get(_ context.Context, id string) (household.Member, error) {
	if value, ok := m[id]; ok {
		return value, nil
	}

	return household.Member{}, domain.ErrNotFound
}

// The scope grants Camille access to the “courses” list; Lea sees nothing.
type scopes struct{}

func (scopes) ScopeForActor(_ context.Context, _ string, person actor.Actor) (*access.Scope, error) {
	grants := []access.Grant{}
	if person.MemberID == "camille" {
		grants = append(
			grants,
			access.Grant{Level: access.LevelList, ResourceID: "courses", Permission: access.PermissionEdit},
		)
	}

	lists := []productivity.OrganizationList{{ID: "courses", SpaceID: "maison"}, {ID: "impots", SpaceID: "bureau"}}

	return access.Resolve(person, grants, nil, lists), nil
}

type items struct{}

func (items) GetItem(_ context.Context, _, id string) (productivity.Item, error) {
	if id == "lait" {
		return productivity.Item{ID: "lait", ListID: "courses", OwnerID: owner}, nil
	}

	return productivity.Item{}, domain.ErrNotFound
}

func (items) GetList(_ context.Context, _, id string) (productivity.OrganizationList, error) {
	return productivity.OrganizationList{ID: id, SpaceID: "maison"}, nil
}

type inbox struct{ events []notification.InboxEvent }

func (i *inbox) NotifyInboxEvent(_ context.Context, event notification.InboxEvent) (notification.Notification, error) {
	i.events = append(i.events, event)

	return notification.Notification{}, nil
}

var household3 = members{
	"camille": {ID: "camille", OwnerID: owner, Email: "camille@girdra.test", Name: "Camille", Role: actor.RoleMember},
	"lea":     {ID: "lea", OwnerID: owner, Email: "lea@girdra.test", Name: "Lea", Role: actor.RoleMember},
	"admin":   {ID: "admin", OwnerID: owner, Email: "admin@girdra.test", Name: "Alex", Role: actor.RoleAdmin},
}

func TestOnlyMembersWhoCanSeeTheItemCanBeAssigned(t *testing.T) {
	service := assignment.NewService(household3, scopes{}, items{}, &inbox{})
	item := productivity.Item{ID: "pain", ListID: "courses", OwnerID: owner}

	if err := service.CheckAssignees(context.Background(), item, []string{"owner", "admin", "camille"}); err != nil {
		t.Fatal(err)
	}

	err := service.CheckAssignees(context.Background(), item, []string{"lea"})
	if !errors.Is(err, domain.ErrInvalid) || !strings.Contains(err.Error(), "Lea does not have access") {
		t.Fatalf("a member without access must be refused: %v", err)
	}

	if err = service.CheckAssignees(
		context.Background(),
		item,
		[]string{"inconnu"},
	); !errors.Is(
		err,
		domain.ErrInvalid,
	) {
		t.Fatalf("an unknown member must be refused: %v", err)
	}

	hidden := productivity.Item{ID: "declaration", ListID: "impots", OwnerID: owner, ParentID: "lait"}
	if err = service.CheckAssignees(context.Background(), hidden, []string{"camille"}); err != nil {
		t.Fatalf("a new sub-item is seen through its parent: %v", err)
	}
}

func TestNewAssigneesAreToldButNotTheAssigner(t *testing.T) {
	box := &inbox{}
	service := assignment.NewService(household3, scopes{}, items{}, box)
	ctx := actor.With(context.Background(), household3["camille"].Actor())
	item := productivity.Item{
		ID:       "pain",
		PublicID: "HS-9",
		ListID:   "courses",
		OwnerID:  owner,
		Title:    "Pain",
		Version:  3,
	}

	service.AssigneesAdded(ctx, item, []string{"camille", "owner", "admin"})

	if len(box.events) != 2 {
		t.Fatalf("events = %+v", box.events)
	}

	first := box.events[0]
	if first.UserID != owner || first.Type != "task.assigned" || first.Route != "/items/HS-9" ||
		first.WorkspaceID != "maison" || first.Code != "assigned_by" || first.Params["member"] != "Camille" || first.Params["item"] != "Pain" {
		t.Fatalf("owner event = %+v", first)
	}

	if box.events[1].UserID != "admin@girdra.test" {
		t.Fatalf("admin event = %+v", box.events[1])
	}
}

func TestCandidatesTellWhoCanSeeTheItem(t *testing.T) {
	service := assignment.NewService(household3, scopes{}, items{}, &inbox{})

	candidates, err := service.Candidates(
		context.Background(),
		productivity.Item{ID: "pain", ListID: "courses", OwnerID: owner},
	)
	if err != nil || len(candidates) != 3 {
		t.Fatalf("candidates = %+v, %v", candidates, err)
	}

	if !candidates[0].Access || !candidates[1].Access || candidates[2].Access {
		t.Fatalf("Alex and Camille can see the item; Lea cannot: %+v", candidates)
	}
}

func TestMentionedMembersAreToldButNotTheAuthor(t *testing.T) {
	box := &inbox{}
	service := assignment.NewService(household3, scopes{}, items{}, box)
	ctx := actor.With(context.Background(), household3["camille"].Actor())
	item := productivity.Item{ID: "pain", PublicID: "HS-9", ListID: "courses", OwnerID: owner, Title: "Pain"}
	comment := productivity.ItemComment{ID: "c1", ItemID: "pain", Version: 2}

	if err := service.CheckMentions(ctx, item, []string{"lea"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("a member who cannot read the comment must not be mentioned: %v", err)
	}

	service.MembersMentioned(ctx, item, comment, []string{"camille", "admin"})

	if len(box.events) != 1 {
		t.Fatalf("events = %+v", box.events)
	}

	event := box.events[0]
	if event.UserID != "admin@girdra.test" || event.Type != "mention" || event.Route != "/items/HS-9" ||
		event.SourceEventID != "mentioned/c1/2" || event.Context["commentId"] != "c1" ||
		event.Context["listId"] != "courses" ||
		event.Code != "mentioned_by" || event.Params["member"] != "Camille" || event.Params["item"] != "Pain" {
		t.Fatalf("mention event = %+v", event)
	}
}
