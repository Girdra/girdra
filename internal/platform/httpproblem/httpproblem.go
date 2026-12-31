// Package httpproblem builds the RFC 7807 problem+json bodies returned by the HTTP layer.
package httpproblem

import (
	"github.com/gin-gonic/gin"
)

// TypeBlank is the RFC 7807 type used when no problem type URI is registered.
const TypeBlank = "about:blank"

// Body returns the problem+json payload for status. An empty detail is omitted so the
// response only carries the members the caller can act on.
func Body(status int, title, detail string) gin.H {
	body := gin.H{"type": TypeBlank, "title": title, "status": status}
	if detail != "" {
		body["detail"] = detail
	}

	return body
}

// Abort writes the problem+json payload for status and stops the handler chain.
func Abort(c *gin.Context, status int, title, detail string) {
	c.AbortWithStatusJSON(status, Body(status, title, detail))
}
