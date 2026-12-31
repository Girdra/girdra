package productivity

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"uuid"

	"girdra.dev/girdra/internal/domain"
)

type WidgetKind string

const itemOrderField = "order"

const (
	WidgetCount        WidgetKind = "count"
	WidgetSum          WidgetKind = "sum"
	WidgetAverage      WidgetKind = "average"
	WidgetDistribution WidgetKind = "distribution"
	WidgetProgress     WidgetKind = "progress"
	WidgetDeadline     WidgetKind = "deadline"
)

type DashboardWidget struct {
	ID      string     `json:"id"`
	Title   string     `json:"title"`
	Kind    WidgetKind `json:"kind"`
	Field   string     `json:"field,omitempty"`
	Formula *Formula   `json:"formula,omitempty"`
}

type Dashboard struct {
	ID         string            `json:"id"`
	OwnerID    string            `json:"ownerId"`
	Name       string            `json:"name"`
	ListIDs    []string          `json:"listIds"`
	Widgets    []DashboardWidget `json:"widgets"`
	Version    uint64            `json:"version"`
	ArchivedAt *time.Time        `json:"archivedAt,omitempty"`
	CreatedAt  time.Time         `json:"createdAt"`
	UpdatedAt  time.Time         `json:"updatedAt"`
}

type DashboardRepository interface {
	CreateDashboard(context.Context, Dashboard) error
	GetDashboard(context.Context, string, string) (Dashboard, error)
	ListDashboards(context.Context, string) ([]Dashboard, error)
	UpdateDashboard(context.Context, Dashboard) error
}

type WidgetValue struct {
	ID       string         `json:"id"`
	Title    string         `json:"title"`
	Kind     WidgetKind     `json:"kind"`
	Count    int            `json:"count,omitempty"`
	Value    float64        `json:"value,omitempty"`
	Amount   *string        `json:"amount,omitempty"`
	ByValue  map[string]int `json:"byValue,omitempty"`
	DueAt    *time.Time     `json:"dueAt,omitempty"`
	Progress int            `json:"progress,omitempty"`
}

type DashboardReadModel struct {
	Dashboard Dashboard     `json:"dashboard"`
	Widgets   []WidgetValue `json:"widgets"`
}

func (d Dashboard) Validate(fieldsByList map[string]map[string]FormulaType) error {
	if strings.TrimSpace(d.OwnerID) == "" || strings.TrimSpace(d.Name) == "" || d.Version == 0 {
		return fmt.Errorf("%w: tableau de bord incomplet", domain.ErrInvalid)
	}

	if len(d.ListIDs) == 0 || len(d.ListIDs) > maxConfiguredLists || len(d.Widgets) == 0 || len(d.Widgets) > 20 {
		return fmt.Errorf("%w: listes ou widgets invalides", domain.ErrInvalid)
	}

	seenLists := map[string]bool{}
	for _, id := range d.ListIDs {
		if strings.TrimSpace(id) == "" || seenLists[id] {
			return fmt.Errorf("%w: liste absente ou dupliquée", domain.ErrInvalid)
		}

		seenLists[id] = true
	}

	seenWidgets := map[string]bool{}
	for _, w := range d.Widgets {
		if err := validateDashboardWidget(w, d.ListIDs, fieldsByList, seenWidgets); err != nil {
			return err
		}
	}

	return nil
}

func validateDashboardWidget(
	widget DashboardWidget,
	listIDs []string,
	fieldsByList map[string]map[string]FormulaType,
	seen map[string]bool,
) error {
	if strings.TrimSpace(widget.ID) == "" || seen[widget.ID] || strings.TrimSpace(widget.Title) == "" {
		return fmt.Errorf("%w: widget incomplet ou dupliqué", domain.ErrInvalid)
	}

	seen[widget.ID] = true
	switch widget.Kind {
	case WidgetCount, WidgetProgress, WidgetDeadline:
	case WidgetSum, WidgetAverage:
		if widget.Formula == nil && strings.TrimSpace(widget.Field) == "" {
			return fmt.Errorf("%w: champ de widget requis", domain.ErrInvalid)
		}
	case WidgetDistribution:
		if strings.TrimSpace(widget.Field) == "" {
			return fmt.Errorf("%w: champ de widget requis", domain.ErrInvalid)
		}
	default:
		return fmt.Errorf("%w: type de widget invalide", domain.ErrInvalid)
	}

	if widget.Formula != nil {
		if err := validateWidgetFormula(widget, listIDs, fieldsByList); err != nil {
			return err
		}
	}

	if (widget.Kind == WidgetSum || widget.Kind == WidgetAverage) && widget.Formula == nil {
		fieldType := commonFieldTypes(listIDs, fieldsByList)[widget.Field]
		if fieldType != FormulaNumber && fieldType != FormulaAmount {
			return fmt.Errorf("%w: champ numérique inconnu pour le widget", domain.ErrInvalid)
		}
	}

	if widget.Kind == WidgetDistribution && !isBuiltinDistributionField(widget.Field) {
		if _, exists := commonFieldTypes(listIDs, fieldsByList)[widget.Field]; !exists {
			return fmt.Errorf("%w: champ de répartition inconnu", domain.ErrInvalid)
		}
	}

	return nil
}

func validateWidgetFormula(
	widget DashboardWidget,
	listIDs []string,
	fieldsByList map[string]map[string]FormulaType,
) error {
	if widget.Kind != WidgetSum && widget.Kind != WidgetAverage {
		return fmt.Errorf("%w: formule réservée aux widgets numériques", domain.ErrInvalid)
	}

	commonTypes := commonFieldTypes(listIDs, fieldsByList)
	if err := ValidateFormula(*widget.Formula, commonTypes); err != nil {
		return err
	}

	if widget.Formula.ResultType != FormulaNumber && widget.Formula.ResultType != FormulaAmount {
		return fmt.Errorf("%w: widget numérique exige une formule numérique", domain.ErrInvalid)
	}

	return nil
}

func isBuiltinDistributionField(field string) bool {
	return field == itemStatusField || field == "type" || field == "owner"
}

func commonFieldTypes(listIDs []string, fieldsByList map[string]map[string]FormulaType) map[string]FormulaType {
	common := map[string]FormulaType{itemOrderField: FormulaNumber}
	if len(listIDs) == 0 {
		return common
	}

	for id, fieldType := range fieldsByList[listIDs[0]] {
		common[id] = fieldType
	}

	for _, listID := range listIDs[1:] {
		current := fieldsByList[listID]

		for id, fieldType := range common {
			if id == itemOrderField {
				continue
			}

			if current[id] != fieldType {
				delete(common, id)
			}
		}
	}

	return common
}

func (s *Service) CreateDashboard(
	ctx context.Context,
	owner, name string,
	listIDs []string,
	widgets []DashboardWidget,
) (Dashboard, error) {
	if s.dashboards == nil {
		return Dashboard{}, fmt.Errorf("repository de tableaux de bord indisponible")
	}

	now := s.clock.Now().UTC()

	d := Dashboard{
		ID: uuid.NewV7().String(), OwnerID: owner, Name: strings.TrimSpace(name),
		ListIDs: listIDs, Widgets: widgets, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.validateDashboard(ctx, d); err != nil {
		return Dashboard{}, err
	}

	return d, s.dashboards.CreateDashboard(ctx, d)
}

func (s *Service) ListDashboards(ctx context.Context, owner string) ([]Dashboard, error) {
	if s.dashboards == nil {
		return nil, fmt.Errorf("repository de tableaux de bord indisponible")
	}

	return s.dashboards.ListDashboards(ctx, owner)
}

func (s *Service) GetProductivityDashboard(ctx context.Context, owner, id string) (Dashboard, error) {
	if s.dashboards == nil {
		return Dashboard{}, fmt.Errorf("repository de tableaux de bord indisponible")
	}

	return s.dashboards.GetDashboard(ctx, owner, id)
}

func (s *Service) UpdateDashboard(ctx context.Context, dashboard Dashboard) (Dashboard, error) {
	if s.dashboards == nil {
		return Dashboard{}, fmt.Errorf("repository de tableaux de bord indisponible")
	}

	current, err := s.dashboards.GetDashboard(ctx, dashboard.OwnerID, dashboard.ID)
	if err != nil {
		return Dashboard{}, err
	}

	if current.ArchivedAt != nil {
		return Dashboard{}, domain.ErrArchived
	}

	if current.Version != dashboard.Version {
		return Dashboard{}, domain.ErrConflict
	}

	dashboard.Version++
	dashboard.CreatedAt = current.CreatedAt
	dashboard.UpdatedAt = s.clock.Now().UTC()

	dashboard.ArchivedAt = current.ArchivedAt
	if err = s.validateDashboard(ctx, dashboard); err != nil {
		return Dashboard{}, err
	}

	return dashboard, s.dashboards.UpdateDashboard(ctx, dashboard)
}

func (s *Service) ArchiveDashboard(
	ctx context.Context,
	owner, id string,
	version uint64,
	restore bool,
) (Dashboard, error) {
	if s.dashboards == nil {
		return Dashboard{}, fmt.Errorf("repository de tableaux de bord indisponible")
	}

	dashboard, err := s.dashboards.GetDashboard(ctx, owner, id)
	if err != nil {
		return Dashboard{}, err
	}

	if dashboard.Version != version {
		return Dashboard{}, domain.ErrConflict
	}

	now := s.clock.Now().UTC()

	if restore {
		if dashboard.ArchivedAt == nil {
			return Dashboard{}, domain.ErrNotArchived
		}

		dashboard.ArchivedAt = nil
	} else {
		if dashboard.ArchivedAt != nil {
			return Dashboard{}, domain.ErrArchived
		}

		dashboard.ArchivedAt = &now
	}

	dashboard.Version++
	dashboard.UpdatedAt = now

	return dashboard, s.dashboards.UpdateDashboard(ctx, dashboard)
}

func (s *Service) validateDashboard(ctx context.Context, dashboard Dashboard) error {
	fieldTypes := make(map[string]map[string]FormulaType, len(dashboard.ListIDs))
	if s.organization == nil {
		return dashboard.Validate(fieldTypes)
	}

	visibleLists, err := s.organization.ListOrganizationLists(ctx, dashboard.OwnerID, OrganizationFilter{})
	if err != nil {
		return err
	}

	accessible := make(map[string]OrganizationList, len(visibleLists))
	for _, list := range visibleLists {
		if !list.IsArchived() {
			accessible[list.ID] = list
		}
	}

	for _, listID := range dashboard.ListIDs {
		list, exists := resolveAccessibleList(accessible, listID)
		if !exists {
			return domain.ErrNotFound
		}

		fieldTypes[listID] = make(map[string]FormulaType)

		definitions, err := s.organization.ListFieldDefinitions(ctx, list.OwnerID, list.ID, OrganizationFilter{})
		if err != nil {
			return err
		}

		for _, definition := range definitions {
			switch definition.Type {
			case FieldNumber:
				fieldTypes[listID][definition.ID] = FormulaNumber
			case FieldAmount:
				fieldTypes[listID][definition.ID] = FormulaAmount
			case FieldText:
				fieldTypes[listID][definition.ID] = FormulaText
			case FieldDate:
				fieldTypes[listID][definition.ID] = FormulaDate
			case FieldCheckbox:
				fieldTypes[listID][definition.ID] = FormulaCheckbox
			case FieldSelect:
				fieldTypes[listID][definition.ID] = FormulaSelect
			case FieldMultiSelect, FieldTags:
				fieldTypes[listID][definition.ID] = FormulaMultiSelect
			}
		}
	}

	return dashboard.Validate(fieldTypes)
}

// BuildDashboardReadModel resolves organization items and source fields on
// demand. Its metrics are read-only and never become persisted business data.
func (s *Service) BuildDashboardReadModel(ctx context.Context, owner, dashboardID string) (DashboardReadModel, error) {
	if s.dashboards == nil || s.organization == nil {
		return DashboardReadModel{}, fmt.Errorf("sources du tableau de bord indisponibles")
	}

	dashboard, err := s.dashboards.GetDashboard(ctx, owner, dashboardID)
	if err != nil {
		return DashboardReadModel{}, err
	}

	if dashboard.ArchivedAt != nil {
		return DashboardReadModel{}, domain.ErrArchived
	}

	visibleLists, err := s.organization.ListOrganizationLists(ctx, owner, OrganizationFilter{})
	if err != nil {
		return DashboardReadModel{}, err
	}

	accessible := make(map[string]OrganizationList, len(visibleLists))
	for _, list := range visibleLists {
		if !list.IsArchived() {
			accessible[list.ID] = list
		}
	}

	items := make([]Item, 0)
	finished := 0
	resolvedIDs := make([]string, 0, len(dashboard.ListIDs))

	for _, listID := range dashboard.ListIDs {
		list, exists := resolveAccessibleList(accessible, listID)
		if !exists {
			return DashboardReadModel{}, domain.ErrNotFound
		}

		resolvedIDs = append(resolvedIDs, list.ID)

		listItems, listErr := s.organization.ListItems(ctx, list.OwnerID, list.ID, OrganizationFilter{})
		if listErr != nil {
			return DashboardReadModel{}, listErr
		}

		definitions, defErr := s.organization.ListFieldDefinitions(
			ctx, list.OwnerID, list.ID, OrganizationFilter{},
		)
		if defErr != nil {
			return DashboardReadModel{}, defErr
		}

		resolved, resolveErr := s.resolveDashboardListItems(ctx, list.OwnerID, listItems, definitions)
		if resolveErr != nil {
			return DashboardReadModel{}, resolveErr
		}

		items = append(items, resolved...)
		finished += countFinished(resolved, list.EffectiveStatuses())
	}

	values := make([]WidgetValue, 0, len(dashboard.Widgets))
	for _, widget := range dashboard.Widgets {
		value, widgetErr := evaluateWidget(widget, items, finished)
		if widgetErr != nil {
			return DashboardReadModel{}, widgetErr
		}

		values = append(values, value)
	}

	// Le modèle de lecture désigne les listes sous leur identifiant canonique actuel.
	dashboard.ListIDs = resolvedIDs

	return DashboardReadModel{Dashboard: dashboard, Widgets: values}, nil
}

func (s *Service) resolveDashboardListItems(
	ctx context.Context,
	owner string,
	listItems []Item,
	definitions []FieldDefinition,
) ([]Item, error) {
	batchResolver, supportsBatch := s.sourceResolver.(BatchSourceResolver)

	sourceRefs := make([]ResourceRef, 0, len(listItems))
	if supportsBatch {
		for _, item := range listItems {
			if !item.IsArchived() && item.Resource != nil {
				sourceRefs = append(sourceRefs, *item.Resource)
			}
		}
	}

	var sources []ResolvedSource

	if len(sourceRefs) > 0 {
		var err error

		sources, err = batchResolver.ResolveSources(ctx, owner, sourceRefs)
		if err != nil {
			return nil, err
		}

		if len(sources) != len(sourceRefs) {
			return nil, fmt.Errorf("résolutions de sources incomplètes")
		}
	}

	resolvedItems := make([]Item, 0, len(listItems))
	batchSourceIndex := 0

	for _, item := range listItems {
		if item.IsArchived() {
			continue
		}

		if supportsBatch && item.Resource != nil {
			source := sources[batchSourceIndex]
			batchSourceIndex++

			resolved, include, err := s.applyDashboardSource(item, definitions, source)
			if err != nil {
				return nil, err
			}

			if include {
				resolvedItems = append(resolvedItems, resolved)
			}

			continue
		}

		resolved, include, err := s.resolveDashboardItem(ctx, item, definitions)
		if err != nil {
			return nil, err
		}

		if include {
			resolvedItems = append(resolvedItems, resolved)
		}
	}

	return resolvedItems, nil
}

const systemListPrefix = "system:"

// resolveAccessibleList retrouve une liste par son identifiant. Les listes
// métier ont perdu leur préfixe « system: » lors du passage aux identifiants
// canoniques ; un tableau de bord enregistré avant ce renommage pointe encore
// vers l'ancien identifiant. L'alias est accepté dans les deux sens, mais
// l'identifiant exact reste prioritaire.
func resolveAccessibleList(accessible map[string]OrganizationList, id string) (OrganizationList, bool) {
	if list, ok := accessible[id]; ok {
		return list, true
	}

	if alias, ok := strings.CutPrefix(id, systemListPrefix); ok {
		list, found := accessible[alias]

		return list, found
	}

	list, found := accessible[systemListPrefix+id]

	return list, found
}

func (s *Service) resolveDashboardItem(
	ctx context.Context,
	item Item,
	definitions []FieldDefinition,
) (Item, bool, error) {
	if item.Resource == nil || s.sourceResolver == nil {
		return item, true, nil
	}

	source, err := s.sourceResolver.ResolveSource(ctx, item.OwnerID, *item.Resource)
	if err != nil {
		return Item{}, false, err
	}

	return s.applyDashboardSource(item, definitions, source)
}

func (s *Service) applyDashboardSource(
	item Item,
	definitions []FieldDefinition,
	source ResolvedSource,
) (Item, bool, error) {
	item.Source = &source
	if !source.Available || source.Archived {
		return item, false, nil
	}

	if source.Title != "" {
		item.Title = source.Title
	}

	if source.Status != "" {
		item.Status = source.Status
	}

	if source.Amount != nil {
		if item.Fields == nil {
			item.Fields = map[string]CustomValue{}
		}

		for _, definition := range definitions {
			if definition.Type == FieldAmount && definition.Name == "amountCents" {
				item.Fields[definition.ID] = CustomValue{Type: FieldAmount, Amount: source.Amount}
			}
		}
	}

	if source.Date != nil {
		item.DueAt = source.Date
	}

	return item, true, nil
}

func evaluateWidget(widget DashboardWidget, items []Item, finished int) (WidgetValue, error) {
	out := WidgetValue{ID: widget.ID, Title: widget.Title, Kind: widget.Kind}

	switch widget.Kind {
	case WidgetCount:
		out.Count = len(items)
	case WidgetSum, WidgetAverage:
		return evaluateNumericWidget(widget, items)
	case WidgetDistribution:
		out.ByValue = distributionWidget(widget, items)
	case WidgetProgress:
		out.Count, out.Progress = progressWidget(len(items), finished)
	case WidgetDeadline:
		out.DueAt = deadlineWidget(items)
	}

	return out, nil
}

//nolint:nestif // Keep exact amount aggregation and numeric aggregation distinct.
func evaluateNumericWidget(widget DashboardWidget, items []Item) (WidgetValue, error) {
	out := WidgetValue{ID: widget.ID, Title: widget.Title, Kind: widget.Kind}

	amountResult := widget.Formula != nil && widget.Formula.ResultType == FormulaAmount

	var amountTotal int64

	for _, item := range items {
		value, amount, ok, err := numericItemValue(item, widget.Field, widget.Formula)
		if err != nil {
			return WidgetValue{}, err
		}

		if ok {
			if itemField, exists := item.Fields[widget.Field]; exists && itemField.Type == FieldAmount {
				amountResult = true
			}

			if amountResult {
				if amount > 0 && amountTotal > math.MaxInt64-amount ||
					amount < 0 && amountTotal < math.MinInt64-amount {
					return WidgetValue{}, fmt.Errorf("%w: débordement du total monétaire", domain.ErrInvalid)
				}

				amountTotal += amount
			} else {
				out.Value += value
			}

			out.Count++
		}
	}

	if widget.Kind == WidgetAverage && out.Count > 0 {
		if amountResult {
			amountTotal /= int64(out.Count)
		} else {
			out.Value /= float64(out.Count)
		}
	}

	if amountResult {
		amount := strconv.FormatInt(amountTotal, 10)
		out.Amount = &amount
	}

	if math.IsInf(out.Value, 0) || math.IsNaN(out.Value) {
		return WidgetValue{}, fmt.Errorf("%w: résultat de widget invalide", domain.ErrInvalid)
	}

	return out, nil
}

func distributionWidget(widget DashboardWidget, items []Item) map[string]int {
	result := make(map[string]int)

	for _, item := range items {
		if field, exists := item.Fields[widget.Field]; exists &&
			(field.Type == FieldMultiSelect || field.Type == FieldTags) {
			for _, option := range field.Options {
				result[option]++
			}

			continue
		}

		if value, ok := itemField(item, widget.Field); ok {
			result[value]++
		}
	}

	return result
}

// countFinished counts the items of a list that are completed or whose status
// ends the work. A linked source tells the group of its own status.
func countFinished(items []Item, statuses []ListStatus) int {
	finished := 0

	for _, item := range items {
		if item.CompletedAt != nil || IsFinalStatus(statuses, item.Status) ||
			item.Source != nil && item.Source.StatusGroup.IsFinal() {
			finished++
		}
	}

	return finished
}

func progressWidget(count, completed int) (int, int) {
	if count == 0 {
		return 0, 0
	}

	return count, int(math.Round(float64(completed) * 100 / float64(count)))
}

func deadlineWidget(items []Item) *time.Time {
	var dueAt *time.Time
	for _, item := range items {
		if item.DueAt != nil && item.CompletedAt == nil &&
			(dueAt == nil || item.DueAt.Before(*dueAt)) {
			due := item.DueAt.UTC()
			dueAt = &due
		}
	}

	return dueAt
}

//nolint:gocognit,nestif // Handles typed number and exact-cent formula inputs in one boundary.
func numericItemValue(item Item, field string, formula *Formula) (float64, int64, bool, error) {
	if formula != nil {
		if formula.ResultType == FormulaAmount {
			values := make(map[string]int64, len(item.Fields))
			for id, value := range item.Fields {
				if value.Type == FieldAmount && value.Amount != nil {
					values[id] = *value.Amount
				}
			}

			value, err := EvaluateAmountFormula(formula.Expression, values)
			if err != nil {
				return 0, 0, false, fmt.Errorf("%w: calcul de formule monétaire impossible: %w", domain.ErrInvalid, err)
			}

			return 0, value, true, nil
		}

		values := make(map[string]float64, len(item.Fields))
		for id, value := range item.Fields {
			switch value.Type {
			case FieldNumber:
				if value.Number != nil {
					values[id] = *value.Number
				}
			case FieldAmount:
				if value.Amount != nil {
					values[id] = float64(*value.Amount)
				}
			}
		}

		values[itemOrderField] = float64(item.Order)

		value, err := EvaluateFormula(formula.Expression, values)

		return value, 0, err == nil, err
	}

	value, exists := item.Fields[field]
	if !exists {
		return 0, 0, false, nil
	}

	switch value.Type {
	case FieldAmount:
		if value.Amount != nil {
			return 0, *value.Amount, true, nil
		}
	case FieldNumber:
		if value.Number != nil {
			return *value.Number, 0, true, nil
		}
	}

	return 0, 0, false, nil
}

func itemField(item Item, field string) (string, bool) {
	switch field {
	case itemStatusField:
		return item.Status, item.Status != ""
	case "type":
		return item.Type, item.Type != ""
	case "owner":
		return item.Owner, item.Owner != ""
	default:
		value, exists := item.Fields[field]
		if !exists {
			return "", false
		}

		switch value.Type {
		case FieldText:
			return value.Text, value.Text != ""
		case FieldSelect:
			return value.Option, value.Option != ""
		case FieldCheckbox:
			if value.Checkbox != nil {
				return fmt.Sprint(*value.Checkbox), true
			}
		case FieldNumber:
			if value.Number != nil {
				return strconv.FormatFloat(*value.Number, 'f', -1, 64), true
			}
		case FieldAmount:
			if value.Amount != nil {
				return strconv.FormatInt(*value.Amount, 10), true
			}
		}
	}

	return "", false
}
