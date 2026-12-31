package webproxy

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestTrustFollowsOnlyTheWebContainer(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, test := range []struct {
		name, peer, address, scheme string
	}{
		{"container network", "172.20.0.2:41000", "203.0.113.44", "https"},
		{"IPv6 container network", "[fd00::2]:41000", "203.0.113.44", "https"},
		{"public peer", "198.51.100.7:41000", "198.51.100.7", "http"},
		{"public IPv6 peer", "[2001:db8::7]:41000", "2001:db8::7", "http"},
	} {
		t.Run(test.name, func(t *testing.T) {
			context, engine := gin.CreateTestContext(httptest.NewRecorder())
			Trust(engine)

			context.Request = httptest.NewRequest(http.MethodGet, "/", nil)
			context.Request.RemoteAddr = test.peer
			context.Request.Header.Set("X-Real-IP", "203.0.113.44")
			context.Request.Header.Set("X-Forwarded-For", "192.0.2.99")
			context.Request.Header.Set("X-Forwarded-Proto", "https")

			if got := context.ClientIP(); got != test.address {
				t.Errorf("client address = %q, want %q", got, test.address)
			}

			if got := context.Scheme(); got != test.scheme {
				t.Errorf("scheme = %q, want %q", got, test.scheme)
			}
		})
	}
}
