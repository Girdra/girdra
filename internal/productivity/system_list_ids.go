package productivity

import "strings"

const (
	canonicalPurchaseListID    = "achats"
	canonicalQuoteListID       = "devis"
	canonicalPaymentListID     = "paiements"
	canonicalBudgetListID      = "budgets"
	canonicalPatrimonyListID   = "patrimoine"
	canonicalMaintenanceListID = "entretien"
	canonicalReferentielListID = "referentiel"
)

// SystemListAlias keeps stable system-field IDs available after a system list
// is renamed to its canonical public ID.
type SystemListAlias struct {
	SystemID    string
	CanonicalID string
}

var canonicalSystemListAliases = []SystemListAlias{
	{SystemID: "system:" + canonicalPurchaseListID, CanonicalID: canonicalPurchaseListID},
	{SystemID: "system:" + canonicalQuoteListID, CanonicalID: canonicalQuoteListID},
	{SystemID: "system:" + canonicalPaymentListID, CanonicalID: canonicalPaymentListID},
	{SystemID: "system:" + canonicalBudgetListID, CanonicalID: canonicalBudgetListID},
	{SystemID: "system:" + canonicalPatrimonyListID, CanonicalID: canonicalPatrimonyListID},
	{SystemID: "system:" + canonicalMaintenanceListID, CanonicalID: canonicalMaintenanceListID},
	{SystemID: "system:" + canonicalReferentielListID, CanonicalID: canonicalReferentielListID},
}

// CanonicalSystemListAliases returns the system-to-canonical list renames used
// by migrations. Return a copy so callers cannot mutate the shared mapping.
func CanonicalSystemListAliases() []SystemListAlias {
	return append([]SystemListAlias(nil), canonicalSystemListAliases...)
}

// SystemFieldNamespace returns the stable field-ID prefix for a system list,
// whether the list is still addressed by its system ID or its canonical ID.
func SystemFieldNamespace(listID string) (string, bool) {
	if strings.HasPrefix(listID, "system:") {
		return listID, true
	}

	for _, alias := range canonicalSystemListAliases {
		if alias.CanonicalID == listID {
			return alias.SystemID, true
		}
	}

	return "", false
}
