package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/1solomonwakhungu/kfleet/internal/mcp/hubclient"
	"github.com/1solomonwakhungu/kfleet/pkg/api"
	"github.com/1solomonwakhungu/kfleet/pkg/types"
	mcpclient "github.com/mark3labs/mcp-go/client"
	protocol "github.com/mark3labs/mcp-go/mcp"
)

func TestCrashloopPods(t *testing.T) {
	cluster := types.Cluster{ID: "cluster-1", Name: "production"}
	pods := []types.Pod{
		{Name: "crashing", Phase: "CrashLoopBackOff"},
		{Name: "restarting", Phase: "Running", RestartCount: highRestartCount},
		{Name: "healthy", Phase: "Running", RestartCount: highRestartCount - 1},
	}
	found := crashloopPods(cluster, pods)
	if len(found) != 2 {
		t.Fatalf("crashloopPods() = %#v, want two pods", found)
	}
	if found[0].ClusterID != cluster.ID || found[0].ClusterName != cluster.Name {
		t.Fatalf("cluster identity = %#v, want %#v", found[0], cluster)
	}
}

func TestFindClusterByNameOrID(t *testing.T) {
	clusters := []types.Cluster{{ID: "cluster-1", Name: "Production"}}
	for _, query := range []string{"cluster-1", "production"} {
		if _, ok := findCluster(clusters, query); !ok {
			t.Errorf("findCluster(%q) did not find cluster", query)
		}
	}
}

// newTestClient starts an in-process MCP client against a server backed by
// hub, which may be nil for tests that never call a hub-backed tool.
func newTestClient(t *testing.T, hub *hubclient.Client) *mcpclient.Client {
	t.Helper()
	server := NewServer(hub)
	client, err := mcpclient.NewInProcessClient(server.server)
	if err != nil {
		t.Fatalf("NewInProcessClient() error = %v", err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("client.Close() error = %v", err)
		}
	})
	ctx := context.Background()
	if err := client.Start(ctx); err != nil {
		t.Fatalf("client.Start() error = %v", err)
	}
	initialize := protocol.InitializeRequest{}
	initialize.Params.ProtocolVersion = protocol.LATEST_PROTOCOL_VERSION
	initialize.Params.ClientInfo = protocol.Implementation{Name: "test", Version: "1"}
	if _, err := client.Initialize(ctx, initialize); err != nil {
		t.Fatalf("client.Initialize() error = %v", err)
	}
	return client
}

func TestRegistersTools(t *testing.T) {
	client := newTestClient(t, nil)
	result, err := client.ListTools(context.Background(), protocol.ListToolsRequest{})
	if err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}
	wantTools := []string{
		"list_clusters",
		"get_cluster_status",
		"find_crashloop_pods",
		"get_events",
		"get_pods",
		"get_deployments",
		"get_services",
		"get_policy_results",
		"get_alerts",
		"diagnose_cluster",
		"get_recent_events",
		"list_namespaces",
		"get_pod_logs",
	}
	if len(result.Tools) != len(wantTools) {
		t.Fatalf("ListTools() returned %d tools, want %d", len(result.Tools), len(wantTools))
	}
	registered := make(map[string]protocol.Tool, len(result.Tools))
	for _, tool := range result.Tools {
		registered[tool.Name] = tool
	}
	for _, name := range wantTools {
		tool, ok := registered[name]
		if !ok {
			t.Errorf("%s not registered: %#v", name, result.Tools)
			continue
		}
		ann := tool.Annotations
		if ann.ReadOnlyHint == nil || !*ann.ReadOnlyHint {
			t.Errorf("tool %s ReadOnlyHint = %v, want true", name, ann.ReadOnlyHint)
		}
		if ann.DestructiveHint == nil || *ann.DestructiveHint {
			t.Errorf("tool %s DestructiveHint = %v, want false", name, ann.DestructiveHint)
		}
		if ann.IdempotentHint == nil || !*ann.IdempotentHint {
			t.Errorf("tool %s IdempotentHint = %v, want true", name, ann.IdempotentHint)
		}
		if ann.OpenWorldHint == nil || *ann.OpenWorldHint {
			t.Errorf("tool %s OpenWorldHint = %v, want false", name, ann.OpenWorldHint)
		}
	}
}

// fakeHub serves the hub endpoints the log and namespace tools call. Each
// log request is recorded so tests can assert the forwarded options.
type fakeHub struct {
	mu        sync.Mutex
	logQuery  url.Values
	logPath   string
	logStream string
	logStatus int
	// agentVersion is reported for the fake cluster.
	agentVersion string
}

func newFakeHub(t *testing.T, hub *fakeHub) *hubclient.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v1/clusters":
			_ = json.NewEncoder(w).Encode(api.ListClustersResponse{Clusters: []types.Cluster{{ID: "cluster-1", Name: "production", AgentVersion: hub.agentVersion}}})
		case r.URL.Path == "/api/v1/clusters/cluster-1/namespaces":
			_ = json.NewEncoder(w).Encode([]string{"apps", "kube-system"})
		case strings.HasSuffix(r.URL.Path, "/logs"):
			hub.mu.Lock()
			hub.logQuery, hub.logPath = r.URL.Query(), r.URL.Path
			stream, status := hub.logStream, hub.logStatus
			hub.mu.Unlock()
			if status != 0 {
				w.WriteHeader(status)
				_ = json.NewEncoder(w).Encode(api.ErrorResponse{Error: "no agent is connected for this cluster"})
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprint(w, stream)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	client, err := hubclient.New(server.URL, "token")
	if err != nil {
		t.Fatalf("hubclient.New() error = %v", err)
	}
	return client
}

func callTool(t *testing.T, client *mcpclient.Client, name string, arguments map[string]any) *protocol.CallToolResult {
	t.Helper()
	request := protocol.CallToolRequest{}
	request.Params.Name = name
	request.Params.Arguments = arguments
	result, err := client.CallTool(context.Background(), request)
	if err != nil {
		t.Fatalf("CallTool(%s) error = %v", name, err)
	}
	return result
}

func resultText(t *testing.T, result *protocol.CallToolResult) string {
	t.Helper()
	for _, content := range result.Content {
		if text, ok := protocol.AsTextContent(content); ok {
			return text.Text
		}
	}
	t.Fatalf("result has no text content: %#v", result.Content)
	return ""
}

func decodeResult[T any](t *testing.T, result *protocol.CallToolResult) T {
	t.Helper()
	if result.IsError {
		t.Fatalf("tool returned error: %s", resultText(t, result))
	}
	var value T
	if err := json.Unmarshal([]byte(resultText(t, result)), &value); err != nil {
		t.Fatalf("decode tool result error = %v", err)
	}
	return value
}

func TestListNamespacesTool(t *testing.T) {
	client := newTestClient(t, newFakeHub(t, &fakeHub{}))
	got := decodeResult[struct {
		Namespaces []string `json:"namespaces"`
		Count      int      `json:"count"`
	}](t, callTool(t, client, "list_namespaces", map[string]any{"cluster": "production"}))
	if got.Count != 2 || strings.Join(got.Namespaces, ",") != "apps,kube-system" {
		t.Fatalf("list_namespaces = %#v, want apps and kube-system", got)
	}
}

func TestGetPodLogsToolForwardsOptions(t *testing.T) {
	hub := &fakeHub{logStream: "data: starting\n\ndata: panic: boom\n\nevent: end\ndata: {}\n\n"}
	client := newTestClient(t, newFakeHub(t, hub))
	got := decodeResult[podLogs](t, callTool(t, client, "get_pod_logs", map[string]any{
		"cluster": "production", "namespace": "apps", "pod": "api-7f9", "container": "app",
		"tailLines": 40, "previous": true, "sinceSeconds": 300,
	}))
	if got.Logs != "starting\npanic: boom" || got.LineCount != 2 || got.Truncated {
		t.Fatalf("get_pod_logs = %#v, want two lines", got)
	}
	if got.Cluster.ID != "cluster-1" || got.Namespace != "apps" || got.Pod != "api-7f9" || got.Container != "app" || !got.Previous {
		t.Fatalf("get_pod_logs identity = %#v", got)
	}

	hub.mu.Lock()
	defer hub.mu.Unlock()
	if hub.logPath != "/api/v1/clusters/cluster-1/pods/apps/api-7f9/logs" {
		t.Fatalf("log path = %q", hub.logPath)
	}
	want := map[string]string{"follow": "false", "container": "app", "tailLines": "40", "previous": "true", "sinceSeconds": "300"}
	for key, value := range want {
		if got := hub.logQuery.Get(key); got != value {
			t.Errorf("query %s = %q, want %q", key, got, value)
		}
	}
}

func TestGetPodLogsToolWarnsWhenAgentIgnoresPrevious(t *testing.T) {
	tests := map[string]struct {
		agentVersion string
		wantNote     bool
	}{
		"old release":         {agentVersion: "0.1.2", wantNote: true},
		"old release with v":  {agentVersion: "v0.1.2", wantNote: true},
		"supporting release":  {agentVersion: "v0.2.0"},
		"development build":   {agentVersion: "dev"},
		"unknown agent build": {},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			hub := &fakeHub{logStream: "data: line\n\nevent: end\ndata: {}\n\n", agentVersion: tt.agentVersion}
			client := newTestClient(t, newFakeHub(t, hub))
			got := decodeResult[podLogs](t, callTool(t, client, "get_pod_logs", map[string]any{
				"cluster": "production", "namespace": "apps", "pod": "api", "previous": true,
			}))
			if hasNote := strings.Contains(got.Note, "ignores previous"); hasNote != tt.wantNote {
				t.Fatalf("note = %q, want old-agent warning %v", got.Note, tt.wantNote)
			}
		})
	}
}

func TestGetPodLogsToolDefaults(t *testing.T) {
	hub := &fakeHub{logStream: "event: end\ndata: {}\n\n"}
	client := newTestClient(t, newFakeHub(t, hub))
	got := decodeResult[podLogs](t, callTool(t, client, "get_pod_logs", map[string]any{
		"cluster": "cluster-1", "namespace": "apps", "pod": "api",
	}))
	if got.LineCount != 0 || got.Previous || !strings.Contains(got.Note, "previous=true") {
		t.Fatalf("get_pod_logs = %#v, want empty output with a previous=true hint", got)
	}
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if got := hub.logQuery.Get("tailLines"); got != strconv.Itoa(defaultPodLogTailLines) {
		t.Fatalf("tailLines = %q, want default %d", got, defaultPodLogTailLines)
	}
	if hub.logQuery.Has("previous") || hub.logQuery.Has("sinceSeconds") || hub.logQuery.Has("container") {
		t.Fatalf("query = %v, want unset options omitted", hub.logQuery)
	}
}

func TestGetPodLogsToolRejectsInvalidArguments(t *testing.T) {
	client := newTestClient(t, newFakeHub(t, &fakeHub{}))
	tests := map[string]struct {
		arguments map[string]any
		want      string
	}{
		"missing pod":     {map[string]any{"cluster": "production", "namespace": "apps"}, "namespace and pod are required"},
		"missing cluster": {map[string]any{"namespace": "apps", "pod": "api"}, "cluster is required"},
		"unknown cluster": {map[string]any{"cluster": "staging", "namespace": "apps", "pod": "api"}, `cluster "staging" was not found`},
		"tail too large":  {map[string]any{"cluster": "production", "namespace": "apps", "pod": "api", "tailLines": maxPodLogTailLines + 1}, "tailLines must be between 1 and 1000"},
		"tail zero":       {map[string]any{"cluster": "production", "namespace": "apps", "pod": "api", "tailLines": 0}, "tailLines must be between 1 and 1000"},
		"negative since":  {map[string]any{"cluster": "production", "namespace": "apps", "pod": "api", "sinceSeconds": -1}, "sinceSeconds must be zero or a positive"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			result := callTool(t, client, "get_pod_logs", tt.arguments)
			if !result.IsError || !strings.Contains(resultText(t, result), tt.want) {
				t.Fatalf("get_pod_logs result = %#v, want error containing %q", result, tt.want)
			}
		})
	}
}

func TestGetPodLogsToolReportsHubErrors(t *testing.T) {
	client := newTestClient(t, newFakeHub(t, &fakeHub{logStatus: http.StatusServiceUnavailable}))
	result := callTool(t, client, "get_pod_logs", map[string]any{"cluster": "production", "namespace": "apps", "pod": "api"})
	if !result.IsError || !strings.Contains(resultText(t, result), "no agent is connected") {
		t.Fatalf("get_pod_logs result = %#v, want hub error", result)
	}
}

func TestNewestLinesWithin(t *testing.T) {
	lines := []string{"aaaa", "bbbb", "cccc"}
	if kept, truncated := newestLinesWithin(lines, 14); truncated || len(kept) != 3 {
		t.Fatalf("newestLinesWithin(14) = %#v, %t, want all lines", kept, truncated)
	}
	kept, truncated := newestLinesWithin(lines, 13)
	if !truncated || strings.Join(kept, ",") != "bbbb,cccc" {
		t.Fatalf("newestLinesWithin(13) = %#v, %t, want newest two lines", kept, truncated)
	}
}

func TestGetPodLogsToolTruncatesLargeOutput(t *testing.T) {
	line := strings.Repeat("x", 1023)
	var stream strings.Builder
	total := maxPodLogBytes/1024 + 10
	for i := 0; i < total; i++ {
		stream.WriteString("data: " + line + "\n\n")
	}
	stream.WriteString("event: end\ndata: {}\n\n")
	client := newTestClient(t, newFakeHub(t, &fakeHub{logStream: stream.String()}))
	got := decodeResult[podLogs](t, callTool(t, client, "get_pod_logs", map[string]any{
		"cluster": "production", "namespace": "apps", "pod": "api", "tailLines": maxPodLogTailLines,
	}))
	if !got.Truncated || len(got.Logs) > maxPodLogBytes || got.LineCount != maxPodLogBytes/1024 {
		t.Fatalf("truncated=%t bytes=%d lines=%d, want output capped at %d bytes", got.Truncated, len(got.Logs), got.LineCount, maxPodLogBytes)
	}
	if !strings.Contains(got.Note, "dropped the 10 oldest lines") {
		t.Fatalf("note = %q, want dropped-line count", got.Note)
	}
}

type richFakeHub struct {
	cluster            types.Cluster
	nodes              []types.Node
	pods               []types.Pod
	events             []types.Event
	deployments        []types.Deployment
	services           []types.Service
	policies           []types.Policy
	policyResults      api.PolicyResultsResponse
	alerts             []types.Alert
	deploymentsErrCode int
	policyResultsErr   int
	alertsErrCode      int
	lastPolicyPath     string
	lastPolicyQuery    url.Values
	lastAlertsQuery    url.Values
	lastDeploymentsNS  string
	lastServicesNS     string
	mu                 sync.Mutex
}

func newRichFakeHub(t *testing.T, state *richFakeHub) (*hubclient.Client, string) {
	t.Helper()
	if state.cluster.ID == "" {
		state.cluster = types.Cluster{ID: "cluster-1", Name: "production", Health: types.HealthDegraded, Version: "v1.31.4"}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/clusters":
			_ = json.NewEncoder(w).Encode(api.ListClustersResponse{Clusters: []types.Cluster{state.cluster}})
		case "/api/v1/clusters/" + state.cluster.ID + "/status":
			_ = json.NewEncoder(w).Encode(api.ClusterStatusResponse{Cluster: state.cluster, Nodes: state.nodes})
		case "/api/v1/clusters/" + state.cluster.ID + "/pods":
			_ = json.NewEncoder(w).Encode(state.pods)
		case "/api/v1/clusters/" + state.cluster.ID + "/events":
			_ = json.NewEncoder(w).Encode(state.events)
		case "/api/v1/clusters/" + state.cluster.ID + "/deployments":
			state.mu.Lock()
			state.lastDeploymentsNS = r.URL.Query().Get("namespace")
			errCode := state.deploymentsErrCode
			state.mu.Unlock()
			if errCode != 0 {
				w.WriteHeader(errCode)
				_ = json.NewEncoder(w).Encode(api.ErrorResponse{Error: "deployments backend unavailable"})
				return
			}
			_ = json.NewEncoder(w).Encode(state.deployments)
		case "/api/v1/clusters/" + state.cluster.ID + "/services":
			state.mu.Lock()
			state.lastServicesNS = r.URL.Query().Get("namespace")
			state.mu.Unlock()
			_ = json.NewEncoder(w).Encode(state.services)
		case "/api/v1/policies":
			_ = json.NewEncoder(w).Encode(api.PolicyListResponse{Policies: state.policies})
		case "/api/v1/policies/results", "/api/v1/clusters/" + state.cluster.ID + "/policy-results":
			state.mu.Lock()
			state.lastPolicyPath = r.URL.Path
			state.lastPolicyQuery = r.URL.Query()
			errCode := state.policyResultsErr
			state.mu.Unlock()
			if errCode != 0 {
				w.WriteHeader(errCode)
				_ = json.NewEncoder(w).Encode(api.ErrorResponse{Error: "policy engine unavailable"})
				return
			}
			_ = json.NewEncoder(w).Encode(state.policyResults)
		case "/api/v1/alerts":
			state.mu.Lock()
			state.lastAlertsQuery = r.URL.Query()
			errCode := state.alertsErrCode
			state.mu.Unlock()
			if errCode != 0 {
				w.WriteHeader(errCode)
				_ = json.NewEncoder(w).Encode(api.ErrorResponse{Error: "alert store unavailable"})
				return
			}
			statusFilter := r.URL.Query().Get("status")
			filtered := make([]types.Alert, 0, len(state.alerts))
			for _, a := range state.alerts {
				if statusFilter == "" || string(a.Status) == statusFilter {
					filtered = append(filtered, a)
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"alerts": filtered})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	client, err := hubclient.New(server.URL, "token")
	if err != nil {
		t.Fatalf("hubclient.New() error = %v", err)
	}
	return client, server.URL
}

func TestGetDeploymentsTool(t *testing.T) {
	state := &richFakeHub{
		deployments: []types.Deployment{
			{Name: "payments-api", Namespace: "payments", DesiredReplicas: 3, AvailableReplicas: 1},
		},
	}
	hub, baseURL := newRichFakeHub(t, state)
	client := newTestClient(t, hub)

	got := decodeResult[struct {
		Cluster     types.Cluster      `json:"cluster"`
		Deployments []types.Deployment `json:"deployments"`
		Count       int                `json:"count"`
		UIURL       string             `json:"uiUrl"`
	}](t, callTool(t, client, "get_deployments", map[string]any{
		"cluster":   "production",
		"namespace": "payments",
	}))

	if got.Count != 1 || len(got.Deployments) != 1 || got.Deployments[0].Name != "payments-api" {
		t.Fatalf("get_deployments = %#v, want payments-api", got)
	}
	wantURL := baseURL + "/clusters/cluster-1?namespace=payments&tab=deployments"
	if got.UIURL != wantURL {
		t.Fatalf("uiUrl = %q, want %q", got.UIURL, wantURL)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.lastDeploymentsNS != "payments" {
		t.Fatalf("forwarded namespace = %q, want payments", state.lastDeploymentsNS)
	}
}

func TestGetServicesTool(t *testing.T) {
	state := &richFakeHub{
		services: []types.Service{
			{Name: "payments-svc", Namespace: "payments", Type: "ClusterIP", ClusterIP: "10.0.0.5"},
		},
	}
	hub, baseURL := newRichFakeHub(t, state)
	client := newTestClient(t, hub)

	got := decodeResult[struct {
		Cluster  types.Cluster   `json:"cluster"`
		Services []types.Service `json:"services"`
		Count    int             `json:"count"`
		UIURL    string          `json:"uiUrl"`
	}](t, callTool(t, client, "get_services", map[string]any{
		"cluster":   "production",
		"namespace": "payments",
	}))

	if got.Count != 1 || len(got.Services) != 1 || got.Services[0].Name != "payments-svc" {
		t.Fatalf("get_services = %#v, want payments-svc", got)
	}
	wantURL := baseURL + "/clusters/cluster-1?namespace=payments&tab=services"
	if got.UIURL != wantURL {
		t.Fatalf("uiUrl = %q, want %q", got.UIURL, wantURL)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.lastServicesNS != "payments" {
		t.Fatalf("forwarded namespace = %q, want payments", state.lastServicesNS)
	}
}

func TestGetPolicyResultsTool(t *testing.T) {
	state := &richFakeHub{
		policyResults: api.PolicyResultsResponse{
			Results: []types.PolicyResult{
				{
					PolicyID:   "no-privileged-containers",
					PolicyName: "No privileged containers",
					Severity:   types.SeverityCritical,
					Status:     types.PolicyFail,
					Subject:    types.PolicySubject{ClusterID: "cluster-1", ClusterName: "production", Namespace: "payments", Name: "payments-api"},
				},
			},
			Summary: types.PolicySummary{Total: 1, ClusterCount: 1},
		},
	}
	hub, baseURL := newRichFakeHub(t, state)
	client := newTestClient(t, hub)

	// Fleet-wide call
	fleet := decodeResult[struct {
		Results []types.PolicyResult `json:"results"`
		Summary types.PolicySummary  `json:"summary"`
		Count   int                  `json:"count"`
		UIURL   string               `json:"uiUrl"`
	}](t, callTool(t, client, "get_policy_results", map[string]any{
		"status":   "fail",
		"severity": "critical",
		"policyId": "no-privileged-containers",
	}))
	if fleet.Count != 1 || fleet.UIURL != baseURL+"/policies" {
		t.Fatalf("get_policy_results(fleet) = %#v", fleet)
	}
	state.mu.Lock()
	if state.lastPolicyPath != "/api/v1/policies/results" ||
		state.lastPolicyQuery.Get("status") != "fail" ||
		state.lastPolicyQuery.Get("severity") != "critical" ||
		state.lastPolicyQuery.Get("policyId") != "no-privileged-containers" {
		t.Fatalf("fleet policy request = %s?%s", state.lastPolicyPath, state.lastPolicyQuery.Encode())
	}
	state.mu.Unlock()

	// Cluster-scoped call
	scoped := decodeResult[struct {
		Cluster types.Cluster        `json:"cluster"`
		Results []types.PolicyResult `json:"results"`
		Count   int                  `json:"count"`
	}](t, callTool(t, client, "get_policy_results", map[string]any{
		"cluster": "production",
		"status":  "fail",
	}))
	if scoped.Cluster.ID != "cluster-1" || scoped.Count != 1 {
		t.Fatalf("get_policy_results(cluster) = %#v", scoped)
	}
	state.mu.Lock()
	if state.lastPolicyPath != "/api/v1/clusters/cluster-1/policy-results" {
		t.Fatalf("cluster policy path = %q", state.lastPolicyPath)
	}
	state.mu.Unlock()

	// Validation errors
	for _, tc := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"status": "bogus"}, "status must be pass, fail, unknown, or stale"},
		{map[string]any{"severity": "extreme"}, "severity must be low, medium, high, or critical"},
		{map[string]any{"cluster": "missing"}, `cluster "missing" was not found`},
	} {
		res := callTool(t, client, "get_policy_results", tc.args)
		if !res.IsError || !strings.Contains(resultText(t, res), tc.want) {
			t.Errorf("get_policy_results(%v) = %#v, want error %q", tc.args, res, tc.want)
		}
	}
}

func TestGetAlertsTool(t *testing.T) {
	state := &richFakeHub{
		alerts: []types.Alert{
			{ID: "a1", ClusterID: "cluster-1", Status: types.AlertStatusFiring, Severity: types.AlertSeverityCritical, Summary: "cluster unreachable"},
			{ID: "a2", ClusterID: "cluster-1", Status: types.AlertStatusResolved, Severity: types.AlertSeverityWarning, Summary: "recovered"},
		},
	}
	hub, baseURL := newRichFakeHub(t, state)
	client := newTestClient(t, hub)

	got := decodeResult[struct {
		Alerts []types.Alert `json:"alerts"`
		Count  int           `json:"count"`
		UIURL  string        `json:"uiUrl"`
	}](t, callTool(t, client, "get_alerts", map[string]any{
		"status": "firing",
		"limit":  10,
	}))
	if got.Count != 1 || len(got.Alerts) != 1 || got.Alerts[0].ID != "a1" {
		t.Fatalf("get_alerts = %#v, want 1 firing alert", got)
	}
	if got.UIURL != baseURL+"/alerts" {
		t.Fatalf("uiUrl = %q, want %s/alerts", got.UIURL, baseURL)
	}
	state.mu.Lock()
	if state.lastAlertsQuery.Get("status") != "firing" || state.lastAlertsQuery.Get("limit") != "10" {
		t.Fatalf("alerts query = %v", state.lastAlertsQuery)
	}
	state.mu.Unlock()

	for _, tc := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"status": "silenced"}, "status must be firing, acknowledged, or resolved"},
		{map[string]any{"limit": -1}, "limit must be between 1 and 500 (or 0 to use the default)"},
		{map[string]any{"limit": 501}, "limit must be between 1 and 500 (or 0 to use the default)"},
	} {
		res := callTool(t, client, "get_alerts", tc.args)
		if !res.IsError || !strings.Contains(resultText(t, res), tc.want) {
			t.Errorf("get_alerts(%v) = %#v, want error %q", tc.args, res, tc.want)
		}
	}
}

func TestDiagnoseClusterEnriched(t *testing.T) {
	state := &richFakeHub{
		cluster: types.Cluster{ID: "cluster-1", Name: "production", Health: types.HealthDegraded, Version: "v1.31.4"},
		nodes: []types.Node{
			{Name: "worker-1", Status: "Ready", Ready: true},
			{Name: "worker-2", Status: "NotReady", Ready: false},
		},
		pods: []types.Pod{
			{Name: "payments-api", Namespace: "default", Phase: "CrashLoopBackOff", RestartCount: 8},
			{Name: "healthy-pod", Namespace: "default", Phase: "Running", RestartCount: 0, Ready: true},
		},
		events: []types.Event{
			{Type: "Warning", Reason: "BackOff", Namespace: "default", Message: "Back-off restarting failed container"},
			{Type: "Normal", Reason: "Scheduled", Namespace: "default", Message: "Scheduled"},
		},
		deployments: []types.Deployment{
			{Name: "payments-api", Namespace: "default", DesiredReplicas: 2, AvailableReplicas: 1},
			{Name: "web", Namespace: "default", DesiredReplicas: 2, AvailableReplicas: 2},
			{Name: "scaled-zero", Namespace: "default", DesiredReplicas: 0, AvailableReplicas: 0},
		},
		policyResults: api.PolicyResultsResponse{
			Results: []types.PolicyResult{
				{PolicyID: "no-privileged", Status: types.PolicyFail, Severity: types.SeverityCritical},
				{PolicyID: "run-as-non-root", Status: types.PolicyFail, Severity: types.SeverityHigh},
				{PolicyID: "passing-check", Status: types.PolicyPass, Severity: types.SeverityLow},
			},
		},
		alerts: []types.Alert{
			{ID: "a1", ClusterID: "cluster-1", Status: types.AlertStatusFiring, Severity: types.AlertSeverityWarning, Summary: "production degraded"},
			{ID: "a2", ClusterID: "cluster-1", Status: types.AlertStatusAcknowledged, Severity: types.AlertSeverityCritical, Summary: "ack alert"},
			{ID: "a3", ClusterID: "cluster-1", Status: types.AlertStatusResolved, Severity: types.AlertSeverityWarning, Summary: "old resolved"},
			{ID: "a4", ClusterID: "other-cluster", Status: types.AlertStatusFiring, Severity: types.AlertSeverityCritical, Summary: "other cluster"},
		},
	}
	hub, baseURL := newRichFakeHub(t, state)
	client := newTestClient(t, hub)

	got := decodeResult[diagnosis](t, callTool(t, client, "diagnose_cluster", map[string]any{"cluster": "production"}))

	if got.Cluster.ID != "cluster-1" || len(got.Nodes) != 2 || len(got.Status.Nodes) != 2 {
		t.Fatalf("cluster/nodes = %#v", got)
	}
	if len(got.Crashloops) != 1 || got.Crashloops[0].Name != "payments-api" {
		t.Fatalf("crashloopPods = %#v, want payments-api", got.Crashloops)
	}
	if !strings.Contains(got.Crashloops[0].UIURL, "/clusters/cluster-1?") || !strings.Contains(got.Crashloops[0].UIURL, "tab=logs") {
		t.Fatalf("crashloop pod uiUrl = %q, want logs deep link", got.Crashloops[0].UIURL)
	}
	if len(got.WarningEvents) != 1 {
		t.Fatalf("warningEvents = %#v, want 1 warning event", got.WarningEvents)
	}
	if len(got.UnavailableDeployments) != 1 || got.UnavailableDeployments[0].Name != "payments-api" {
		t.Fatalf("unavailableDeployments = %#v, want only payments-api", got.UnavailableDeployments)
	}
	if len(got.FailingPolicies) != 2 {
		t.Fatalf("failingPolicies = %#v, want 2 failing policies", got.FailingPolicies)
	}
	if len(got.ActiveAlerts) != 2 {
		t.Fatalf("activeAlerts = %#v, want 2 active alerts for cluster-1", got.ActiveAlerts)
	}
	if got.UIURL != baseURL+"/clusters/cluster-1" {
		t.Fatalf("uiUrl = %q, want %s/clusters/cluster-1", got.UIURL, baseURL)
	}
	if len(got.Warnings) != 0 {
		t.Fatalf("warnings = %#v, want none", got.Warnings)
	}

	joinedSummary := strings.Join(got.Summary, "\n")
	for _, want := range []string{
		"Cluster production is degraded",
		"1 node not ready (worker-2)",
		"1 pod in CrashLoopBackOff (default/payments-api)",
		"1 deployment unavailable (default/payments-api 1/2)",
		"2 critical/high policy checks failing",
		"2 active alerts (1 firing, 1 acknowledged)",
		"1 Kubernetes Warning event",
	} {
		if !strings.Contains(joinedSummary, want) {
			t.Errorf("summary missing %q:\n%s", want, joinedSummary)
		}
	}
}

func TestDiagnoseClusterGracefulDegradation(t *testing.T) {
	state := &richFakeHub{
		cluster:            types.Cluster{ID: "cluster-1", Name: "production", Health: types.HealthHealthy},
		nodes:              []types.Node{{Name: "worker-1", Status: "Ready", Ready: true}},
		pods:               []types.Pod{{Name: "api", Namespace: "apps", Phase: "CrashLoopBackOff", RestartCount: 6}},
		deploymentsErrCode: http.StatusInternalServerError,
		policyResultsErr:   http.StatusServiceUnavailable,
		alertsErrCode:      http.StatusBadGateway,
	}
	hub, baseURL := newRichFakeHub(t, state)
	client := newTestClient(t, hub)

	got := decodeResult[diagnosis](t, callTool(t, client, "diagnose_cluster", map[string]any{"cluster": "production"}))
	if got.Cluster.ID != "cluster-1" || len(got.Crashloops) != 1 {
		t.Fatalf("diagnosis core data lost on partial failure: %#v", got)
	}
	if got.UIURL != baseURL+"/clusters/cluster-1" {
		t.Fatalf("uiUrl = %q, want cluster URL", got.UIURL)
	}
	if len(got.Warnings) < 3 {
		t.Fatalf("warnings = %#v, want warnings for deployments, policies, and alerts", got.Warnings)
	}
	joinedWarnings := strings.Join(got.Warnings, "\n")
	for _, want := range []string{"deployments", "policy results", "alerts"} {
		if !strings.Contains(joinedWarnings, want) {
			t.Errorf("warnings missing %q:\n%s", want, joinedWarnings)
		}
	}
}

func TestDiagnoseClusterHealthySummary(t *testing.T) {
	state := &richFakeHub{
		cluster:     types.Cluster{ID: "cluster-1", Name: "production", Health: types.HealthHealthy},
		nodes:       []types.Node{{Name: "worker-1", Status: "Ready", Ready: true}},
		pods:        []types.Pod{{Name: "api", Namespace: "apps", Phase: "Running", Ready: true}},
		deployments: []types.Deployment{{Name: "api", Namespace: "apps", DesiredReplicas: 2, AvailableReplicas: 2}},
	}
	hub, _ := newRichFakeHub(t, state)
	client := newTestClient(t, hub)

	got := decodeResult[diagnosis](t, callTool(t, client, "diagnose_cluster", map[string]any{"cluster": "production"}))
	if len(got.Summary) != 1 || !strings.Contains(got.Summary[0], "looks healthy") {
		t.Fatalf("summary = %#v, want single healthy summary line", got.Summary)
	}
}

func TestUIURLsOnExistingTools(t *testing.T) {
	state := &richFakeHub{
		cluster: types.Cluster{ID: "cluster 1/a", Name: "prod eu", Health: types.HealthHealthy},
		nodes:   []types.Node{{Name: "n1", Ready: true}},
		pods:    []types.Pod{{Name: "api", Namespace: "apps", Phase: "Running", Ready: true}},
		events:  []types.Event{{Type: "Warning", Reason: "OOM", Namespace: "apps"}},
	}
	hub, baseURL := newRichFakeHub(t, state)
	client := newTestClient(t, hub)

	statusRes := decodeResult[clusterStatusResult](t, callTool(t, client, "get_cluster_status", map[string]any{"cluster": "prod eu"}))
	if statusRes.UIURL != baseURL+"/clusters/cluster%201%2Fa" || len(statusRes.Nodes) != 1 {
		t.Fatalf("get_cluster_status = %#v", statusRes)
	}

	podsRes := decodeResult[struct {
		Pods  []types.Pod `json:"pods"`
		UIURL string      `json:"uiUrl"`
	}](t, callTool(t, client, "get_pods", map[string]any{"cluster": "prod eu", "namespace": "apps"}))
	if podsRes.UIURL != baseURL+"/clusters/cluster%201%2Fa?namespace=apps&tab=pods" {
		t.Fatalf("get_pods uiUrl = %q", podsRes.UIURL)
	}

	eventsRes := decodeResult[struct {
		Events []types.Event `json:"events"`
		UIURL  string        `json:"uiUrl"`
	}](t, callTool(t, client, "get_events", map[string]any{"cluster": "prod eu", "namespace": "apps"}))
	if eventsRes.UIURL != baseURL+"/clusters/cluster%201%2Fa?namespace=apps&tab=events" {
		t.Fatalf("get_events uiUrl = %q", eventsRes.UIURL)
	}
}

func TestDiagnoseClusterWarnsWhenAlertsReachCap(t *testing.T) {
	alerts := make([]types.Alert, diagnoseAlertsLimit)
	for i := range alerts {
		alerts[i] = types.Alert{
			ID:        fmt.Sprintf("firing-%d", i),
			ClusterID: "cluster-1",
			Status:    types.AlertStatusFiring,
			Severity:  types.AlertSeverityWarning,
		}
	}
	state := &richFakeHub{
		cluster: types.Cluster{ID: "cluster-1", Name: "production", Health: types.HealthDegraded},
		nodes:   []types.Node{{Name: "worker-1", Ready: true}},
		alerts:  alerts,
	}
	hub, _ := newRichFakeHub(t, state)
	client := newTestClient(t, hub)

	got := decodeResult[diagnosis](t, callTool(t, client, "diagnose_cluster", map[string]any{"cluster": "production"}))
	if len(got.ActiveAlerts) != diagnoseAlertsLimit {
		t.Fatalf("activeAlerts count = %d, want %d", len(got.ActiveAlerts), diagnoseAlertsLimit)
	}
	joinedWarnings := strings.Join(got.Warnings, "\n")
	if !strings.Contains(joinedWarnings, "query cap") || !strings.Contains(joinedWarnings, "firing alerts") {
		t.Fatalf("warnings = %#v, want firing alerts cap truncation warning", got.Warnings)
	}
}

func TestDiagnoseClusterReturnsErrorOnContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var cancelOnce sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/clusters":
			_ = json.NewEncoder(w).Encode(api.ListClustersResponse{
				Clusters: []types.Cluster{{ID: "cluster-1", Name: "production", Health: types.HealthHealthy}},
			})
		case "/api/v1/clusters/cluster-1/status":
			_ = json.NewEncoder(w).Encode(api.ClusterStatusResponse{
				Cluster: types.Cluster{ID: "cluster-1", Name: "production", Health: types.HealthHealthy},
				Nodes:   []types.Node{{Name: "n1", Ready: true}},
			})
		default:
			// Trigger caller context cancellation once optional sub-calls start.
			cancelOnce.Do(cancel)
			<-r.Context().Done()
		}
	}))
	defer server.Close()

	hub, err := hubclient.New(server.URL, "token")
	if err != nil {
		t.Fatalf("hubclient.New() error = %v", err)
	}
	handlers := &toolHandlers{hub: hub}
	req := protocol.CallToolRequest{}
	req.Params.Name = "diagnose_cluster"
	req.Params.Arguments = map[string]any{"cluster": "production"}

	res, err := handlers.diagnoseCluster(ctx, req)
	if err != nil {
		t.Fatalf("diagnoseCluster() unexpected transport error = %v", err)
	}
	if !res.IsError || !strings.Contains(resultText(t, res), "context canceled") {
		t.Fatalf("diagnoseCluster(canceled) = %#v, want tool error reporting context canceled", res)
	}
}
