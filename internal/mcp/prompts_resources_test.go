package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/1solomonwakhungu/kfleet/pkg/api"
	"github.com/1solomonwakhungu/kfleet/pkg/types"
	protocol "github.com/mark3labs/mcp-go/mcp"
)

func promptText(t *testing.T, result *protocol.GetPromptResult) string {
	t.Helper()
	if len(result.Messages) == 0 {
		t.Fatal("GetPromptResult has no messages")
	}
	text, ok := protocol.AsTextContent(result.Messages[0].Content)
	if !ok {
		t.Fatalf("prompt message content is not text: %#v", result.Messages[0].Content)
	}
	return text.Text
}

func TestPromptsListAndGet(t *testing.T) {
	hub, baseURL := newRichFakeHub(t, &richFakeHub{})
	client := newTestClient(t, hub)
	ctx := context.Background()

	listRes, err := client.ListPrompts(ctx, protocol.ListPromptsRequest{})
	if err != nil {
		t.Fatalf("ListPrompts() error = %v", err)
	}
	prompts := make(map[string]protocol.Prompt, len(listRes.Prompts))
	for _, p := range listRes.Prompts {
		prompts[p.Name] = p
	}
	for _, name := range []string{"triage_fleet", "investigate_cluster", "share_incident_brief"} {
		if _, ok := prompts[name]; !ok {
			t.Fatalf("prompt %q not registered: %#v", name, listRes.Prompts)
		}
	}

	// Verify triage_fleet prompt
	triageReq := protocol.GetPromptRequest{}
	triageReq.Params.Name = "triage_fleet"
	triageRes, err := client.GetPrompt(ctx, triageReq)
	if err != nil {
		t.Fatalf("GetPrompt(triage_fleet) error = %v", err)
	}
	triageMsg := promptText(t, triageRes)
	for _, want := range []string{"list_clusters", "get_alerts", "find_crashloop_pods", "get_policy_results", "diagnose_cluster", baseURL + "/alerts", baseURL + "/policies", "untrusted data"} {
		if !strings.Contains(triageMsg, want) {
			t.Errorf("triage_fleet prompt missing %q:\n%s", want, triageMsg)
		}
	}

	// Verify investigate_cluster prompt
	invReq := protocol.GetPromptRequest{}
	invReq.Params.Name = "investigate_cluster"
	invReq.Params.Arguments = map[string]string{"cluster": "demo-eu-west"}
	invRes, err := client.GetPrompt(ctx, invReq)
	if err != nil {
		t.Fatalf("GetPrompt(investigate_cluster) error = %v", err)
	}
	invMsg := promptText(t, invRes)
	for _, want := range []string{"demo-eu-west", "diagnose_cluster", "previous=true", "get_recent_events", "untrusted data"} {
		if !strings.Contains(invMsg, want) {
			t.Errorf("investigate_cluster prompt missing %q:\n%s", want, invMsg)
		}
	}

	// Missing required cluster argument should fail
	invMissing := protocol.GetPromptRequest{}
	invMissing.Params.Name = "investigate_cluster"
	if _, err := client.GetPrompt(ctx, invMissing); err == nil {
		t.Error("GetPrompt(investigate_cluster without cluster) error = nil, want error")
	}

	// Verify share_incident_brief prompt with optional args
	shareReq := protocol.GetPromptRequest{}
	shareReq.Params.Name = "share_incident_brief"
	shareReq.Params.Arguments = map[string]string{
		"cluster":   "demo-eu-west",
		"namespace": "payments",
		"pod":       "ledger-api-6f75-demo",
	}
	shareRes, err := client.GetPrompt(ctx, shareReq)
	if err != nil {
		t.Fatalf("GetPrompt(share_incident_brief) error = %v", err)
	}
	shareMsg := promptText(t, shareRes)
	for _, want := range []string{"demo-eu-west", "payments", "ledger-api-6f75-demo", "Redact", "Diagnosed with kfleet", baseURL, "untrusted data"} {
		if !strings.Contains(shareMsg, want) {
			t.Errorf("share_incident_brief prompt missing %q:\n%s", want, shareMsg)
		}
	}

	shareMissing := protocol.GetPromptRequest{}
	shareMissing.Params.Name = "share_incident_brief"
	if _, err := client.GetPrompt(ctx, shareMissing); err == nil {
		t.Error("GetPrompt(share_incident_brief without cluster) error = nil, want error")
	}
}

func TestResourcesListAndRead(t *testing.T) {
	state := &richFakeHub{
		cluster: types.Cluster{ID: "cluster-1", Name: "production", Health: types.HealthDegraded, Version: "v1.31.4"},
		policies: []types.Policy{
			{ID: "no-privileged", Name: "No privileged containers", Category: "security", Severity: types.SeverityCritical, Scope: types.ScopeWorkload},
		},
		policyResults: api.PolicyResultsResponse{
			Results: []types.PolicyResult{
				{PolicyID: "no-privileged", Status: types.PolicyFail, Severity: types.SeverityCritical},
			},
			Summary: types.PolicySummary{
				Total:        1,
				ClusterCount: 1,
				ByStatus:     map[types.PolicyStatus]int{types.PolicyFail: 1},
				BySeverity:   map[types.PolicySeverity]int{types.SeverityCritical: 1},
			},
		},
		alerts: []types.Alert{
			{ID: "a1", ClusterID: "cluster-1", Status: types.AlertStatusFiring, Severity: types.AlertSeverityWarning},
			{ID: "a2", ClusterID: "cluster-1", Status: types.AlertStatusResolved, Severity: types.AlertSeverityWarning},
		},
	}
	hub, baseURL := newRichFakeHub(t, state)
	client := newTestClient(t, hub)
	ctx := context.Background()

	listRes, err := client.ListResources(ctx, protocol.ListResourcesRequest{})
	if err != nil {
		t.Fatalf("ListResources() error = %v", err)
	}
	resources := make(map[string]protocol.Resource, len(listRes.Resources))
	for _, r := range listRes.Resources {
		resources[r.URI] = r
	}
	for _, uri := range []string{resourceFleetSummaryURI, resourcePoliciesURI} {
		r, ok := resources[uri]
		if !ok {
			t.Fatalf("resource %q not registered: %#v", uri, listRes.Resources)
		}
		if r.MIMEType != "application/json" {
			t.Errorf("resource %q MIME type = %q, want application/json", uri, r.MIMEType)
		}
	}

	// Read kfleet://fleet/summary
	summaryReq := protocol.ReadResourceRequest{}
	summaryReq.Params.URI = resourceFleetSummaryURI
	summaryRes, err := client.ReadResource(ctx, summaryReq)
	if err != nil {
		t.Fatalf("ReadResource(fleet/summary) error = %v", err)
	}
	if len(summaryRes.Contents) != 1 {
		t.Fatalf("fleet/summary contents count = %d, want 1", len(summaryRes.Contents))
	}
	textContent, ok := protocol.AsTextResourceContents(summaryRes.Contents[0])
	if !ok {
		t.Fatalf("fleet/summary content is not text: %#v", summaryRes.Contents[0])
	}
	var summary fleetSummaryResource
	if err := json.Unmarshal([]byte(textContent.Text), &summary); err != nil {
		t.Fatalf("decode fleet/summary JSON: %v", err)
	}
	if summary.ClusterCount != 1 || summary.FiringAlertsCount != 1 || summary.FailingPoliciesCount != 1 {
		t.Fatalf("fleet/summary = %#v", summary)
	}
	if summary.HealthCounts["degraded"] != 1 {
		t.Fatalf("healthCounts = %#v, want degraded=1", summary.HealthCounts)
	}
	if summary.UIURLs.Fleet != baseURL+"/" || summary.UIURLs.Alerts != baseURL+"/alerts" || summary.UIURLs.Policies != baseURL+"/policies" || summary.UIURLs.Clusters["cluster-1"] != baseURL+"/clusters/cluster-1" {
		t.Fatalf("uiUrls = %#v", summary.UIURLs)
	}

	// Read kfleet://policies
	policiesReq := protocol.ReadResourceRequest{}
	policiesReq.Params.URI = resourcePoliciesURI
	policiesRes, err := client.ReadResource(ctx, policiesReq)
	if err != nil {
		t.Fatalf("ReadResource(policies) error = %v", err)
	}
	pText, ok := protocol.AsTextResourceContents(policiesRes.Contents[0])
	if !ok {
		t.Fatalf("policies content is not text: %#v", policiesRes.Contents[0])
	}
	var catalog policiesCatalogResource
	if err := json.Unmarshal([]byte(pText.Text), &catalog); err != nil {
		t.Fatalf("decode policies JSON: %v", err)
	}
	if catalog.Count != 1 || len(catalog.Policies) != 1 || catalog.Policies[0].ID != "no-privileged" || catalog.UIURL != baseURL+"/policies" {
		t.Fatalf("policies resource = %#v", catalog)
	}
}

func TestFleetSummaryResourceGracefulDegradation(t *testing.T) {
	state := &richFakeHub{
		cluster:          types.Cluster{ID: "cluster-1", Name: "production", Health: types.HealthHealthy},
		policyResultsErr: http.StatusInternalServerError,
		alertsErrCode:    http.StatusServiceUnavailable,
	}
	hub, _ := newRichFakeHub(t, state)
	client := newTestClient(t, hub)

	req := protocol.ReadResourceRequest{}
	req.Params.URI = resourceFleetSummaryURI
	res, err := client.ReadResource(context.Background(), req)
	if err != nil {
		t.Fatalf("ReadResource(fleet/summary) error = %v", err)
	}
	textContent, ok := protocol.AsTextResourceContents(res.Contents[0])
	if !ok {
		t.Fatalf("fleet/summary content is not text: %#v", res.Contents[0])
	}
	var summary fleetSummaryResource
	if err := json.Unmarshal([]byte(textContent.Text), &summary); err != nil {
		t.Fatalf("decode fleet/summary JSON: %v", err)
	}
	if summary.ClusterCount != 1 || len(summary.Warnings) != 2 {
		t.Fatalf("degraded fleet/summary = %#v, want 1 cluster and 2 warnings", summary)
	}
}

func TestFleetSummaryResourceMarksTruncatedFiringAlerts(t *testing.T) {
	alerts := make([]types.Alert, maxAlertsLimit)
	for i := range alerts {
		alerts[i] = types.Alert{
			ID:        fmt.Sprintf("alert-%d", i),
			ClusterID: "cluster-1",
			Status:    types.AlertStatusFiring,
			Severity:  types.AlertSeverityCritical,
		}
	}
	state := &richFakeHub{
		cluster: types.Cluster{ID: "cluster-1", Name: "production", Health: types.HealthUnreachable},
		alerts:  alerts,
	}
	hub, _ := newRichFakeHub(t, state)
	client := newTestClient(t, hub)

	req := protocol.ReadResourceRequest{}
	req.Params.URI = resourceFleetSummaryURI
	res, err := client.ReadResource(context.Background(), req)
	if err != nil {
		t.Fatalf("ReadResource(fleet/summary) error = %v", err)
	}
	textContent, ok := protocol.AsTextResourceContents(res.Contents[0])
	if !ok {
		t.Fatalf("fleet/summary content is not text: %#v", res.Contents[0])
	}
	var summary fleetSummaryResource
	if err := json.Unmarshal([]byte(textContent.Text), &summary); err != nil {
		t.Fatalf("decode fleet/summary JSON: %v", err)
	}
	if summary.FiringAlertsCount != maxAlertsLimit || !summary.FiringAlertsTruncated {
		t.Fatalf("fleet/summary = %#v, want firingAlertsCount=%d and firingAlertsTruncated=true", summary, maxAlertsLimit)
	}
	if !strings.Contains(strings.Join(summary.Warnings, "\n"), "query cap") {
		t.Fatalf("warnings = %#v, want cap truncation warning", summary.Warnings)
	}

	// Verify omitzero omits zero-value uiUrls cleanly.
	raw, err := json.Marshal(fleetSummaryResource{Clusters: []types.Cluster{}})
	if err != nil {
		t.Fatalf("marshal empty fleetSummaryResource: %v", err)
	}
	if strings.Contains(string(raw), `"uiUrls"`) {
		t.Fatalf("zero uiUrls was not omitted: %s", string(raw))
	}
}
