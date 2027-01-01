package api

import (
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
)

const maxGitHubWebhookBody = 4 << 20

// githubWebhook acknowledges only authenticated, durably recorded deliveries.
// Processing is intentionally separated from the public callback so retries
// cannot execute a Girdra workflow in the HTTP request.
func (h *Handler) githubWebhook(c *gin.Context) {
	if h.githubEvents == nil || h.connectors == nil {
		httpproblem.Abort(c, http.StatusServiceUnavailable, message.GitHubWebhookUnavailable)

		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxGitHubWebhookBody))
	if err != nil {
		httpproblem.Abort(c, http.StatusRequestEntityTooLarge, message.GitHubWebhookTooLarge)

		return
	}

	deliveryID := strings.TrimSpace(c.GetHeader("X-GitHub-Delivery"))

	eventName := strings.TrimSpace(c.GetHeader("X-GitHub-Event"))
	if deliveryID == "" || eventName == "" {
		httpproblem.Abort(c, http.StatusBadRequest, message.GitHubWebhookHeadersMissing)

		return
	}

	installationID, repository, err := github.DecodeWebhookScope(body)
	if err != nil {
		httpproblem.Abort(c, http.StatusBadRequest, message.GitHubWebhookRepositoryMissing)

		return
	}

	candidates, err := h.connectors.FindGitHubCandidates(
		c.Request.Context(),
		installationID,
		repository,
	)
	if err != nil || len(candidates) == 0 {
		httpproblem.Abort(c, http.StatusForbidden, message.GitHubWebhookRepositoryRefused)

		return
	}

	connectionIDs := make([]string, 0, len(candidates))
	ownerID := ""

	for _, candidate := range candidates {
		if github.VerifyWebhookSignature(
			body,
			c.GetHeader("X-Hub-Signature-256"),
			candidate.Secrets["webhookSecret"],
		) == nil {
			connectionIDs = append(connectionIDs, candidate.ID)
			if ownerID == "" {
				ownerID = candidate.OwnerID
			}
		}
	}

	if len(connectionIDs) == 0 {
		httpproblem.Abort(c, http.StatusUnauthorized, message.GitHubWebhookSignatureInvalid)

		return
	}

	event := github.WebhookEvent{
		OwnerID:        ownerID,
		DeliveryID:     deliveryID,
		Event:          eventName,
		InstallationID: installationID,
		Repository:     repository,
		ConnectorIDs:   connectionIDs,
		Payload:        body,
		Status:         github.WebhookPending,
		ReceivedAt:     time.Now().UTC(),
	}
	if saved, err := h.githubEvents.SaveIfAbsent(c.Request.Context(), event); err != nil {
		httpproblem.Abort(c, http.StatusInternalServerError, message.GitHubWebhookNotSaved)

		return
	} else if !saved {
		c.JSON(http.StatusAccepted, gin.H{"accepted": true, "duplicate": true})

		return
	}

	c.JSON(http.StatusAccepted, gin.H{"accepted": true})
}
