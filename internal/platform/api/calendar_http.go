package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"girdra.dev/girdra/internal/calendar"
	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/ownerscope"
	"github.com/gin-gonic/gin"
)

// CalendarFeedPathPrefix is the public, unauthenticated prefix of the
// subscription URLs; the secret token is the next path segment.
const CalendarFeedPathPrefix = "/api/calendar/"

// ConfigureCalendar wires the "Calendrier" app (iCal subscription feed).
func ConfigureCalendar(h *Handler, service *calendar.Service) { h.calendar = service }

type calendarFeedBody struct {
	Version         int64      `json:"version"`
	ListIDs         []string   `json:"listIds"`
	AllDayReminder  string     `json:"allDayReminder"`
	TimedReminder   string     `json:"timedReminder"`
	Active          bool       `json:"active"`
	TokenHint       string     `json:"tokenHint,omitempty"`
	TokenCreatedAt  *time.Time `json:"tokenCreatedAt,omitempty"`
	RefreshInterval string     `json:"refreshInterval"`
}

type calendarFeedOutput struct{ Body calendarFeedBody }

type calendarSettingsInput struct {
	Body struct {
		Version        int64    `json:"version"        minimum:"1"`
		ListIDs        []string `json:"listIds"                    maxItems:"100"`
		AllDayReminder string   `json:"allDayReminder" enum:"none,same-day-9h,day-before-9h,week-before-9h"`
		TimedReminder  string   `json:"timedReminder"  enum:"none,at-time,15m,30m,1h,1d"`
	}
}

type calendarVersionInput struct {
	Body struct {
		Version int64 `json:"version" minimum:"1"`
	}
}

type calendarTokenOutput struct {
	Body struct {
		Feed calendarFeedBody `json:"feed"`
		// Token is returned only by this call; Girdra keeps its hash.
		Token string `json:"token"`
		// Path is the subscription path, to be prefixed by the public origin.
		Path string `json:"path"`
	}
}

func calendarFeedResponse(feed calendar.Feed) calendarFeedBody {
	listIDs := feed.ListIDs
	if listIDs == nil {
		listIDs = []string{}
	}

	return calendarFeedBody{
		Version: feed.Version, ListIDs: listIDs,
		AllDayReminder: string(feed.AllDayReminder), TimedReminder: string(feed.TimedReminder),
		Active: feed.Active(), TokenHint: feed.TokenHint, TokenCreatedAt: feed.TokenCreatedAt,
		RefreshInterval: calendar.RefreshInterval,
	}
}

func (h *Handler) calendarUser() (string, error) {
	if h.calendar == nil {
		return "", problem(domain.ErrNotFound)
	}

	return h.currentUserID()
}

func (h *Handler) getCalendarFeed(ctx context.Context, _ *struct{}) (*calendarFeedOutput, error) {
	userID, err := h.calendarUser()
	if err != nil {
		return nil, err
	}

	feed, err := h.calendar.GetFeed(ctx, userID)
	if err != nil {
		return nil, problem(err)
	}

	return &calendarFeedOutput{Body: calendarFeedResponse(feed)}, nil
}

func (h *Handler) updateCalendarFeed(ctx context.Context, input *calendarSettingsInput) (*calendarFeedOutput, error) {
	userID, err := h.calendarUser()
	if err != nil {
		return nil, err
	}

	feed, err := h.calendar.Configure(ctx, userID, calendar.Settings{
		ListIDs:        input.Body.ListIDs,
		AllDayReminder: calendar.AllDayReminder(input.Body.AllDayReminder),
		TimedReminder:  calendar.TimedReminder(input.Body.TimedReminder),
	}, input.Body.Version)
	if err != nil {
		return nil, problem(err)
	}

	return &calendarFeedOutput{Body: calendarFeedResponse(feed)}, nil
}

func (h *Handler) rotateCalendarToken(ctx context.Context, input *calendarVersionInput) (*calendarTokenOutput, error) {
	userID, err := h.calendarUser()
	if err != nil {
		return nil, err
	}

	feed, token, err := h.calendar.RotateToken(ctx, userID, input.Body.Version)
	if err != nil {
		return nil, problem(err)
	}

	output := &calendarTokenOutput{}
	output.Body.Feed = calendarFeedResponse(feed)
	output.Body.Token = token
	output.Body.Path = CalendarFeedPathPrefix + token + ".ics"

	return output, nil
}

func (h *Handler) revokeCalendarToken(ctx context.Context, input *calendarVersionInput) (*calendarFeedOutput, error) {
	userID, err := h.calendarUser()
	if err != nil {
		return nil, err
	}

	feed, err := h.calendar.RevokeToken(ctx, userID, input.Body.Version)
	if err != nil {
		return nil, problem(err)
	}

	return &calendarFeedOutput{Body: calendarFeedResponse(feed)}, nil
}

func (h *Handler) registerCalendarFeed(r *gin.Engine) {
	r.GET(CalendarFeedPathPrefix+":file", h.calendarFeed)
	r.HEAD(CalendarFeedPathPrefix+":file", h.calendarFeed)
}

// calendarFeed serves the public subscription URL. The token is the only
// credential: every refusal (malformed, unknown, revoked token, feed of a
// user who is no longer the account owner) is the same bare 404, so the
// endpoint reveals nothing without a valid token.
func (h *Handler) calendarFeed(c *gin.Context) {
	c.Header("Cache-Control", "private, no-cache")
	c.Header("X-Robots-Tag", "noindex, nofollow")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("X-Content-Type-Options", "nosniff")

	token, ok := strings.CutSuffix(c.Param("file"), ".ics")
	if h.calendar == nil || !ok {
		c.String(http.StatusNotFound, "Not found")

		return
	}

	ctx := c.Request.Context()

	feed, err := h.calendar.FeedForToken(ctx, token)
	if err == nil {
		owner, ownerErr := h.currentUserID()
		if ownerErr != nil || owner != feed.UserID {
			err = domain.ErrNotFound
		}
	}

	if errors.Is(err, domain.ErrNotFound) {
		c.String(http.StatusNotFound, "Not found")

		return
	}

	if err != nil {
		_ = c.Error(err)
		c.String(http.StatusServiceUnavailable, "Unavailable")

		return
	}

	ctx = ownerscope.WithOwner(ctx, feed.UserID)

	events, err := h.calendar.Events(ctx, feed)
	if err != nil {
		_ = c.Error(err)
		c.String(http.StatusServiceUnavailable, "Unavailable")

		return
	}

	baseURL := h.calendarBaseURL(c)
	body := calendar.Render(feed, events, calendar.RenderOptions{
		BaseURL: baseURL, UIDDomain: strings.TrimPrefix(strings.TrimPrefix(baseURL, "https://"), "http://"),
	})

	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`
	c.Header("ETag", etag)

	if c.GetHeader("If-None-Match") == etag {
		c.Status(http.StatusNotModified)

		return
	}

	c.Header("Content-Disposition", `inline; filename="girdra.ics"`)
	c.Data(http.StatusOK, "text/calendar; charset=utf-8", body)
}

// calendarBaseURL is the public origin used for item links: the configured
// application domain, else the origin of the request.
func (h *Handler) calendarBaseURL(c *gin.Context) string {
	if h.settings != nil {
		if current := h.settings.Current(); current != nil {
			if baseURL, err := githubAppRuntimeBaseURL(current.State.Settings.AppDomain); err == nil {
				return baseURL
			}
		}
	}

	host := c.Request.Host
	if host == "" || strings.ContainsAny(host, "/?#@ ") {
		return ""
	}

	scheme := schemeHTTPS
	if c.Request.TLS == nil && c.GetHeader("X-Forwarded-Proto") != schemeHTTPS {
		scheme = schemeHTTP
	}

	return scheme + "://" + host
}
