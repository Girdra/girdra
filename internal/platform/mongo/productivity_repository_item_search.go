package mongo

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

func (r *ProductivityRepository) SearchItems(
	ctx context.Context,
	owner string,
	query string,
	listID, itemType, status string,
	includeArchived bool,
) ([]productivity.SearchResult, error) {
	if itemType == "resource" {
		return nil, domain.ErrInvalid
	}

	results := make([]productivity.SearchResult, 0, 50)
	resultIDs := make(map[string]struct{}, 50)

	if publicID, isPublicID := normalizeSearchPublicID(query); isPublicID {
		item, lookupErr := r.GetItemByPublicID(ctx, owner, publicID)
		if lookupErr == nil {
			if searchPublicIDItemMatchesFilters(item, listID, itemType, status, includeArchived) {
				results = appendSearchResults(results, resultIDs, []productivity.SearchResult{{
					Item: item, Excerpt: item.PublicID, Highlight: item.PublicID,
				}})
			}
		} else if !errors.Is(lookupErr, domain.ErrNotFound) {
			return nil, lookupErr
		}
	}

	fuzzyQuery := mongoFuzzySearchQuery(query)

	itemSearchQuery := query
	if fuzzyQuery != "" {
		itemSearchQuery = mongoSearchQuery(query)
	}

	fuzzyItems := make([]productivity.SearchResult, 0, 50)

	if len(results) < 50 {
		exactItems, itemFuzzyItems, err := r.searchOrganizationItems(
			ctx, owner, itemSearchQuery, query, listID, itemType, status,
			includeArchived, fuzzyQuery != "", 50-len(results), resultIDs,
		)
		if err != nil {
			return nil, err
		}

		results = appendSearchResults(results, resultIDs, exactItems)
		fuzzyItems = itemFuzzyItems
	}

	if len(results) < 50 {
		exactRelated, searchErr := r.searchRelatedItems(
			ctx, owner, query, query, listID, itemType, status, includeArchived, false,
			50-len(results), resultIDs,
		)
		if searchErr != nil {
			return nil, searchErr
		}

		results = appendSearchResults(results, resultIDs, exactRelated)
	}

	if fuzzyQuery == "" {
		return results, nil
	}

	results = appendSearchResults(results, resultIDs, fuzzyItems)
	if len(results) == 50 {
		return results, nil
	}

	fuzzyRelated, err := r.searchRelatedItems(
		ctx, owner, fuzzyQuery, query, listID, itemType, status, includeArchived, true,
		50-len(results), resultIDs,
	)
	if err != nil {
		return nil, err
	}

	results = appendSearchResults(results, resultIDs, fuzzyRelated)

	return results, nil
}

func searchPublicIDItemMatchesFilters(
	item productivity.Item,
	listID, itemType, status string,
	includeArchived bool,
) bool {
	return (includeArchived || !item.IsArchived()) &&
		(listID == "" || item.ListID == listID) &&
		(itemType == "" || item.Type == itemType) &&
		(status == "" || item.Status == status)
}

func appendSearchResults(
	results []productivity.SearchResult,
	resultIDs map[string]struct{},
	candidates []productivity.SearchResult,
) []productivity.SearchResult {
	for _, result := range candidates {
		if _, exists := resultIDs[result.Item.ID]; exists || len(results) == 50 {
			continue
		}

		results = append(results, result)
		resultIDs[result.Item.ID] = struct{}{}
	}

	return results
}

func normalizeSearchPublicID(query string) (string, bool) {
	match := globalSearchPublicIDPattern.FindStringSubmatch(strings.ToUpper(strings.TrimSpace(query)))
	if match == nil {
		return "", false
	}

	return match[1] + match[3] + "-" + match[2] + match[4], true
}

func (r *ProductivityRepository) searchOrganizationItems(
	ctx context.Context,
	owner, textQuery, originalQuery, listID, itemType, status string,
	includeArchived, allowFuzzy bool,
	limit int,
	excludedIDs map[string]struct{},
) ([]productivity.SearchResult, []productivity.SearchResult, error) {
	filter := bson.M{
		"owner_id": owner,
		"type":     bson.M{"$ne": "resource"},
		"$text":    bson.M{"$search": textQuery, "$language": searchLanguage},
	}
	addOrganizationSearchFilters(filter, listID, itemType, status, includeArchived)

	cursor, err := r.items.Find(
		ctx,
		filter,
		options.Find().
			SetSort(bson.D{{Key: "score", Value: bson.M{"$meta": "textScore"}}}).
			SetBatchSize(100),
	)
	if err != nil {
		return nil, nil, mapError(err)
	}

	defer func() { _ = cursor.Close(ctx) }()

	results := make([]productivity.SearchResult, 0, limit)
	fuzzyResults := make([]productivity.SearchResult, 0, 50)

	for cursor.Next(ctx) {
		var doc organizationItemDTO
		if err = cursor.Decode(&doc); err != nil {
			return nil, nil, mapError(err)
		}

		if _, excluded := excludedIDs[doc.ID]; excluded {
			continue
		}

		item := itemFromDTO(doc)

		excerpt, highlight, distance, matched := matchItemSearchText(item, originalQuery)
		if !matched {
			continue
		}

		result := productivity.SearchResult{
			Item: item, Excerpt: excerpt, Highlight: highlight, Fuzzy: distance > 0,
		}
		if result.Fuzzy {
			if allowFuzzy && len(fuzzyResults) < 50 {
				fuzzyResults = append(fuzzyResults, result)
			}
		} else {
			results = append(results, result)
		}

		if len(results) == limit {
			break
		}
	}

	if err = cursor.Err(); err != nil {
		return nil, nil, mapError(err)
	}

	return results, fuzzyResults, nil
}

func addOrganizationSearchFilters(
	filter bson.M,
	listID, itemType, status string,
	includeArchived bool,
) {
	if listID != "" {
		filter["list_id"] = listID
	}

	if itemType != "" {
		filter["type"] = itemType
	}

	if status != "" {
		filter["status"] = status
	}

	if !includeArchived {
		filter["archived_at"] = nil
	}
}

func (r *ProductivityRepository) searchRelatedItems(
	ctx context.Context,
	owner, textQuery, originalQuery, listID, itemType, status string,
	includeArchived, fuzzyOnly bool,
	limit int,
	excludedIDs map[string]struct{},
) ([]productivity.SearchResult, error) {
	if limit <= 0 {
		return nil, nil
	}

	scope := relatedItemSearchScope{
		owner: owner, listID: listID, itemType: itemType, status: status,
		includeArchived: includeArchived, excludedIDs: excludedIDs,
	}
	hits := make([]relatedItemSearchHit, 0)

	for _, source := range itemSearchSources(r, owner) {
		sourceHits, err := searchRelatedItemContent(
			ctx, r.items, source.collection, source.filter, source.field,
			textQuery, originalQuery, fuzzyOnly, scope,
		)
		if err != nil {
			return nil, err
		}

		hits = append(hits, sourceHits...)
	}

	return r.findRelatedItems(ctx, owner, hits, listID, itemType, status, includeArchived, limit)
}

type itemSearchSource struct {
	collection *mongo.Collection
	filter     bson.M
	field      string
}
type relatedItemSearchScope struct {
	owner           string
	listID          string
	itemType        string
	status          string
	includeArchived bool
	excludedIDs     map[string]struct{}
}

func itemSearchSources(r *ProductivityRepository, owner string) []itemSearchSource {
	return []itemSearchSource{
		{
			collection: r.itemComments,
			filter:     bson.M{"owner_id": owner, "archived_at": nil},
			field:      "body",
		},
		{
			collection: r.db.DB.Collection("attachments"),
			filter:     bson.M{"owner_id": owner, "owner_type": "item", "archived_at": nil},
			field:      "original_filename",
		},
	}
}

func (r *ProductivityRepository) findRelatedItems(
	ctx context.Context,
	owner string,
	hits []relatedItemSearchHit,
	listID, itemType, status string,
	includeArchived bool,
	limit int,
) ([]productivity.SearchResult, error) {
	excerpts := make(map[string]relatedItemSearchHit, len(hits))

	ids := make([]string, 0, len(hits))
	for _, hit := range hits {
		if _, exists := excerpts[hit.ItemID]; exists {
			continue
		}

		excerpts[hit.ItemID] = hit
		ids = append(ids, hit.ItemID)
	}

	if len(ids) == 0 || limit <= 0 {
		return nil, nil
	}

	filter := bson.M{
		"owner_id": owner,
		"id":       bson.M{"$in": ids},
		"type":     bson.M{"$ne": "resource"},
	}
	addOrganizationSearchFilters(filter, listID, itemType, status, includeArchived)

	cursor, err := r.items.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "id", Value: 1}}))
	if err != nil {
		return nil, mapError(err)
	}

	defer func() { _ = cursor.Close(ctx) }()

	var docs []organizationItemDTO
	if err = cursor.All(ctx, &docs); err != nil {
		return nil, mapError(err)
	}

	items := make(map[string]productivity.Item, len(docs))
	for _, doc := range docs {
		item := itemFromDTO(doc)
		items[item.ID] = item
	}

	results := make([]productivity.SearchResult, 0, limit)

	for _, id := range ids {
		item, ok := items[id]
		if !ok {
			continue
		}

		hit := excerpts[id]

		results = append(results, productivity.SearchResult{
			Item: item, Excerpt: hit.Excerpt, Highlight: hit.Highlight, Fuzzy: hit.Fuzzy,
		})
		if len(results) >= limit {
			break
		}
	}

	return results, nil
}

type relatedItemSearchHit struct {
	ItemID    string
	Excerpt   string
	Highlight string
	Fuzzy     bool
}

func searchRelatedItemContent(
	ctx context.Context,
	itemsCollection *mongo.Collection,
	collection *mongo.Collection,
	filter bson.M,
	contentField, textQuery, originalQuery string,
	fuzzyOnly bool,
	scope relatedItemSearchScope,
) ([]relatedItemSearchHit, error) {
	filter["$text"] = bson.M{"$search": textQuery, "$language": searchLanguage}

	cursor, err := collection.Find(
		ctx,
		filter,
		options.Find().
			SetProjection(bson.M{"item_id": 1, contentField: 1}).
			SetSort(bson.D{{Key: "score", Value: bson.M{"$meta": "textScore"}}}).
			SetBatchSize(100),
	)
	if err != nil {
		return nil, mapError(err)
	}

	defer func() { _ = cursor.Close(ctx) }()

	const (
		relatedSearchCandidateBatch = 100
		maxRelatedSearchHits        = 200
	)

	hits := make([]relatedItemSearchHit, 0, 50)
	checkedItemIDs := make(map[string]struct{})
	pending := make([]relatedItemSearchHit, 0, relatedSearchCandidateBatch)

	for cursor.Next(ctx) {
		var document bson.M
		if err = cursor.Decode(&document); err != nil {
			return nil, mapError(err)
		}

		hit, ok := makeRelatedItemSearchHit(document, contentField, originalQuery, fuzzyOnly)
		if !ok {
			continue
		}

		if _, excluded := scope.excludedIDs[hit.ItemID]; excluded {
			continue
		}

		if _, checked := checkedItemIDs[hit.ItemID]; checked {
			continue
		}

		checkedItemIDs[hit.ItemID] = struct{}{}

		pending = append(pending, hit)
		if len(pending) == relatedSearchCandidateBatch {
			valid, validationErr := eligibleRelatedItemSearchHits(
				ctx, itemsCollection, scope, pending, maxRelatedSearchHits-len(hits),
			)
			if validationErr != nil {
				return nil, validationErr
			}

			hits = append(hits, valid...)
			pending = pending[:0]
		}

		if len(hits) == maxRelatedSearchHits {
			break
		}
	}

	if err = cursor.Err(); err != nil {
		return nil, mapError(err)
	}

	if len(pending) > 0 && len(hits) < maxRelatedSearchHits {
		valid, validationErr := eligibleRelatedItemSearchHits(
			ctx, itemsCollection, scope, pending, maxRelatedSearchHits-len(hits),
		)
		if validationErr != nil {
			return nil, validationErr
		}

		hits = append(hits, valid...)
	}

	return hits, nil
}

func eligibleRelatedItemSearchHits(
	ctx context.Context,
	itemsCollection *mongo.Collection,
	scope relatedItemSearchScope,
	candidates []relatedItemSearchHit,
	limit int,
) ([]relatedItemSearchHit, error) {
	if len(candidates) == 0 || limit <= 0 {
		return nil, nil
	}

	ids := make([]string, 0, len(candidates))
	for _, hit := range candidates {
		ids = append(ids, hit.ItemID)
	}

	filter := bson.M{
		"owner_id": scope.owner,
		"id":       bson.M{"$in": ids},
		"type":     bson.M{"$ne": "resource"},
	}
	addOrganizationSearchFilters(filter, scope.listID, scope.itemType, scope.status, scope.includeArchived)

	cursor, err := itemsCollection.Find(
		ctx, filter, options.Find().SetProjection(bson.M{"id": 1}),
	)
	if err != nil {
		return nil, mapError(err)
	}

	defer func() { _ = cursor.Close(ctx) }()

	var matchingItems []struct {
		ID string `bson:"id"`
	}
	if err = cursor.All(ctx, &matchingItems); err != nil {
		return nil, mapError(err)
	}

	matchingIDs := make(map[string]struct{}, len(matchingItems))
	for _, item := range matchingItems {
		matchingIDs[item.ID] = struct{}{}
	}

	valid := make([]relatedItemSearchHit, 0, limit)

	for _, hit := range candidates {
		if _, matches := matchingIDs[hit.ItemID]; !matches {
			continue
		}

		valid = append(valid, hit)
		if len(valid) == limit {
			break
		}
	}

	return valid, nil
}

func makeRelatedItemSearchHit(
	document bson.M,
	contentField, query string,
	fuzzyOnly bool,
) (relatedItemSearchHit, bool) {
	itemID, _ := document["item_id"].(string)

	excerpt, _ := document[contentField].(string)
	if itemID == "" || excerpt == "" {
		return relatedItemSearchHit{}, false
	}

	highlight, distance, matched := matchSearchText(excerpt, query)
	if !matched || (fuzzyOnly && distance == 0) || (!fuzzyOnly && distance > 0) {
		return relatedItemSearchHit{}, false
	}

	return relatedItemSearchHit{
		ItemID: itemID, Excerpt: excerpt, Highlight: highlight, Fuzzy: distance > 0,
	}, true
}

func matchItemSearchText(item productivity.Item, query string) (string, string, int, bool) {
	texts := []string{item.Title, item.Description}
	for _, value := range item.Fields {
		texts = append(texts, value.Text, value.Option)
		texts = append(texts, value.Options...)
	}

	return bestSearchExcerpt(texts, query)
}

func bestSearchExcerpt(texts []string, query string) (string, string, int, bool) {
	bestExcerpt, bestHighlight, bestDistance := "", "", 2

	for _, text := range texts {
		highlight, distance, matched := matchSearchText(text, query)
		if matched && distance < bestDistance {
			bestExcerpt, bestHighlight, bestDistance = text, highlight, distance
		}
	}

	if bestDistance <= 1 {
		return bestExcerpt, bestHighlight, bestDistance, true
	}

	return "", "", 2, false
}

func splitSearchWords(value string) []string {
	return strings.FieldsFunc(value, func(char rune) bool {
		return !unicode.IsLetter(char) && !unicode.IsNumber(char)
	})
}

func oneEditDistance(left, right []rune) int {
	switch {
	case len(left) == len(right):
		return sameLengthEditDistance(left, right)
	case len(left)+1 == len(right):
		return oneInsertionDistance(left, right)
	case len(right)+1 == len(left):
		return oneInsertionDistance(right, left)
	default:
		return 2
	}
}

func sameLengthEditDistance(left, right []rune) int {
	first, second := -1, -1

	for index := range left {
		if left[index] == right[index] {
			continue
		}

		if first < 0 {
			first = index

			continue
		}

		if second < 0 {
			second = index

			continue
		}

		return 2
	}

	switch {
	case first < 0:
		return 0
	case second == first+1 && left[first] == right[second] && left[second] == right[first]:
		return 1
	case second < 0:
		return 1
	default:
		return 2
	}
}

func oneInsertionDistance(shorter, longer []rune) int {
	shortIndex, longIndex := 0, 0
	skipped := false

	for shortIndex < len(shorter) && longIndex < len(longer) {
		if shorter[shortIndex] == longer[longIndex] {
			shortIndex++
			longIndex++

			continue
		}

		if skipped {
			return 2
		}

		skipped = true
		longIndex++
	}

	return 1
}

type searchVariantBuilder struct {
	values []string
	seen   map[string]struct{}
}

func newSearchVariantBuilder() *searchVariantBuilder {
	return &searchVariantBuilder{
		values: make([]string, 0, maxSearchTerms),
		seen:   make(map[string]struct{}, maxSearchTerms),
	}
}

func deleteSearchRune(word []rune, position int) []rune {
	result := make([]rune, 0, len(word)-1)
	result = append(result, word[:position]...)

	return append(result, word[position+1:]...)
}

func insertSearchRune(word []rune, position int, value rune) []rune {
	result := make([]rune, 0, len(word)+1)
	result = append(result, word[:position]...)
	result = append(result, value)

	return append(result, word[position:]...)
}

func replaceSearchRune(word []rune, position int, value rune) []rune {
	result := append([]rune{}, word...)
	result[position] = value

	return result
}

func swapSearchRunes(word []rune, position int) []rune {
	result := append([]rune{}, word...)
	result[position], result[position+1] = result[position+1], result[position]

	return result
}

func mongoSearchQuery(query string) string {
	tokens := splitSearchWords(query)

	variants := newSearchVariantBuilder()
	for _, token := range tokens {
		variants.add(token)
	}

	if len(tokens) <= 3 {
		for _, token := range tokens {
			runes := []rune(foldSearchText(token))
			if len(runes) >= 4 && len(runes) <= 12 && !variants.addOneEditVariants(runes) {
				break
			}
		}
	}

	return strings.Join(variants.values, " ")
}

func mongoFuzzySearchQuery(query string) string {
	tokens := splitSearchWords(query)
	if len(tokens) > 3 {
		return ""
	}

	variants := newSearchVariantBuilder()
	// Exact terms were already queried; excluding them avoids rescanning wildcard-index
	// matches from metadata fields that the content validator intentionally ignores.
	for _, token := range tokens {
		variants.seen[foldSearchText(token)] = struct{}{}
	}

	for _, token := range tokens {
		runes := []rune(foldSearchText(token))
		if len(runes) >= 4 && len(runes) <= 12 && !variants.addOneEditVariants(runes) {
			break
		}
	}

	return strings.Join(variants.values, " ")
}

func foldSearchText(value string) string {
	var folded strings.Builder

	for _, char := range cases.Fold().String(norm.NFD.String(value)) {
		if !unicode.Is(unicode.Mn, char) {
			folded.WriteRune(char)
		}
	}

	return folded.String()
}

func matchSearchText(text, query string) (string, int, bool) {
	queryTerms := splitSearchWords(query)
	textTerms := splitSearchWords(text)
	bestHighlight, worstDistance := "", 0

	for _, queryTerm := range queryTerms {
		foldedQuery := []rune(foldSearchText(queryTerm))
		termHighlight, termDistance := "", 2

		for _, textTerm := range textTerms {
			foldedText := []rune(foldSearchText(textTerm))

			distance := oneEditDistance(foldedQuery, foldedText)
			if distance < termDistance {
				termHighlight, termDistance = textTerm, distance
			}
		}

		if termDistance > 1 {
			return "", 2, false
		}

		if termDistance > worstDistance || bestHighlight == "" {
			bestHighlight, worstDistance = termHighlight, termDistance
		}
	}

	if len(queryTerms) > 0 {
		return bestHighlight, worstDistance, true
	}

	return "", 2, false
}

const maxSearchTerms = 2048

func (builder *searchVariantBuilder) add(value string) bool {
	if value == "" {
		return true
	}

	if _, exists := builder.seen[value]; exists {
		return true
	}

	if len(builder.values) >= maxSearchTerms {
		return false
	}

	builder.seen[value] = struct{}{}
	builder.values = append(builder.values, value)

	return len(builder.values) < maxSearchTerms
}

func (builder *searchVariantBuilder) addOneEditVariants(word []rune) bool {
	return builder.addDeletionAndSwapVariants(word) &&
		builder.addInsertionVariants(word) &&
		builder.addSubstitutionVariants(word)
}

func (builder *searchVariantBuilder) addDeletionAndSwapVariants(word []rune) bool {
	for position := range word {
		if !builder.add(string(deleteSearchRune(word, position))) {
			return false
		}

		if position+1 < len(word) && !builder.add(string(swapSearchRunes(word, position))) {
			return false
		}
	}

	return true
}

func (builder *searchVariantBuilder) addInsertionVariants(word []rune) bool {
	for position := 0; position <= len(word); position++ {
		for _, letter := range "abcdefghijklmnopqrstuvwxyz" {
			if !builder.add(string(insertSearchRune(word, position, letter))) {
				return false
			}
		}
	}

	return true
}

func (builder *searchVariantBuilder) addSubstitutionVariants(word []rune) bool {
	for position, current := range word {
		for _, letter := range "abcdefghijklmnopqrstuvwxyz" {
			if current != letter && !builder.add(string(replaceSearchRune(word, position, letter))) {
				return false
			}
		}
	}

	return true
}

// The hyphen is optional with the default prefixes only: with any other one,
// "COVID19" could be a word.
var globalSearchPublicIDPattern = regexp.MustCompile(
	`^(?:(` + productivity.DefaultItemPrefix + `|` + productivity.LegacyItemPrefix + `)-?([1-9][0-9]*)` +
		`|([A-Z][A-Z0-9]{1,9})-([1-9][0-9]*))$`,
)
