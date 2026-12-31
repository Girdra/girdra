package productivity

import (
	"math"
	"testing"
)

func TestAggregateViewAmountsUsesVisibleItemsAndGroups(t *testing.T) {
	firstAmount, secondAmount, hiddenAmount := int64(100), int64(201), int64(900)
	archivedAmount := int64(400)
	items := []Item{
		{
			ID:     "one",
			Status: "En cours",
			Fields: map[string]CustomValue{"price": {Type: FieldAmount, Amount: &firstAmount}},
		},
		{
			ID:     "two",
			Status: "En cours",
			Fields: map[string]CustomValue{"price": {Type: FieldAmount, Amount: &secondAmount}},
		},
		{
			ID:     "three",
			Status: "Terminé",
			Fields: map[string]CustomValue{"price": {Type: FieldAmount, Amount: &hiddenAmount}},
		},
		{
			ID:     "archived",
			Status: "En cours",
			Fields: map[string]CustomValue{"price": {Type: FieldAmount, Amount: &archivedAmount}},
		},
	}
	items[3].ArchivedAt = &items[0].CreatedAt

	got, err := AggregateViewAmounts(
		items,
		[]string{"one", "two", "archived"},
		[]string{"field:price"},
		itemStatusField,
	)
	if err != nil {
		t.Fatal(err)
	}

	if total := got.Total["field:price"]; total.SumCents != 301 || total.AverageCents != 150 || total.Count != 2 {
		t.Fatalf("overall amount total = %+v", total)
	}

	if total := got.Groups["En cours"]["field:price"]; total.SumCents != 301 || total.Count != 2 {
		t.Fatalf("group amount total = %+v", total)
	}

	if _, exists := got.Groups["Terminé"]; exists {
		t.Fatalf("filtered item unexpectedly included: %+v", got.Groups)
	}
}

func TestAggregateViewAmountsRejectsOverflowAndInvalidColumns(t *testing.T) {
	maximum, one := int64(math.MaxInt64), int64(1)

	items := []Item{
		{ID: "one", Fields: map[string]CustomValue{"price": {Type: FieldAmount, Amount: &maximum}}},
		{ID: "two", Fields: map[string]CustomValue{"price": {Type: FieldAmount, Amount: &one}}},
	}
	if _, err := AggregateViewAmounts(items, []string{"one", "two"}, []string{"field:price"}, ""); err == nil {
		t.Fatal("expected integer-cent overflow rejection")
	}

	if _, err := AggregateViewAmounts(items, []string{"one"}, []string{"title"}, ""); err == nil {
		t.Fatal("expected non-field column rejection")
	}
}
