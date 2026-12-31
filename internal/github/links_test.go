package github

import (
	"context"
	"errors"
	"testing"
	"time"
)

type issueLinkRepository struct {
	values       []IssueLink
	onGetByIssue func()
}

func (r *issueLinkRepository) List(context.Context, string, string) ([]IssueLink, error) {
	return r.values, nil
}

func (r *issueLinkRepository) GetByItem(_ context.Context, owner, item string) (IssueLink, error) {
	for _, value := range r.values {
		if value.OwnerID == owner && value.ItemID == item {
			return value, nil
		}
	}

	return IssueLink{}, ErrIssueLinkNotFound
}

func (r *issueLinkRepository) GetByIssue(
	_ context.Context,
	owner, repository string,
	number int,
) (IssueLink, error) {
	for _, value := range r.values {
		if value.OwnerID == owner && value.Repository == repository && value.IssueNumber == number {
			if r.onGetByIssue != nil {
				r.onGetByIssue()
				r.onGetByIssue = nil
			}

			return value, nil
		}
	}

	return IssueLink{}, ErrIssueLinkNotFound
}

func (r *issueLinkRepository) Create(_ context.Context, value IssueLink) error {
	r.values = append(r.values, value)

	return nil
}

func (r *issueLinkRepository) Update(_ context.Context, value IssueLink, expectedVersion uint64) error {
	for index := range r.values {
		if r.values[index].ID == value.ID {
			if r.values[index].Version != expectedVersion {
				return ErrIssueLinkConflict
			}

			r.values[index] = value

			return nil
		}
	}

	return ErrIssueLinkNotFound
}

func TestIssueLinkServiceRejectsDuplicateItem(t *testing.T) {
	repository := &issueLinkRepository{}
	service := NewIssueLinkService(repository)

	value, err := NewIssueLink(
		"owner",
		"workspace",
		"item",
		"connector",
		"Acme/girdra",
		353,
		"node",
		"US",
		"https://github.com/Acme/girdra/issues/353",
		"open",
		time.Now().UTC(),
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = service.Create(context.Background(), value); err != nil {
		t.Fatal(err)
	}

	if _, err = service.Create(context.Background(), value); !errors.Is(err, ErrIssueLinkConflict) {
		t.Fatalf("duplicate error = %v, want conflict", err)
	}
}

func TestIssueLinkServiceUpdatesProviderSnapshotWithoutChangingAuditCreation(t *testing.T) {
	repository := &issueLinkRepository{}
	service := NewIssueLinkService(repository)
	createdAt := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

	value, err := NewIssueLink(
		"owner", "workspace", "item", "connector", "org/repo", 7,
		"node", "title", "https://github.com/org/repo/issues/7", "open", createdAt,
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.Create(context.Background(), value); err != nil {
		t.Fatal(err)
	}

	value.State = "closed"
	value.StateReason = "completed"
	value.SourceCreatedAt = createdAt
	value.SourceUpdatedAt = createdAt.Add(time.Hour)
	value.Author = "octocat"
	value.Assignees = []string{"ada"}

	updated, changed, err := service.UpdateSource(context.Background(), value.Version, value)
	if err != nil {
		t.Fatal(err)
	}

	if !changed {
		t.Fatal("source snapshot change was not reported")
	}

	if updated.CreatedAt != createdAt || updated.Version != 2 || updated.State != "closed" ||
		updated.Author != "octocat" {
		t.Fatalf("updated link = %#v", updated)
	}

	unchanged, changed, err := service.UpdateSource(context.Background(), updated.Version, value)
	if err != nil {
		t.Fatal(err)
	}

	if changed || unchanged.Version != 2 || unchanged.UpdatedAt != updated.UpdatedAt {
		t.Fatalf("unchanged snapshot was rewritten: %#v", unchanged)
	}

	stale := value
	stale.SourceUpdatedAt = createdAt.Add(30 * time.Minute)
	stale.IssueTitle = "Older title"
	stale.State = "open"

	unchanged, changed, err = service.UpdateSource(context.Background(), updated.Version, stale)
	if err != nil {
		t.Fatal(err)
	}

	if changed || unchanged.IssueTitle != "title" || unchanged.State != "closed" {
		t.Fatalf("stale snapshot replaced source state: %#v", unchanged)
	}
}

func TestIssueLinkServiceUsesCompareAndSwapForSourceUpdates(t *testing.T) {
	repository := &issueLinkRepository{}
	service := NewIssueLinkService(repository)
	now := time.Now().UTC()

	value, err := NewIssueLink(
		"owner", "workspace", "item", "connector", "org/repo", 9,
		"node", "title", "https://github.com/org/repo/issues/9", "open", now,
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.Create(context.Background(), value); err != nil {
		t.Fatal(err)
	}

	staleRead := value
	newer := value
	newer.SourceUpdatedAt = now.Add(time.Minute)

	newer.IssueTitle = "newer"
	if _, changed, err := service.UpdateSource(context.Background(), value.Version, newer); err != nil || !changed {
		t.Fatalf("first source update: changed=%v err=%v", changed, err)
	}

	staleRead.SourceUpdatedAt = now.Add(2 * time.Minute)

	staleRead.IssueTitle = "stale concurrent write"
	if _, _, err := service.UpdateSource(
		context.Background(),
		staleRead.Version,
		staleRead,
	); !errors.Is(
		err,
		ErrIssueLinkConflict,
	) {
		t.Fatalf("stale version error = %v, want conflict", err)
	}

	current, err := repository.GetByIssue(context.Background(), "owner", "org/repo", 9)
	if err != nil || current.IssueTitle != "newer" || current.Version != 2 {
		t.Fatalf("CAS did not preserve newer snapshot: link=%#v err=%v", current, err)
	}
}

func TestIssueLinkServiceCASRejectsUpdateRacedAfterRead(t *testing.T) {
	repository := &issueLinkRepository{}
	service := NewIssueLinkService(repository)
	now := time.Now().UTC()

	link, err := NewIssueLink(
		"owner", "workspace", "item", "connector", "org/repo", 10,
		"node", "Original", "https://github.com/org/repo/issues/10", "open", now,
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.Create(context.Background(), link); err != nil {
		t.Fatal(err)
	}

	repository.onGetByIssue = func() {
		repository.values[0].IssueTitle = "Concurrent newer write"
		repository.values[0].Version++
	}

	update := link
	update.IssueTitle = "Stale write"

	update.SourceUpdatedAt = now.Add(time.Minute)
	if _, _, err := service.UpdateSource(
		context.Background(),
		link.Version,
		update,
	); !errors.Is(
		err,
		ErrIssueLinkConflict,
	) {
		t.Fatalf("concurrent CAS error = %v, want conflict", err)
	}

	if repository.values[0].IssueTitle != "Concurrent newer write" || repository.values[0].Version != 2 {
		t.Fatalf("racing source update replaced latest link: %#v", repository.values[0])
	}
}
