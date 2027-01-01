package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/platform/webproxy"
	"go.girdra.dev/girdra/internal/settings"
	"go.uber.org/zap"
)

func TestCookiesAreSecureUnlessPlainHTTPIsAllowed(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const container, public = "172.20.0.2:41000", "198.51.100.7:41000"

	for _, test := range []struct {
		name, environment, peer, scheme string
		allowHTTP, secure               bool
	}{
		{"production over HTTPS", "production", container, "https", false, true},
		{"production over HTTP", "production", container, "http", false, true},
		{"HTTP allowed, HTTPS request", "production", container, "https", true, true},
		{"HTTP allowed, HTTP request", "production", container, "http", true, false},
		{"HTTP allowed, scheme from an untrusted peer", "production", public, "https", true, false},
		{"development", "development", container, "http", false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			controller := settings.NewController(
				settings.NewService(&authRepo{value: settings.RuntimeSettings{
					AuthDisabled: true, SessionSecret: "a secret long enough for secure session cookies",
				}}, authClock{}),
				NewBuilder(config.Config{
					Environment: test.environment, AllowInsecureHTTP: test.allowHTTP,
				}),
				zap.NewNop(),
				settings.EnvironmentTest,
			)
			if err := controller.Initialize(t.Context()); err != nil {
				t.Fatal(err)
			}

			manager := NewManager(controller)

			recorder := httptest.NewRecorder()
			context, engine := gin.CreateTestContext(recorder)
			webproxy.Trust(engine)

			context.Request = httptest.NewRequest(http.MethodGet, "/", nil)
			context.Request.RemoteAddr = test.peer
			context.Request.Header.Set("X-Forwarded-Proto", test.scheme)

			runtime := manager.runtime()
			runtime.setCookie(context, "flow", "value", 60)
			manager.setRefreshCookie(context, "value", 60)
			manager.setMCPSessionCookie(context, "owner@example.com", time.Now().Add(time.Hour))
			manager.setOIDCSessionCookie(context, "owner@example.com", time.Now().Add(time.Hour))
			manager.clearOIDCSessionCookie(context)
			manager.setDeviceCookie(context, "value", 60)

			cookies := recorder.Result().Cookies()
			if len(cookies) != 6 {
				t.Fatalf("cookies = %d, want 6", len(cookies))
			}

			for _, cookie := range cookies {
				if cookie.Secure != test.secure || !cookie.HttpOnly {
					t.Errorf("%s: Secure = %t, HttpOnly = %t, want %t, true",
						cookie.Name, cookie.Secure, cookie.HttpOnly, test.secure)
				}
			}
		})
	}
}
