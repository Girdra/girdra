package workflow

import (
	"context"
	"errors"
	"time"
	"uuid"
)

var (
	ErrNotFound = errors.New("workflow not found")
	ErrConflict = errors.New("workflow version conflict")
	ErrInvalid  = errors.New("invalid workflow")
)

type Service struct {
	repository Repository
	executor   Executor
	now        func() time.Time
}

func NewService(repository Repository, tools ToolRegistry) *Service {
	return &Service{
		repository: repository,
		executor:   Executor{Repository: repository, Tools: tools},
		now:        func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) List(ctx context.Context, owner, workspace string, archived bool) ([]Workflow, error) {
	if !validKey(owner) || !validKey(workspace) {
		return nil, ErrInvalid
	}

	return s.repository.List(ctx, owner, workspace, archived)
}

func (s *Service) Get(ctx context.Context, owner, workspace, id string) (Workflow, error) {
	value, err := s.repository.Get(ctx, owner, workspace, id)
	if err != nil {
		return Workflow{}, ErrNotFound
	}

	return value, nil
}

func (s *Service) Create(ctx context.Context, value Workflow) (Workflow, error) {
	value.ID = uuid.NewV7().String()

	value.Version, value.Active = 1, false
	if err := value.Validate(); err != nil {
		return Workflow{}, errors.Join(ErrInvalid, err)
	}

	if err := s.repository.Create(ctx, value); err != nil {
		return Workflow{}, err
	}

	return value, nil
}

func (s *Service) Update(
	ctx context.Context,
	owner, workspace, id string,
	expected uint64,
	value Workflow,
) (Workflow, error) {
	current, err := s.Get(ctx, owner, workspace, id)
	if err != nil {
		return Workflow{}, err
	}

	if current.Version != expected {
		return Workflow{}, ErrConflict
	}

	if current.ArchivedAt != nil {
		return Workflow{}, ErrNotFound
	}

	value.ID, value.OwnerID, value.WorkspaceID = id, owner, workspace

	value.Version, value.Active, value.ArchivedAt = current.Version+1, current.Active, current.ArchivedAt
	if err := value.Validate(); err != nil {
		return Workflow{}, errors.Join(ErrInvalid, err)
	}

	if err := s.repository.Save(ctx, value, expected); err != nil {
		return Workflow{}, ErrConflict
	}

	return value, nil
}

func (s *Service) SetActive(
	ctx context.Context,
	owner, workspace, id string,
	version uint64,
	active bool,
) (Workflow, error) {
	value, err := s.Get(ctx, owner, workspace, id)
	if err != nil {
		return Workflow{}, err
	}

	if value.Version != version {
		return Workflow{}, ErrConflict
	}

	if value.ArchivedAt != nil {
		return Workflow{}, ErrNotFound
	}

	value.Version++

	value.Active = active
	if err := s.repository.Save(ctx, value, version); err != nil {
		return Workflow{}, ErrConflict
	}

	return value, nil
}

func (s *Service) Archive(
	ctx context.Context,
	owner, workspace, id string,
	version uint64,
	restore bool,
) (Workflow, error) {
	value, err := s.Get(ctx, owner, workspace, id)
	if err != nil {
		return Workflow{}, err
	}

	if value.Version != version {
		return Workflow{}, ErrConflict
	}

	if value.ArchivedAt != nil && !restore {
		return Workflow{}, ErrConflict
	}

	if value.ArchivedAt == nil && restore {
		return Workflow{}, ErrConflict
	}

	value.Version++
	if restore {
		value.ArchivedAt = nil
	} else {
		now := s.now().UTC()
		value.ArchivedAt = &now
		value.Active = false
	}

	if err := s.repository.Save(ctx, value, version); err != nil {
		return Workflow{}, ErrConflict
	}

	return value, nil
}

func (s *Service) Run(
	ctx context.Context,
	owner, workspace, id, occurrence string,
	inputs map[string]Value,
) (Execution, error) {
	result, err := s.executor.Run(ctx, owner, workspace, id, occurrence, inputs)
	if err != nil {
		return result, errors.Join(ErrInvalid, err)
	}

	return result, nil
}

// RunProviderEvent dispatches one external event to active workflows whose
// declarative provider trigger matches it. The occurrence key is supplied by
// the provider delivery and therefore remains idempotent across retries.
func (s *Service) RunProviderEvent(
	ctx context.Context,
	owner, workspace, source, event, occurrence string,
	inputs map[string]Value,
) ([]Execution, error) {
	workflows, err := s.repository.List(ctx, owner, workspace, false)
	if err != nil {
		return nil, err
	}

	results := make([]Execution, 0)

	var failures []error

	for _, value := range workflows {
		matches := false

		for _, trigger := range value.Triggers {
			if (trigger.Kind == ProviderEvent || trigger.Kind == Webhook) &&
				trigger.Source == source && trigger.Event == event {
				matches = true

				break
			}
		}

		if !matches || !value.Active || value.ArchivedAt != nil {
			continue
		}

		result, runErr := s.Run(
			ctx,
			owner,
			workspace,
			value.ID,
			occurrence+":"+value.ID,
			inputs,
		)
		if runErr != nil {
			failures = append(failures, runErr)

			continue
		}

		results = append(results, result)
	}

	return results, errors.Join(failures...)
}
