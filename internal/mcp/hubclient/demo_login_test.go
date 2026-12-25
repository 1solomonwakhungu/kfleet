package hubclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1solomonwakhungu/kfleet/pkg/api"
)

// A demo hub refuses every login. Credentials left in the configuration must
// not stop the client from reading a hub that needs none.
func TestCredentialsAreNotNeededOnADemoHub(t *testing.T) {
	for _, demo := range []bool{true, false} {
		hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v1/auth/login":
				api.WriteError(w, http.StatusMethodNotAllowed, "public demo is read-only")
			case "/api/v1/meta":
				_ = api.WriteJSON(w, http.StatusOK, api.RuntimeInfo{DemoMode: demo})
			default:
				_, _ = w.Write([]byte(`{"clusters":[]}`))
			}
		}))
		t.Cleanup(hub.Close)
		client, err := NewWithCredentials(hub.URL, "reader", "password")
		if err != nil {
			t.Fatal(err)
		}
		_, err = client.ListClusters(context.Background())
		if demo && err != nil {
			t.Errorf("ListClusters() on a demo hub error = %v", err)
		}
		if !demo && (err == nil || !strings.Contains(err.Error(), "405")) {
			t.Errorf("ListClusters() on a hub that refuses the login error = %v, want the 405", err)
		}
	}
}
