package server

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/1solomonwakhungu/kfleet/internal/config"
	"github.com/1solomonwakhungu/kfleet/pkg/types"
)

func TestAlertHistoryAndAcknowledgementAreTenantScoped(t *testing.T) {
	server := newTestHTTPServer(t)
	st := serverStoreForTest(t, server)
	now := time.Now().UTC()
	for _, alert := range []types.Alert{
		{
			ID: "alert-a", TenantID: "tenant-a", RuleID: "fleet-health-degraded",
			RuleName: "Cluster health degraded", ClusterID: "cluster-a", ClusterName: "alpha",
			DedupeKey: "degraded:cluster-a", Health: types.HealthDegraded,
			Severity: types.AlertSeverityWarning, Summary: "alpha is degraded",
			Status: types.AlertStatusFiring, TriggeredAt: now, UpdatedAt: now,
			DeliveryStatus: types.AlertDeliveryDisabled,
		},
		{
			ID: "alert-b", TenantID: "tenant-b", RuleID: "fleet-health-degraded",
			RuleName: "Cluster health degraded", ClusterID: "cluster-b", ClusterName: "bravo",
			DedupeKey: "degraded:cluster-b", Health: types.HealthDegraded,
			Severity: types.AlertSeverityWarning, Summary: "bravo is degraded",
			Status: types.AlertStatusFiring, TriggeredAt: now, UpdatedAt: now,
			DeliveryStatus: types.AlertDeliveryDisabled,
		},
	} {
		created, err := st.CreateAlertIfDue(context.Background(), alert, 0)
		if err != nil || !created {
			t.Fatalf("CreateAlertIfDue(%s) = %v, %v, want true, nil", alert.ID, created, err)
		}
	}

	list := tenantRequest(t, server, http.MethodGet, "/api/v1/alerts", "tenant-a", "")
	var history alertListResponse
	decodeResponse(t, list, &history)
	if len(history.Alerts) != 1 || history.Alerts[0].ID != "alert-a" {
		t.Fatalf("tenant-a alert history = %#v, want only alert-a", history.Alerts)
	}

	crossTenant := tenantRequest(
		t,
		server,
		http.MethodPost,
		"/api/v1/alerts/alert-b/acknowledge",
		"tenant-a",
		`{"acknowledgedBy":"spoofed"}`,
	)
	crossTenant.Body.Close()
	if crossTenant.StatusCode != http.StatusNotFound {
		t.Fatalf("cross-tenant acknowledge status = %d, want %d", crossTenant.StatusCode, http.StatusNotFound)
	}
}

func TestAlertHistoryAndAcknowledgementLifecycle(t *testing.T) {
	server, registration := registeredAgent(t)
	approveAgent(t, server, registration.ClusterID)

	snapshot := agentRequest(
		t,
		server,
		http.MethodPost,
		"/api/v1/clusters/"+registration.ClusterID+"/status",
		registration.Token,
		snapshotPayload(),
	)
	if snapshot.StatusCode != http.StatusOK {
		t.Fatalf("snapshot status = %d, want %d", snapshot.StatusCode, http.StatusOK)
	}
	snapshot.Body.Close()

	list := request(t, server, http.MethodGet, "/api/v1/alerts", "")
	if list.StatusCode != http.StatusOK {
		t.Fatalf("alert list status = %d, want %d", list.StatusCode, http.StatusOK)
	}
	var history alertListResponse
	decodeResponse(t, list, &history)
	if len(history.Alerts) != 1 {
		t.Fatalf("alert history length = %d, want 1", len(history.Alerts))
	}
	alert := history.Alerts[0]
	if alert.RuleID != "fleet-health-degraded" ||
		alert.Status != types.AlertStatusFiring ||
		alert.DeliveryStatus != types.AlertDeliveryDisabled {
		t.Fatalf("created alert = %#v", alert)
	}

	acknowledged := request(
		t,
		server,
		http.MethodPost,
		"/api/v1/alerts/"+alert.ID+"/acknowledge",
		`{"acknowledgedBy":"on-call"}`,
	)
	if acknowledged.StatusCode != http.StatusOK {
		t.Fatalf("acknowledge status = %d, want %d", acknowledged.StatusCode, http.StatusOK)
	}
	var updated types.Alert
	decodeResponse(t, acknowledged, &updated)
	if updated.Status != types.AlertStatusAcknowledged ||
		updated.AcknowledgedBy == "" ||
		updated.AcknowledgedBy == "on-call" ||
		updated.AcknowledgedAt == nil {
		t.Fatalf("acknowledged alert = %#v", updated)
	}

	repeated := request(
		t,
		server,
		http.MethodPost,
		"/api/v1/alerts/"+alert.ID+"/acknowledge",
		`{"acknowledgedBy":"on-call"}`,
	)
	defer repeated.Body.Close()
	if repeated.StatusCode != http.StatusConflict {
		t.Fatalf("repeated acknowledge status = %d, want %d", repeated.StatusCode, http.StatusConflict)
	}
}

// Leaving out enabled switched a rule off, and the answer was a plain 200.
func TestAlertRuleNeedsEveryField(t *testing.T) {
	server := newTestHTTPServer(t)
	for _, body := range []string{
		`{"name":"Unreachable","health":"unreachable","severity":"critical","cooldownSeconds":900}`,
		`{"name":"Unreachable","health":"unreachable","severity":"critical","enabled":true}`,
	} {
		response := request(t, server, http.MethodPut, "/api/v1/alert-rules/fleet-health-unreachable", body)
		_ = response.Body.Close()
		if response.StatusCode != http.StatusBadRequest {
			t.Errorf("PUT %s = %d, want %d", body, response.StatusCode, http.StatusBadRequest)
		}
	}
	var rules alertRuleListResponse
	decodeResponse(t, request(t, server, http.MethodGet, "/api/v1/alert-rules", ""), &rules)
	for _, rule := range rules.Rules {
		if !rule.Enabled || rule.CooldownSeconds == 0 {
			t.Errorf("rule changed by a refused update: %#v", rule)
		}
	}
}

func TestAlertRuleEndpoints(t *testing.T) {
	server := newTestHTTPServer(t)
	list := request(t, server, http.MethodGet, "/api/v1/alert-rules", "")
	var rules alertRuleListResponse
	decodeResponse(t, list, &rules)
	if len(rules.Rules) != 2 {
		t.Fatalf("default alert rules = %d, want 2", len(rules.Rules))
	}

	update := request(t, server, http.MethodPut, "/api/v1/alert-rules/fleet-health-degraded", `{
		"name":"Degraded cluster",
		"health":"degraded",
		"severity":"critical",
		"cooldownSeconds":30,
		"enabled":true
	}`)
	if update.StatusCode != http.StatusOK {
		t.Fatalf("update rule status = %d, want %d", update.StatusCode, http.StatusOK)
	}
	var saved types.AlertRule
	decodeResponse(t, update, &saved)
	if saved.ID != "fleet-health-degraded" ||
		saved.Name != "Degraded cluster" ||
		saved.Severity != types.AlertSeverityCritical ||
		saved.CooldownSeconds != 30 {
		t.Fatalf("saved rule = %#v", saved)
	}

	invalid := request(t, server, http.MethodPut, "/api/v1/alert-rules/invalid", `{
		"name":"Healthy is not alertable",
		"health":"healthy",
		"severity":"warning",
		"cooldownSeconds":30,
		"enabled":true
	}`)
	defer invalid.Body.Close()
	if invalid.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid rule status = %d, want %d", invalid.StatusCode, http.StatusBadRequest)
	}
}

// Nothing else can resolve an alert once its cluster is gone, so it would
// fire forever.
func TestDeletingAClusterResolvesItsAlerts(t *testing.T) {
	server := newTestHTTPServer(t)
	st := serverStoreForTest(t, server)
	now := time.Now().UTC()
	for _, id := range []string{"removed", "kept"} {
		if err := st.CreateCluster(context.Background(), types.Cluster{ID: id, Name: id, RegisteredAt: now}); err != nil {
			t.Fatal(err)
		}
		if _, err := st.CreateAlertIfDue(context.Background(), types.Alert{
			ID: "alert-" + id, RuleID: "fleet-health-degraded", RuleName: "Cluster health degraded",
			ClusterID: id, ClusterName: id, DedupeKey: id, Health: types.HealthDegraded,
			Severity: types.AlertSeverityWarning, Summary: id + " is degraded", Status: types.AlertStatusFiring,
			TriggeredAt: now, UpdatedAt: now, DeliveryStatus: types.AlertDeliveryDisabled,
		}, 0); err != nil {
			t.Fatal(err)
		}
	}

	response := requestWithSession(t, server, http.MethodDelete, "/api/v1/clusters/removed", defaultSessionFor(server), "")
	_ = response.Body.Close()

	for id, want := range map[string]types.AlertStatus{"alert-removed": types.AlertStatusResolved, "alert-kept": types.AlertStatusFiring} {
		alert, err := st.GetAlert(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if alert.Status != want {
			t.Errorf("%s is %s, want %s", id, alert.Status, want)
		}
	}
}

func TestAcknowledgeAlertBodyIsOptional(t *testing.T) {
	server := newTestHTTPServer(t)
	st := serverStoreForTest(t, server)
	now := time.Now().UTC()
	if _, err := st.CreateAlertIfDue(context.Background(), types.Alert{
		ID: "alert", RuleID: "fleet-health-degraded", RuleName: "Cluster health degraded",
		ClusterID: "cluster", ClusterName: "cluster", DedupeKey: "cluster", Health: types.HealthDegraded,
		Severity: types.AlertSeverityWarning, Summary: "degraded", Status: types.AlertStatusFiring,
		TriggeredAt: now, UpdatedAt: now, DeliveryStatus: types.AlertDeliveryDisabled,
	}, 0); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		body string
		want int
	}{{"{", http.StatusBadRequest}, {"", http.StatusOK}} {
		response := requestWithSession(t, server, http.MethodPost, "/api/v1/alerts/alert/acknowledge", defaultSessionFor(server), step.body)
		_ = response.Body.Close()
		if response.StatusCode != step.want {
			t.Errorf("acknowledge with body %q status = %d, want %d", step.body, response.StatusCode, step.want)
		}
	}
}

// The staleness check skips clusters that are already unreachable. An outage
// that began inside the cooldown of an earlier one was therefore never
// announced, however long it lasted.
func TestSecondOutageIsAnnouncedAfterTheCooldown(t *testing.T) {
	_, srv := newLogTestServer(t, &config.Config{})
	ctx := context.Background()
	now := time.Now().UTC()
	if err := srv.store.CreateCluster(ctx, types.Cluster{ID: "edge", Name: "edge", Health: types.HealthHealthy, RegisteredAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := srv.store.UpsertAlertRule(ctx, types.AlertRule{
		ID: "fleet-health-unreachable", Name: "Cluster unreachable", Health: types.HealthUnreachable,
		Severity: types.AlertSeverityCritical, CooldownSeconds: 1, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	goSilent := func() {
		t.Helper()
		// The heartbeat is recent, and the check runs as if an hour had passed.
		if err := srv.store.UpdateHealth(ctx, "edge", types.HealthHealthy, time.Now().UTC()); err != nil {
			t.Fatal(err)
		}
		cluster, err := srv.store.GetCluster(ctx, "edge")
		if err != nil {
			t.Fatal(err)
		}
		srv.alerts.Evaluate(ctx, cluster)
		srv.markStaleClusters(ctx, time.Now().UTC().Add(time.Hour))
	}
	alerts := func() int {
		t.Helper()
		history, err := srv.store.ListAlerts(ctx, "", 100)
		if err != nil {
			t.Fatal(err)
		}
		return len(history)
	}

	goSilent()
	goSilent()
	if got := alerts(); got != 1 {
		t.Fatalf("alerts inside the cooldown = %d, want 1", got)
	}
	time.Sleep(1100 * time.Millisecond)
	for range 3 {
		srv.markStaleClusters(ctx, time.Now().UTC().Add(time.Hour))
	}
	if got := alerts(); got != 2 {
		t.Fatalf("alerts after the cooldown = %d, want 2: one per outage", got)
	}
	time.Sleep(1100 * time.Millisecond)
	srv.markStaleClusters(ctx, time.Now().UTC().Add(time.Hour))
	if got := alerts(); got != 2 {
		t.Fatalf("alerts for the same outage = %d, want still 2", got)
	}
}
