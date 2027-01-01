package mongo

import (
	"context"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (r *ProductivityRepository) CreateView(ctx context.Context, v productivity.SavedView) error {
	_, e := r.views.InsertOne(ctx, viewDTO(v))

	return mapError(e)
}

func (r *ProductivityRepository) EnsureView(
	ctx context.Context,
	v productivity.SavedView,
) (productivity.SavedView, bool, error) {
	result, err := r.views.UpdateOne(
		ctx,
		bson.M{"owner_id": v.OwnerID, "id": v.ID},
		bson.M{"$setOnInsert": viewDTO(v)},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return productivity.SavedView{}, false, mapError(err)
	}

	stored, err := r.GetView(ctx, v.OwnerID, v.ID)
	if err != nil {
		return productivity.SavedView{}, false, err
	}

	return stored, result.UpsertedCount == 1, nil
}

func (r *ProductivityRepository) GetView(ctx context.Context, owner, id string) (productivity.SavedView, error) {
	var d savedViewDTO

	e := r.views.FindOne(ctx, bson.M{"owner_id": owner, "id": id}).Decode(&d)
	if e != nil {
		return productivity.SavedView{}, mapError(e)
	}

	return viewFromDTO(d), nil
}

func (r *ProductivityRepository) ListViews(
	ctx context.Context,
	owner string,
	f productivity.Filter,
) ([]productivity.SavedView, error) {
	filter := bson.M{"owner_id": owner}
	if f.Domain != "" {
		filter["domain"] = f.Domain
	}

	if f.Archived != nil {
		if *f.Archived {
			filter["archived_at"] = bson.M{"$ne": nil}
		} else {
			filter["archived_at"] = nil
		}
	}

	cur, e := r.views.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}}))
	if e != nil {
		return nil, e
	}
	defer func() { _ = cur.Close(ctx) }()

	var ds []savedViewDTO
	if e = cur.All(ctx, &ds); e != nil {
		return nil, e
	}

	out := make([]productivity.SavedView, len(ds))
	for i, d := range ds {
		out[i] = viewFromDTO(d)
	}

	return out, nil
}

func (r *ProductivityRepository) UpdateView(ctx context.Context, v productivity.SavedView) error {
	res, e := r.views.ReplaceOne(ctx, bson.M{"owner_id": v.OwnerID, "id": v.ID, "version": v.Version - 1}, viewDTO(v))
	if e != nil {
		return mapError(e)
	}

	if res.MatchedCount == 0 {
		return domain.ErrConflict
	}

	return nil
}

func (r *ProductivityRepository) CreateDashboard(ctx context.Context, v productivity.Dashboard) error {
	_, err := r.dashboards.InsertOne(ctx, dashboardToDTO(v))

	return mapError(err)
}

func (r *ProductivityRepository) GetDashboard(ctx context.Context, owner, id string) (productivity.Dashboard, error) {
	var d dashboardDTO
	if err := r.dashboards.FindOne(ctx, bson.M{"owner_id": owner, "id": id}).Decode(&d); err != nil {
		return productivity.Dashboard{}, mapError(err)
	}

	return dashboardFromDTO(d), nil
}

func (r *ProductivityRepository) ListDashboards(ctx context.Context, owner string) ([]productivity.Dashboard, error) {
	cur, err := r.dashboards.Find(ctx, bson.M{"owner_id": owner, "archived_at": nil},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer func() { _ = cur.Close(ctx) }()

	var docs []dashboardDTO
	if err = cur.All(ctx, &docs); err != nil {
		return nil, err
	}

	out := make([]productivity.Dashboard, len(docs))
	for i := range docs {
		out[i] = dashboardFromDTO(docs[i])
	}

	return out, nil
}

func (r *ProductivityRepository) UpdateDashboard(ctx context.Context, v productivity.Dashboard) error {
	result, err := r.dashboards.ReplaceOne(ctx,
		bson.M{"owner_id": v.OwnerID, "id": v.ID, "version": v.Version - 1}, dashboardToDTO(v))
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return domain.ErrConflict
	}

	return nil
}

func (r *ProductivityRepository) CreateList(ctx context.Context, v productivity.FollowUpList) error {
	_, e := r.lists.InsertOne(ctx, listDTO(v))

	return mapError(e)
}

func (r *ProductivityRepository) GetList(ctx context.Context, owner, id string) (productivity.FollowUpList, error) {
	var d followUpListDTO

	e := r.lists.FindOne(ctx, bson.M{"owner_id": owner, "id": id}).Decode(&d)
	if e != nil {
		return productivity.FollowUpList{}, mapError(e)
	}

	return listFromDTO(d), nil
}

func (r *ProductivityRepository) ListLists(
	ctx context.Context,
	owner string,
	f productivity.Filter,
) ([]productivity.FollowUpList, error) {
	filter := bson.M{"owner_id": owner}

	if f.Archived != nil {
		if *f.Archived {
			filter["archived_at"] = bson.M{"$ne": nil}
		} else {
			filter["archived_at"] = nil
		}
	}

	cur, e := r.lists.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "order", Value: 1}, {Key: "id", Value: 1}}))
	if e != nil {
		return nil, e
	}
	defer func() { _ = cur.Close(ctx) }()

	var ds []followUpListDTO
	if e = cur.All(ctx, &ds); e != nil {
		return nil, e
	}

	out := make([]productivity.FollowUpList, len(ds))
	for i, d := range ds {
		out[i] = listFromDTO(d)
	}

	return out, nil
}

func (r *ProductivityRepository) UpdateList(ctx context.Context, v productivity.FollowUpList) error {
	res, e := r.lists.ReplaceOne(ctx, bson.M{"owner_id": v.OwnerID, "id": v.ID, "version": v.Version - 1}, listDTO(v))
	if e != nil {
		return mapError(e)
	}

	if res.MatchedCount == 0 {
		return domain.ErrConflict
	}

	return nil
}

func viewDTO(v productivity.SavedView) savedViewDTO {
	return savedViewDTO{
		ID:            v.ID,
		OwnerID:       v.OwnerID,
		Name:          v.Name,
		Domain:        v.Domain,
		Sort:          v.Sort,
		GroupBy:       v.GroupBy,
		Density:       productivity.NormalizeLegacyViewDensity(v.Density),
		Filters:       v.Filters,
		Configuration: convertBSONModel[*productivity.ViewConfiguration, *viewConfigurationDTO](v.Configuration),
		Location:      convertBSONModel[*productivity.ViewLocation, *viewLocationDTO](v.Location),
		Pinned:        v.Pinned,
		Protected:     v.Protected,
		Default:       v.Default,
		Icon:          v.Icon,
		Order:         v.Order,
		Version:       v.Version,
		ArchivedAt:    v.ArchivedAt,
		CreatedAt:     utcPtr(v.CreatedAt),
		UpdatedAt:     utcPtr(v.UpdatedAt),
	}
}

func viewFromDTO(v savedViewDTO) productivity.SavedView {
	return productivity.SavedView{
		ID:            v.ID,
		OwnerID:       v.OwnerID,
		Name:          v.Name,
		Domain:        v.Domain,
		Sort:          v.Sort,
		GroupBy:       v.GroupBy,
		Density:       productivity.NormalizeLegacyViewDensity(v.Density),
		Filters:       v.Filters,
		Configuration: convertBSONModel[*viewConfigurationDTO, *productivity.ViewConfiguration](v.Configuration),
		Location:      convertBSONModel[*viewLocationDTO, *productivity.ViewLocation](v.Location),
		Pinned:        v.Pinned,
		Protected:     v.Protected,
		Default:       v.Default,
		Icon:          v.Icon,
		Order:         v.Order,
		Version:       v.Version,
		Archive:       domain.Archive{ArchivedAt: v.ArchivedAt},
		CreatedAt:     utc(v.CreatedAt),
		UpdatedAt:     utc(v.UpdatedAt),
	}
}

func dashboardToDTO(v productivity.Dashboard) dashboardDTO {
	return dashboardDTO{
		ID: v.ID, OwnerID: v.OwnerID, Name: v.Name, ListIDs: v.ListIDs,
		Widgets: convertBSONModel[[]productivity.DashboardWidget, []dashboardWidgetDTO](v.Widgets),
		Version: v.Version, ArchivedAt: v.ArchivedAt, CreatedAt: utcPtr(v.CreatedAt), UpdatedAt: utcPtr(v.UpdatedAt),
	}
}

func dashboardFromDTO(v dashboardDTO) productivity.Dashboard {
	return productivity.Dashboard{
		ID: v.ID, OwnerID: v.OwnerID, Name: v.Name, ListIDs: v.ListIDs,
		Widgets: convertBSONModel[[]dashboardWidgetDTO, []productivity.DashboardWidget](v.Widgets),
		Version: v.Version, ArchivedAt: v.ArchivedAt, CreatedAt: utc(v.CreatedAt), UpdatedAt: utc(v.UpdatedAt),
	}
}

func listDTO(v productivity.FollowUpList) followUpListDTO {
	return followUpListDTO{
		v.ID,
		v.OwnerID,
		v.Name,
		v.Description,
		v.Domain,
		v.Order,
		convertBSONModel[[]productivity.ResourceRef, []resourceRefDTO](v.Resources),
		v.Version,
		v.ArchivedAt,
		utcPtr(v.CreatedAt),
		utcPtr(v.UpdatedAt),
	}
}

func listFromDTO(v followUpListDTO) productivity.FollowUpList {
	return productivity.FollowUpList{
		ID:          v.ID,
		OwnerID:     v.OwnerID,
		Name:        v.Name,
		Description: v.Description,
		Domain:      v.Domain,
		Order:       v.Order,
		Resources:   convertBSONModel[[]resourceRefDTO, []productivity.ResourceRef](v.Resources),
		Version:     v.Version,
		Archive:     domain.Archive{ArchivedAt: v.ArchivedAt},
		CreatedAt:   utc(v.CreatedAt),
		UpdatedAt:   utc(v.UpdatedAt),
	}
}

func utc(v *time.Time) time.Time {
	if v == nil {
		return time.Time{}
	}

	return v.UTC()
}

func utcPtr(v time.Time) *time.Time {
	v = v.UTC()

	return &v
}
