package turnstile

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func server(t *testing.T, body string, status int, seen *map[string]string) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()

		if seen != nil {
			*seen = map[string]string{
				"secret": r.PostForm.Get("secret"), "response": r.PostForm.Get("response"),
				"remoteip": r.PostForm.Get("remoteip"),
			}
		}

		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	return srv
}

func TestTheAnswerIsVerifiedWithTheSecretAndTheAddress(t *testing.T) {
	var seen map[string]string

	srv := server(t, `{"success":true}`, http.StatusOK, &seen)
	verifier := New("the-secret").WithURL(srv.URL)

	ok, err := verifier.Verify(context.Background(), "the-token", "203.0.113.4")
	if err != nil || !ok {
		t.Fatalf("verify = %v, %v", ok, err)
	}

	if seen["secret"] != "the-secret" || seen["response"] != "the-token" || seen["remoteip"] != "203.0.113.4" {
		t.Fatalf("sent = %v", seen)
	}
}

func TestARefusedOrEmptyAnswerIsNotValid(t *testing.T) {
	srv := server(t, `{"success":false,"error-codes":["invalid-input-response"]}`, http.StatusOK, nil)
	verifier := New("s").WithURL(srv.URL)

	if ok, err := verifier.Verify(context.Background(), "bad", ""); ok || err != nil {
		t.Fatalf("refused token = %v, %v", ok, err)
	}

	for _, token := range []string{"", "   ", string(make([]byte, maxTokenLength+1))} {
		if ok, err := verifier.Verify(context.Background(), token, ""); ok || err != nil {
			t.Fatalf("token of %d bytes = %v, %v: refused without a call", len(token), ok, err)
		}
	}
}

func TestAnUnreachableServiceIsAnErrorNotAPass(t *testing.T) {
	for _, srv := range []*httptest.Server{
		server(t, `oops`, http.StatusBadGateway, nil),
		server(t, `not json`, http.StatusOK, nil),
	} {
		if ok, err := New(
			"s",
		).WithURL(srv.URL).
			Verify(context.Background(), "t", ""); ok ||
			!errors.Is(err, ErrUnavailable) {
			t.Fatalf("verify = %v, %v, want unavailable", ok, err)
		}
	}

	if ok, err := New(
		"s",
	).WithURL("http://127.0.0.1:1").
		Verify(context.Background(), "t", ""); ok ||
		!errors.Is(err, ErrUnavailable) {
		t.Fatalf("unreachable = %v, %v", ok, err)
	}
}
