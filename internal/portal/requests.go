package portal

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
	"uuid"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/productivity"
)

// RequestState is where a request of a visitor stands in the moderation.
type RequestState string

const (
	RequestPending  RequestState = "pending"
	RequestAccepted RequestState = "accepted"
	RequestRejected RequestState = "rejected"
	RequestMerged   RequestState = "merged"
)

const (
	maxRequestTitle       = 200
	maxRequestDescription = 5000
	maxRequestContact     = 254
	maxRequestReason      = 500
	requestsPerHour       = 5
	requestsPerDay        = 20
	requestsPerAddress    = 10
	defaultRequestType    = "Feature"
)

var contactPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

// Request is the record of a visitor's request. It lives next to the item and
// holds what must never be public: who asked, and how to reach them.
type Request struct {
	ID           string
	ItemID       string
	ListID       string
	VisitorID    string
	VisitorLogin string
	Title        string
	// Contact is the e-mail address the visitor left. It is shown to the owner
	// only, never on the portal and never in the public API.
	Contact    string
	State      RequestState
	Reason     string
	MergedInto string
	CreatedAt  time.Time
	DecidedAt  *time.Time
}

// RequestRepository stores the requests of an owner.
type RequestRepository interface {
	CreateRequest(ctx context.Context, owner string, value Request) error
	GetRequest(ctx context.Context, owner, id string) (Request, error)
	ListRequests(ctx context.Context, owner string, state RequestState) ([]Request, error)
	ListRequestsByVisitor(ctx context.Context, owner, visitorID string) ([]Request, error)
	UpdateRequest(ctx context.Context, owner string, value Request) error
	CountRequestsSince(ctx context.Context, owner, visitorID string, since time.Time) (int, error)
}

// Intake is the part of the backlog service that handles requests: every write
// goes through the domain service, never around it.
type Intake interface {
	CreatePortalRequest(
		ctx context.Context,
		owner, listID string,
		item productivity.Item,
	) (productivity.Item, error)
	ModeratePortalRequest(ctx context.Context, owner, itemID, status string) (productivity.Item, error)
	ArchiveItem(ctx context.Context, owner, id string, version uint64, restore bool) (productivity.Item, error)
	CreateItemComment(ctx context.Context, owner, itemID, body string) (productivity.ItemComment, error)
}

// RequestNotifier tells the team that a request arrived.
type RequestNotifier interface {
	RequestReceived(ctx context.Context, owner string, request Request)
}

// Requester is the visitor who asks.
type Requester struct {
	ID    string
	Login string
}

// RequestInput is what a visitor sends.
type RequestInput struct {
	Title       string
	Description string
	Contact     string
	// Website is a field that humans never see: a robot fills it.
	Website string
	// CaptchaToken is the answer of the challenge that the browser solved.
	CaptchaToken string
}

// Captcha checks the answer of an anti-spam challenge. It is optional: without
// one, the request form relies on the honeypot and on the limits alone.
type Captcha interface {
	// Verify reports whether the token is valid. An error means it could not be checked.
	Verify(ctx context.Context, token, address string) (bool, error)
}

// EnableCaptcha asks every request to carry the answer of a challenge.
func (s *Service) EnableCaptcha(captcha Captcha) { s.captcha = captcha }

// checkCaptcha refuses a request whose challenge is missing, wrong or unchecked:
// when the check cannot run, the request is not accepted.
func (s *Service) checkCaptcha(ctx context.Context, token, address string) error {
	if s.captcha == nil {
		return nil
	}

	if ok, err := s.captcha.Verify(ctx, token, address); err != nil || !ok {
		return message.PortalCaptchaFailed.As(domain.ErrInvalid)
	}

	return nil
}

// MyRequest is a request as its author sees it.
type MyRequest struct {
	ID        string
	Title     string
	State     RequestState
	Status    string
	PublicID  string
	Reason    string
	CreatedAt time.Time
}

// QueueEntry is a request as the owner moderates it.
type QueueEntry struct {
	Request
	Description string
	ListName    string
}

type addressLimiter struct {
	mu   sync.Mutex
	seen map[string][]time.Time
}

func (l *addressLimiter) allow(address string, now time.Time, limit int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.seen == nil {
		l.seen = map[string][]time.Time{}
	}

	recent := slices.DeleteFunc(l.seen[address], func(at time.Time) bool { return now.Sub(at) > time.Hour })
	if len(recent) >= limit {
		l.seen[address] = recent

		return false
	}

	l.seen[address] = append(recent, now)

	return true
}

// EnableRequests turns the requests of visitors on.
func (s *Service) EnableRequests(repo RequestRepository, intake Intake, notifier RequestNotifier) {
	s.requests, s.intake, s.notifier = repo, intake, notifier
	s.addresses = &addressLimiter{}
}

// PortalIntakeEnabled tells whether a list accepts requests: the pending status
// of a list stays in place while it does.
func (s *Service) PortalIntakeEnabled(ctx context.Context, owner, listID string) bool {
	_, setting, err := s.published(ctx, owner, listID)

	return err == nil && setting.AcceptRequests
}

func (s *Service) intakeList(
	ctx context.Context,
	owner, listID string,
) (productivity.OrganizationList, Publication, error) {
	if s.requests == nil || s.intake == nil {
		return productivity.OrganizationList{}, Publication{}, domain.ErrNotFound
	}

	list, setting, err := s.published(ctx, owner, listID)
	if err != nil || !setting.AcceptRequests {
		return productivity.OrganizationList{}, Publication{}, domain.ErrNotFound
	}

	return list, setting, nil
}

func cleanRequest(in RequestInput) (RequestInput, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.Contact = strings.TrimSpace(in.Contact)

	if in.Title == "" || utf8.RuneCountInString(in.Title) > maxRequestTitle ||
		utf8.RuneCountInString(in.Description) > maxRequestDescription ||
		len(in.Contact) > maxRequestContact || (in.Contact != "" && !contactPattern.MatchString(in.Contact)) {
		return in, message.PortalRequestInvalid.As(domain.ErrInvalid)
	}

	return in, nil
}

func requestType(setting Publication) string {
	if len(setting.ItemTypes) > 0 {
		return setting.ItemTypes[0]
	}

	return defaultRequestType
}

// SubmitRequest stores a request of a signed-in visitor. The item starts in the
// pending status whatever the visitor sends, and waits for the moderation.
func (s *Service) SubmitRequest(
	ctx context.Context,
	owner string,
	who Requester,
	address, listID string,
	in RequestInput,
) (MyRequest, error) {
	list, setting, err := s.intakeList(ctx, owner, listID)
	if err != nil {
		return MyRequest{}, err
	}

	in, err = cleanRequest(in)
	if err != nil {
		return MyRequest{}, err
	}

	now := s.now().UTC()

	if in.Website != "" {
		// A robot filled the hidden field: answer as if it worked, store nothing.
		return MyRequest{ID: uuid.NewV7().String(), Title: in.Title, State: RequestPending, CreatedAt: now}, nil
	}

	if err = s.checkCaptcha(ctx, in.CaptchaToken, address); err != nil {
		return MyRequest{}, err
	}

	if !s.addresses.allow(address, now, requestsPerAddress) {
		return MyRequest{}, message.PortalRateLimited.As(domain.ErrRateLimited)
	}

	for window, limit := range map[time.Duration]int{time.Hour: requestsPerHour, 24 * time.Hour: requestsPerDay} {
		count, countErr := s.requests.CountRequestsSince(ctx, owner, who.ID, now.Add(-window))
		if countErr != nil {
			return MyRequest{}, countErr
		}

		if count >= limit {
			return MyRequest{}, message.PortalRateLimited.As(domain.ErrRateLimited)
		}
	}

	description := in.Description
	if description != "" {
		description += "\n\n"
	}

	description += "Requested on the portal by " + who.Login + "."

	item, err := s.intake.CreatePortalRequest(ctx, owner, list.ID, productivity.Item{
		Type: requestType(setting), Title: in.Title, Description: description, Owner: "owner",
	})
	if err != nil {
		return MyRequest{}, err
	}

	request := Request{
		ID: uuid.NewV7().String(), ItemID: item.ID, ListID: list.ID, VisitorID: who.ID, VisitorLogin: who.Login,
		Title: in.Title, Contact: in.Contact, State: RequestPending, CreatedAt: now,
	}
	if err = s.requests.CreateRequest(ctx, owner, request); err != nil {
		return MyRequest{}, err
	}

	if s.notifier != nil {
		s.notifier.RequestReceived(ctx, owner, request)
	}

	return MyRequest{
		ID: request.ID, Title: request.Title, State: RequestPending, Status: pendingLabel(list),
		CreatedAt: now,
	}, nil
}

func pendingLabel(list productivity.OrganizationList) string {
	name, _ := list.PendingStatusName()

	return name
}

// MyRequests lists the requests of a visitor with where they stand, newest first.
func (s *Service) MyRequests(ctx context.Context, owner, visitorID string) ([]MyRequest, error) {
	if s.requests == nil {
		return []MyRequest{}, nil
	}

	values, err := s.requests.ListRequestsByVisitor(ctx, owner, visitorID)
	if err != nil {
		return nil, err
	}

	out := make([]MyRequest, 0, len(values))

	for _, value := range values {
		mine := MyRequest{
			ID: value.ID, Title: value.Title, State: value.State, Reason: value.Reason, CreatedAt: value.CreatedAt,
		}

		if value.State == RequestAccepted {
			if item, itemErr := s.catalog.GetItem(ctx, owner, value.ItemID); itemErr == nil && !item.IsArchived() {
				mine.Status, mine.PublicID = item.Status, item.PublicID
			}
		}

		out = append(out, mine)
	}

	slices.SortFunc(out, func(a, b MyRequest) int { return b.CreatedAt.Compare(a.CreatedAt) })

	return out, nil
}

// PendingRequests is the moderation queue of the owner.
func (s *Service) PendingRequests(ctx context.Context, owner string) ([]QueueEntry, error) {
	if s.requests == nil {
		return []QueueEntry{}, nil
	}

	values, err := s.requests.ListRequests(ctx, owner, RequestPending)
	if err != nil {
		return nil, err
	}

	out := make([]QueueEntry, 0, len(values))

	for _, value := range values {
		entry := QueueEntry{Request: value}

		if item, itemErr := s.catalog.GetItem(ctx, owner, value.ItemID); itemErr == nil {
			entry.Description = item.Description
		}

		if list, listErr := s.catalog.GetList(ctx, owner, value.ListID); listErr == nil {
			entry.ListName = list.Name
		}

		out = append(out, entry)
	}

	slices.SortFunc(out, func(a, b QueueEntry) int { return a.CreatedAt.Compare(b.CreatedAt) })

	return out, nil
}

func (s *Service) pendingRequest(ctx context.Context, owner, id string) (Request, error) {
	if s.requests == nil || s.intake == nil {
		return Request{}, domain.ErrNotFound
	}

	value, err := s.requests.GetRequest(ctx, owner, id)
	if err != nil {
		return Request{}, err
	}

	if value.State != RequestPending {
		return Request{}, message.PortalRequestNotPending.As(domain.ErrInvalid)
	}

	return value, nil
}

func (s *Service) decide(
	ctx context.Context,
	owner string,
	value Request,
	state RequestState,
	reason, mergedInto string,
) (Request, error) {
	now := s.now().UTC()
	value.State, value.Reason, value.MergedInto, value.DecidedAt = state, reason, mergedInto, &now

	if err := s.requests.UpdateRequest(ctx, owner, value); err != nil {
		return Request{}, err
	}

	return value, nil
}

// acceptedStatus is where an accepted request goes: the Backlog when the list
// has one, else its first active status.
func acceptedStatus(list productivity.OrganizationList) string {
	statuses := list.EffectiveStatuses()

	for _, status := range statuses {
		if status.ID != productivity.PortalPendingStatusID && strings.EqualFold(status.Name, "Backlog") {
			return status.Name
		}
	}

	for _, status := range statuses {
		if status.ID != productivity.PortalPendingStatusID && status.Group == productivity.StatusActive {
			return status.Name
		}
	}

	return statuses[0].Name
}

// AcceptRequest moves a request to the backlog, tagged community.
func (s *Service) AcceptRequest(ctx context.Context, owner, id string) (Request, error) {
	value, err := s.pendingRequest(ctx, owner, id)
	if err != nil {
		return Request{}, err
	}

	list, err := s.catalog.GetList(ctx, owner, value.ListID)
	if err != nil {
		return Request{}, err
	}

	if _, err = s.intake.ModeratePortalRequest(ctx, owner, value.ItemID, acceptedStatus(list)); err != nil {
		return Request{}, err
	}

	return s.decide(ctx, owner, value, RequestAccepted, "", "")
}

// RejectRequest archives a request, with the reason the requester will read.
func (s *Service) RejectRequest(ctx context.Context, owner, id, reason string) (Request, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > maxRequestReason {
		return Request{}, message.PortalRequestInvalid.As(domain.ErrInvalid)
	}

	value, err := s.pendingRequest(ctx, owner, id)
	if err != nil {
		return Request{}, err
	}

	if err = s.archiveRequestItem(ctx, owner, value); err != nil {
		return Request{}, err
	}

	return s.decide(ctx, owner, value, RequestRejected, reason, "")
}

// MergeRequest adds a request to an existing item as a comment, and archives it.
func (s *Service) MergeRequest(ctx context.Context, owner, id, targetPublicID string) (Request, error) {
	value, err := s.pendingRequest(ctx, owner, id)
	if err != nil {
		return Request{}, err
	}

	target, err := s.catalog.GetItemByPublicID(ctx, owner, strings.TrimSpace(targetPublicID))
	if err != nil || target.IsArchived() || target.ID == value.ItemID {
		return Request{}, message.PortalRequestInvalid.As(domain.ErrInvalid)
	}

	if targetList, listErr := s.catalog.GetList(ctx, owner, target.ListID); listErr != nil ||
		targetList.IsPending(target) {
		return Request{}, message.PortalRequestInvalid.As(domain.ErrInvalid)
	}

	item, err := s.catalog.GetItem(ctx, owner, value.ItemID)
	if err != nil {
		return Request{}, err
	}

	text := "Merged from the request \"" + value.Title + "\" of " + value.VisitorLogin + " on the portal."
	if item.Description != "" {
		text += "\n\n" + item.Description
	}

	if _, err = s.intake.CreateItemComment(ctx, owner, target.ID, text); err != nil {
		return Request{}, err
	}

	if err = s.archiveRequestItem(ctx, owner, value); err != nil {
		return Request{}, err
	}

	return s.decide(ctx, owner, value, RequestMerged, "", target.PublicID)
}

func (s *Service) archiveRequestItem(ctx context.Context, owner string, value Request) error {
	item, err := s.catalog.GetItem(ctx, owner, value.ItemID)
	if err != nil {
		return err
	}

	_, err = s.intake.ArchiveItem(ctx, owner, item.ID, item.Version, false)

	return err
}
