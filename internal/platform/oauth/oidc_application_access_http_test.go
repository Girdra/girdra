package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/oidcclient"
	"go.girdra.dev/girdra/internal/oidcprovider"
	"go.girdra.dev/girdra/internal/securityaudit"
)

type oidcApplicationAccessRegistry struct {
	client oidcclient.Client
}

func (r oidcApplicationAccessRegistry) Create(context.Context, oidcclient.Client) error {
	return nil
}

func (r oidcApplicationAccessRegistry) List(context.Context) ([]oidcclient.Client, error) {
	return []oidcclient.Client{r.client}, nil
}

func (r oidcApplicationAccessRegistry) Get(_ context.Context, key string) (oidcclient.Client, error) {
	if key != r.client.Key {
		return oidcclient.Client{}, oidcclient.ErrNotFound
	}

	return r.client, nil
}

func (r oidcApplicationAccessRegistry) Save(
	context.Context,
	oidcclient.Client,
	uint64,
) (oidcclient.Client, error) {
	return oidcclient.Client{}, nil
}

func TestOIDCAuthorizeGETShowsAccessDenialWithoutIssuingCode(t *testing.T) {
	gin.SetMode(gin.TestMode)

	client := oidcclient.Client{
		ID: "app:chores", Key: "chores", Name: "Chores",
		RedirectURIs: []string{"https://chores.example/callback"},
	}
	registry := oidcApplicationAccessRegistry{client: client}
	repository := newOIDCHTTPRepository()
	provider := oidcprovider.NewService(
		repository, registry,
		oidcHTTPIdentities{identity: oidcprovider.Identity{
			Subject: "member-01", Email: "member@example.test", Role: actor.RoleMember,
		}},
		nil,
	)
	handler := &Handler{
		oidcProvider:  provider,
		applications:  oidcclient.NewService(registry),
		runtime:       oidcTestRuntime(t),
		securityAudit: securityaudit.NewService(&oauthAuditRepository{}),
	}

	digest := sha256.Sum256([]byte("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~"))
	query := url.Values{
		"response_type":         {"code"},
		"client_id":             {client.ID},
		"redirect_uri":          {client.RedirectURIs[0]},
		"state":                 {"state-123"},
		"nonce":                 {"nonce-123"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(digest[:])},
		"code_challenge_method": {"S256"},
		"scope":                 {"openid"},
	}
	person := actor.Actor{Email: "member@example.test", Name: "Member", MemberID: "member-01", Role: actor.RoleMember}
	request := httptest.NewRequest("GET", "/oauth/oidc/authorize?"+query.Encode(), nil)
	request = request.WithContext(actor.With(request.Context(), person))
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = request

	handler.oidcAuthorizeGET(context)

	if recorder.Code != 200 || recorder.Header().Get("Location") != "" ||
		recorder.Header().Get("Cache-Control") != "no-store" ||
		!strings.Contains(recorder.Body.String(), "does not have access to Chores") {
		t.Fatalf("unauthorized authorize response = status %d, headers %v, body %s",
			recorder.Code, recorder.Header(), recorder.Body.String())
	}

	if len(repository.codes) != 0 {
		t.Fatalf("authorization denial issued a code: %#v", repository.codes)
	}
}
