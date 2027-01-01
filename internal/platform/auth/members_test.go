package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/settings"
)

type fakeDirectory struct {
	members map[string]actor.Actor
}

func (d *fakeDirectory) Admit(_ context.Context, _, email, _, _ string) (actor.Actor, error) {
	return d.Lookup(context.Background(), "", email)
}

func (d *fakeDirectory) Lookup(_ context.Context, _, email string) (actor.Actor, error) {
	value, ok := d.members[email]
	if !ok {
		return actor.Actor{}, actor.ErrNotInvited
	}

	return value, nil
}

func (d *fakeDirectory) RecordOwner(context.Context, string, string, string) error { return nil }

func TestMembersAuthenticateOnlyWhileInvited(t *testing.T) {
	gin.SetMode(gin.TestMode)

	manager := testManager(t, settings.RuntimeSettings{
		GoogleClientID:     "client",
		GoogleClientSecret: "secret",
		GoogleRedirectURL:  "https://girdra.example/api/auth/callback",
		AllowedGoogleEmail: "owner@example.com",
		SessionSecret:      "a secret long enough for secure session cookies",
		AppDomain:          "girdra.example",
	})
	directory := &fakeDirectory{members: map[string]actor.Actor{
		"camille@example.com": {Email: "camille@example.com", MemberID: "m1", Role: actor.RoleReader},
	}}
	manager.SetMemberDirectory(directory)

	router := gin.New()
	router.GET("/session", manager.currentSession)
	router.GET("/api/v1/me", manager.Middleware(), func(c *gin.Context) {
		person, _ := actor.From(c.Request.Context())
		c.JSON(http.StatusOK, gin.H{"role": person.Role, "email": person.Email})
	})

	token, _, err := manager.accessToken("camille@example.com", "Camille", "https://pic", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}

	call := func(path string) (int, map[string]any) {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("Authorization", "Bearer "+token)

		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)

		var body map[string]any

		_ = json.Unmarshal(response.Body.Bytes(), &body)

		return response.Code, body
	}

	status, body := call("/api/v1/me")
	if status != http.StatusOK || body["role"] != "reader" || body["email"] != "camille@example.com" {
		t.Fatalf("member request = %d %v", status, body)
	}

	status, body = call("/session")
	if status != http.StatusOK || body["authenticated"] != true || body["role"] != "reader" ||
		body["memberId"] != "m1" || body["picture"] != "https://pic" {
		t.Fatalf("member session = %d %v", status, body)
	}

	delete(directory.members, "camille@example.com")

	if status, _ = call("/api/v1/me"); status != http.StatusUnauthorized {
		t.Fatalf("revoked member request = %d, want 401", status)
	}

	if status, body = call("/session"); body["authenticated"] != false {
		t.Fatalf("revoked member session = %d %v", status, body)
	}
}

func TestOwnerIsAnActorWithFullAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)

	manager := testManager(t, settings.RuntimeSettings{
		GoogleClientID:     "client",
		GoogleClientSecret: "secret",
		GoogleRedirectURL:  "https://girdra.example/api/auth/callback",
		AllowedGoogleEmail: "owner@example.com",
		SessionSecret:      "a secret long enough for secure session cookies",
		AppDomain:          "girdra.example",
	})

	router := gin.New()
	router.GET("/api/v1/me", manager.Middleware(), func(c *gin.Context) {
		person, _ := actor.From(c.Request.Context())
		c.JSON(http.StatusOK, gin.H{"role": person.Role})
	})

	token, _, err := manager.accessToken("owner@example.com", "Owner", "", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	request.Header.Set("Authorization", "Bearer "+token)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK || response.Body.String() != `{"role":"owner"}` {
		t.Fatalf("owner = %d %s", response.Code, response.Body.String())
	}

	stranger, _, err := manager.accessToken("stranger@example.com", "", "", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}

	request = httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	request.Header.Set("Authorization", "Bearer "+stranger)

	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("stranger without directory = %d, want 401", response.Code)
	}
}
