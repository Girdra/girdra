package push

import "testing"

func TestSubscriptionRequiresHTTPSAndKeys(t *testing.T) {
	value := Subscription{
		UserID:   "owner@example.com",
		Channel:  "web_push",
		Endpoint: "http://localhost/push",
		P256DH:   "bad",
		Auth:     "bad",
	}
	if err := value.Validate(); err == nil {
		t.Fatal("expected invalid subscription")
	}
}
