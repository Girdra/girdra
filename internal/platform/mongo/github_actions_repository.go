package mongo

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.girdra.dev/girdra/internal/github"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	githubActionRunsCollection      = "github_action_runs"
	githubActionJobsCollection      = "github_action_jobs"
	githubActionWorkflowsCollection = "github_action_workflows"
	githubCheckRunsCollection       = "github_check_runs"
)

// GitHubActionsRepository stores the Actions read model fed by webhooks and
// the reconciliation. Every write is conditional so an older delivery, or a
// reconciliation that read GitHub before a webhook, never moves data back.
type GitHubActionsRepository struct {
	runs      *mongo.Collection
	jobs      *mongo.Collection
	workflows *mongo.Collection
	checks    *mongo.Collection
}

func NewGitHubActionsRepository(db *Database) *GitHubActionsRepository {
	return &GitHubActionsRepository{
		runs:      db.DB.Collection(githubActionRunsCollection),
		jobs:      db.DB.Collection(githubActionJobsCollection),
		workflows: db.DB.Collection(githubActionWorkflowsCollection),
		checks:    db.DB.Collection(githubCheckRunsCollection),
	}
}

func githubRepositoryKey(repository string) string {
	return strings.ToLower(strings.TrimSpace(repository))
}

type githubActionRunDocument struct {
	OwnerID       string    `bson:"owner_id"`
	ID            int64     `bson:"id"`
	RepositoryKey string    `bson:"repository_key"`
	Repository    string    `bson:"repository"`
	WorkflowID    int64     `bson:"workflow_id"`
	Name          string    `bson:"name"`
	RunNumber     int       `bson:"run_number"`
	Attempt       int       `bson:"attempt"`
	Event         string    `bson:"event"`
	Branch        string    `bson:"branch"`
	Status        string    `bson:"status"`
	Conclusion    string    `bson:"conclusion"`
	URL           string    `bson:"url"`
	Actor         string    `bson:"actor"`
	HeadSHA       string    `bson:"head_sha"`
	CreatedAt     time.Time `bson:"created_at"`
	UpdatedAt     time.Time `bson:"updated_at"`
	StartedAt     time.Time `bson:"started_at"`
	SavedAt       time.Time `bson:"saved_at"`
}

func (d githubActionRunDocument) domain() github.ActionRun {
	return github.ActionRun{
		ID: d.ID, WorkflowID: d.WorkflowID, Repository: d.Repository, Name: d.Name,
		RunNumber: d.RunNumber, Attempt: d.Attempt, Event: d.Event, Branch: d.Branch,
		Status: d.Status, Conclusion: d.Conclusion, URL: d.URL, Actor: d.Actor,
		CreatedAt: d.CreatedAt.UTC(), UpdatedAt: d.UpdatedAt.UTC(), HeadSHA: d.HeadSHA,
		StartedAt: d.StartedAt.UTC(),
	}
}

type githubActionStepDocument struct {
	Name   string `bson:"name"`
	Status string `bson:"status"`
}

type githubActionJobDocument struct {
	OwnerID       string                     `bson:"owner_id"`
	ID            int64                      `bson:"id"`
	RunID         int64                      `bson:"run_id"`
	RunAttempt    int                        `bson:"run_attempt"`
	RepositoryKey string                     `bson:"repository_key"`
	Repository    string                     `bson:"repository"`
	Name          string                     `bson:"name"`
	Status        string                     `bson:"status"`
	StatusRank    int                        `bson:"status_rank"`
	Conclusion    string                     `bson:"conclusion"`
	URL           string                     `bson:"url"`
	Steps         []githubActionStepDocument `bson:"steps"`
	StartedAt     time.Time                  `bson:"started_at"`
	CompletedAt   time.Time                  `bson:"completed_at"`
	SavedAt       time.Time                  `bson:"saved_at"`
}

func (d githubActionJobDocument) domain() github.ActionJob {
	job := github.ActionJob{
		ID: d.ID, RunID: d.RunID, RunAttempt: d.RunAttempt, Repository: d.Repository,
		Name: d.Name, Status: d.Status, Conclusion: d.Conclusion, URL: d.URL,
		StartedAt: d.StartedAt.UTC(), CompletedAt: d.CompletedAt.UTC(),
	}
	for _, step := range d.Steps {
		job.Steps = append(job.Steps, github.RunStep{Name: step.Name, Status: step.Status})
	}

	return job
}

type githubActionWorkflowDocument struct {
	ID             int64    `bson:"id"`
	Name           string   `bson:"name"`
	Path           string   `bson:"path"`
	State          string   `bson:"state"`
	URL            string   `bson:"url"`
	Schedules      []string `bson:"schedules"`
	SchedulesKnown bool     `bson:"schedules_known"`
}

// githubActionWorkflowsDocument holds the whole catalog of one repository: a
// repository without any workflow still records that it was synchronized.
type githubActionWorkflowsDocument struct {
	OwnerID       string                         `bson:"owner_id"`
	RepositoryKey string                         `bson:"repository_key"`
	Repository    string                         `bson:"repository"`
	Workflows     []githubActionWorkflowDocument `bson:"workflows"`
	SyncedAt      time.Time                      `bson:"synced_at"`
}

type githubCheckRunDocument struct {
	OwnerID       string    `bson:"owner_id"`
	ID            int64     `bson:"id"`
	RepositoryKey string    `bson:"repository_key"`
	Repository    string    `bson:"repository"`
	HeadSHA       string    `bson:"head_sha"`
	Name          string    `bson:"name"`
	Status        string    `bson:"status"`
	StatusRank    int       `bson:"status_rank"`
	Conclusion    string    `bson:"conclusion"`
	URL           string    `bson:"url"`
	StartedAt     time.Time `bson:"started_at"`
	CompletedAt   time.Time `bson:"completed_at"`
	SavedAt       time.Time `bson:"saved_at"`
}

func (d githubCheckRunDocument) domain() github.CheckRun {
	return github.CheckRun{
		ID: d.ID, Repository: d.Repository, HeadSHA: d.HeadSHA, Name: d.Name, Status: d.Status,
		Conclusion: d.Conclusion, URL: d.URL, StartedAt: d.StartedAt.UTC(), CompletedAt: d.CompletedAt.UTC(),
	}
}

// conditionalUpsert writes the document when the stored one is not newer. A
// duplicate key means a newer version is already stored: the write is skipped.
func conditionalUpsert(
	ctx context.Context,
	collection *mongo.Collection,
	filter bson.M,
	document any,
) error {
	_, err := collection.ReplaceOne(ctx, filter, document, options.Replace().SetUpsert(true))
	if mongo.IsDuplicateKeyError(err) {
		return nil
	}

	return mapError(err)
}

func validOwnedID(owner string, id int64) error {
	if strings.TrimSpace(owner) == "" || id < 1 {
		return errors.New("GitHub Actions record requires an owner and an id")
	}

	return nil
}

func (r *GitHubActionsRepository) SaveRun(ctx context.Context, owner string, run github.ActionRun) error {
	if err := validOwnedID(owner, run.ID); err != nil {
		return err
	}

	ctx, cancel := withTimeout(ctx)
	defer cancel()

	document := githubActionRunDocument{
		OwnerID: owner, ID: run.ID, RepositoryKey: githubRepositoryKey(run.Repository),
		Repository: run.Repository, WorkflowID: run.WorkflowID, Name: run.Name,
		RunNumber: run.RunNumber, Attempt: run.Attempt, Event: run.Event, Branch: run.Branch,
		Status: run.Status, Conclusion: run.Conclusion, URL: run.URL, Actor: run.Actor,
		HeadSHA: run.HeadSHA, CreatedAt: run.CreatedAt.UTC(), UpdatedAt: run.UpdatedAt.UTC(),
		StartedAt: run.StartedAt.UTC(), SavedAt: time.Now().UTC(),
	}

	return conditionalUpsert(ctx, r.runs, bson.M{
		"owner_id": owner, "id": run.ID, "updated_at": bson.M{"$lte": run.UpdatedAt.UTC()},
	}, document)
}

func (r *GitHubActionsRepository) SaveJob(ctx context.Context, owner string, job github.ActionJob) error {
	if err := validOwnedID(owner, job.ID); err != nil {
		return err
	}

	ctx, cancel := withTimeout(ctx)
	defer cancel()

	rank := github.StatusRank(job.Status)
	document := githubActionJobDocument{
		OwnerID: owner, ID: job.ID, RunID: job.RunID, RunAttempt: job.RunAttempt,
		RepositoryKey: githubRepositoryKey(job.Repository), Repository: job.Repository,
		Name: job.Name, Status: job.Status, StatusRank: rank, Conclusion: job.Conclusion,
		URL: job.URL, Steps: make([]githubActionStepDocument, 0, len(job.Steps)),
		StartedAt: job.StartedAt.UTC(), CompletedAt: job.CompletedAt.UTC(), SavedAt: time.Now().UTC(),
	}

	for _, step := range job.Steps {
		document.Steps = append(document.Steps, githubActionStepDocument{Name: step.Name, Status: step.Status})
	}

	return conditionalUpsert(ctx, r.jobs, bson.M{
		"owner_id": owner, "id": job.ID, "status_rank": bson.M{"$lte": rank},
	}, document)
}

func (r *GitHubActionsRepository) SaveCheckRun(ctx context.Context, owner string, check github.CheckRun) error {
	if err := validOwnedID(owner, check.ID); err != nil {
		return err
	}

	ctx, cancel := withTimeout(ctx)
	defer cancel()

	rank := github.StatusRank(check.Status)
	document := githubCheckRunDocument{
		OwnerID: owner, ID: check.ID, RepositoryKey: githubRepositoryKey(check.Repository),
		Repository: check.Repository, HeadSHA: check.HeadSHA, Name: check.Name, Status: check.Status,
		StatusRank: rank, Conclusion: check.Conclusion, URL: check.URL,
		StartedAt: check.StartedAt.UTC(), CompletedAt: check.CompletedAt.UTC(), SavedAt: time.Now().UTC(),
	}

	return conditionalUpsert(ctx, r.checks, bson.M{
		"owner_id": owner, "id": check.ID, "status_rank": bson.M{"$lte": rank},
	}, document)
}

func (r *GitHubActionsRepository) SaveWorkflows(
	ctx context.Context,
	owner string,
	value github.ActionWorkflows,
) error {
	key := githubRepositoryKey(value.Repository)
	if strings.TrimSpace(owner) == "" || key == "" || value.SyncedAt.IsZero() {
		return errors.New("GitHub workflows require an owner, a repository and a sync date")
	}

	ctx, cancel := withTimeout(ctx)
	defer cancel()

	document := githubActionWorkflowsDocument{
		OwnerID: owner, RepositoryKey: key, Repository: value.Repository,
		Workflows: make([]githubActionWorkflowDocument, 0, len(value.Workflows)),
		SyncedAt:  value.SyncedAt.UTC(),
	}

	for _, workflow := range value.Workflows {
		document.Workflows = append(document.Workflows, githubActionWorkflowDocument{
			ID: workflow.ID, Name: workflow.Name, Path: workflow.Path, State: workflow.State,
			URL: workflow.URL, Schedules: workflow.Schedules, SchedulesKnown: workflow.SchedulesKnown,
		})
	}

	return conditionalUpsert(ctx, r.workflows, bson.M{
		"owner_id": owner, "repository_key": key, "synced_at": bson.M{"$lte": value.SyncedAt.UTC()},
	}, document)
}

func (r *GitHubActionsRepository) ListRuns(
	ctx context.Context,
	owner, repository string,
	workflowID int64,
	limit int,
) ([]github.ActionRun, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	filter := bson.M{"owner_id": owner, "repository_key": githubRepositoryKey(repository)}
	if workflowID > 0 {
		filter["workflow_id"] = workflowID
	}

	cursor, err := r.runs.Find(
		ctx,
		filter,
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "id", Value: -1}}).
			SetLimit(int64(max(limit, 1))),
	)
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	var documents []githubActionRunDocument
	if err := cursor.All(ctx, &documents); err != nil {
		return nil, mapError(err)
	}

	values := make([]github.ActionRun, 0, len(documents))
	for _, document := range documents {
		values = append(values, document.domain())
	}

	return values, nil
}

func (r *GitHubActionsRepository) ListJobs(
	ctx context.Context,
	owner string,
	runID int64,
) ([]github.ActionJob, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	cursor, err := r.jobs.Find(
		ctx,
		bson.M{"owner_id": owner, "run_id": runID},
		options.Find().SetSort(bson.D{{Key: "id", Value: 1}}),
	)
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	var documents []githubActionJobDocument
	if err := cursor.All(ctx, &documents); err != nil {
		return nil, mapError(err)
	}

	values := make([]github.ActionJob, 0, len(documents))
	for _, document := range documents {
		values = append(values, document.domain())
	}

	return values, nil
}

func (r *GitHubActionsRepository) GetWorkflows(
	ctx context.Context,
	owner, repository string,
) (github.ActionWorkflows, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var document githubActionWorkflowsDocument

	err := r.workflows.FindOne(
		ctx,
		bson.M{"owner_id": owner, "repository_key": githubRepositoryKey(repository)},
	).Decode(&document)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return github.ActionWorkflows{Repository: repository}, nil
	}

	if err != nil {
		return github.ActionWorkflows{}, mapError(err)
	}

	value := github.ActionWorkflows{Repository: document.Repository, SyncedAt: document.SyncedAt.UTC()}
	for _, workflow := range document.Workflows {
		value.Workflows = append(value.Workflows, github.ActionWorkflow{
			ID: workflow.ID, Name: workflow.Name, Path: workflow.Path, State: workflow.State,
			URL: workflow.URL, Schedules: workflow.Schedules, SchedulesKnown: workflow.SchedulesKnown,
		})
	}

	return value, nil
}

func (r *GitHubActionsRepository) ListCheckRuns(
	ctx context.Context,
	owner, repository, headSHA string,
) ([]github.CheckRun, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	cursor, err := r.checks.Find(ctx, bson.M{
		"owner_id": owner, "repository_key": githubRepositoryKey(repository), "head_sha": headSHA,
	})
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	var documents []githubCheckRunDocument
	if err := cursor.All(ctx, &documents); err != nil {
		return nil, mapError(err)
	}

	values := make([]github.CheckRun, 0, len(documents))
	for _, document := range documents {
		values = append(values, document.domain())
	}

	return values, nil
}

func githubActionRunIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "id", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "owner_id", Value: 1},
				{Key: "repository_key", Value: 1},
				{Key: "created_at", Value: -1},
			},
		},
		{
			Keys: bson.D{
				{Key: "owner_id", Value: 1},
				{Key: "repository_key", Value: 1},
				{Key: "workflow_id", Value: 1},
				{Key: "created_at", Value: -1},
			},
		},
	}
}

func githubActionJobIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "id", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "run_id", Value: 1}},
		},
	}
}

func githubActionWorkflowIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "repository_key", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
	}
}

func githubCheckRunIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "id", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "owner_id", Value: 1},
				{Key: "repository_key", Value: 1},
				{Key: "head_sha", Value: 1},
			},
		},
	}
}

var _ github.ActionStore = (*GitHubActionsRepository)(nil)
