package productivity

import (
	"context"
	"fmt"
	"testing"
)

type listBenchmarkResolver struct{ calls int }

func (r *listBenchmarkResolver) ResolveSource(_ context.Context, _ string, ref ResourceRef) (ResolvedSource, error) {
	r.calls++

	return ResolvedSource{Available: true, Title: ref.ID}, nil
}

// BenchmarkListItemsProfile captures service CPU/allocations and resolver call
// counts at representative cardinalities. Mongo wire/query costs must be
// measured separately with the documented integration setup.
func BenchmarkListItemsProfile(b *testing.B) {
	for _, size := range []int{100, 1_000, 25_000} {
		b.Run(fmt.Sprintf("items=%d", size), func(b *testing.B) {
			repo := &organizationMemory{
				lists: map[string]OrganizationList{"list": {ID: "list", OwnerID: "owner"}},
				items: make(map[string]Item, size), fields: map[string]FieldDefinition{},
			}
			for i := range size {
				id := fmt.Sprintf("item-%06d", i)

				item := Item{ID: id, OwnerID: "owner", ListID: "list", Type: "task", Title: id}
				if i%4 == 0 {
					item.Resource = &ResourceRef{Domain: "fixture", ID: id}
				}

				if i%8 == 0 {
					item.Fields = map[string]CustomValue{
						"related": {Relation: &RelationValue{Domain: "fixture", ID: fmt.Sprintf("relation-%d", i)}},
					}
				}

				if i > 0 && i%5 == 0 {
					item.ParentID = fmt.Sprintf("item-%06d", i-1)
				}

				repo.items[id] = item
			}

			resolver := &listBenchmarkResolver{}
			service := NewOrganizationService(repo, organizationTestClock{}, resolver)

			b.ReportAllocs()
			b.ResetTimer()

			for range b.N {
				resolver.calls = 0

				items, err := service.ListItems(context.Background(), "owner", "list", OrganizationFilter{})
				if err != nil || len(items) != size {
					b.Fatalf("ListItems returned %d items, err=%v", len(items), err)
				}
			}

			b.StopTimer()
			b.ReportMetric(float64(resolver.calls)/float64(b.N), "resolve/op")
			b.ReportMetric(float64(size), "items/op")
		})
	}
}

func BenchmarkDashboardMultiListProfile(b *testing.B) {
	for _, total := range []int{100, 1_000, 25_000} {
		b.Run(fmt.Sprintf("items=%d/lists=5", total), func(b *testing.B) {
			const listCount = 5

			repo := &dashboardMemoryRepo{
				dashboards: map[string]Dashboard{
					"dashboard": {
						ID: "dashboard", OwnerID: "owner", ListIDs: make([]string, listCount),
						Widgets: []DashboardWidget{{ID: "count", Title: "Items", Kind: WidgetCount}},
					},
				},
				lists:  make(map[string]OrganizationList, listCount),
				items:  make(map[string][]Item, listCount),
				fields: make(map[string][]FieldDefinition, listCount),
			}
			resolver := &listBenchmarkResolver{}

			for listIndex := range listCount {
				listID := fmt.Sprintf("list-%d", listIndex)
				repo.dashboards["dashboard"].ListIDs[listIndex] = listID
				repo.lists[listID] = OrganizationList{ID: listID, OwnerID: "owner"}

				repo.items[listID] = make([]Item, 0, total/listCount+1)
				for itemIndex := range total / listCount {
					id := fmt.Sprintf("%s-item-%06d", listID, itemIndex)

					item := Item{ID: id, OwnerID: "owner", ListID: listID, Type: "task", Title: id}
					if itemIndex%4 == 0 {
						item.Resource = &ResourceRef{Domain: "fixture", ID: id}
					}

					if itemIndex%8 == 0 {
						item.Fields = map[string]CustomValue{
							"related": {Relation: &RelationValue{Domain: "fixture", ID: id + "-relation"}},
						}
					}

					repo.items[listID] = append(repo.items[listID], item)
				}
			}

			service := &Service{dashboards: repo, organization: repo, sourceResolver: resolver}

			b.ReportAllocs()
			b.ResetTimer()

			for range b.N {
				resolver.calls = 0

				model, err := service.BuildDashboardReadModel(context.Background(), "owner", "dashboard")
				if err != nil || len(model.Widgets) != 1 || model.Widgets[0].Count != total/listCount*listCount {
					b.Fatalf("dashboard count=%v err=%v", model.Widgets, err)
				}
			}

			b.StopTimer()
			b.ReportMetric(float64(resolver.calls)/float64(b.N), "resolve/op")
			b.ReportMetric(float64(listCount), "lists/op")
		})
	}
}
