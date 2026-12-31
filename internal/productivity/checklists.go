package productivity

import (
	"fmt"
	"strings"
	"uuid"

	"girdra.dev/girdra/internal/domain"
)

// Checklists are a component of an item: they live inside the item document,
// share its optimistic version and archive, and are never a separate collection.
const (
	maxChecklistsPerItem     = 20
	maxChecklistEntries      = 200
	maxChecklistNameLength   = 200
	maxChecklistEntryLength  = 500
	defaultChecklistItemName = "Checklist"
)

// ChecklistEntry is one line to tick in an item checklist.
type ChecklistEntry struct {
	ID      string `json:"id"      required:"false" doc:"Vide pour une nouvelle ligne."`
	Text    string `json:"text"`
	Checked bool   `json:"checked" required:"false"`
}

// Checklist is a named, ordered list of entries inside an item. The slice
// order is the display order.
type Checklist struct {
	ID      string           `json:"id"      required:"false" doc:"Vide pour une nouvelle checklist."`
	Name    string           `json:"name"    required:"false"`
	Entries []ChecklistEntry `json:"entries" required:"false"`
}

// ChecklistProgress counts the ticked entries of every checklist of an item.
type ChecklistProgress struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// ChecklistProgressOf derives the progress shown in list and board views.
func ChecklistProgressOf(checklists []Checklist) ChecklistProgress {
	progress := ChecklistProgress{}

	for _, checklist := range checklists {
		for _, entry := range checklist.Entries {
			progress.Total++

			if entry.Checked {
				progress.Done++
			}
		}
	}

	return progress
}

// NormalizeChecklists trims names and texts, gives an identifier to new
// checklists and entries, and rejects oversized or ambiguous payloads. A nil
// input stays nil so callers can distinguish "unchanged" from "cleared".
func NormalizeChecklists(checklists []Checklist) ([]Checklist, error) {
	if checklists == nil {
		return nil, nil
	}

	if len(checklists) > maxChecklistsPerItem {
		return nil, fmt.Errorf("%w: %d checklists au plus par item", domain.ErrInvalid, maxChecklistsPerItem)
	}

	seen := map[string]bool{}
	normalized := make([]Checklist, 0, len(checklists))

	for _, checklist := range checklists {
		name := strings.TrimSpace(checklist.Name)
		if name == "" {
			name = defaultChecklistItemName
		}

		if len([]rune(name)) > maxChecklistNameLength {
			return nil, fmt.Errorf("%w: nom de checklist trop long", domain.ErrInvalid)
		}

		if len(checklist.Entries) > maxChecklistEntries {
			return nil, fmt.Errorf("%w: %d lignes au plus par checklist", domain.ErrInvalid, maxChecklistEntries)
		}

		id, err := checklistIdentifier(checklist.ID, seen)
		if err != nil {
			return nil, err
		}

		entries := make([]ChecklistEntry, 0, len(checklist.Entries))

		for _, entry := range checklist.Entries {
			text := strings.TrimSpace(entry.Text)
			if text == "" || len([]rune(text)) > maxChecklistEntryLength {
				return nil, fmt.Errorf("%w: ligne de checklist vide ou trop longue", domain.ErrInvalid)
			}

			entryID, err := checklistIdentifier(entry.ID, seen)
			if err != nil {
				return nil, err
			}

			entries = append(entries, ChecklistEntry{ID: entryID, Text: text, Checked: entry.Checked})
		}

		normalized = append(normalized, Checklist{ID: id, Name: name, Entries: entries})
	}

	return normalized, nil
}

func checklistIdentifier(id string, seen map[string]bool) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		id = uuid.NewV7().String()
	}

	if len(id) > 100 || seen[id] {
		return "", fmt.Errorf("%w: identifiant de checklist invalide ou dupliqué", domain.ErrInvalid)
	}

	seen[id] = true

	return id, nil
}

// ResetChecklists unticks every entry and keeps identifiers: used when a
// recurring item is reused for its next occurrence.
func ResetChecklists(checklists []Checklist) []Checklist {
	if checklists == nil {
		return nil
	}

	reset := make([]Checklist, len(checklists))
	for index, checklist := range checklists {
		entries := make([]ChecklistEntry, len(checklist.Entries))
		for entryIndex, entry := range checklist.Entries {
			entry.Checked = false
			entries[entryIndex] = entry
		}

		checklist.Entries = entries
		reset[index] = checklist
	}

	return reset
}

// CopyChecklists returns unticked checklists without identifiers, so the
// receiving item (next recurring task, item created from a template) gets its
// own ones on normalization.
func CopyChecklists(checklists []Checklist) []Checklist {
	if checklists == nil {
		return nil
	}

	copied := ResetChecklists(checklists)
	for index := range copied {
		copied[index].ID = ""
		for entryIndex := range copied[index].Entries {
			copied[index].Entries[entryIndex].ID = ""
		}
	}

	return copied
}
