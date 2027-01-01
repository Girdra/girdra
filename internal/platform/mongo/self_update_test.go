package mongo

import (
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/selfupdate"
)

func TestSelfUpdateFromDTOKeepsRequest(t *testing.T) {
	at := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)

	state := selfUpdateFromDTO(selfUpdateDTO{
		AgentSeenAt: at,
		Request: &selfUpdateRequestDTO{
			Version: "v0.6.0", RequestedBy: "owner@example.test", RequestedAt: at, UpdatedAt: at,
			Status: selfupdate.StatusRunning, Message: "backup",
		},
	})

	if state.Request == nil || state.Request.Version != "v0.6.0" || state.Request.Status != selfupdate.StatusRunning ||
		state.Request.Message != "backup" || !state.AgentSeenAt.Equal(at) {
		t.Fatalf("state = %+v", state)
	}

	if empty := selfUpdateFromDTO(selfUpdateDTO{}); empty.Request != nil {
		t.Fatalf("empty state has a request: %+v", empty)
	}
}
