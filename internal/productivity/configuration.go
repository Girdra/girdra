package productivity

import (
	"context"
	"fmt"
	"strings"
	"uuid"

	"girdra.dev/girdra/internal/domain"
)

// ConfigurationService owns the versioned task types and item templates.
type ConfigurationService struct {
	repo  ProductivityConfigurationRepository
	clock domain.Clock
}

func NewConfigurationService(repo ProductivityConfigurationRepository, clock domain.Clock) *ConfigurationService {
	return &ConfigurationService{repo: repo, clock: clock}
}

func (s *ConfigurationService) CreateItemTemplate(ctx context.Context, v ItemTemplate) (ItemTemplate, error) {
	now := s.clock.Now().UTC()
	v.ID, v.Version, v.CreatedAt, v.UpdatedAt = uuid.NewV7().String(), 1, now, now

	v.Name = strings.TrimSpace(v.Name)

	checklists, err := NormalizeChecklists(v.Checklists)
	if err != nil {
		return ItemTemplate{}, err
	}

	v.Checklists = ResetChecklists(checklists)
	if err := v.Validate(); err != nil {
		return ItemTemplate{}, err
	}

	return v, s.repo.CreateItemTemplate(ctx, v)
}

func (s *ConfigurationService) GetItemTemplate(ctx context.Context, owner, id string) (ItemTemplate, error) {
	return s.repo.GetItemTemplate(ctx, owner, id)
}

func (s *ConfigurationService) ListItemTemplates(
	ctx context.Context,
	owner, workspace string,
	archived *bool,
) ([]ItemTemplate, error) {
	return s.repo.ListItemTemplates(ctx, owner, workspace, archived)
}

func (s *ConfigurationService) UpdateItemTemplate(ctx context.Context, v ItemTemplate) (ItemTemplate, error) {
	cur, err := s.repo.GetItemTemplate(ctx, v.OwnerID, v.ID)
	if err != nil {
		return ItemTemplate{}, err
	}

	if cur.IsArchived() {
		return ItemTemplate{}, domain.ErrArchived
	}

	if cur.Version != v.Version {
		return ItemTemplate{}, domain.ErrConflict
	}

	if v.WorkspaceID != cur.WorkspaceID {
		return ItemTemplate{}, fmt.Errorf("%w: workspace cannot change", domain.ErrInvalid)
	}

	v.Name, v.Version, v.CreatedAt, v.UpdatedAt = strings.TrimSpace(
		v.Name,
	), cur.Version+1, cur.CreatedAt, s.clock.Now().
		UTC()

	v.Archive, v.Provenance = cur.Archive, cur.Provenance
	// Absent checklists keep the stored ones; an empty list removes them.
	if v.Checklists == nil {
		v.Checklists = cur.Checklists
	} else {
		checklists, normalizeErr := NormalizeChecklists(v.Checklists)
		if normalizeErr != nil {
			return ItemTemplate{}, normalizeErr
		}

		v.Checklists = ResetChecklists(checklists)
	}

	if err = v.Validate(); err != nil {
		return ItemTemplate{}, err
	}

	return v, s.repo.UpdateItemTemplate(ctx, v)
}

func (s *ConfigurationService) SetItemTemplateArchived(
	ctx context.Context,
	owner, id string,
	version uint64,
	archived bool,
) (ItemTemplate, error) {
	v, err := s.repo.GetItemTemplate(ctx, owner, id)
	if err != nil {
		return ItemTemplate{}, err
	}

	if v.Version != version {
		return ItemTemplate{}, domain.ErrConflict
	}

	if archived {
		err = v.ArchiveAt(s.clock.Now())
	} else {
		err = v.Restore()
	}

	if err != nil {
		return ItemTemplate{}, err
	}

	v.Version++
	v.UpdatedAt = s.clock.Now().UTC()

	return v, s.repo.UpdateItemTemplate(ctx, v)
}

func (s *ConfigurationService) CreateTaskType(ctx context.Context, v TaskType) (TaskType, error) {
	now := s.clock.Now().UTC()
	v.ID, v.Version, v.CreatedAt, v.UpdatedAt = uuid.NewV7().String(), 1, now, now

	v.Name = strings.TrimSpace(v.Name)
	if v.SingularName == "" {
		v.SingularName = v.Name
	}

	if v.PluralName == "" {
		v.PluralName = v.Name
	}

	if err := v.Validate(); err != nil {
		return TaskType{}, err
	}

	return v, s.repo.CreateTaskType(ctx, v)
}

func (s *ConfigurationService) GetTaskType(ctx context.Context, owner, id string) (TaskType, error) {
	return s.repo.GetTaskType(ctx, owner, id)
}

func (s *ConfigurationService) ListTaskTypes(
	ctx context.Context,
	owner, workspace string,
	archived *bool,
) ([]TaskType, error) {
	return s.repo.ListTaskTypes(ctx, owner, workspace, archived)
}

func (s *ConfigurationService) UpdateTaskType(ctx context.Context, v TaskType) (TaskType, error) {
	cur, err := s.repo.GetTaskType(ctx, v.OwnerID, v.ID)
	if err != nil {
		return TaskType{}, err
	}

	if cur.IsArchived() {
		return TaskType{}, domain.ErrArchived
	}

	if cur.Version != v.Version {
		return TaskType{}, domain.ErrConflict
	}

	if v.WorkspaceID != cur.WorkspaceID {
		return TaskType{}, fmt.Errorf("%w: workspace cannot change", domain.ErrInvalid)
	}

	v.Name, v.Version, v.CreatedAt, v.UpdatedAt = strings.TrimSpace(
		v.Name,
	), cur.Version+1, cur.CreatedAt, s.clock.Now().
		UTC()
	if v.SingularName == "" {
		v.SingularName = v.Name
	}

	if v.PluralName == "" {
		v.PluralName = v.Name
	}

	v.Archive = cur.Archive

	v.Provenance = cur.Provenance
	if err = v.Validate(); err != nil {
		return TaskType{}, err
	}

	return v, s.repo.UpdateTaskType(ctx, v)
}

func (s *ConfigurationService) SetTaskTypeArchived(
	ctx context.Context,
	owner, id string,
	version uint64,
	archived bool,
) (TaskType, error) {
	v, err := s.repo.GetTaskType(ctx, owner, id)
	if err != nil {
		return TaskType{}, err
	}

	if v.Version != version {
		return TaskType{}, domain.ErrConflict
	}

	if archived {
		err = v.ArchiveAt(s.clock.Now())
	} else {
		err = v.Restore()
	}

	if err != nil {
		return TaskType{}, err
	}

	v.Version++
	v.UpdatedAt = s.clock.Now().UTC()

	return v, s.repo.UpdateTaskType(ctx, v)
}

// ReplaceAndArchiveTaskType transfers every persisted reference in the
// workspace before archiving the source type. The repository applies the
// transfer atomically so concurrent version changes cannot leave a partial
// migration.
func (s *ConfigurationService) ReplaceAndArchiveTaskType(
	ctx context.Context,
	owner, sourceID, targetID string,
	version uint64,
) (TaskType, error) {
	source, err := s.repo.GetTaskType(ctx, owner, sourceID)
	if err != nil {
		return TaskType{}, err
	}

	if source.Version != version {
		return TaskType{}, domain.ErrConflict
	}

	if source.IsArchived() {
		return TaskType{}, domain.ErrArchived
	}

	if source.ID == targetID {
		return TaskType{}, fmt.Errorf("%w: choisissez un autre type de tâche", domain.ErrInvalid)
	}

	target, err := s.repo.GetTaskType(ctx, owner, targetID)
	if err != nil {
		return TaskType{}, err
	}

	if target.WorkspaceID != source.WorkspaceID || target.IsArchived() || !target.Active {
		return TaskType{}, fmt.Errorf(
			"%w: le type de remplacement doit être actif dans le même espace", domain.ErrInvalid,
		)
	}

	repository, ok := s.repo.(TaskTypeRetirementRepository)
	if !ok {
		return TaskType{}, fmt.Errorf("%w: transfert des types indisponible", domain.ErrInvalid)
	}

	return repository.ReplaceTaskTypeReferences(ctx, source, target, s.clock.Now().UTC())
}

// ReplaceBaseTaskType maps the legacy implicit "task" value to an active
// configured type, including every persisted reference in the workspace.
func (s *ConfigurationService) ReplaceBaseTaskType(
	ctx context.Context,
	owner, workspaceID, targetID string,
	version uint64,
) (TaskType, error) {
	if strings.TrimSpace(workspaceID) == "" || strings.TrimSpace(targetID) == "" || version == 0 {
		return TaskType{}, domain.ErrInvalid
	}

	target, err := s.repo.GetTaskType(ctx, owner, targetID)
	if err != nil {
		return TaskType{}, err
	}

	if target.Version != version {
		return TaskType{}, domain.ErrConflict
	}

	if target.WorkspaceID != workspaceID || target.IsArchived() || !target.Active {
		return TaskType{}, fmt.Errorf(
			"%w: le type de remplacement doit être actif dans le même espace", domain.ErrInvalid,
		)
	}

	configuredTypes, err := s.repo.ListTaskTypes(ctx, owner, workspaceID, nil)
	if err != nil {
		return TaskType{}, err
	}

	for _, taskType := range configuredTypes {
		if taskType.Name == BaseTaskTypeName {
			return TaskType{}, fmt.Errorf(
				"%w: le type task est configuré et doit être retiré depuis le catalogue", domain.ErrInvalid,
			)
		}
	}

	repository, ok := s.repo.(TaskTypeRetirementRepository)
	if !ok {
		return TaskType{}, fmt.Errorf("%w: transfert des types indisponible", domain.ErrInvalid)
	}

	return repository.ReplaceBaseTaskTypeReferences(
		ctx, owner, workspaceID, target, s.clock.Now().UTC(),
	)
}
