package mongo

import (
	"context"
	"errors"

	"go.girdra.dev/girdra/internal/apps"
	"go.girdra.dev/girdra/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const appPreferencesCollection = "app_preferences"

type appPreferencesDTO struct {
	UserID  string                  `bson:"user_id"`
	Version int64                   `bson:"version"`
	Pinned  []string                `bson:"pinned"`
	GitHub  *githubAppPreferenceDTO `bson:"github,omitempty"`
	Home    *homeAppPreferenceDTO   `bson:"home,omitempty"`
}

type homeAppPreferenceDTO struct {
	Widgets []string `bson:"widgets"`
}

// githubAppPreferenceDTO is optional: documents written before it existed
// read as "no filter, no pinned workflow", without migration.
type githubAppPreferenceDTO struct {
	PullRequestFilters githubPullRequestFiltersDTO `bson:"pull_request_filters"`
	PinnedWorkflows    []pinnedWorkflowDTO         `bson:"pinned_workflows"`
}

type githubPullRequestFiltersDTO struct {
	WorkspaceID string `bson:"workspace_id,omitempty"`
	Repository  string `bson:"repository,omitempty"`
	State       string `bson:"state,omitempty"`
	Author      string `bson:"author,omitempty"`
	Review      string `bson:"review,omitempty"`
	Checks      string `bson:"checks,omitempty"`
}

type pinnedWorkflowDTO struct {
	ListID       string `bson:"list_id"`
	Repository   string `bson:"repository"`
	WorkflowID   int64  `bson:"workflow_id"`
	WorkflowName string `bson:"workflow_name,omitempty"`
}

type AppPreferencesRepository struct {
	collection *mongo.Collection
}

func appPreferencesIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{{
		Keys:    bson.D{{Key: "user_id", Value: 1}},
		Options: options.Index().SetUnique(true),
	}}
}

func NewAppPreferencesRepository(db *Database) *AppPreferencesRepository {
	return &AppPreferencesRepository{collection: db.DB.Collection(appPreferencesCollection)}
}

func appPreferencesToDTO(value apps.UserPreferences) appPreferencesDTO {
	pinned := value.Pinned
	if pinned == nil {
		pinned = []string{}
	}

	filters := value.GitHub.PullRequestFilters
	pins := make([]pinnedWorkflowDTO, 0, len(value.GitHub.PinnedWorkflows))

	for _, pin := range value.GitHub.PinnedWorkflows {
		pins = append(pins, pinnedWorkflowDTO{
			ListID: pin.ListID, Repository: pin.Repository, WorkflowID: pin.WorkflowID, WorkflowName: pin.WorkflowName,
		})
	}

	return appPreferencesDTO{
		UserID: value.UserID, Version: value.Version, Pinned: pinned,
		GitHub: &githubAppPreferenceDTO{
			PullRequestFilters: githubPullRequestFiltersDTO{
				WorkspaceID: filters.WorkspaceID, Repository: filters.Repository, State: filters.State,
				Author: filters.Author, Review: filters.Review, Checks: filters.Checks,
			},
			PinnedWorkflows: pins,
		},
		Home: &homeAppPreferenceDTO{Widgets: value.Home.Widgets},
	}
}

func appPreferencesFromDTO(value appPreferencesDTO) apps.UserPreferences {
	pinned := value.Pinned
	if pinned == nil {
		pinned = []string{}
	}

	result := apps.UserPreferences{
		UserID: value.UserID, Version: value.Version, Pinned: pinned,
		GitHub: apps.GitHubPreferences{PinnedWorkflows: []apps.PinnedWorkflow{}},
		Home:   apps.DefaultHomePreferences(),
	}
	if value.GitHub == nil {
		if value.Home != nil {
			result.Home = apps.HomePreferences{Widgets: value.Home.Widgets}
		}

		return result
	}

	filters := value.GitHub.PullRequestFilters
	result.GitHub.PullRequestFilters = apps.GitHubPullRequestFilters{
		WorkspaceID: filters.WorkspaceID, Repository: filters.Repository, State: filters.State,
		Author: filters.Author, Review: filters.Review, Checks: filters.Checks,
	}

	for _, pin := range value.GitHub.PinnedWorkflows {
		result.GitHub.PinnedWorkflows = append(result.GitHub.PinnedWorkflows, apps.PinnedWorkflow{
			ListID: pin.ListID, Repository: pin.Repository, WorkflowID: pin.WorkflowID, WorkflowName: pin.WorkflowName,
		})
	}

	if value.Home != nil {
		result.Home = apps.HomePreferences{Widgets: value.Home.Widgets}
	}

	return result
}

func (r *AppPreferencesRepository) GetPreferences(ctx context.Context, userID string) (apps.UserPreferences, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	value, err := findOrInsertUserDocument(
		ctx, r.collection, userID, appPreferencesToDTO(apps.DefaultPreferences(userID)),
	)
	if err != nil {
		return apps.UserPreferences{}, err
	}

	return appPreferencesFromDTO(value), nil
}

// findOrInsertUserDocument reads the per-user document keyed by user_id,
// inserting defaults on first read (a concurrent insert is tolerated).
func findOrInsertUserDocument[T any](
	ctx context.Context,
	collection *mongo.Collection,
	userID string,
	defaults T,
) (T, error) {
	key := bson.M{"user_id": userID}

	var value T

	err := collection.FindOne(ctx, key).Decode(&value)
	if err == nil {
		return value, nil
	}

	if !errors.Is(err, mongo.ErrNoDocuments) {
		return value, mapError(err)
	}

	if _, err = collection.InsertOne(ctx, defaults); err != nil && !mongo.IsDuplicateKeyError(err) {
		return value, mapError(err)
	}

	if err = collection.FindOne(ctx, key).Decode(&value); err != nil {
		return value, mapError(err)
	}

	return value, nil
}

func (r *AppPreferencesRepository) UpdatePreferences(
	ctx context.Context,
	value apps.UserPreferences,
	expectedVersion int64,
) (apps.UserPreferences, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	if _, err := r.GetPreferences(ctx, value.UserID); err != nil {
		return apps.UserPreferences{}, err
	}

	dto := appPreferencesToDTO(value)
	filter := bson.M{"user_id": value.UserID, "version": expectedVersion}
	update := bson.M{
		"$set": bson.M{"pinned": dto.Pinned, "github": dto.GitHub, "home": dto.Home},
		"$inc": bson.M{"version": 1},
	}

	var updated appPreferencesDTO

	err := r.collection.FindOneAndUpdate(ctx, filter, update, options.FindOneAndUpdate().SetReturnDocument(options.After)).
		Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return apps.UserPreferences{}, domain.ErrConflict
	}

	if err != nil {
		return apps.UserPreferences{}, mapError(err)
	}

	return appPreferencesFromDTO(updated), nil
}
