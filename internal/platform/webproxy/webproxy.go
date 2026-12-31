// Package webproxy defines which peers may describe the original request to the API.
package webproxy

import "github.com/gin-gonic/gin"

// peers are the networks where the web container can be: loopback, private, shared and
// link-local ranges. The web container always replaces X-Real-IP and X-Forwarded-Proto with
// values it has checked against TRUSTED_PROXIES, so clients cannot forge them through it.
var peers = []string{
	"127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10", "169.254.0.0/16",
	"::1/128", "fc00::/7", "fe80::/10",
}

// Trust makes Context.ClientIP and Context.Scheme follow the web container. Headers from any
// other peer are ignored.
func Trust(engine *gin.Engine) {
	engine.RemoteIPHeaders = []string{"X-Real-IP"}

	if err := engine.SetTrustedProxies(peers); err != nil {
		panic(err) // Only a malformed constant above can fail.
	}
}
