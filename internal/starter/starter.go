// Package starter gives a new instance its first content: a space, a list, item
// types, statuses and, on request, sample items that can be removed later.
package starter

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
)

const (
	spaceProvenance = "starter:space"
	listProvenance  = "starter:list"
	listName        = "Tasks"
)

// SampleItem is a sample as it was created. Another version means that someone
// changed it since.
type SampleItem struct {
	ID      string
	Version uint64
}

// State remembers what was installed for an owner, so that nothing comes back
// after having been renamed, archived or removed.
type State struct {
	SpaceID string
	ListID  string
	// SampleAddedAt is set once: samples are never added twice.
	SampleAddedAt *time.Time
	// SampleItems are the samples not removed yet, parents before children.
	SampleItems []SampleItem
}

// Repository keeps the state and makes each change atomic.
type Repository interface {
	Get(ctx context.Context, owner string) (State, error)
	// Update runs change in one transaction and stores the state it returns. For
	// one owner, changes run one after the other. On an error, nothing that was
	// written with the given context remains. The change may run several times.
	Update(ctx context.Context, owner string, change func(context.Context, State) (State, error)) error
	// ItemHasAdditions tells whether an item received a comment, a link, an
	// attachment or a recurrence: none of them changes its version.
	ItemHasAdditions(ctx context.Context, owner, itemID string) (bool, error)
}

// Service installs and removes the starter content.
type Service struct {
	repository    Repository
	organization  *productivity.OrganizationService
	configuration *productivity.ConfigurationService
	views         *productivity.Service
	clock         domain.Clock
}

// NewService returns the service.
func NewService(
	repository Repository,
	organization *productivity.OrganizationService,
	configuration *productivity.ConfigurationService,
	views *productivity.Service,
	clock domain.Clock,
) *Service {
	return &Service{
		repository: repository, organization: organization, configuration: configuration, views: views, clock: clock,
	}
}

// Options choose the optional content.
type Options struct {
	SampleData bool
}

// Result describes the starter content of the owner after a call.
type Result struct {
	// SpaceID and ListID are empty when the owner already had content of their own:
	// nothing was installed then.
	SpaceID string
	ListID  string
	// SampleItems counts the samples still tracked.
	SampleItems int
}

// Install gives the owner a space, a list, types, statuses, priorities and
// views. It can be called again, also at the same time: it completes a missing
// sample but never creates twice, nor restores what was changed or removed. An
// owner who already has a space or a list is left alone.
//
// The owner is the identifier that holds the data of the instance: the owner's
// e-mail address as account.NormalizeEmail writes it.
func (s *Service) Install(ctx context.Context, owner string, options Options) (Result, error) {
	var result Result

	err := s.repository.Update(ctx, owner, func(ctx context.Context, state State) (State, error) {
		if state.SpaceID == "" {
			empty, err := s.isEmpty(ctx, owner)
			if err != nil || !empty {
				result = Result{}

				return state, err
			}

			if state.SpaceID, state.ListID, err = s.installWorkspace(ctx, owner); err != nil {
				return state, err
			}
		}

		if options.SampleData && state.SampleAddedAt == nil {
			if err := s.addSampleItems(ctx, owner, &state); err != nil {
				return state, err
			}
		}

		result = Result{SpaceID: state.SpaceID, ListID: state.ListID, SampleItems: len(state.SampleItems)}

		return state, nil
	})
	if err != nil {
		return Result{}, err
	}

	return result, nil
}

func (s *Service) isEmpty(ctx context.Context, owner string) (bool, error) {
	spaces, err := s.organization.ListSpaces(ctx, owner, productivity.OrganizationFilter{})
	if err != nil || len(spaces) > 0 {
		return false, err
	}

	lists, err := s.organization.ListLists(ctx, owner, productivity.OrganizationFilter{})

	return len(lists) == 0, err
}

func (s *Service) installWorkspace(ctx context.Context, owner string) (string, string, error) {
	space, err := s.organization.CreateSpace(ctx, owner, productivity.Space{
		Name: productivity.DefaultSpaceName, Icon: "layout-grid", Provenance: spaceProvenance,
	})
	if err != nil {
		return "", "", err
	}

	list, err := s.organization.CreateList(ctx, owner, productivity.OrganizationList{
		SpaceID: space.ID, Name: listName, Color: "blue", Provenance: listProvenance,
	})
	if err != nil {
		return "", "", err
	}

	if _, err = s.installListDefaults(ctx, owner, space.ID, list.ID); err != nil {
		return "", "", err
	}

	if _, err = s.configuration.CreateTaskType(ctx, projectType(owner, space.ID)); err != nil {
		return "", "", err
	}

	return space.ID, list.ID, nil
}
