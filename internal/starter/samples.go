package starter

import (
	"context"
	"errors"
	"slices"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
)

const (
	projectTypeName = "Project"
	day             = 24 * time.Hour
)

// Ranks of the standard priorities, from the most to the least urgent.
const (
	priorityUrgent = iota
	priorityHigh
	priorityNormal
	priorityLow
)

type sample struct {
	title       string
	description string
	// column is the rank of the status among those of the same group.
	group    productivity.StatusGroup
	column   int
	priority int
	// dueIn counts days from today; zero means no due date.
	dueIn     int
	checklist []string
	children  []sample
}

func samples() []sample {
	return []sample{
		{
			title: "Plan a weekend trip",
			description: "This project is an example: it groups several tasks. Edit it, or remove all the " +
				"sample data from the settings.",
			group: productivity.StatusActive, column: 1, priority: priorityNormal, dueIn: 14,
			children: []sample{
				{title: "Choose the destination", group: productivity.StatusClosed, priority: priorityNormal},
				{
					title: "Book the train tickets",
					group: productivity.StatusActive, column: 1, priority: priorityHigh, dueIn: 3,
				},
				{
					title: "Pack the bags",
					group: productivity.StatusActive, priority: priorityLow, dueIn: 13,
					checklist: []string{"Clothes", "Chargers", "Tickets"},
				},
			},
		},
		{
			title: "Renew the library card", description: "A task can also stand on its own.",
			group: productivity.StatusActive, priority: priorityUrgent, dueIn: 1,
		},
	}
}

func projectType(owner, spaceID string) productivity.TaskType {
	return productivity.TaskType{
		OwnerID: owner, WorkspaceID: spaceID, Name: projectTypeName, PluralName: "Projects",
		Description: "Groups several tasks.", Icon: "rocket", Color: "blue", Order: 1,
		Statuses: defaultStatusNames(), Fields: []string{installNotesName}, Active: true,
		Provenance: "starter:task-type:project",
	}
}

// addSampleItems writes the samples in the installed list and tracks them. A
// list that was archived since stays as it is.
func (s *Service) addSampleItems(ctx context.Context, owner string, state *State) error {
	list, err := s.organization.GetList(ctx, owner, state.ListID)
	if err != nil {
		return err
	}

	if list.IsArchived() {
		return nil
	}

	priority, err := s.organization.GetField(ctx, owner, productivity.StandardPriorityFieldID(list.ID))
	if err != nil {
		return err
	}

	now := s.clock.Now().UTC()
	// The function may run several times: never append to the slice of a former run.
	state.SampleAddedAt, state.SampleItems = &now, nil

	var add func(values []sample, parentID string) error

	add = func(values []sample, parentID string) error {
		for _, value := range values {
			item := value.item(list, priority, now)
			item.ParentID = parentID

			created, createErr := s.organization.CreateItem(ctx, owner, list.ID, item)
			if createErr != nil {
				return createErr
			}

			state.SampleItems = append(state.SampleItems, SampleItem{ID: created.ID, Version: created.Version})

			if createErr = add(value.children, created.ID); createErr != nil {
				return createErr
			}
		}

		return nil
	}

	return add(samples(), "")
}

// item uses the statuses and priorities of the list by group and rank: their
// names belong to the user.
func (v sample) item(
	list productivity.OrganizationList,
	priority productivity.FieldDefinition,
	now time.Time,
) productivity.Item {
	item := productivity.Item{
		Title: v.title, Description: v.description, Type: installTaskName, Owner: productivity.OwnerAssignee,
		Status: v.status(list), ShowPullRequestBadge: true,
	}

	if len(v.children) > 0 {
		item.Type = projectTypeName
	}

	if v.group.IsFinal() && item.Status != "" {
		item.CompletedAt = &now
	}

	if v.dueIn > 0 {
		// Midnight UTC is a date without a time.
		item.DueAt = new(now.Truncate(day).Add(time.Duration(v.dueIn) * day))
	}

	if v.priority < len(priority.Options) {
		item.Fields = map[string]productivity.CustomValue{
			priority.ID: {Type: productivity.FieldSelect, Option: priority.Options[v.priority]},
		}
	}

	if len(v.checklist) > 0 {
		entries := make([]productivity.ChecklistEntry, len(v.checklist))
		for i, text := range v.checklist {
			entries[i].Text = text
		}

		item.Checklists = []productivity.Checklist{{Name: "To pack", Entries: entries}}
	}

	return item
}

// status is empty, thus the first one of the list, when the group has none.
func (v sample) status(list productivity.OrganizationList) string {
	names := []string{}

	for _, status := range list.EffectiveStatuses() {
		if productivity.StatusGroupOf(list.EffectiveStatuses(), status.Name) == v.group {
			names = append(names, status.Name)
		}
	}

	if len(names) == 0 {
		return ""
	}

	return names[min(v.column, len(names)-1)]
}

// SampleItems counts the sample items that can still be removed.
func (s *Service) SampleItems(ctx context.Context, owner string) (int, error) {
	state, err := s.repository.Get(ctx, owner)

	return len(state.SampleItems), err
}

// Removal tells what happened to the sample items.
type Removal struct {
	Removed int `json:"removed"`
	// Kept counts the samples that someone changed: they are now ordinary items.
	Kept int `json:"kept"`
}

// RemoveSampleData archives the sample items that nobody changed, completed or
// commented, and forgets all of them. A second call does nothing.
func (s *Service) RemoveSampleData(ctx context.Context, owner string) (Removal, error) {
	var removal Removal

	err := s.repository.Update(ctx, owner, func(ctx context.Context, state State) (State, error) {
		removal = Removal{}

		// Children first: a parent is kept as long as something is under it.
		for _, tracked := range slices.Backward(state.SampleItems) {
			item, err := s.organization.GetItem(ctx, owner, tracked.ID)
			if errors.Is(err, domain.ErrNotFound) || (err == nil && item.IsArchived()) {
				continue
			}

			if err != nil {
				return state, err
			}

			changed, err := s.isChanged(ctx, item, tracked)
			if err != nil {
				return state, err
			}

			if changed {
				removal.Kept++

				continue
			}

			if _, err = s.organization.ArchiveItem(ctx, owner, item.ID, item.Version, false); err != nil {
				return state, err
			}

			removal.Removed++
		}

		state.SampleItems = nil

		return state, nil
	})
	if err != nil {
		return Removal{}, err
	}

	return removal, nil
}

func (s *Service) isChanged(ctx context.Context, item productivity.Item, tracked SampleItem) (bool, error) {
	if item.Version != tracked.Version {
		return true, nil
	}

	children, err := s.organization.ListItems(ctx, item.OwnerID, item.ListID, productivity.OrganizationFilter{
		ParentID: item.ID, Archived: new(false),
	})
	if err != nil || len(children) > 0 {
		return true, err
	}

	return s.repository.ItemHasAdditions(ctx, item.OwnerID, item.ID)
}
