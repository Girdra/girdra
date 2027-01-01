package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"go.girdra.dev/girdra/internal/platform/auth"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/settings"
)

func observedRouter(t *testing.T, cfg config.Config) (*gin.Engine, *observer.ObservedLogs) {
	t.Helper()

	controller := settings.NewController(
		settings.NewService(&runtimeRepository{missing: true}, fixedClock{}),
		auth.NewBuilder(cfg), zap.NewNop(), cfg.Environment,
	)
	if err := controller.Initialize(t.Context()); err != nil {
		t.Fatal(err)
	}

	core, logs := observer.New(zap.InfoLevel)

	return newRouter(cfg, zap.New(core), auth.NewManager(controller), nil, nil, &Handler{}), logs
}

func TestRouterTrustsClientAddressOnlyFromTheWebContainer(t *testing.T) {
	router, logs := observedRouter(t, config.Config{Environment: settings.EnvironmentProduction})

	for peer, want := range map[string]string{
		"172.20.0.2:41000":   "203.0.113.44",
		"198.51.100.7:41000": "198.51.100.7",
	} {
		request := httptest.NewRequest(http.MethodGet, "/health", nil)
		request.RemoteAddr = peer
		request.Header.Set("X-Real-IP", "203.0.113.44")
		request.Header.Set("X-Forwarded-For", "192.0.2.99")
		router.ServeHTTP(httptest.NewRecorder(), request)

		entries := logs.FilterMessage("HTTP request").All()
		if len(entries) == 0 || entries[len(entries)-1].ContextMap()["client_ip"] != want {
			t.Fatalf("peer %s: access log = %+v, want client %s", peer, entries, want)
		}
	}
}

func TestRouterWarnsWhenProductionAllowsPlainHTTP(t *testing.T) {
	for _, allowed := range []bool{true, false} {
		_, logs := observedRouter(t, config.Config{
			Environment: settings.EnvironmentProduction, AllowInsecureHTTP: allowed,
		})

		if got := logs.FilterLevelExact(zap.WarnLevel).Len() == 1; got != allowed {
			t.Fatalf("AllowInsecureHTTP = %t: warning logged = %t", allowed, got)
		}
	}
}

func TestCalendarLinksFollowTheForwardedScheme(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, test := range []struct{ peer, want string }{
		{"172.20.0.2:41000", "https://girdra.example"},
		{"198.51.100.7:41000", "http://girdra.example"},
	} {
		router, _ := observedRouter(t, config.Config{Environment: settings.EnvironmentProduction})

		var got string

		router.GET("/base", func(c *gin.Context) { got = (&Handler{}).calendarBaseURL(c) })

		request := httptest.NewRequest(http.MethodGet, "http://girdra.example/base", nil)
		request.RemoteAddr = test.peer
		request.Header.Set("X-Forwarded-Proto", "https")
		router.ServeHTTP(httptest.NewRecorder(), request)

		if got != test.want {
			t.Errorf("peer %s: base URL = %q, want %q", test.peer, got, test.want)
		}
	}
}
