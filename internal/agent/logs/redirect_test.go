package logs

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1solomonwakhungu/kfleet/internal/agent/config"
)

func TestLogChannelTokenStaysWithTheHubOnRedirect(t *testing.T) {
	leaked := make(chan string, 1)
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		leaked <- r.Header.Get("Authorization")
	}))
	t.Cleanup(other.Close)
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(hub.Close)

	client := NewClient(hub.URL, "prod", "agent-token", "", NewStreamerWithOpener(&stubOpener{}), testLogger(), (&config.Config{}).HubHTTPClient(0))
	err := client.connect(context.Background())
	if err == nil || !strings.Contains(err.Error(), other.URL) {
		t.Errorf("connect() error = %v, want it to name %s", err, other.URL)
	}
	select {
	case token := <-leaked:
		t.Errorf("sent to the other address: %q", token)
	default:
	}
}
