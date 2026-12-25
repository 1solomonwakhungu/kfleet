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

// An ingress that redirects to HTTPS keeps a Secure cookie working, even when
// the hub URL starts with http://.
func TestSecureCookieWorksThroughAnHTTPSRedirect(t *testing.T) {
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/auth/login" {
			http.SetCookie(w, &http.Cookie{Name: "kfleet_session", Value: "token", Path: "/", Secure: true, HttpOnly: true})
			_, _ = w.Write([]byte(`{}`))
			return
		}
		if _, err := r.Cookie("kfleet_session"); err != nil {
			api.WriteError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		_, _ = w.Write([]byte(`{"clusters":[]}`))
	}))
	t.Cleanup(secure.Close)
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://"+r.Host+r.URL.RequestURI(), http.StatusPermanentRedirect)
	}))
	t.Cleanup(plain.Close)

	client, err := NewWithCredentials("http://hub.example.test", "reader", "correct-password")
	if err != nil {
		t.Fatal(err)
	}
	client.httpClient.Transport = redirectingIngress{
		plain:  rewriteHost{host: plain.Listener.Addr().String()},
		secure: rewriteHost{host: secure.Listener.Addr().String(), transport: secure.Client().Transport},
	}
	if _, err := client.ListClusters(context.Background()); err != nil {
		t.Fatalf("ListClusters() through an HTTPS redirect error = %v", err)
	}
}

type redirectingIngress struct{ plain, secure rewriteHost }

func (i redirectingIngress) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL.Scheme == "https" {
		return i.secure.RoundTrip(request)
	}
	return i.plain.RoundTrip(request)
}

type rewriteHost struct {
	host      string
	transport http.RoundTripper
}

func (r rewriteHost) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.Host = request.URL.Host
	clone.URL.Host = r.host
	transport := r.transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	response, err := transport.RoundTrip(clone)
	if response != nil {
		response.Request = request
	}
	return response, err
}
