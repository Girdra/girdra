package auth

import (
	"errors"
	"net/http"

	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/setup"
	"github.com/gin-gonic/gin"
)

const (
	setupClosedMessage    = "Girdra is already set up."
	setupWrongCodeMessage = "This setup code is not the one in the API log."
)

// SetSetup enables the installation of an empty instance.
func (m *Manager) SetSetup(service *setup.Service) { m.setup = service }

func (m *Manager) registerSetup(router *gin.Engine) {
	group := router.Group("/api/setup")
	group.GET("", m.setupStatus)
	group.POST("", m.completeSetup)
}

func (m *Manager) setupStatus(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"required": m.setup != nil && m.setup.Required()})
}

type setupInput struct {
	Code          string `json:"code"`
	Email         string `json:"email"`
	Password      string `json:"password"`
	PublicAddress string `json:"publicAddress"`
	SampleData    bool   `json:"sampleData"`
}

// completeSetup is public: the setup code is the only protection, so every
// attempt counts until the code is right.
func (m *Manager) completeSetup(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	if m.setup == nil || !m.setup.Required() {
		abortDetail(c, http.StatusGone, setupClosedMessage)

		return
	}

	address := clientNetwork(c, m.runtime().production)
	if !takeAttempt(c, m.limits.setup, address) {
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, passwordBodyLimit)

	var input setupInput
	if !bindJSON(c, &input) {
		return
	}

	err := m.setup.Complete(c.Request.Context(), setup.Request(input))
	if !errors.Is(err, setup.ErrWrongCode) {
		m.limits.setup.Refund(address)
	}

	switch {
	case err == nil:
		c.Status(http.StatusNoContent)
	case errors.Is(err, setup.ErrWrongCode):
		abortDetail(c, http.StatusForbidden, setupWrongCodeMessage)
	case errors.Is(err, setup.ErrClosed):
		abortDetail(c, http.StatusGone, setupClosedMessage)
	case errors.Is(err, domain.ErrInvalid):
		abortDetail(c, http.StatusUnprocessableEntity, domain.UserMessage(err))
	default:
		serverError(c, err)
	}
}
