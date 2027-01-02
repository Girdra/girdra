package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/portal"
)

type voteStateJSON struct {
	Votes int  `json:"votes"`
	Voted bool `json:"voted"`
}

type reactionJSON struct {
	TargetID string `json:"targetId"`
	Emoji    string `json:"emoji"`
	Count    int    `json:"count"`
	Mine     bool   `json:"mine"`
}

type reactionsJSON struct {
	Allowed   []string       `json:"allowed"`
	Reactions []reactionJSON `json:"reactions"`
}

type reactionBody struct {
	Target string `json:"target"`
	Emoji  string `json:"emoji"`
	Active bool   `json:"active"`
}

func (h *Handler) registerPortalEngagement(group *gin.RouterGroup) {
	group.PUT("/items/:id/vote", h.publicVote)
	group.DELETE("/items/:id/vote", h.publicUnvote)
	group.GET("/items/:id/reactions", h.publicReactions)
	group.POST("/items/:id/reactions", h.publicReact)
}

// visitorID is the signed-in visitor of a read, or "" for an anonymous one. A
// blocked visitor has no session, so they read as anonymous and cannot write.
func (h *Handler) visitorID(c *gin.Context) string {
	if value, ok := h.currentVisitor(c); ok {
		return value.ID
	}

	return ""
}

func (h *Handler) publicVote(c *gin.Context) { h.toggleVote(c, true) }

func (h *Handler) publicUnvote(c *gin.Context) { h.toggleVote(c, false) }

func (h *Handler) toggleVote(c *gin.Context, on bool) {
	owner, ok := h.publicOwner(c)
	if !ok {
		return
	}

	who, ok := h.requireVisitor(c)
	if !ok {
		return
	}

	voter := portal.Voter{ID: who.ID}

	var (
		state portal.VoteState
		err   error
	)

	if on {
		state, err = h.portal.Vote(c.Request.Context(), owner, voter, c.Param("id"))
	} else {
		state, err = h.portal.Unvote(c.Request.Context(), owner, voter, c.Param("id"))
	}

	if err != nil {
		h.publicFailure(c, err)

		return
	}

	c.JSON(http.StatusOK, voteStateJSON{Votes: state.Votes, Voted: state.Voted})
}

func (h *Handler) publicReactions(c *gin.Context) {
	owner, ok := h.publicOwner(c)
	if !ok {
		return
	}

	values, err := h.portal.Reactions(c.Request.Context(), owner, h.visitorID(c), c.Param("id"))
	if err != nil {
		h.publicFailure(c, err)

		return
	}

	out := reactionsJSON{Allowed: portal.ReactionSet, Reactions: make([]reactionJSON, 0, len(values))}
	for _, value := range values {
		out.Reactions = append(out.Reactions, reactionJSON{
			TargetID: value.TargetID, Emoji: value.Emoji, Count: value.Count, Mine: value.Mine,
		})
	}

	c.JSON(http.StatusOK, out)
}

func (h *Handler) publicReact(c *gin.Context) {
	owner, ok := h.publicOwner(c)
	if !ok {
		return
	}

	who, ok := h.requireVisitor(c)
	if !ok {
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBody)

	var body reactionBody
	if err := c.ShouldBindJSON(&body); err != nil {
		h.publicFailure(c, message.PortalReactionInvalid.As(domain.ErrInvalid))

		return
	}

	err := h.portal.React(
		c.Request.Context(), owner, portal.Voter{ID: who.ID}, c.Param("id"), body.Target, body.Emoji, body.Active,
	)
	if err != nil {
		h.publicFailure(c, err)

		return
	}

	h.publicReactions(c)
}

// The votes, for the team. The number is read-only: it is counted from the
// votes of visitors and there is no way to set it.

type portalVotesOutput struct {
	Body struct {
		Votes map[string]int `json:"votes"`
	}
}

func (h *Handler) registerPortalEngagementAdmin(api huma.API) {
	reg(api, http.MethodGet, "/api/v1/settings/portal/votes", "list-portal-votes", h.listPortalVotes)
}

func (h *Handler) listPortalVotes(ctx context.Context, _ *struct{}) (*portalVotesOutput, error) {
	owner, err := h.portalOwner()
	if err != nil {
		return nil, err
	}

	votes, err := h.portal.VoteTotals(ctx, owner)
	if err != nil {
		return nil, problem(err)
	}

	out := &portalVotesOutput{}
	out.Body.Votes = votes

	return out, nil
}
