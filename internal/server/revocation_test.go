package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/1solomonwakhungu/kfleet/internal/auth"
	"github.com/1solomonwakhungu/kfleet/internal/config"
	"github.com/1solomonwakhungu/kfleet/internal/store"
	"github.com/1solomonwakhungu/kfleet/pkg/api"
	"github.com/1solomonwakhungu/kfleet/pkg/types"
	"github.com/coder/websocket"
)

// Dashboards and log views are long-lived requests that only checked the
// session when they opened, so signed-out, disabled, and deleted users kept
// receiving live data.
func TestLiveStreamsEndWithTheSession(t *testing.T) {
	users := func(server *httptest.Server, id string) string { return server.URL + "/api/v1/users/" + id }
	for _, test := range []struct {
		name   string
		revoke func(t *testing.T, server *httptest.Server, st store.Store, user types.User, session string)
	}{
		{"sign out", func(t *testing.T, server *httptest.Server, _ store.Store, _ types.User, session string) {
			mutateAs(t, session, http.MethodPost, server.URL+"/api/v1/auth/logout", "")
		}},
		{"disable", func(t *testing.T, server *httptest.Server, _ store.Store, user types.User, _ string) {
			mutateAs(t, defaultSessionFor(server), http.MethodPatch, users(server, user.ID), `{"role":"read_only","disabled":true}`)
		}},
		{"delete", func(t *testing.T, server *httptest.Server, _ store.Store, user types.User, _ string) {
			mutateAs(t, defaultSessionFor(server), http.MethodDelete, users(server, user.ID), "")
		}},
		{"password reset", func(t *testing.T, server *httptest.Server, _ store.Store, user types.User, _ string) {
			mutateAs(t, defaultSessionFor(server), http.MethodPatch, users(server, user.ID)+"/password", `{"newPassword":"another-long-password"}`)
		}},
		{"expiry", func(t *testing.T, _ *httptest.Server, st store.Store, user types.User, session string) {
			if err := st.DeleteSession(context.Background(), auth.HashToken(session)); err != nil {
				t.Fatal(err)
			}
			if err := st.CreateSession(context.Background(), auth.HashToken(session), user.ID, time.Now().UTC().Add(-time.Second)); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			server, srv := newLogTestServer(t, &config.Config{})
			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			go srv.broadcast.Run(ctx)
			if err := srv.store.CreateCluster(ctx, types.Cluster{ID: "cluster", Name: "cluster", RegisteredAt: time.Now().UTC()}); err != nil {
				t.Fatal(err)
			}
			srv.logs.register(newAgentLogConn("cluster"))

			leaving := createTestUser(t, srv.store, types.RoleReadOnly)
			leavingSession := createTestSession(t, srv.store, leaving)
			staying := createTestSession(t, srv.store, createTestUser(t, srv.store, types.RoleReadOnly))
			dashboard, logs := openStreams(t, server, leavingSession)
			otherDashboard, otherLogs := openStreams(t, server, staying)

			test.revoke(t, server, srv.store, leaving, leavingSession)

			deadline := time.After(3 * streamSessionCheckInterval)
			for name, closed := range map[string]<-chan struct{}{"dashboard": dashboard, "log": logs} {
				select {
				case <-closed:
				case <-deadline:
					t.Errorf("the %s stream is still open", name)
					deadline = time.After(0)
				}
			}
			select {
			case <-otherDashboard:
				t.Error("another user's dashboard stream was closed")
			case <-otherLogs:
				t.Error("another user's log stream was closed")
			default:
			}
		})
	}
}

// openStreams opens a dashboard WebSocket and a followed log stream. Each
// returned channel closes when the hub ends that stream.
func openStreams(t *testing.T, server *httptest.Server, session string) (dashboard, logs <-chan struct{}) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http")+"/ws/clusters", &websocket.DialOptions{
		HTTPHeader: http.Header{"Cookie": []string{sessionCookieName + "=" + session}},
	})
	if err != nil {
		t.Fatalf("websocket.Dial() error = %v", err)
	}
	t.Cleanup(func() { _ = conn.CloseNow() })
	dashboardClosed := make(chan struct{})
	go func() {
		defer close(dashboardClosed)
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				return
			}
		}
	}()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v1/clusters/cluster/pods/default/web/logs", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: session})
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("log stream status = %d, want %d", response.StatusCode, http.StatusOK)
	}
	logsClosed := make(chan struct{})
	go func() {
		defer close(logsClosed)
		defer func() { _ = response.Body.Close() }()
		_, _ = io.Copy(io.Discard, response.Body)
	}()
	return dashboardClosed, logsClosed
}

func mutateAs(t *testing.T, session, method, endpoint, body string) {
	t.Helper()
	request, err := http.NewRequest(method, endpoint, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: session})
	request.Header.Set(csrfHeaderName, "1")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode >= http.StatusBadRequest {
		t.Fatalf("%s %s status = %d", method, endpoint, response.StatusCode)
	}
}

// Leaving out "disabled" used to mean false, so changing the role of a
// deactivated user let them sign in again.
func TestUpdateUserChangesOnlyTheFieldsSent(t *testing.T) {
	server := newTestHTTPServer(t)
	st := serverStoreForTest(t, server)
	target := createTestUser(t, st, types.RoleOperator)

	for _, step := range []struct {
		body         string
		wantStatus   int
		wantRole     types.Role
		wantDisabled bool
	}{
		{`{"disabled":true}`, http.StatusOK, types.RoleOperator, true},
		{`{"role":"read_only"}`, http.StatusOK, types.RoleReadOnly, true},
		{`{"disabled":false}`, http.StatusOK, types.RoleReadOnly, false},
		{`{}`, http.StatusBadRequest, types.RoleReadOnly, false},
	} {
		response := requestWithSession(t, server, http.MethodPatch, "/api/v1/users/"+target.ID, defaultSessionFor(server), step.body)
		_ = response.Body.Close()
		if response.StatusCode != step.wantStatus {
			t.Errorf("PATCH %s status = %d, want %d", step.body, response.StatusCode, step.wantStatus)
		}
		user, err := st.GetUserByID(context.Background(), target.ID)
		if err != nil {
			t.Fatal(err)
		}
		if user.Role != step.wantRole || user.Disabled != step.wantDisabled {
			t.Errorf("after PATCH %s user is role=%s disabled=%t, want role=%s disabled=%t", step.body, user.Role, user.Disabled, step.wantRole, step.wantDisabled)
		}
	}
}

// The audit log must show what changed and for whom, also after the account is
// gone and its ID can no longer be looked up.
func TestUserAuditEventsNameTheUserAndTheChange(t *testing.T) {
	server := newTestHTTPServer(t)
	st := serverStoreForTest(t, server)
	admin := defaultSessionFor(server)
	target := createTestUser(t, st, types.RoleReadOnly)
	path := server.URL + "/api/v1/users/" + target.ID

	mutateAs(t, admin, http.MethodPatch, path, `{"role":"read_only","disabled":true}`)
	mutateAs(t, admin, http.MethodPatch, path, `{"role":"read_only","disabled":false}`)
	mutateAs(t, admin, http.MethodPatch, path+"/password", `{"newPassword":"another-long-password"}`)
	mutateAs(t, admin, http.MethodDelete, path, "")

	response := requestWithSession(t, server, http.MethodGet, "/api/v1/audit", admin, "")
	var audit api.ListAuditEventsResponse
	decodeResponse(t, response, &audit)
	var details []string
	for _, event := range audit.Events {
		if event.TargetID == target.ID {
			details = append(details, event.Action+" "+event.Details)
		}
	}
	name := fmt.Sprintf("username=%q", target.Username)
	want := []string{
		"user.delete " + name,
		"user.password_update reset_by_admin " + name,
		"user.update " + name + " role=read_only disabled=false",
		"user.update " + name + " role=read_only disabled=true",
	}
	if fmt.Sprint(details) != fmt.Sprint(want) {
		t.Errorf("audit details =\n%s\nwant\n%s", strings.Join(details, "\n"), strings.Join(want, "\n"))
	}
}

// A session from before the account was disabled must not work again once the
// account is enabled.
func TestDisablingAUserEndsTheirSessions(t *testing.T) {
	server := newTestHTTPServer(t)
	st := serverStoreForTest(t, server)
	target := createTestUser(t, st, types.RoleReadOnly)
	session := createTestSession(t, st, target)
	path := server.URL + "/api/v1/users/" + target.ID

	mutateAs(t, defaultSessionFor(server), http.MethodPatch, path, `{"disabled":true}`)
	mutateAs(t, defaultSessionFor(server), http.MethodPatch, path, `{"disabled":false}`)

	response := requestWithSession(t, server, http.MethodGet, "/api/v1/auth/me", session, "")
	_ = response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Errorf("a session from before the disable got status %d, want %d", response.StatusCode, http.StatusUnauthorized)
	}
}
