package api

import (
	"io"
	"net/http"
	"strings"
	"time"

	"girdra.dev/girdra/internal/github"
	"girdra.dev/girdra/internal/platform/httpproblem"
	"github.com/gin-gonic/gin"
)

const maxGitHubWebhookBody = 4 << 20

// githubWebhook acknowledges only authenticated, durably recorded deliveries.
// Processing is intentionally separated from the public callback so retries
// cannot execute a Girdra workflow in the HTTP request.
func (h *Handler) githubWebhook(c *gin.Context) {
	if h.githubEvents == nil || h.connectors == nil {
		httpproblem.Abort(
			c,
			http.StatusServiceUnavailable,
			"Connecteur GitHub indisponible",
			"La persistance des événements GitHub est indisponible.",
		)

		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxGitHubWebhookBody))
	if err != nil {
		httpproblem.Abort(
			c,
			http.StatusRequestEntityTooLarge,
			"Webhook trop volumineux",
			"Le payload GitHub est trop volumineux.",
		)

		return
	}

	deliveryID := strings.TrimSpace(c.GetHeader("X-GitHub-Delivery"))

	eventName := strings.TrimSpace(c.GetHeader("X-GitHub-Event"))
	if deliveryID == "" || eventName == "" {
		httpproblem.Abort(c, http.StatusBadRequest, "Webhook incomplet", "Les en-têtes GitHub sont incomplets.")

		return
	}

	installationID, repository, err := github.DecodeWebhookScope(body)
	if err != nil {
		httpproblem.Abort(
			c,
			http.StatusBadRequest,
			"Webhook incomplet",
			"Le dépôt ou l’installation GitHub est absent.",
		)

		return
	}

	candidates, err := h.connectors.FindGitHubCandidates(
		c.Request.Context(),
		installationID,
		repository,
	)
	if err != nil || len(candidates) == 0 {
		httpproblem.Abort(
			c,
			http.StatusForbidden,
			"Dépôt GitHub non autorisé",
			"Ce dépôt n’est pas autorisé par un connecteur GitHub actif.",
		)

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
		httpproblem.Abort(
			c,
			http.StatusUnauthorized,
			"Signature refusée",
			"La signature du webhook GitHub est invalide.",
		)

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
		httpproblem.Abort(
			c,
			http.StatusInternalServerError,
			"Webhook non enregistré",
			"Le webhook GitHub n’a pas pu être enregistré.",
		)

		return
	} else if !saved {
		c.JSON(http.StatusAccepted, gin.H{"accepted": true, "duplicate": true})

		return
	}

	c.JSON(http.StatusAccepted, gin.H{"accepted": true})
}
