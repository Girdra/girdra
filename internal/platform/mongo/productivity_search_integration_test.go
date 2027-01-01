package mongo

// French search corpus is intentional: it verifies accent folding, stemming, excerpts, and field indexing.

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// This French search corpus covers accent folding, stems, excerpts, and indexed descriptions.
func TestProductivitySearchMongoIndexesItemsAndAppliesOwnerAndStatusFilters(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	repo := NewProductivityRepository(db)
	insertSearchJournalLists(t, ctx, db,
		[2]string{"owner-search", "list-a"},
		[2]string{"owner-search", "list-b"},
		[2]string{"other-owner", "list-a"},
	)

	now := time.Now().UTC()
	for _, item := range []productivity.Item{
		{
			ID: "item-search-1", OwnerID: "owner-search", ListID: "list-a", Type: "task",
			Title: "Acheter du pain", Description: "Pour le petit déjeuner", Status: "À faire",
			Fields:  map[string]productivity.CustomValue{"note": {Type: productivity.FieldText, Text: "boulangerie près du marché"}},
			Version: 1, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: "item-search-2", OwnerID: "owner-search", ListID: "list-b", Type: "note",
			Title: "Pain archivé", Description: "", Status: "Terminé", Version: 1,
			Archive: domain.Archive{ArchivedAt: &now}, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: "item-search-private", OwnerID: "other-owner", ListID: "list-a", Type: "task",
			Title: "Acheter du pain", Status: "À faire", Version: 1, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: "item-search-comment", OwnerID: "owner-search", ListID: "list-a", Type: "task",
			Title: "Organiser une réunion", Description: "Préparer l'ordre du jour", Status: "À faire",
			Version: 1, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: "item-search-attachment", OwnerID: "owner-search", ListID: "list-a", Type: "task",
			Title: "Préparer le budget", Status: "À faire", Version: 1, CreatedAt: now, UpdatedAt: now,
		},
	} {
		if err := repo.CreateItem(ctx, item); err != nil {
			t.Fatalf("create item %s: %v", item.ID, err)
		}
	}

	if _, err := db.DB.Collection("organization_item_comments").InsertOne(ctx, bson.M{
		"id": "comment-search", "owner_id": "owner-search", "item_id": "item-search-comment",
		"body": "Compte rendu préparé", "version": 1, "created_at": now, "updated_at": now,
	}); err != nil {
		t.Fatalf("create searchable comment: %v", err)
	}

	if _, err := db.DB.Collection("organization_item_comments").InsertOne(ctx, bson.M{
		"id": "comment-search-partial", "owner_id": "owner-search",
		"item_id": "item-search-comment", "body": "Compte sans résumé",
		"version": 1, "created_at": now, "updated_at": now,
	}); err != nil {
		t.Fatalf("create partial-token comment: %v", err)
	}

	if _, err := db.DB.Collection("attachments").InsertOne(ctx, bson.M{
		"id": "attachment-search", "owner_id": "owner-search", "owner_type": "item",
		"item_id": "item-search-attachment", "original_filename": "budget-prévisionnel.pdf",
		"created_at": now, "updated_at": now,
	}); err != nil {
		t.Fatalf("create searchable attachment: %v", err)
	}

	results, err := repo.SearchItems(ctx, "owner-search", "pain", "list-a", "task", "À faire", false)
	if err != nil {
		t.Fatalf("search French text: %v", err)
	}

	if len(results) != 1 || results[0].Item.ID != "item-search-1" {
		t.Fatalf("filtered search results = %+v", results)
	}

	if results[0].Excerpt == "" {
		t.Fatal("search result must include an excerpt")
	}

	fieldResults, err := repo.SearchItems(ctx, "owner-search", "boulangerie", "", "", "", false)
	if err != nil || len(fieldResults) != 1 || fieldResults[0].Excerpt != "boulangerie près du marché" {
		t.Fatalf("search custom field = %+v, %v", fieldResults, err)
	}

	fieldTypoResults, err := repo.SearchItems(ctx, "owner-search", "boulangeri", "", "", "", false)
	if err != nil || len(fieldTypoResults) != 1 ||
		fieldTypoResults[0].Highlight != "boulangerie" || !fieldTypoResults[0].Fuzzy {
		t.Fatalf("search one omitted vowel in custom field = %+v, %v", fieldTypoResults, err)
	}

	accentResults, err := repo.SearchItems(ctx, "owner-search", "marche", "", "", "", false)
	if err != nil || len(accentResults) != 1 || accentResults[0].Highlight != "marché" {
		t.Fatalf("search diacritic-insensitive custom field = %+v, %v", accentResults, err)
	}

	commentResults, err := repo.SearchItems(ctx, "owner-search", "compte rendu", "", "", "", false)
	if err != nil || len(commentResults) != 1 || commentResults[0].Item.ID != "item-search-comment" ||
		commentResults[0].Excerpt != "Compte rendu préparé" {
		t.Fatalf("search comment = %+v, %v", commentResults, err)
	}

	typoResults, err := repo.SearchItems(ctx, "owner-search", "comtpe", "", "", "", false)
	if err != nil || len(typoResults) != 1 ||
		typoResults[0].Item.ID != "item-search-comment" ||
		typoResults[0].Highlight != "Compte" || !typoResults[0].Fuzzy {
		t.Fatalf("search typo in comment = %+v, %v", typoResults, err)
	}

	missingConsonantResults, err := repo.SearchItems(ctx, "owner-search", "comte", "", "", "", false)
	if err != nil || len(missingConsonantResults) != 1 ||
		missingConsonantResults[0].Item.ID != "item-search-comment" ||
		missingConsonantResults[0].Highlight != "Compte" || !missingConsonantResults[0].Fuzzy {
		t.Fatalf("search missing consonant in comment = %+v, %v", missingConsonantResults, err)
	}

	attachmentResults, err := repo.SearchItems(ctx, "owner-search", "prévisionnel", "", "", "", false)
	if err != nil || len(attachmentResults) != 1 || attachmentResults[0].Item.ID != "item-search-attachment" ||
		attachmentResults[0].Excerpt != "budget-prévisionnel.pdf" {
		t.Fatalf("search attachment name = %+v, %v", attachmentResults, err)
	}

	archived, err := repo.SearchItems(ctx, "owner-search", "pain", "", "", "", true)
	if err != nil {
		t.Fatalf("search including archived items: %v", err)
	}

	if len(archived) != 2 {
		t.Fatalf("include archived search returned %d items, want 2", len(archived))
	}

	if _, err = repo.SearchItems(ctx, "owner-search", "pain", "", "resource", "", false); !errors.Is(
		err, domain.ErrInvalid,
	) {
		t.Fatalf("search internal resource type error = %v, want invalid", err)
	}
}

func TestProductivitySearchKeepsExactResultForQueryLongerThanThreeWords(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	repo := NewProductivityRepository(db)
	insertSearchJournalLists(t, ctx, db, [2]string{"search-long-query-owner", "search-long-query-list"})

	now := time.Now().UTC()

	item := productivity.Item{
		ID: "search-long-query-item", OwnerID: "search-long-query-owner",
		ListID: "search-long-query-list", Type: "task", Title: "Réviser le dossier",
		Status: "À faire", Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateItem(ctx, item); err != nil {
		t.Fatalf("create item for long search query: %v", err)
	}

	if _, err := db.DB.Collection("organization_item_comments").InsertOne(ctx, bson.M{
		"id": "search-long-query-comment", "owner_id": item.OwnerID, "item_id": item.ID,
		"body":    "Compte rendu préparé avec succès vendredi matin",
		"version": 1, "created_at": now, "updated_at": now,
	}); err != nil {
		t.Fatalf("create matching comment for long search query: %v", err)
	}

	const query = "compte rendu préparé avec succès vendredi matin"

	results, err := repo.SearchItems(ctx, item.OwnerID, query, "", "", "", false)
	if err != nil || len(results) != 1 || results[0].Item.ID != item.ID ||
		results[0].Excerpt != "Compte rendu préparé avec succès vendredi matin" ||
		results[0].Fuzzy {
		t.Fatalf("exact long-query results = %+v, %v", results, err)
	}
}

func TestProductivitySearchFindsPublicIDAcrossCaseAndHyphenVariantsWithinOwner(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	repo := NewProductivityRepository(db)
	now := time.Now().UTC()
	archivedAt := now
	items := []productivity.Item{
		{
			ID: "search-public-id-item", OwnerID: "search-public-id-owner", PublicID: "HS-394",
			ListID: "search-public-id-list", Type: "task", Title: "Réviser le dossier",
			Status: "À faire", Version: 1, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: "search-public-id-archived", OwnerID: "search-public-id-owner", PublicID: "HS-395",
			ListID: "search-public-id-list", Type: "task", Title: "Dossier archivé",
			Status: "Terminé", Version: 1, Archive: domain.Archive{ArchivedAt: &archivedAt},
			CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: "search-public-id-private", OwnerID: "other-public-id-owner", PublicID: "HS-396",
			ListID: "search-public-id-list", Type: "task", Title: "Privé",
			Status: "À faire", Version: 1, CreatedAt: now, UpdatedAt: now,
		},
	}

	documents := make([]any, 0, len(items))
	for _, item := range items {
		documents = append(documents, itemDTO(item))
	}

	if _, err := db.DB.Collection("organization_items").InsertMany(ctx, documents); err != nil {
		t.Fatalf("insert searchable public-ID items: %v", err)
	}

	for _, query := range []string{"HS-394", "hs-394", "hs394"} {
		results, err := repo.SearchItems(
			ctx, "search-public-id-owner", query, "search-public-id-list", "task", "À faire", false,
		)
		if err != nil || len(results) != 1 || results[0].Item.ID != "search-public-id-item" ||
			results[0].Excerpt != "HS-394" || results[0].Highlight != "HS-394" || results[0].Fuzzy {
			t.Fatalf("public-ID query %q = %+v, %v", query, results, err)
		}
	}

	wrongList, err := repo.SearchItems(
		ctx, "search-public-id-owner", "hs394", "another-list", "", "", false,
	)
	if err != nil || len(wrongList) != 0 {
		t.Fatalf("public-ID search ignored list scope: %+v, %v", wrongList, err)
	}

	privateItem, err := repo.SearchItems(ctx, "search-public-id-owner", "HS-396", "", "", "", false)
	if err != nil || len(privateItem) != 0 {
		t.Fatalf("public-ID search escaped owner scope: %+v, %v", privateItem, err)
	}

	archivedByDefault, err := repo.SearchItems(
		ctx, "search-public-id-owner", "HS-395", "", "", "", false,
	)
	if err != nil || len(archivedByDefault) != 0 {
		t.Fatalf("public-ID search included archived item by default: %+v, %v", archivedByDefault, err)
	}

	archivedIncluded, err := repo.SearchItems(
		ctx, "search-public-id-owner", "HS-395", "", "", "", true,
	)
	if err != nil || len(archivedIncluded) != 1 || archivedIncluded[0].Item.ID != "search-public-id-archived" {
		t.Fatalf("public-ID search including archived item = %+v, %v", archivedIncluded, err)
	}
}

func TestProductivitySearchPublicIDExactMatchPrecedesTextMatch(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	repo := NewProductivityRepository(db)
	now := time.Now().UTC()
	items := []productivity.Item{
		{
			ID: "search-public-id-exact", OwnerID: "search-public-id-combined-owner",
			PublicID: "HS-501", ListID: "search-public-id-list-a", Type: "task",
			Title: "Item désigné par le PublicID", Status: "À faire",
			Version: 1, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: "search-public-id-text", OwnerID: "search-public-id-combined-owner",
			ListID: "search-public-id-list-a", Type: "task",
			Title: "Référence mentionnée dans un commentaire", Status: "À faire",
			Version: 1, CreatedAt: now, UpdatedAt: now,
		},
	}

	documents := []any{itemDTO(items[0]), itemDTO(items[1])}
	if _, err := db.DB.Collection("organization_items").InsertMany(ctx, documents); err != nil {
		t.Fatalf("insert PublicID and text match items: %v", err)
	}

	if _, err := db.DB.Collection("organization_item_comments").InsertOne(ctx, bson.M{
		"id": "search-public-id-mention", "owner_id": items[0].OwnerID, "item_id": items[1].ID,
		"body":    "Référence HS-501 dans le commentaire",
		"version": 1, "created_at": now, "updated_at": now,
	}); err != nil {
		t.Fatalf("insert text match mentioning the PublicID: %v", err)
	}

	results, err := repo.SearchItems(ctx, items[0].OwnerID, "HS-501", "", "", "", false)
	if err != nil || len(results) != 2 ||
		results[0].Item.ID != items[0].ID || results[0].Excerpt != "HS-501" ||
		results[1].Item.ID != items[1].ID || results[1].Excerpt != "Référence HS-501 dans le commentaire" {
		t.Fatalf("PublicID and text results = %+v, %v", results, err)
	}
}

func TestProductivitySearchPublicIDExactMatchStillFillsFiftyTextResults(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	repo := NewProductivityRepository(db)
	now := time.Now().UTC()

	const (
		owner  = "search-public-id-fill-owner"
		listID = "search-public-id-fill-list"
	)

	documents := make([]any, 0, 51)

	documents = append(documents, itemDTO(productivity.Item{
		ID: "search-public-id-fill-exact", OwnerID: owner, PublicID: "HS-503",
		ListID: listID, Type: "task", Title: "Item exact",
		Status: "À faire", Version: 1, CreatedAt: now, UpdatedAt: now,
	}))
	for i := range 50 {
		documents = append(documents, itemDTO(productivity.Item{
			ID: fmt.Sprintf("search-public-id-fill-text-%03d", i), OwnerID: owner,
			ListID: listID, Type: "task", Title: fmt.Sprintf("Référence HS-503 document %03d", i),
			Status: "À faire", Version: 1, CreatedAt: now, UpdatedAt: now,
		}))
	}

	if _, err := db.DB.Collection("organization_items").InsertMany(ctx, documents); err != nil {
		t.Fatalf("insert PublicID and matching text results: %v", err)
	}

	results, err := repo.SearchItems(ctx, owner, "HS-503", listID, "task", "À faire", false)
	if err != nil || len(results) != 50 || results[0].Item.ID != "search-public-id-fill-exact" {
		t.Fatalf("PublicID and text result page = count %d, results %+v, error %v", len(results), results, err)
	}

	for _, result := range results {
		if result.Fuzzy {
			t.Fatalf("exact PublicID query unexpectedly returned fuzzy item: %+v", result)
		}
	}
}

func TestProductivitySearchContinuesTextSearchWhenPublicIDIsOutsideListFilter(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	repo := NewProductivityRepository(db)
	now := time.Now().UTC()

	items := []productivity.Item{
		{
			ID: "search-public-id-other-list", OwnerID: "search-public-id-filter-owner",
			PublicID: "HS-502", ListID: "other-list", Type: "task",
			Title: "Item exact hors liste", Status: "À faire",
			Version: 1, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: "search-public-id-filtered-text", OwnerID: "search-public-id-filter-owner",
			ListID: "search-public-id-filter-list", Type: "task",
			Title: "Item textuel dans la liste", Status: "À faire",
			Version: 1, CreatedAt: now, UpdatedAt: now,
		},
	}
	if _, err := db.DB.Collection("organization_items").InsertMany(
		ctx, []any{itemDTO(items[0]), itemDTO(items[1])},
	); err != nil {
		t.Fatalf("insert PublicID list-filter items: %v", err)
	}

	if _, err := db.DB.Collection("organization_item_comments").InsertOne(ctx, bson.M{
		"id": "search-public-id-filter-comment", "owner_id": items[0].OwnerID,
		"item_id": items[1].ID, "body": "Référence HS-502 dans cette liste",
		"version": 1, "created_at": now, "updated_at": now,
	}); err != nil {
		t.Fatalf("insert filtered-list text match: %v", err)
	}

	results, err := repo.SearchItems(
		ctx, items[0].OwnerID, "HS-502", "search-public-id-filter-list", "", "", false,
	)
	if err != nil || len(results) != 1 || results[0].Item.ID != items[1].ID ||
		results[0].Excerpt != "Référence HS-502 dans cette liste" {
		t.Fatalf("text results after out-of-list PublicID match = %+v, %v", results, err)
	}
}

func TestProductivitySearchMongoSyntheticLatency(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	const itemCount = 2000

	now := time.Now().UTC()

	documents := make([]any, 0, itemCount)
	for i := range itemCount {
		title := fmt.Sprintf("Tâche de maintenance numéro %04d", i)
		provenance := "chaudière"

		idempotencyKey := fmt.Sprintf("chaudière-interne-%04d", i)
		if i == itemCount-1 {
			title = "Réviser la chaudière"
			provenance = ""
			idempotencyKey = ""
		}

		documents = append(documents, itemDTO(productivity.Item{
			ID: fmt.Sprintf("search-benchmark-%04d", i), OwnerID: "search-benchmark-owner",
			ListID: "search-benchmark-list", Type: "task", Title: title,
			Description: "Planifier une intervention annuelle", Status: "À faire",
			Provenance: provenance, IdempotencyKey: idempotencyKey,
			Version: 1, CreatedAt: now, UpdatedAt: now,
		}))
	}

	if _, err := db.DB.Collection("organization_items").InsertMany(ctx, documents); err != nil {
		t.Fatalf("insert %d synthetic search items: %v", itemCount, err)
	}

	comments := make([]any, 400)
	for i := range comments {
		comments[i] = bson.M{
			"id":       fmt.Sprintf("search-benchmark-comment-%04d", i),
			"owner_id": "search-benchmark-owner",
			"item_id":  fmt.Sprintf("search-benchmark-%04d", i%itemCount),
			"body":     fmt.Sprintf("Note de maintenance numéro %04d", i),
			"version":  1, "created_at": now, "updated_at": now,
		}
	}

	if _, err := db.DB.Collection("organization_item_comments").InsertMany(ctx, comments); err != nil {
		t.Fatalf("insert %d synthetic search comments: %v", len(comments), err)
	}

	attachments := make([]any, 200)
	for i := range attachments {
		attachments[i] = bson.M{
			"id":       fmt.Sprintf("search-benchmark-attachment-%04d", i),
			"owner_id": "search-benchmark-owner", "owner_type": "item",
			"item_id":           fmt.Sprintf("search-benchmark-%04d", i%itemCount),
			"original_filename": fmt.Sprintf("document-maintenance-%04d.pdf", i),
			"created_at":        now, "updated_at": now,
		}
	}

	if _, err := db.DB.Collection("attachments").InsertMany(ctx, attachments); err != nil {
		t.Fatalf("insert %d synthetic search attachments: %v", len(attachments), err)
	}

	repo := NewProductivityRepository(db)

	const iterations = 30

	latencies := make([]time.Duration, 0, iterations)
	for range iterations {
		started := time.Now()
		results, err := repo.SearchItems(
			ctx, "search-benchmark-owner", "chaudière", "search-benchmark-list", "task", "À faire", false,
		)

		latencies = append(latencies, time.Since(started))

		if err != nil {
			t.Fatalf("search synthetic items: %v", err)
		}

		if len(results) != 1 || results[0].Item.ID != "search-benchmark-1999" {
			t.Fatalf("synthetic query results = %+v", results)
		}
	}

	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })

	p95Index := (iterations*95+99)/100 - 1
	t.Logf(
		"SearchItems repository latency on local MongoDB: items=%d comments=%d attachments=%d iterations=%d p50=%s p95=%s",
		itemCount,
		len(comments),
		len(attachments),
		iterations,
		latencies[iterations/2],
		latencies[p95Index],
	)
}

func TestProductivitySearchMongoSkipsUnsearchableWildcardCandidates(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	repo := NewProductivityRepository(db)
	now := time.Now().UTC()

	documents := make([]any, 0, 226)
	for i := range 225 {
		documents = append(documents, itemDTO(productivity.Item{
			ID: fmt.Sprintf("search-wildcard-filler-%04d", i), OwnerID: "search-wildcard-owner",
			ListID: "search-wildcard-list", Type: "task", Title: fmt.Sprintf("Élément divers %04d", i),
			Description: "Texte sans correspondance", Status: "À faire",
			Provenance: "cobalt", IdempotencyKey: fmt.Sprintf("cobalt-filler-%04d", i),
			Version: 1, CreatedAt: now, UpdatedAt: now,
		}))
	}

	documents = append(documents, itemDTO(productivity.Item{
		ID: "search-wildcard-target", OwnerID: "search-wildcard-owner",
		ListID: "search-wildcard-list", Type: "task", Title: "Élément cible",
		Description: "Texte différent",
		Fields: map[string]productivity.CustomValue{
			"note": {Type: productivity.FieldText, Text: "Information cobalt"},
		},
		Status: "À faire", Version: 1, CreatedAt: now, UpdatedAt: now,
	}))
	if _, err := db.DB.Collection("organization_items").InsertMany(ctx, documents); err != nil {
		t.Fatalf("insert wildcard candidate fixture: %v", err)
	}

	results, err := repo.SearchItems(
		ctx, "search-wildcard-owner", "cobalt", "search-wildcard-list", "task", "", false,
	)
	if err != nil || len(results) != 1 || results[0].Item.ID != "search-wildcard-target" {
		t.Fatalf("content search after wildcard metadata candidates = %+v, %v", results, err)
	}
}

func TestProductivitySearchRelatedCandidateCapAppliesListFilterBeforeLimiting(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	repo := NewProductivityRepository(db)
	now := time.Now().UTC()

	const (
		owner           = "search-related-filter-owner"
		requestedList   = "search-related-requested-list"
		otherList       = "search-related-other-list"
		targetCommentID = "search-related-target-comment"
		query           = "compte rendu"
	)

	outsideBody := strings.Repeat("compte rendu ", 8)

	comments := make([]any, 0, 221)
	items := make([]any, 0, 221)

	for i := range 220 {
		itemID := fmt.Sprintf("search-related-outside-item-%03d", i)
		items = append(items, itemDTO(productivity.Item{
			ID: itemID, OwnerID: owner, ListID: otherList, Type: "task",
			Title: fmt.Sprintf("Tâche étrangère %03d", i), Status: "À faire",
			Version: 1, CreatedAt: now, UpdatedAt: now,
		}))
		comments = append(comments, bson.M{
			"id": fmt.Sprintf("search-related-outside-comment-%03d", i), "owner_id": owner,
			"item_id": itemID, "body": outsideBody,
			"version": 1, "created_at": now, "updated_at": now,
		})
	}

	items = append(items, itemDTO(productivity.Item{
		ID: "search-related-target-item", OwnerID: owner, ListID: requestedList,
		Type: "task", Title: "Élément recherché", Status: "À faire",
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}))
	comments = append(comments, bson.M{
		"id": targetCommentID, "owner_id": owner, "item_id": "search-related-target-item",
		"body": "compte rendu final", "version": 1, "created_at": now, "updated_at": now,
	})

	if _, err := db.DB.Collection("organization_items").InsertMany(ctx, items); err != nil {
		t.Fatalf("insert filtered/unfiltered related items: %v", err)
	}

	if _, err := db.DB.Collection("organization_item_comments").InsertMany(ctx, comments); err != nil {
		t.Fatalf("insert filtered/unfiltered related comments: %v", err)
	}

	rawCandidates, err := db.DB.Collection("organization_item_comments").Find(
		ctx,
		bson.M{
			"owner_id": owner,
			"$text":    bson.M{"$search": query, "$language": searchLanguage},
		},
		options.Find().
			SetProjection(bson.M{"id": 1}).
			SetSort(bson.D{
				{Key: "score", Value: bson.M{"$meta": "textScore"}},
				{Key: "id", Value: 1},
			}).
			SetLimit(200),
	)
	if err != nil {
		t.Fatalf("query the first 200 unfiltered related candidates: %v", err)
	}
	defer func() { _ = rawCandidates.Close(ctx) }()

	var rawComments []struct {
		ID string `bson:"id"`
	}
	if err = rawCandidates.All(ctx, &rawComments); err != nil {
		t.Fatalf("read the first 200 unfiltered related candidates: %v", err)
	}

	for _, comment := range rawComments {
		if comment.ID == targetCommentID {
			t.Fatal("fixture must place the eligible comment after 200 out-of-list candidates")
		}
	}

	results, err := repo.SearchItems(ctx, owner, query, requestedList, "task", "À faire", false)
	if err != nil || len(results) != 1 || results[0].Item.ID != "search-related-target-item" ||
		results[0].Excerpt != "compte rendu final" {
		t.Fatalf("eligible related match after out-of-list candidates = %+v, %v", results, err)
	}
}

func TestProductivitySearchExactLinkedMatchPrecedesFiftyFuzzyItems(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	repo := NewProductivityRepository(db)
	now := time.Now().UTC()

	documents := make([]any, 0, 51)
	for i := range 50 {
		documents = append(documents, itemDTO(productivity.Item{
			ID: fmt.Sprintf("search-fuzzy-item-%03d", i), OwnerID: "search-priority-owner",
			ListID: "search-priority-list", Type: "task", Title: "Compte rendu",
			Status: "À faire", Version: 1, CreatedAt: now, UpdatedAt: now,
		}))
	}

	documents = append(documents, itemDTO(productivity.Item{
		ID: "search-exact-linked-target", OwnerID: "search-priority-owner",
		ListID: "search-priority-list", Type: "task", Title: "Rédiger le rapport",
		Status: "À faire", Version: 1, CreatedAt: now, UpdatedAt: now,
	}))
	if _, err := db.DB.Collection("organization_items").InsertMany(ctx, documents); err != nil {
		t.Fatalf("insert fuzzy and exact linked items: %v", err)
	}

	if _, err := db.DB.Collection("organization_item_comments").InsertOne(ctx, bson.M{
		"id": "search-exact-linked-comment", "owner_id": "search-priority-owner",
		"item_id": "search-exact-linked-target", "body": "comtpe rendy",
		"version": 1, "created_at": now, "updated_at": now,
	}); err != nil {
		t.Fatalf("insert exact linked comment: %v", err)
	}

	results, err := repo.SearchItems(
		ctx, "search-priority-owner", "comtpe rendy", "", "", "", false,
	)
	if err != nil {
		t.Fatalf("search exact linked result before fuzzy items: %v", err)
	}

	if len(results) != 50 || results[0].Item.ID != "search-exact-linked-target" ||
		results[0].Fuzzy || results[0].Highlight != "comtpe" {
		t.Fatalf("exact linked result ordering = %+v", results)
	}

	for _, result := range results[1:] {
		if !result.Fuzzy {
			t.Fatalf("result after exact linked match is not approximate: %+v", result)
		}
	}
}

func TestProductivitySearchRelatedValidationContinuesPastTwoHundredPartialTokens(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	repo := NewProductivityRepository(db)
	now := time.Now().UTC()
	partialBody := strings.Join([]string{
		"compte", "compte", "compte", "compte", "compte",
		"compté", "comptes", "compter", "comptant", "compteur",
	}, " ")

	comments := make([]any, 221)
	for i := range 220 {
		comments[i] = bson.M{
			"id": fmt.Sprintf("search-partial-comment-%03d", i), "owner_id": "search-partial-owner",
			"item_id": fmt.Sprintf("search-partial-item-%03d", i),
			"body":    partialBody, "version": 1, "created_at": now, "updated_at": now,
		}
	}

	comments[220] = bson.M{
		"id": "search-full-comment", "owner_id": "search-partial-owner",
		"item_id": "search-full-target", "body": "compte rendu complet",
		"version": 1, "created_at": now, "updated_at": now,
	}
	if _, err := db.DB.Collection("organization_item_comments").InsertMany(ctx, comments); err != nil {
		t.Fatalf("insert partial and complete search comments: %v", err)
	}

	rawCandidates, err := db.DB.Collection("organization_item_comments").Find(
		ctx,
		bson.M{
			"owner_id": "search-partial-owner",
			"$text":    bson.M{"$search": "compte rendu", "$language": searchLanguage},
		},
		options.Find().
			SetProjection(bson.M{"id": 1}).
			SetSort(bson.D{{Key: "score", Value: bson.M{"$meta": "textScore"}}}).
			SetLimit(200),
	)
	if err != nil {
		t.Fatalf("query the bounded raw-candidate window: %v", err)
	}
	defer func() { _ = rawCandidates.Close(ctx) }()

	var rawComments []struct {
		ID string `bson:"id"`
	}
	if err = rawCandidates.All(ctx, &rawComments); err != nil {
		t.Fatalf("read the bounded raw-candidate window: %v", err)
	}

	for _, comment := range rawComments {
		if comment.ID == "search-full-comment" {
			t.Fatal("fixture must place more than 200 partial-token candidates before the full match")
		}
	}

	items := make([]any, 0, len(comments))
	for i := range 220 {
		items = append(items, itemDTO(productivity.Item{
			ID: fmt.Sprintf("search-partial-item-%03d", i), OwnerID: "search-partial-owner",
			ListID: "search-partial-list", Type: "task", Title: fmt.Sprintf("Divers %03d", i),
			Status: "À faire", Version: 1, CreatedAt: now, UpdatedAt: now,
		}))
	}

	items = append(items, itemDTO(productivity.Item{
		ID: "search-full-target", OwnerID: "search-partial-owner",
		ListID: "search-partial-list", Type: "task", Title: "Document de chantier",
		Status: "À faire", Version: 1, CreatedAt: now, UpdatedAt: now,
	}))
	if _, err := db.DB.Collection("organization_items").InsertMany(ctx, items); err != nil {
		t.Fatalf("insert items related to partial/full comments: %v", err)
	}

	results, err := repo.SearchItems(
		ctx, "search-partial-owner", "compte rendu", "search-partial-list", "task", "", false,
	)
	if err != nil || len(results) != 1 || results[0].Item.ID != "search-full-target" ||
		results[0].Excerpt != "compte rendu complet" {
		t.Fatalf("full-token comment after partial candidates = %+v, %v", results, err)
	}
}

// insertSearchJournalLists creates lists attached to a space: CreateItem journals each item created in its list’s space.
func insertSearchJournalLists(t *testing.T, ctx context.Context, db *Database, ownerLists ...[2]string) {
	t.Helper()

	for _, ownerList := range ownerLists {
		if _, err := db.DB.Collection("organization_lists").InsertOne(ctx, bson.M{
			"id": ownerList[1], "owner_id": ownerList[0], "space_id": ownerList[1] + "-space",
		}); err != nil {
			t.Fatalf("insert search list %s/%s: %v", ownerList[0], ownerList[1], err)
		}
	}
}
