package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/portal"
)

type publicCommentJSON struct {
	ID        string    `json:"id"`
	ParentID  string    `json:"parentId,omitempty"`
	Body      string    `json:"body"`
	Login     string    `json:"login,omitempty"`
	AvatarURL string    `json:"avatarUrl,omitempty"`
	Team      bool      `json:"team"`
	Edited    bool      `json:"edited"`
	CreatedAt time.Time `json:"createdAt"`
}

func publicCommentOf(value portal.PublicComment) publicCommentJSON {
	return publicCommentJSON{
		ID: value.ID, ParentID: value.ParentID, Body: value.Body, Login: value.Login, AvatarURL: value.AvatarURL,
		Team: value.Team, Edited: value.Edited, CreatedAt: value.CreatedAt,
	}
}

type publicCommentBody struct {
	Body     string `json:"body"`
	ParentID string `json:"parentId"`
}

func (h *Handler) registerPortalComments(group *gin.RouterGroup) {
	group.GET("/items/:id/comments", h.publicComments)
	group.POST("/items/:id/comments", h.publicPostComment)
	group.PATCH("/items/:id/comments/:commentId", h.publicEditComment)
	group.DELETE("/items/:id/comments/:commentId", h.publicDeleteComment)
}

func (h *Handler) publicComments(c *gin.Context) {
	owner, ok := h.publicOwner(c)
	if !ok {
		return
	}

	values, err := h.portal.Comments(c.Request.Context(), owner, c.Param("id"))
	if err != nil {
		h.publicFailure(c, err)

		return
	}

	out := make([]publicCommentJSON, 0, len(values))
	for _, value := range values {
		out = append(out, publicCommentOf(value))
	}

	c.JSON(http.StatusOK, out)
}

// requireCommenter is requireVisitor with the avatar that a comment shows.
func (h *Handler) requireCommenter(c *gin.Context) (portal.Commenter, bool) {
	who, ok := h.requireVisitor(c)
	if !ok {
		return portal.Commenter{}, false
	}

	value, _ := h.currentVisitor(c)

	return portal.Commenter{ID: who.ID, Login: who.Login, AvatarURL: value.AvatarURL}, true
}

func (h *Handler) readCommentBody(c *gin.Context) (publicCommentBody, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBody)

	var body publicCommentBody
	if err := c.ShouldBindJSON(&body); err != nil {
		h.publicFailure(c, message.CommentInvalid.As(domain.ErrInvalid))

		return body, false
	}

	return body, true
}

func (h *Handler) publicPostComment(c *gin.Context) {
	owner, ok := h.publicOwner(c)
	if !ok {
		return
	}

	who, ok := h.requireCommenter(c)
	if !ok {
		return
	}

	body, ok := h.readCommentBody(c)
	if !ok {
		return
	}

	created, err := h.portal.PostComment(c.Request.Context(), owner, who, c.Param("id"), body.Body, body.ParentID)
	if err != nil {
		h.publicFailure(c, err)

		return
	}

	c.JSON(http.StatusCreated, publicCommentOf(created))
}

func (h *Handler) publicEditComment(c *gin.Context) {
	owner, ok := h.publicOwner(c)
	if !ok {
		return
	}

	who, ok := h.requireCommenter(c)
	if !ok {
		return
	}

	body, ok := h.readCommentBody(c)
	if !ok {
		return
	}

	updated, err := h.portal.EditComment(
		c.Request.Context(), owner, who, c.Param("id"), c.Param("commentId"), body.Body,
	)
	if err != nil {
		h.publicFailure(c, err)

		return
	}

	c.JSON(http.StatusOK, publicCommentOf(updated))
}

func (h *Handler) publicDeleteComment(c *gin.Context) {
	owner, ok := h.publicOwner(c)
	if !ok {
		return
	}

	who, ok := h.requireCommenter(c)
	if !ok {
		return
	}

	if err := h.portal.DeleteComment(c.Request.Context(), owner, who, c.Param("id"), c.Param("commentId")); err != nil {
		h.publicFailure(c, err)

		return
	}

	c.Status(http.StatusNoContent)
}
