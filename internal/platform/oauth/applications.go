package oauth

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"girdra.dev/girdra/internal/actor"
	"girdra.dev/girdra/internal/oidcclient"
	"github.com/gin-gonic/gin"
)

type applicationInput struct {
	Key          string   `json:"key"`
	Name         string   `json:"name"`
	RedirectURIs []string `json:"redirectUris"`
	Version      uint64   `json:"version"`
}

type applicationRolesInput struct {
	ApplicationRoles []string          `json:"applicationRoles"`
	RoleMappings     map[string]string `json:"roleMappings"`
	Version          uint64            `json:"version"`
}

type credentialGrantPolicyInput struct {
	MaxTTLSeconds  int64    `json:"maxTtlSeconds"`
	AllowedRPIDs   []string `json:"allowedRpIds"`
	AllowedClaims  []string `json:"allowedClaims"`
	AllowedScopes  []string `json:"allowedScopes"`
	AllowedActions []string `json:"allowedActions"`
	Version        uint64   `json:"version"`
}

func (h *Handler) applicationRoleAccess(c *gin.Context) {
	person, ok := actor.From(c.Request.Context())
	if !ok || !person.IsAdmin() {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{keyDetail: "Accès réservé à un administrateur."})

		return
	}

	snapshot := h.runtime.Current()
	if snapshot == nil || !applicationOrigin(c.GetHeader("Origin"),
		snapshot.State.Settings.GoogleRedirectURL, snapshot.State.Settings.AppDomain) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{keyDetail: "Origine refusée."})

		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
}

func (h *Handler) ownerApplicationAccess(c *gin.Context) {
	person, ok := actor.From(c.Request.Context())
	if !ok || person.Role != actor.RoleOwner {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{keyDetail: "Accès réservé au propriétaire."})

		return
	}

	if c.Request.Method == http.MethodGet {
		return
	}
	// Same-origin browser requests only. A Bearer token remains mandatory;
	// no cross-origin cookie request may mutate the registry in dev mode either.
	snapshot := h.runtime.Current()
	if snapshot == nil || !applicationOrigin(c.GetHeader("Origin"),
		snapshot.State.Settings.GoogleRedirectURL, snapshot.State.Settings.AppDomain) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{keyDetail: "Origine refusée."})

		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
}

func applicationOrigin(origin, callback, domain string) bool {
	candidate, err := url.Parse(origin)
	if err != nil || candidate.Scheme == "" || candidate.Host == "" ||
		candidate.User != nil || candidate.Path != "" || candidate.RawQuery != "" ||
		candidate.Fragment != "" {
		return false
	}

	if candidate.Scheme == "http" && (candidate.Hostname() == "localhost" ||
		candidate.Hostname() == "127.0.0.1" || candidate.Hostname() == "::1") {
		return true
	}

	redirect, err := url.Parse(callback)

	return err == nil && redirect.Scheme == "https" && domain != "" &&
		origin == redirect.Scheme+"://"+domain
}

func applicationError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, oidcclient.ErrInvalid):
		c.JSON(http.StatusBadRequest, gin.H{keyDetail: "Nom, clé ou URI de redirection invalide."})
	case errors.Is(err, oidcclient.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{keyDetail: "Application introuvable."})
	case errors.Is(err, oidcclient.ErrRoleInUse):
		c.JSON(http.StatusConflict, gin.H{keyDetail: "Ce rôle applicatif est encore utilisé."})
	case errors.Is(err, oidcclient.ErrConflict):
		c.JSON(http.StatusConflict, gin.H{keyDetail: "Application déjà enregistrée ou modifiée ailleurs."})
	default:
		c.JSON(http.StatusServiceUnavailable, gin.H{keyDetail: "Gestion des applications indisponible."})
	}
}

func (h *Handler) listApplications(c *gin.Context) {
	clients, err := h.applications.List(c.Request.Context())
	if err != nil {
		applicationError(c, err)

		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"applications": clients})
}

func (h *Handler) auditApplication(c *gin.Context, operation string, fn func() error) error {
	subject, _ := c.Get("user_email")
	email := fmt.Sprint(subject)
	// No request body, redirect URI, OAuth secret, or dynamic key in audit.
	action := "oidc.application." + operation
	if h.securityAudit == nil || h.securityAudit.Record(c.Request.Context(),
		strings.ToLower(email), "user", action, "/api/auth/oidc-apps", "started") != nil {
		return errors.New("audit unavailable")
	}

	err := fn()

	outcome := "success"
	if err != nil {
		outcome = "failure"
	}

	_ = h.securityAudit.Record(c.Request.Context(), email, "user",
		action, "/api/auth/oidc-apps", outcome)

	return err
}

func (h *Handler) createApplication(c *gin.Context) {
	var in applicationInput
	if c.ShouldBindJSON(&in) != nil {
		applicationError(c, oidcclient.ErrInvalid)

		return
	}

	var result oidcclient.Client

	err := h.auditApplication(c, "create", func() (err error) {
		result, err = h.applications.Create(c.Request.Context(), in.Key, in.Name, in.RedirectURIs)

		return err
	})
	if err != nil {
		applicationError(c, err)

		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusCreated, result)
}

func (h *Handler) configureApplicationRoles(c *gin.Context) {
	var in applicationRolesInput
	if c.ShouldBindJSON(&in) != nil {
		applicationError(c, oidcclient.ErrInvalid)

		return
	}

	var result oidcclient.Client

	err := h.auditApplication(c, "roles.configure", func() (err error) {
		result, err = h.applications.ConfigureRoles(
			c.Request.Context(), c.Param("key"),
			in.ApplicationRoles, in.RoleMappings, in.Version,
		)

		return err
	})
	if err != nil {
		applicationError(c, err)

		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, result)
}

func (h *Handler) configureCredentialGrantPolicy(c *gin.Context) {
	var in credentialGrantPolicyInput
	if c.ShouldBindJSON(&in) != nil {
		applicationError(c, oidcclient.ErrInvalid)

		return
	}

	var result oidcclient.Client

	err := h.auditApplication(c, "credential-grant-policy.configure", func() (err error) {
		result, err = h.applications.ConfigureCredentialGrantPolicy(
			c.Request.Context(), c.Param("key"),
			oidcclient.CredentialGrantPolicy{
				MaxTTLSeconds:  in.MaxTTLSeconds,
				AllowedRPIDs:   in.AllowedRPIDs,
				AllowedClaims:  in.AllowedClaims,
				AllowedScopes:  in.AllowedScopes,
				AllowedActions: in.AllowedActions,
			},
			in.Version,
		)

		return err
	})
	if err != nil {
		applicationError(c, err)

		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, result)
}

func (h *Handler) updateApplication(c *gin.Context) {
	var in applicationInput
	if c.ShouldBindJSON(&in) != nil {
		applicationError(c, oidcclient.ErrInvalid)

		return
	}

	var result oidcclient.Client

	err := h.auditApplication(c, "update", func() (err error) {
		result, err = h.applications.Update(c.Request.Context(), c.Param("key"),
			in.Name, in.RedirectURIs, in.Version)

		return err
	})
	if err != nil {
		applicationError(c, err)

		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, result)
}

func (h *Handler) disableApplication(c *gin.Context) {
	var in struct {
		Version uint64 `json:"version"`
	}
	if c.ShouldBindJSON(&in) != nil {
		applicationError(c, oidcclient.ErrInvalid)

		return
	}

	err := h.auditApplication(c, "disable", func() error {
		_, err := h.applications.Disable(c.Request.Context(), c.Param("key"), in.Version)
		if err == nil && h.oidcProvider != nil {
			err = h.oidcProvider.RevokeClientSessions(c.Request.Context(), c.Param("key"))
		}

		return err
	})
	if err != nil {
		applicationError(c, err)

		return
	}

	c.Status(http.StatusNoContent)
}
