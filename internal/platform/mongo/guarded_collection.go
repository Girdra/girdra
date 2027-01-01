package mongo

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"unicode/utf8"

	"go.girdra.dev/girdra/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// maxFilterText bounds one text of a filter: an identifier, an address, a token. Nothing that a repository looks
// for is longer; the texts that are stored (descriptions, settings) only go through updates, which have no limit.
const maxFilterText = 16 << 10

// safeDatabase hands out the collections of the database with the guard below.
type safeDatabase struct{ *mongo.Database }

func (d *safeDatabase) Collection(name string, opts ...options.Lister[options.CollectionOptions]) *safeCollection {
	return &safeCollection{Collection: d.Database.Collection(name, opts...)}
}

// safeCollection checks what a repository hands to the driver, at the only place where it goes through.
//
// The operands of a query are built in the code with typed BSON values (bson.M, bson.D, bson.A) around texts taken
// from requests. A text stays a text for the driver, so it cannot add an operator. This guard makes that a rule that
// is checked instead of assumed: a decoded JSON object (map[string]any) is refused where a value is expected, as is a
// text that cannot be a real identifier (not UTF-8, a NUL character, longer than maxFilterText). A refused query is
// not sent.
type safeCollection struct{ *mongo.Collection }

// guardFilter returns the filter unchanged when it is well formed.
func guardFilter(filter any) (any, error) {
	if err := checkOperand(reflect.ValueOf(filter), true, 0); err != nil {
		return nil, err
	}

	return filter, nil
}

// guardUpdate returns an update, a replacement or a pipeline unchanged when it is well formed. Its texts are data
// (titles, descriptions), so they keep any content and any length.
func guardUpdate(update any) (any, error) {
	if err := checkOperand(reflect.ValueOf(update), false, 0); err != nil {
		return nil, err
	}

	return update, nil
}

const maxOperandDepth = 32

var (
	errOperandDepth  = fmt.Errorf("%w: the query is nested too deeply", domain.ErrInvalid)
	errOperandObject = fmt.Errorf("%w: the query holds an object that was not built by the code", domain.ErrInvalid)
	errOperandText   = fmt.Errorf("%w: the query holds a text that is not valid", domain.ErrInvalid)
)

func checkOperand(value reflect.Value, strict bool, depth int) error {
	if depth > maxOperandDepth {
		return errOperandDepth
	}

	for value.IsValid() && (value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer) {
		if value.IsNil() {
			return nil
		}

		value = value.Elem()
	}

	if !value.IsValid() {
		return nil
	}

	switch value.Kind() {
	case reflect.String:
		if strict {
			return checkText(value.String())
		}
	case reflect.Map:
		return checkMap(value, strict, depth)
	case reflect.Slice, reflect.Array:
		return checkList(value, strict, depth)
	case reflect.Struct:
		return checkPair(value, strict, depth)
	default:
	}

	return nil
}

// checkMap refuses a map that is not a BSON document built by the code: bson.M is what the repositories write,
// while a map[string]any comes from decoding a request.
func checkMap(value reflect.Value, strict bool, depth int) error {
	if value.Type().Key().Kind() != reflect.String || value.Type() == reflect.TypeFor[map[string]any]() {
		return errOperandObject
	}

	for _, key := range value.MapKeys() {
		if strict && checkText(key.String()) != nil {
			return errOperandText
		}

		if err := checkOperand(value.MapIndex(key), strict, depth+1); err != nil {
			return err
		}
	}

	return nil
}

// checkList walks bson.A, bson.D (a list of pairs) and the other slices; bytes are data and are not walked.
func checkList(value reflect.Value, strict bool, depth int) error {
	if value.Type().Elem().Kind() == reflect.Uint8 {
		return nil
	}

	for i := range value.Len() {
		if err := checkOperand(value.Index(i), strict, depth+1); err != nil {
			return err
		}
	}

	return nil
}

// checkPair walks a field of a bson.D: a key and its value. Other structs are values that the driver encodes.
func checkPair(value reflect.Value, strict bool, depth int) error {
	if value.Type() != reflect.TypeFor[bson.E]() {
		return nil
	}

	if strict && checkText(value.Field(0).String()) != nil {
		return errOperandText
	}

	return checkOperand(value.Field(1), strict, depth+1)
}

func checkText(text string) error {
	if len(text) > maxFilterText || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return errOperandText
	}

	return nil
}

func failedResult(err error) *mongo.SingleResult {
	return mongo.NewSingleResultFromDocument(bson.D{}, err, nil)
}

func (c *safeCollection) Find(
	ctx context.Context, filter any, opts ...options.Lister[options.FindOptions],
) (*mongo.Cursor, error) {
	filter, err := guardFilter(filter)
	if err != nil {
		return nil, err
	}

	return c.Collection.Find(ctx, filter, opts...)
}

func (c *safeCollection) FindOne(
	ctx context.Context, filter any, opts ...options.Lister[options.FindOneOptions],
) *mongo.SingleResult {
	filter, err := guardFilter(filter)
	if err != nil {
		return failedResult(err)
	}

	return c.Collection.FindOne(ctx, filter, opts...)
}

func (c *safeCollection) FindOneAndUpdate(
	ctx context.Context, filter, update any, opts ...options.Lister[options.FindOneAndUpdateOptions],
) *mongo.SingleResult {
	filter, err := guardFilter(filter)
	if err != nil {
		return failedResult(err)
	}

	update, err = guardUpdate(update)
	if err != nil {
		return failedResult(err)
	}

	return c.Collection.FindOneAndUpdate(ctx, filter, update, opts...)
}

func (c *safeCollection) FindOneAndDelete(
	ctx context.Context, filter any, opts ...options.Lister[options.FindOneAndDeleteOptions],
) *mongo.SingleResult {
	filter, err := guardFilter(filter)
	if err != nil {
		return failedResult(err)
	}

	return c.Collection.FindOneAndDelete(ctx, filter, opts...)
}

func (c *safeCollection) FindOneAndReplace(
	ctx context.Context, filter, replacement any, opts ...options.Lister[options.FindOneAndReplaceOptions],
) *mongo.SingleResult {
	filter, err := guardFilter(filter)
	if err != nil {
		return failedResult(err)
	}

	replacement, err = guardUpdate(replacement)
	if err != nil {
		return failedResult(err)
	}

	return c.Collection.FindOneAndReplace(ctx, filter, replacement, opts...)
}

func (c *safeCollection) UpdateOne(
	ctx context.Context, filter, update any, opts ...options.Lister[options.UpdateOneOptions],
) (*mongo.UpdateResult, error) {
	filter, err := guardFilter(filter)
	if err != nil {
		return nil, err
	}

	update, err = guardUpdate(update)
	if err != nil {
		return nil, err
	}

	return c.Collection.UpdateOne(ctx, filter, update, opts...)
}

func (c *safeCollection) UpdateMany(
	ctx context.Context, filter, update any, opts ...options.Lister[options.UpdateManyOptions],
) (*mongo.UpdateResult, error) {
	filter, err := guardFilter(filter)
	if err != nil {
		return nil, err
	}

	update, err = guardUpdate(update)
	if err != nil {
		return nil, err
	}

	return c.Collection.UpdateMany(ctx, filter, update, opts...)
}

func (c *safeCollection) ReplaceOne(
	ctx context.Context, filter, replacement any, opts ...options.Lister[options.ReplaceOptions],
) (*mongo.UpdateResult, error) {
	filter, err := guardFilter(filter)
	if err != nil {
		return nil, err
	}

	replacement, err = guardUpdate(replacement)
	if err != nil {
		return nil, err
	}

	return c.Collection.ReplaceOne(ctx, filter, replacement, opts...)
}

func (c *safeCollection) DeleteOne(
	ctx context.Context, filter any, opts ...options.Lister[options.DeleteOneOptions],
) (*mongo.DeleteResult, error) {
	filter, err := guardFilter(filter)
	if err != nil {
		return nil, err
	}

	return c.Collection.DeleteOne(ctx, filter, opts...)
}

func (c *safeCollection) DeleteMany(
	ctx context.Context, filter any, opts ...options.Lister[options.DeleteManyOptions],
) (*mongo.DeleteResult, error) {
	filter, err := guardFilter(filter)
	if err != nil {
		return nil, err
	}

	return c.Collection.DeleteMany(ctx, filter, opts...)
}

func (c *safeCollection) CountDocuments(
	ctx context.Context, filter any, opts ...options.Lister[options.CountOptions],
) (int64, error) {
	filter, err := guardFilter(filter)
	if err != nil {
		return 0, err
	}

	return c.Collection.CountDocuments(ctx, filter, opts...)
}

func (c *safeCollection) Aggregate(
	ctx context.Context, pipeline any, opts ...options.Lister[options.AggregateOptions],
) (*mongo.Cursor, error) {
	pipeline, err := guardFilter(pipeline)
	if err != nil {
		return nil, err
	}

	return c.Collection.Aggregate(ctx, pipeline, opts...)
}
