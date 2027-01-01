package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/notification"
	"go.girdra.dev/girdra/internal/platform/auth"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/push"
	"go.girdra.dev/girdra/internal/settings"
	"go.uber.org/zap"
)

type httpNotificationRepository struct {
	mu     sync.Mutex
	values map[string]notification.Notification
}

func (r *httpNotificationRepository) Create(
	_ context.Context,
	value notification.Notification,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.values == nil {
		r.values = map[string]notification.Notification{}
	}

	r.values[value.ID] = value

	return nil
}

func (r *httpNotificationRepository) CreateIfAbsent(
	_ context.Context,
	value notification.Notification,
) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, existing := range r.values {
		if value.SourceEventID != "" && existing.SourceEventID == value.SourceEventID {
			return false, nil
		}
	}

	r.values[value.ID] = value

	return true, nil
}

func (r *httpNotificationRepository) List(
	_ context.Context,
	userID string,
	filter notification.Filter,
) ([]notification.Notification, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	values := make([]notification.Notification, 0)
	for _, value := range r.values {
		if value.UserID != userID ||
			(!filter.IncludeArchived && value.ArchivedAt != nil) ||
			(filter.UnreadOnly && value.ReadAt != nil) {
			continue
		}

		values = append(values, value)
	}

	return values, nil
}

func (r *httpNotificationRepository) MarkRead(
	_ context.Context,
	userID, id string,
	now time.Time,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	value, ok := r.values[id]
	if !ok || value.UserID != userID {
		return domain.ErrNotFound
	}

	value.ReadAt = &now
	r.values[id] = value

	return nil
}

func (r *httpNotificationRepository) MarkAllRead(
	_ context.Context,
	userID string,
	now time.Time,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for id, value := range r.values {
		if value.UserID == userID && value.ReadAt == nil {
			value.ReadAt = &now
			r.values[id] = value
		}
	}

	return nil
}

func (r *httpNotificationRepository) Archive(
	_ context.Context,
	userID, id string,
	now time.Time,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	value, ok := r.values[id]
	if !ok || value.UserID != userID {
		return domain.ErrNotFound
	}

	value.ArchivedAt = &now
	r.values[id] = value

	return nil
}

func (*httpNotificationRepository) Restore(context.Context, string, string) error { return nil }
func (*httpNotificationRepository) Snooze(context.Context, string, string, time.Time) error {
	return nil
}

func (*httpNotificationRepository) SetRead(context.Context, string, string, bool, time.Time) error {
	return nil
}

func (*httpNotificationRepository) GetPreferences(
	_ context.Context,
	userID, workspaceID string,
) (notification.UserPreferences, error) {
	return notification.DefaultPreferences(userID, workspaceID), nil
}

func (*httpNotificationRepository) UpdatePreferences(
	_ context.Context,
	value notification.UserPreferences,
	expected int64,
) (notification.UserPreferences, error) {
	value.Version = expected + 1

	return value, nil
}

type httpPushRepository struct {
	mu     sync.Mutex
	values map[string]push.Subscription
}

func (r *httpPushRepository) Upsert(
	_ context.Context,
	value push.Subscription,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.values == nil {
		r.values = map[string]push.Subscription{}
	}

	for _, current := range r.values {
		if current.UserID == value.UserID && current.Channel == value.Channel &&
			current.Endpoint == value.Endpoint {
			value.ID = current.ID
			value.CreatedAt = current.CreatedAt

			break
		}
	}

	r.values[value.ID] = value

	return nil
}

func (r *httpPushRepository) List(
	_ context.Context,
	userID string,
) ([]push.Subscription, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	values := make([]push.Subscription, 0)
	for _, value := range r.values {
		if value.UserID == userID && value.RevokedAt == nil {
			values = append(values, value)
		}
	}

	return values, nil
}

func (r *httpPushRepository) Revoke(
	_ context.Context,
	userID, id string,
	now time.Time,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	value, ok := r.values[id]
	if !ok || value.UserID != userID {
		return domain.ErrNotFound
	}

	value.RevokedAt = &now
	r.values[id] = value

	return nil
}

type httpPushSender struct {
	calls int
}

func (s *httpPushSender) Send(
	_ context.Context,
	_ push.Subscription,
	_, _, _, _ string,
) error {
	s.calls++

	return nil
}

func TestNotificationAndPushRoutesHTTPWithSimulatedSender(t *testing.T) {
	gin.SetMode(gin.TestMode)

	runtimeRepository := &runtimeRepository{
		value: settings.RuntimeSettings{
			AuthDisabled:  true,
			SessionSecret: "a secret long enough for secure session cookies",
			Version:       1,
		},
	}

	controller := settings.NewController(
		settings.NewService(runtimeRepository, fixedClock{}),
		auth.NewBuilder(config.Config{Environment: "development"}),
		zap.NewNop(),
		"development",
	)
	if err := controller.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}

	notificationRepository := &httpNotificationRepository{}
	pushRepository := &httpPushRepository{}
	sender := &httpPushSender{}
	pushService := push.NewServiceWithSender(
		pushRepository,

		fixedClock{},
		sender,
	)
	notificationService := notification.NewServiceWithPush(
		notificationRepository,

		fixedClock{},
		pushService,
	)
	h := &Handler{
		settings:      controller,
		notifications: notificationService,
		subscriptions: pushService,
	}
	manager := auth.NewManager(controller)

	router := gin.New()
	router.Use(manager.Middleware())
	router.GET("/api/v1/inbox/preferences", func(c *gin.Context) {
		value, err := h.getInboxPreferences(c, &inboxPreferencesInput{WorkspaceID: c.Query("workspaceId")})
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"detail": err.Error()})

			return
		}

		c.JSON(http.StatusOK, value.Body)
	})
	router.PUT("/api/v1/inbox/preferences", func(c *gin.Context) {
		var input inboxPreferencesInput

		input.WorkspaceID = c.Query("workspaceId")
		if err := c.ShouldBindJSON(&input.Body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"detail": err.Error()})

			return
		}

		value, err := h.updateInboxPreferences(c, &input)
		if err != nil {
			c.JSON(http.StatusConflict, gin.H{"detail": err.Error()})

			return
		}

		c.JSON(http.StatusOK, value.Body)
	})
	router.POST("/api/v1/notifications/test", func(c *gin.Context) {
		value, err := h.testNotification(c, &struct{}{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})

			return
		}

		c.JSON(http.StatusOK, value)
	})
	router.POST("/api/v1/notification-subscriptions", func(c *gin.Context) {
		var input subscriptionCreateInput
		if err := c.ShouldBindJSON(&input.Body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"detail": err.Error()})

			return
		}

		value, err := h.createNotificationSubscription(c, &input)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})

			return
		}

		c.JSON(http.StatusOK, value)
	})
	router.GET("/api/v1/notification-subscriptions", func(c *gin.Context) {
		value, err := h.listNotificationSubscriptions(c, &struct{}{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})

			return
		}

		c.JSON(http.StatusOK, value.Body)
	})
	router.POST(
		"/api/v1/notification-subscriptions/:id/revoke",
		func(c *gin.Context) {
			value, err := h.revokeNotificationSubscription(
				c,
				&subscriptionIDInput{ID: c.Param("id")},
			)
			if err != nil {
				c.JSON(
					http.StatusInternalServerError,
					gin.H{"detail": err.Error()},
				)

				return
			}

			c.JSON(http.StatusOK, value)
		},
	)

	subscriptionRequest := `{"channel":"web_push","endpoint":"https://push.example/subscription","keys":{"p256dh":"cHVi","auth":"YXV0YQ"}}`

	response := serveJSON(
		router,
		http.MethodPost,
		"/api/v1/notification-subscriptions",
		subscriptionRequest,
	)
	if response.Code != http.StatusOK {
		t.Fatalf(
			"create subscription status=%d body=%s",
			response.Code,
			response.Body.String(),
		)
	}

	var created subscriptionBody
	decodeJSON(t, response, &created)

	if created.ID == "" {
		t.Fatal("subscription id is empty")
	}

	response = serveJSON(
		router,
		http.MethodPost,
		"/api/v1/notifications/test",
		"{}",
	)
	if response.Code != http.StatusOK {
		t.Fatalf(
			"test notification status=%d body=%s",
			response.Code,
			response.Body.String(),
		)
	}

	if sender.calls != 1 {
		t.Fatalf("simulated push calls=%d, want 1", sender.calls)
	}

	response = serveJSON(router, http.MethodGet, "/api/v1/inbox/preferences?workspaceId=workspace-a", "")
	if response.Code != http.StatusOK {
		t.Fatalf("get Inbox preferences status=%d body=%s", response.Code, response.Body.String())
	}

	var preferences inboxPreferencesBody
	decodeJSON(t, response, &preferences)

	if preferences.Version != 1 || preferences.WorkspaceID != "workspace-a" {
		t.Fatalf("unexpected initial Inbox preferences: %+v", preferences)
	}

	response = serveJSON(
		router,
		http.MethodPut,
		"/api/v1/inbox/preferences?workspaceId=workspace-a",
		`{"version":1,"primaryEvents":["mention"],"sort":"oldest","groupBy":"context","showAll":true,"openMode":"fullscreen"}`,
	)
	if response.Code != http.StatusOK {
		t.Fatalf("update Inbox preferences status=%d body=%s", response.Code, response.Body.String())
	}

	decodeJSON(t, response, &preferences)

	if preferences.Version != 2 || preferences.Sort != "oldest" || !preferences.ShowAll {
		t.Fatalf("unexpected updated Inbox preferences: %+v", preferences)
	}

	response = serveJSON(
		router,
		http.MethodGet,
		"/api/v1/notification-subscriptions",
		"",
	)
	if response.Code != http.StatusOK || response.Body.Len() == 0 {
		t.Fatalf(
			"list subscriptions status=%d body=%s",
			response.Code,
			response.Body.String(),
		)
	}

	response = serveJSON(
		router,
		http.MethodPost,
		"/api/v1/notification-subscriptions/"+created.ID+"/revoke",
		"{}",
	)
	if response.Code != http.StatusOK {
		t.Fatalf(
			"revoke subscription status=%d body=%s",
			response.Code,
			response.Body.String(),
		)
	}
}

func TestWebPushConfigurationExposesOnlyPublicSettings(t *testing.T) {
	controller := settings.NewController(
		settings.NewService(&runtimeRepository{
			value: settings.RuntimeSettings{
				AuthDisabled:      true,
				WebPushEnabled:    true,
				WebPushSubject:    "mailto:notifications@example.test",
				WebPushPublicKey:  "public-vapid-key",
				WebPushPrivateKey: "private-vapid-key",
				SessionSecret:     "a secret long enough for secure session cookies",
				Version:           1,
			},
		}, fixedClock{}),
		auth.NewBuilder(config.Config{Environment: "development"}),
		zap.NewNop(),
		"development",
	)
	if err := controller.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}

	handler := &Handler{settings: controller}

	configuration, err := handler.getWebPushConfiguration(context.Background(), &struct{}{})
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := json.Marshal(configuration.Body)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(encoded), `"enabled":true`) ||
		!strings.Contains(string(encoded), `"publicKey":"public-vapid-key"`) ||
		strings.Contains(string(encoded), "private-vapid-key") {
		t.Fatalf("public Web Push config = %s", encoded)
	}
}

func decodeJSON(t *testing.T, response *httptest.ResponseRecorder, target any) {
	t.Helper()

	if err := json.Unmarshal(response.Body.Bytes(), target); err != nil {
		t.Fatal(err)
	}
}

func serveJSON(
	router http.Handler,
	method, path, body string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, nil)
	if body != "" {
		request = httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
	}

	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	return response
}
