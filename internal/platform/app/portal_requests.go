package app

import (
	"context"

	"go.girdra.dev/girdra/internal/notification"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/platform/turnstile"
	"go.girdra.dev/girdra/internal/portal"
	"go.girdra.dev/girdra/internal/productivity"
)

const requestTitleParam = "title"

// portalRequestNotifier tells the owner, in the Inbox, that a visitor sent a request.
type portalRequestNotifier struct {
	inbox   *notification.Service
	catalog *productivity.OrganizationService
}

func (n portalRequestNotifier) RequestReceived(ctx context.Context, owner string, request portal.Request) {
	workspace := "default"
	if list, err := n.catalog.GetList(ctx, owner, request.ListID); err == nil && list.SpaceID != "" {
		workspace = list.SpaceID
	}

	// A failure to notify never fails the request.
	_, _ = n.inbox.NotifyInboxEvent(ctx, notification.InboxEvent{
		SourceEventID: "portal-request/" + request.ID, UserID: owner, Type: "portal.request",
		WorkspaceID: workspace, ItemID: request.ItemID, Code: "portal_request",
		Params: map[string]string{"visitor": request.VisitorLogin, requestTitleParam: request.Title},
		Route:  "/settings",
	})
}

// ConfigurePortalRequests lets visitors send requests to the published lists.
func ConfigurePortalRequests(
	service *portal.Service,
	requests portal.RequestRepository,
	engagement portal.EngagementStore,
	organization *productivity.OrganizationService,
	views *productivity.Service,
	inbox *notification.Service,
	cfg config.Config,
) {
	service.EnableRequests(requests, organization, portalRequestNotifier{inbox: inbox, catalog: organization})
	service.EnableComments(organization)
	service.EnableEngagement(engagement)
	service.EnableViews(views)

	if cfg.PortalTurnstileSiteKey != "" && cfg.PortalTurnstileSecretKey != "" {
		service.EnableCaptcha(turnstile.New(cfg.PortalTurnstileSecretKey))
	}

	organization.SetPortalIntakeGuard(service)
}
