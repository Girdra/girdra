package option

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
	"uuid"

	"girdra.dev/girdra/internal/domain"
)

type Option struct {
	ID      string
	Type    string
	Label   string
	Order   int
	Active  bool
	Version uint64
	domain.Archive
	CreatedAt time.Time
	UpdatedAt time.Time
}

func New(
	id, optionType, label string,
	order int,
	now time.Time,
) (Option, error) {
	o := Option{
		ID:        strings.TrimSpace(id),
		Type:      strings.TrimSpace(optionType),
		Label:     strings.TrimSpace(label),
		Order:     order,
		Active:    true,
		Version:   1,
		CreatedAt: now.UTC(),
		UpdatedAt: now.UTC(),
	}
	if err := o.Validate(); err != nil {
		return Option{}, err
	}

	return o, nil
}

func (o Option) Validate() error {
	if err := domain.RequireText("id", o.ID); err != nil {
		return err
	}

	if err := domain.RequireText("type", o.Type); err != nil {
		return err
	}

	if err := domain.RequireText("label", o.Label); err != nil {
		return err
	}

	if o.Order < 0 {
		return fmt.Errorf("%w: order must be non-negative", domain.ErrInvalid)
	}

	if o.Active == o.IsArchived() {
		return fmt.Errorf(
			"%w: active and archivedAt are inconsistent",
			domain.ErrInvalid,
		)
	}

	if o.Version == 0 {
		return fmt.Errorf("%w: version must be positive", domain.ErrInvalid)
	}

	return nil
}

func (o *Option) ArchiveAt(now time.Time) error {
	if err := o.Archive.ArchiveAt(now); err != nil {
		return err
	}

	o.Active = false
	o.UpdatedAt = now.UTC()

	return nil
}

func (o *Option) RestoreAt(now time.Time) error {
	if err := o.Restore(); err != nil {
		return err
	}

	o.Active = true
	o.UpdatedAt = now.UTC()

	return nil
}

type Filter struct {
	Type   string
	Active *bool
}
type Repository interface {
	Create(context.Context, Option) error
	Update(context.Context, Option) error
	Get(context.Context, string) (Option, error)
	List(context.Context, Filter) ([]Option, error)
}

type UsageChecker interface {
	IsUsed(context.Context, string) (bool, error)
}

type noUsageChecker struct{}

func (noUsageChecker) IsUsed(
	context.Context,
	string,
) (bool, error) {
	return false, nil
}

type Service struct {
	repo  Repository
	clock domain.Clock
	usage UsageChecker
}

func NewService(
	repo Repository,
	clock domain.Clock,
) *Service {
	return &Service{repo: repo, clock: clock, usage: noUsageChecker{}}
}

func NewServiceWithUsage(
	repo Repository,
	clock domain.Clock,
	usage UsageChecker,
) *Service {
	return &Service{repo: repo, clock: clock, usage: usage}
}

func (s *Service) Create(
	ctx context.Context,
	optionType, label string,
	order int,
) (Option, error) {
	id := uuid.NewV7().String()

	o, err := New(id, optionType, label, order, s.clock.Now())
	if err != nil {
		return Option{}, err
	}

	if err = s.repo.Create(ctx, o); err != nil {
		return Option{}, err
	}

	return o, nil
}

func (s *Service) Get(ctx context.Context, id string) (Option, error) {
	return s.repo.Get(ctx, id)
}

func (s *Service) Update(
	ctx context.Context,
	candidate Option,
) (Option, error) {
	current, err := s.repo.Get(ctx, candidate.ID)
	if err != nil {
		return Option{}, err
	}

	if current.IsArchived() {
		return Option{}, domain.ErrArchived
	}

	if candidate.Version != current.Version {
		return Option{}, domain.ErrConflict
	}

	if candidate.Type != current.Type {
		return Option{}, fmt.Errorf(
			"%w: option type cannot change",
			domain.ErrInvalid,
		)
	}

	candidate.Version++
	candidate.Archive = current.Archive
	candidate.Active = true
	candidate.CreatedAt = current.CreatedAt

	candidate.UpdatedAt = s.clock.Now().UTC()
	if err = candidate.Validate(); err != nil {
		return Option{}, err
	}

	if err = s.repo.Update(ctx, candidate); err != nil {
		return Option{}, err
	}

	return candidate, nil
}

func (s *Service) Archive(
	ctx context.Context,
	id string,
	version ...uint64,
) (Option, error) {
	return s.changeArchive(ctx, id, requiredVersion(version), true)
}

func (s *Service) Restore(
	ctx context.Context,
	id string,
	version ...uint64,
) (Option, error) {
	return s.changeArchive(ctx, id, requiredVersion(version), false)
}

func requiredVersion(version []uint64) uint64 {
	if len(version) == 1 {
		return version[0]
	}

	return 0
}

func (s *Service) changeArchive(
	ctx context.Context,
	id string,
	version uint64,
	archive bool,
) (Option, error) {
	o, err := s.repo.Get(ctx, id)
	if err != nil {
		return Option{}, err
	}

	if version != o.Version {
		return Option{}, domain.ErrConflict
	}

	if archive {
		used, usageErr := s.usage.IsUsed(ctx, id)
		if usageErr != nil {
			return Option{}, usageErr
		}

		if used {
			return Option{}, fmt.Errorf(
				"%w: option is used by an active resource",
				domain.ErrConflict,
			)
		}

		err = o.ArchiveAt(s.clock.Now())
	} else {
		err = o.RestoreAt(s.clock.Now())
	}

	if err != nil {
		return Option{}, err
	}

	o.Version++
	if err = s.repo.Update(ctx, o); err != nil {
		return Option{}, err
	}

	return o, nil
}

func (s *Service) List(ctx context.Context, filter Filter) ([]Option, error) {
	return s.repo.List(ctx, filter)
}

func ActiveByType(
	ctx context.Context,
	repo Repository,
	optionType string,
) ([]Option, error) {
	active := true

	options, err := repo.List(ctx, Filter{Type: optionType, Active: &active})
	if err != nil {
		return nil, err
	}

	sort.Slice(options, func(i, j int) bool {
		if options[i].Order == options[j].Order {
			return options[i].ID < options[j].ID
		}

		return options[i].Order < options[j].Order
	})

	return options, nil
}

func ValidateReference(
	ctx context.Context,
	repo Repository,
	id, optionType string,
) error {
	o, err := repo.Get(ctx, id)
	if err != nil {
		return err
	}

	if !o.Active || o.IsArchived() || o.Type != optionType {
		return fmt.Errorf(
			"%w: option %q is not an active %s",
			domain.ErrInvalid,
			id,
			optionType,
		)
	}

	return nil
}
