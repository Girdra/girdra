package mongo

import (
	"testing"
	"time"
)

func TestStatusAgeCursorRoundTripsUTCStatusTimeAndItemID(t *testing.T) {
	statusChangedAt := time.Date(2026, 11, 1, 12, 34, 56, 789, time.FixedZone("offset", 2*60*60))
	cursor := encodeStatusAgeCursor(statusChangedAt, "item-1")

	gotTime, gotID, err := decodeStatusAgeCursor(cursor)
	if err != nil {
		t.Fatal(err)
	}

	if !gotTime.Equal(statusChangedAt.UTC()) || gotID != "item-1" {
		t.Fatalf("decoded cursor = (%s, %q), want (%s, %q)", gotTime, gotID, statusChangedAt.UTC(), "item-1")
	}
}

func TestStatusAgeCursorRejectsMalformedTokens(t *testing.T) {
	for _, cursor := range []string{"!", "", "aXRlbS1vbmx5"} {
		if _, _, err := decodeStatusAgeCursor(cursor); err == nil {
			t.Errorf("decodeStatusAgeCursor(%q) unexpectedly succeeded", cursor)
		}
	}
}
