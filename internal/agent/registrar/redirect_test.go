package registrar

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/1solomonwakhungu/kfleet/internal/agent/config"
)

// The agent proves its identity in the request body when it registers again,
// and a 307 or 308 redirect repeats the body.
func TestAgentTokensStayWithTheHubOnRedirect(t *testing.T) {
	for _, status := range []int{http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			leaked := make(chan string, 10)
			other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				leaked <- r.URL.Path + " " + r.Header.Get("Authorization") + " " + string(body)
			}))
			t.Cleanup(other.Close)
			var redirect atomic.Bool
			hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if redirect.Load() {
					http.Redirect(w, r, other.URL+r.URL.Path, status)
					return
				}
				_, _ = w.Write([]byte(`{"clusterId":"c1","token":"agent-secret"}`))
			}))
			t.Cleanup(hub.Close)

			registrar := New(&config.Config{HubURL: hub.URL, HubToken: "registration-secret", ClusterName: "c"}, nil, nil)
			if _, err := registrar.Register(context.Background(), ""); err != nil {
				t.Fatal(err)
			}
			redirect.Store(true)
			_, registerErr := registrar.Register(context.Background(), "")
			_, heartbeatErr := registrar.Heartbeat(context.Background())
			close(leaked)
			for got := range leaked {
				t.Errorf("sent to the other address: %s", got)
			}
			for _, err := range []error{registerErr, heartbeatErr} {
				if err == nil || !strings.Contains(err.Error(), other.URL) {
					t.Errorf("error = %v, want it to name %s", err, other.URL)
				}
			}
		})
	}
}
