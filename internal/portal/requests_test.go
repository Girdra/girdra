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

type memoryRequests struct{ values []Request }

func (r *memoryRequests) CreateRequest(_ context.Context, _ string, value Request) error {
	r.values = append(r.values, value)

	return nil
}

func (r *memoryRequests) GetRequest(_ context.Context, _, id string) (Request, error) {
	for _, value := range r.values {
		if value.ID == id {
			return value, nil
		}
	}

	return Request{}, domain.ErrNotFound
}

func (r *memoryRequests) ListRequests(_ context.Context, _ string, state RequestState) ([]Request, error) {
	var out []Request

	for _, value := range r.values {
		if value.State == state {
			out = append(out, value)
		}
	}

	return out, nil
}

func (r *memoryRequests) ListRequestsByVisitor(_ context.Context, _, visitorID string) ([]Request, error) {
	var out []Request

	for _, value := range r.values {
		if value.VisitorID == visitorID {
			out = append(out, value)
		}
	}

	return out, nil
}

func (r *memoryRequests) UpdateRequest(_ context.Context, _ string, value Request) error {
	for i := range r.values {
		if r.values[i].ID == value.ID {
			r.values[i] = value

			return nil
		}
	}

	return domain.ErrNotFound
}

func (r *memoryRequests) CountRequestsSince(_ context.Context, _, visitorID string, since time.Time) (int, error) {
	count := 0

	for _, value := range r.values {
		if value.VisitorID == visitorID && !value.CreatedAt.Before(since) {
			count++
		}
	}

	return count, nil
}

// memoryIntake stands for the backlog service: it keeps the rules the portal relies on.
type memoryIntake struct {
	catalog  *memoryCatalog
	comments []string
}

func (i *memoryIntake) CreatePortalRequest(
	_ context.Context,
	_, listID string,
	item productivity.Item,
) (productivity.Item, error) {
	item.ID = "req" + strconv.Itoa(len(i.catalog.items))
	item.ListID, item.Status = listID, "Pending moderation"
	i.catalog.items = append(i.catalog.items, item)

	return item, nil
}

func (i *memoryIntake) ModeratePortalRequest(
	_ context.Context,
	_, itemID, status string,
) (productivity.Item, error) {
	for n := range i.catalog.items {
		if i.catalog.items[n].ID == itemID {
			i.catalog.items[n].Status = status

			return i.catalog.items[n], nil
		}
	}

	return productivity.Item{}, domain.ErrNotFound
}

func (i *memoryIntake) ArchiveItem(
	_ context.Context,
	_, id string,
	_ uint64,
	_ bool,
) (productivity.Item, error) {
	for n := range i.catalog.items {
		if i.catalog.items[n].ID == id {
			now := time.Now()
			i.catalog.items[n].ArchivedAt = &now

			return i.catalog.items[n], nil
		}
	}

	return productivity.Item{}, domain.ErrNotFound
}

func (i *memoryIntake) CreateItemComment(
	_ context.Context,
	_, _, body string,
) (productivity.ItemComment, error) {
	i.comments = append(i.comments, body)

	return productivity.ItemComment{}, nil
}

type countingNotifier struct{ count int }

func (n *countingNotifier) RequestReceived(context.Context, string, Request) { n.count++ }

func requestService(t *testing.T, accept bool) (*Service, *memoryCatalog, *memoryIntake, *countingNotifier) {
	t.Helper()

	service, _ := fixture()

	catalog, ok := service.catalog.(*memoryCatalog)
	if !ok {
		t.Fatal("the fixture uses a memory catalog")
	}

	intake := &memoryIntake{catalog: catalog}
	notifier := &countingNotifier{}
	service.EnableRequests(&memoryRequests{}, intake, notifier)

	if _, err := service.Save(context.Background(), "owner", Publication{
		Kind: KindList, ID: "l1", Published: true, AcceptRequests: accept,
	}); err != nil {
		t.Fatal(err)
	}

	return service, catalog, intake, notifier
}

var visitor = Requester{ID: "v1", Login: "octocat"}

func TestRequestsAreRefusedWhereTheSettingDoesNotAcceptThem(t *testing.T) {
	service, _, _, _ := requestService(t, false)

	_, err := service.SubmitRequest(
		context.Background(),
		"owner",
		visitor,
		"1.1.1.1",
		"l1",
		RequestInput{Title: "Idea"},
	)
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("request on a list that does not accept them: %v", err)
	}

	_, err = service.SubmitRequest(context.Background(), "owner", visitor, "1.1.1.1", "l2", RequestInput{Title: "Idea"})
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("request on an unpublished list: %v", err)
	}
}

func TestARequestWaitsForModerationAndIsNeverPublic(t *testing.T) {
	service, _, _, notifier := requestService(t, true)
	ctx := context.Background()

	created, err := service.SubmitRequest(ctx, "owner", visitor, "1.1.1.1", "l1", RequestInput{
		Title: " Dark mode ", Description: "Please", Contact: "me@example.org",
	})
	if err != nil || created.State != RequestPending || created.Title != "Dark mode" || notifier.count != 1 {
		t.Fatalf("created = %+v, %v, notified %d", created, err, notifier.count)
	}

	items, err := service.Items(ctx, "owner", "l1", "")
	if err != nil {
		t.Fatal(err)
	}

	for _, item := range items {
		if item.Title == "Dark mode" {
			t.Fatalf("a pending request must never be public: %+v", item)
		}
	}

	queue, err := service.PendingRequests(ctx, "owner")
	if err != nil || len(queue) != 1 || queue[0].Contact != "me@example.org" {
		t.Fatalf("queue = %+v, %v", queue, err)
	}

	mine, err := service.MyRequests(ctx, "owner", "v1")
	if err != nil || len(mine) != 1 || mine[0].State != RequestPending {
		t.Fatalf("mine = %+v, %v", mine, err)
	}

	if other, _ := service.MyRequests(ctx, "owner", "v2"); len(other) != 0 {
		t.Fatalf("a visitor read the requests of another: %+v", other)
	}
}

func TestRequestInputIsValidatedAndRobotsStoreNothing(t *testing.T) {
	service, _, _, notifier := requestService(t, true)
	ctx := context.Background()

	for _, in := range []RequestInput{
		{Title: "  "},
		{Title: "ok", Contact: "not an address"},
		{Title: string(make([]byte, 300))},
	} {
		if _, err := service.SubmitRequest(
			ctx,
			"owner",
			visitor,
			"1.1.1.1",
			"l1",
			in,
		); !errors.Is(
			err,
			domain.ErrInvalid,
		) {
			t.Fatalf("%+v error = %v, want invalid", in, err)
		}
	}

	if _, err := service.SubmitRequest(
		ctx, "owner", visitor, "1.1.1.1", "l1", RequestInput{Title: "Spam", Website: "http://spam"},
	); err != nil {
		t.Fatal(err)
	}

	if queue, _ := service.PendingRequests(ctx, "owner"); len(queue) != 0 || notifier.count != 0 {
		t.Fatalf("a robot stored a request: %+v", queue)
	}
}

func TestRequestsAreRateLimitedPerIdentity(t *testing.T) {
	service, _, _, _ := requestService(t, true)
	ctx := context.Background()

	for i := range requestsPerHour {
		if _, err := service.SubmitRequest(
			ctx, "owner", visitor, "10.0.0."+strconv.Itoa(i), "l1", RequestInput{Title: "Idea " + strconv.Itoa(i)},
		); err != nil {
			t.Fatalf("request %d: %v", i, err)
		}
	}

	_, err := service.SubmitRequest(ctx, "owner", visitor, "10.0.0.99", "l1", RequestInput{Title: "One more"})
	if !errors.Is(err, domain.ErrRateLimited) {
		t.Fatalf("error = %v, want rate limited", err)
	}
}

func TestRequestsAreRateLimitedPerAddress(t *testing.T) {
	service, _, _, _ := requestService(t, true)
	ctx := context.Background()

	var err error

	for i := range requestsPerAddress + 1 {
		who := Requester{ID: "v" + strconv.Itoa(i), Login: "user" + strconv.Itoa(i)}
		_, err = service.SubmitRequest(ctx, "owner", who, "9.9.9.9", "l1", RequestInput{Title: "Idea"})
	}

	if !errors.Is(err, domain.ErrRateLimited) {
		t.Fatalf("error = %v, want rate limited", err)
	}
}

func TestModerationAcceptsRejectsAndMerges(t *testing.T) {
	service, catalog, intake, _ := requestService(t, true)
	ctx := context.Background()

	submit := func(title string) Request {
		mine, err := service.SubmitRequest(ctx, "owner", visitor, "1.1.1.1", "l1", RequestInput{Title: title})
		if err != nil {
			t.Fatal(err)
		}

		request, err := service.requests.GetRequest(ctx, "owner", mine.ID)
		if err != nil {
			t.Fatal(err)
		}

		return request
	}

	accepted := submit("Accepted")
	if _, err := service.AcceptRequest(ctx, "owner", accepted.ID); err != nil {
		t.Fatal(err)
	}

	if item, _ := catalog.GetItem(ctx, "owner", accepted.ItemID); item.Status != "Backlog" {
		t.Fatalf("an accepted request goes to the Backlog: %+v", item)
	}

	if _, err := service.AcceptRequest(ctx, "owner", accepted.ID); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("accepting twice: %v", err)
	}

	rejected := submit("Rejected")
	if _, err := service.RejectRequest(ctx, "owner", rejected.ID, " "); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("rejecting without a reason: %v", err)
	}

	if _, err := service.RejectRequest(ctx, "owner", rejected.ID, "Out of scope"); err != nil {
		t.Fatal(err)
	}

	merged := submit("Merged")
	if _, err := service.MergeRequest(ctx, "owner", merged.ID, "GIR-1"); err != nil {
		t.Fatal(err)
	}

	if len(intake.comments) != 1 {
		t.Fatalf("the merged request must become a comment of the target: %v", intake.comments)
	}

	mine, _ := service.MyRequests(ctx, "owner", "v1")
	states := map[string]RequestState{}

	for _, request := range mine {
		states[request.Title] = request.State
	}

	if states["Accepted"] != RequestAccepted || states["Rejected"] != RequestRejected ||
		states["Merged"] != RequestMerged {
		t.Fatalf("states = %v", states)
	}

	if queue, _ := service.PendingRequests(ctx, "owner"); len(queue) != 0 {
		t.Fatalf("the queue keeps decided requests: %+v", queue)
	}
}

type fakeCaptcha struct {
	valid   string
	failing bool
	calls   int
}

func (f *fakeCaptcha) Verify(_ context.Context, token, _ string) (bool, error) {
	f.calls++

	if f.failing {
		return false, errors.New("unreachable")
	}

	return token == f.valid, nil
}

func TestRequestsNeedTheChallengeWhenThePortalUsesOne(t *testing.T) {
	service, _, _, _ := requestService(t, true)
	captcha := &fakeCaptcha{valid: "solved"}
	service.EnableCaptcha(captcha)

	ctx := context.Background()
	submit := func(token string) error {
		_, err := service.SubmitRequest(
			ctx, "owner", visitor, "1.1.1.1", "l1", RequestInput{Title: "Idea", CaptchaToken: token},
		)

		return err
	}

	for _, token := range []string{"", "guess"} {
		if err := submit(token); !errors.Is(err, domain.ErrInvalid) {
			t.Fatalf("token %q: %v, want invalid", token, err)
		}
	}

	if queue, _ := service.PendingRequests(ctx, "owner"); len(queue) != 0 {
		t.Fatalf("a request without a valid challenge was stored: %+v", queue)
	}

	if err := submit("solved"); err != nil {
		t.Fatalf("a solved challenge: %v", err)
	}

	captcha.failing = true

	if err := submit("solved"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("when the check cannot run, the request is refused: %v", err)
	}
}

func TestRequestsNeedNoChallengeWithoutOne(t *testing.T) {
	service, _, _, _ := requestService(t, true)

	if _, err := service.SubmitRequest(
		context.Background(), "owner", visitor, "1.1.1.1", "l1", RequestInput{Title: "Idea"},
	); err != nil {
		t.Fatal(err)
	}
}
