package mongo

import (
	"go.girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type ProductivityRepository struct {
	db                                                         *Database
	views, lists, organizationLists, items, fields, dashboards *mongo.Collection
	itemComments                                               *mongo.Collection
	itemLinks                                                  *mongo.Collection
	itemLinkGraphLocks                                         *mongo.Collection
	spaces, folders                                            *mongo.Collection
	itemTemplates, taskTypes                                   *mongo.Collection
	workflows                                                  *mongo.Collection
	syncJournal                                                *SyncJournal
}

func NewProductivityRepository(db *Database) *ProductivityRepository {
	return &ProductivityRepository{
		db:                db,
		views:             db.DB.Collection("saved_views"),
		lists:             db.DB.Collection("follow_up_lists"),
		organizationLists: db.DB.Collection("organization_lists"),
		items:             db.DB.Collection("organization_items"),
		fields: db.DB.Collection(
			"organization_field_definitions",
		),
		dashboards:         db.DB.Collection("productivity_dashboards"),
		itemComments:       db.DB.Collection("organization_item_comments"),
		itemLinks:          db.DB.Collection("organization_item_links"),
		itemLinkGraphLocks: db.DB.Collection("organization_item_link_graph_locks"),
		spaces: db.DB.Collection(
			organizationSpacesCollection,
		),
		folders:       db.DB.Collection(organizationFoldersCollection),
		itemTemplates: db.DB.Collection("organization_item_templates"),
		taskTypes:     db.DB.Collection("organization_task_types"),
		workflows:     db.DB.Collection("workflows"),
		syncJournal:   NewSyncJournal(db),
	}
}

var (
	_ productivity.ItemCommentRepository                 = (*ProductivityRepository)(nil)
	_ productivity.ItemLinkRepository                    = (*ProductivityRepository)(nil)
	_ productivity.ItemLinkCycleWriteRepository          = (*ProductivityRepository)(nil)
	_ productivity.OrganizationRepository                = (*ProductivityRepository)(nil)
	_ productivity.ListDefaultsRepository                = (*ProductivityRepository)(nil)
	_ productivity.StatusAgeItemRepository               = (*ProductivityRepository)(nil)
	_ productivity.RelationChoiceItemRepository          = (*ProductivityRepository)(nil)
	_ productivity.OrganizationItemIdempotencyRepository = (*ProductivityRepository)(nil)
	_ productivity.ItemPublicIDRepository                = (*ProductivityRepository)(nil)
	_ productivity.TaskTypeRetirementRepository          = (*ProductivityRepository)(nil)
	_ productivity.DashboardRepository                   = (*ProductivityRepository)(nil)
	_ productivity.SavedViewRepository                   = (*ProductivityRepository)(nil)
	_ productivity.StandardViewRepository                = (*ProductivityRepository)(nil)
	_ productivity.FollowUpListRepository                = (*ProductivityRepository)(nil)
)
