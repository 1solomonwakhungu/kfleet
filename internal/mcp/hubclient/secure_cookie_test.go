package hubclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/1solomonwakhungu/kfleet/pkg/api"
)

// A hub on plain HTTP sets a Secure cookie that the client never sends back.
// The login works, so "authentication required" would point at the wrong thing.
func TestSecureCookieOverPlainHTTPIsExplained(t *testing.T) {
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/auth/login" {
			http.SetCookie(w, &http.Cookie{Name: "kfleet_session", Value: "token", Path: "/", Secure: true, HttpOnly: true})
			_, _ = w.Write([]byte(`{}`))
			return
		}
		api.WriteError(w, http.StatusUnauthorized, "authentication required")
	}))
	t.Cleanup(hub.Close)
	address, err := url.Parse(hub.URL)
	if err != nil {
		t.Fatal(err)
	}

	client, err := NewWithCredentials("http://hub.example.test", "reader", "correct-password")
	if err != nil {
		t.Fatal(err)
	}
	client.httpClient.Transport = rewriteHost{host: address.Host}

	_, err = client.ListClusters(context.Background())
	if err == nil || !strings.Contains(err.Error(), "https") || !strings.Contains(err.Error(), "KFLEET_SESSION_COOKIE_INSECURE") {
		t.Fatalf("ListClusters() error = %v, want it to explain the HTTPS-only session cookie", err)
	}
}

type rewriteHost struct{ host string }

func (r rewriteHost) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.URL.Host = r.host
	return http.DefaultTransport.RoundTrip(clone)
}
