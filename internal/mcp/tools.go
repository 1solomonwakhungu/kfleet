package mcp

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/1solomonwakhungu/kfleet/internal/mcp/hubclient"
	"github.com/1solomonwakhungu/kfleet/pkg/api"
	"github.com/1solomonwakhungu/kfleet/pkg/types"
	protocol "github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
	"golang.org/x/mod/semver"
)

const (
	highRestartCount = 5

	// defaultPodLogTailLines and maxPodLogTailLines keep get_pod_logs output
	// small enough for a model's context window by default.
	defaultPodLogTailLines = 100
	maxPodLogTailLines     = 1000
	// maxPodLogBytes caps the log text returned by get_pod_logs. When the
	// lines exceed it, the oldest lines are dropped so the newest output
	// (usually the failure) survives.
	maxPodLogBytes = 256 << 10

	// maxAlertsLimit mirrors the hub's GET /api/v1/alerts maximum page size.
	maxAlertsLimit = 500
	// diagnoseAlertsLimit bounds each alert query issued during diagnose_cluster.
	diagnoseAlertsLimit = 200
)

type toolHandlers struct {
	hub *hubclient.Client
}

type crashloopPod struct {
	ClusterID   string `json:"clusterId"`
	ClusterName string `json:"clusterName"`
	UIURL       string `json:"uiUrl,omitempty"`
	types.Pod
}

type clusterStatusResult struct {
	api.ClusterStatusResponse
	UIURL string `json:"uiUrl,omitempty"`
}

type diagnosis struct {
	Cluster                types.Cluster             `json:"cluster"`
	Status                 api.ClusterStatusResponse `json:"status"`
	Nodes                  []types.Node              `json:"nodes"`
	Crashloops             []crashloopPod            `json:"crashloopPods"`
	WarningEvents          []types.Event             `json:"warningEvents"`
	UnavailableDeployments []types.Deployment        `json:"unavailableDeployments"`
	FailingPolicies        []types.PolicyResult      `json:"failingPolicies"`
	ActiveAlerts           []types.Alert             `json:"activeAlerts"`
	Summary                []string                  `json:"summary"`
	UIURL                  string                    `json:"uiUrl,omitempty"`
	Warnings               []string                  `json:"warnings,omitempty"`
}

// readOnlyTool builds a tool declaration stamped with read-only MCP annotations
// so AI clients can auto-approve safe diagnostic calls without confirmation friction.
func readOnlyTool(name string, opts ...protocol.ToolOption) protocol.Tool {
	allOpts := make([]protocol.ToolOption, 0, len(opts)+4)
	allOpts = append(allOpts,
		protocol.WithReadOnlyHintAnnotation(true),
		protocol.WithDestructiveHintAnnotation(false),
		protocol.WithIdempotentHintAnnotation(true),
		protocol.WithOpenWorldHintAnnotation(false),
	)
	allOpts = append(allOpts, opts...)
	return protocol.NewTool(name, allOpts...)
}

func registerTools(server *mcpserver.MCPServer, hub *hubclient.Client) {
	handlers := &toolHandlers{hub: hub}
	tools := []mcpserver.ServerTool{
		{
			Tool: readOnlyTool("list_clusters",
				protocol.WithDescription("List every kfleet-managed cluster with its health, Kubernetes version, node count, and pod count.")),
			Handler: handlers.listClusters,
		},
		{
			Tool: readOnlyTool("get_cluster_status",
				protocol.WithDescription("Get the latest complete status snapshot and node details for a cluster by name or ID."),
				protocol.WithString("cluster", protocol.Required(), protocol.Description("Cluster name or ID"))),
			Handler: handlers.getClusterStatus,
		},
		{
			Tool: readOnlyTool("find_crashloop_pods",
				protocol.WithDescription("Find pods in CrashLoopBackOff or with at least five container restarts, across one cluster or the entire fleet."),
				protocol.WithString("cluster", protocol.Description("Optional cluster name or ID; omit to scan all clusters"))),
			Handler: handlers.findCrashloopPods,
		},
		{
			Tool: readOnlyTool("get_events",
				protocol.WithDescription("Get Kubernetes events for a cluster, optionally filtered by namespace and event type."),
				protocol.WithString("cluster", protocol.Required(), protocol.Description("Cluster name or ID")),
				protocol.WithString("namespace", protocol.Description("Optional Kubernetes namespace")),
				protocol.WithString("type", protocol.Enum("Normal", "Warning"), protocol.Description("Optional event type"))),
			Handler: handlers.getEvents,
		},
		{
			Tool: readOnlyTool("get_pods",
				protocol.WithDescription("List pods in a cluster, optionally limited to a Kubernetes namespace."),
				protocol.WithString("cluster", protocol.Required(), protocol.Description("Cluster name or ID")),
				protocol.WithString("namespace", protocol.Description("Optional Kubernetes namespace"))),
			Handler: handlers.getPods,
		},
		{
			Tool: readOnlyTool("get_deployments",
				protocol.WithDescription("List deployments in a cluster with replica readiness and images, optionally limited to a Kubernetes namespace."),
				protocol.WithString("cluster", protocol.Required(), protocol.Description("Cluster name or ID")),
				protocol.WithString("namespace", protocol.Description("Optional Kubernetes namespace"))),
			Handler: handlers.getDeployments,
		},
		{
			Tool: readOnlyTool("get_services",
				protocol.WithDescription("List Kubernetes services in a cluster, optionally limited to a Kubernetes namespace."),
				protocol.WithString("cluster", protocol.Required(), protocol.Description("Cluster name or ID")),
				protocol.WithString("namespace", protocol.Description("Optional Kubernetes namespace"))),
			Handler: handlers.getServices,
		},
		{
			Tool: readOnlyTool("get_policy_results",
				protocol.WithDescription("Evaluate built-in read-only drift and security policies across the fleet or a single cluster, optionally filtered by status, severity, or policy ID."),
				protocol.WithString("cluster", protocol.Description("Optional cluster name or ID; omit for fleet-wide policy results")),
				protocol.WithString("status", protocol.Enum("pass", "fail", "unknown", "stale"), protocol.Description("Optional evaluation status filter")),
				protocol.WithString("severity", protocol.Enum("low", "medium", "high", "critical"), protocol.Description("Optional policy severity filter")),
				protocol.WithString("policyId", protocol.Description("Optional policy ID filter"))),
			Handler: handlers.getPolicyResults,
		},
		{
			Tool: readOnlyTool("get_alerts",
				protocol.WithDescription("List durable fleet health alerts, optionally filtered by lifecycle status and limited in count."),
				protocol.WithString("status", protocol.Enum("firing", "acknowledged", "resolved"), protocol.Description("Optional alert status filter")),
				protocol.WithNumber("limit", protocol.Description("Maximum number of alerts to return (default 100, max 500)"))),
			Handler: handlers.getAlerts,
		},
		{
			Tool: readOnlyTool("diagnose_cluster",
				protocol.WithDescription("Diagnose a cluster by combining its status, nodes, crashlooping pods, Warning events, unavailable deployments, failing policies, active alerts, plain-English summary, and direct kfleet UI link."),
				protocol.WithString("cluster", protocol.Required(), protocol.Description("Cluster name or ID"))),
			Handler: handlers.diagnoseCluster,
		},
		{
			Tool: readOnlyTool("get_recent_events",
				protocol.WithDescription("Get recent operational timeline events (registration, approval, heartbeat state changes, version changes, reconnects, policy findings) for one cluster or the entire fleet."),
				protocol.WithString("cluster", protocol.Description("Optional cluster name or ID; omit for a fleet-wide timeline")),
				protocol.WithString("since", protocol.Description("Optional RFC3339 timestamp; only events at or after this time")),
				protocol.WithString("until", protocol.Description("Optional RFC3339 timestamp; only events strictly before this time")),
				protocol.WithNumber("before", protocol.Description("Optional positive cursor from nextCursor for the next older page")),
				protocol.WithNumber("limit", protocol.Description("Maximum number of events to return (default 50, max 500)"))),
			Handler: handlers.getTimeline,
		},
		{
			Tool: readOnlyTool("list_namespaces",
				protocol.WithDescription("List the Kubernetes namespaces in a cluster's latest snapshot."),
				protocol.WithString("cluster", protocol.Required(), protocol.Description("Cluster name or ID"))),
			Handler: handlers.listNamespaces,
		},
		{
			Tool: readOnlyTool("get_pod_logs",
				protocol.WithDescription("Fetch recent logs for a pod container. Set previous=true to read the last terminated instance, which holds the crash reason for a CrashLoopBackOff pod."),
				protocol.WithString("cluster", protocol.Required(), protocol.Description("Cluster name or ID")),
				protocol.WithString("namespace", protocol.Required(), protocol.Description("Kubernetes namespace of the pod")),
				protocol.WithString("pod", protocol.Required(), protocol.Description("Pod name")),
				protocol.WithString("container", protocol.Description("Optional container name; required for pods with more than one container")),
				protocol.WithNumber("tailLines", protocol.Description("Number of most recent lines to return (default 100, max 1000)")),
				protocol.WithBoolean("previous", protocol.Description("Read logs from the previous terminated container instance (default false)")),
				protocol.WithNumber("sinceSeconds", protocol.Description("Optional; only return lines newer than this many seconds"))),
			Handler: handlers.getPodLogs,
		},
	}
	for i := range tools {
		tools[i].Handler = checkArguments(tools[i].Tool, tools[i].Handler)
	}
	server.AddTools(tools...)
}

// checkArguments rejects arguments the request accessors cannot read. They
// fall back to the default instead, so a filter would silently not apply.
// Unset (null or empty) arguments and numbers or booleans sent as text stay accepted.
func checkArguments(tool protocol.Tool, next mcpserver.ToolHandlerFunc) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, request protocol.CallToolRequest) (*protocol.CallToolResult, error) {
		for name, value := range request.GetArguments() {
			property, ok := tool.InputSchema.Properties[name].(map[string]any)
			if !ok || value == nil || value == "" {
				continue
			}
			switch property["type"] {
			case "string":
				if _, ok := value.(string); !ok {
					return protocol.NewToolResultError(name + " must be a string"), nil
				}
			case "number":
				number, isNumber := value.(float64)
				if isNumber && number == math.Trunc(number) {
					continue
				}
				if _, err := request.RequireInt(name); isNumber || err != nil {
					return protocol.NewToolResultError(name + " must be a whole number"), nil
				}
			case "boolean":
				if _, err := request.RequireBool(name); err != nil {
					return protocol.NewToolResultError(name + " must be true or false"), nil
				}
			}
		}
		return next(ctx, request)
	}
}

func (h *toolHandlers) hubBaseURL() string {
	if h == nil || h.hub == nil {
		return ""
	}
	return h.hub.HubBaseURL()
}

func uiPageURL(baseURL, path string) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return ""
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return baseURL + path
}

func uiClusterURL(baseURL, clusterID, tab, namespace string) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	clusterID = strings.TrimSpace(clusterID)
	if baseURL == "" || clusterID == "" {
		return ""
	}
	u := baseURL + "/clusters/" + url.PathEscape(clusterID)
	query := url.Values{}
	if tab = strings.TrimSpace(tab); tab != "" {
		query.Set("tab", tab)
	}
	if namespace = strings.TrimSpace(namespace); namespace != "" {
		query.Set("namespace", namespace)
	}
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	return u
}

func uiPodLogsURL(baseURL, clusterID, namespace, pod string) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	clusterID = strings.TrimSpace(clusterID)
	if baseURL == "" || clusterID == "" {
		return ""
	}
	u := baseURL + "/clusters/" + url.PathEscape(clusterID)
	query := url.Values{}
	query.Set("tab", "logs")
	namespace = strings.TrimSpace(namespace)
	pod = strings.TrimSpace(pod)
	if namespace != "" && pod != "" {
		query.Set("pod", namespace+"/"+pod)
	}
	return u + "?" + query.Encode()
}

func withUIURL(payload map[string]any, u string) map[string]any {
	if u != "" {
		payload["uiUrl"] = u
	}
	return payload
}

func (h *toolHandlers) listClusters(ctx context.Context, _ protocol.CallToolRequest) (*protocol.CallToolResult, error) {
	clusters, err := h.hub.ListClusters(ctx)
	if err != nil {
		return toolError("list clusters", err), nil
	}
	return jsonResult(withUIURL(map[string]any{
		"clusters": clusters,
		"count":    len(clusters),
	}, uiPageURL(h.hubBaseURL(), "/")))
}

func (h *toolHandlers) getClusterStatus(ctx context.Context, request protocol.CallToolRequest) (*protocol.CallToolResult, error) {
	cluster, result := h.requiredCluster(ctx, request)
	if result != nil {
		return result, nil
	}
	status, err := h.hub.GetClusterStatus(ctx, cluster.ID)
	if err != nil {
		return toolError("get cluster status", err), nil
	}
	return jsonResult(clusterStatusResult{
		ClusterStatusResponse: status,
		UIURL:                 uiClusterURL(h.hubBaseURL(), cluster.ID, "", ""),
	})
}

func (h *toolHandlers) findCrashloopPods(ctx context.Context, request protocol.CallToolRequest) (*protocol.CallToolResult, error) {
	clusterName := strings.TrimSpace(request.GetString("cluster", ""))
	clusters, err := h.hub.ListClusters(ctx)
	if err != nil {
		return toolError("list clusters", err), nil
	}
	uiURL := uiPageURL(h.hubBaseURL(), "/")
	if clusterName != "" {
		cluster, ok := findCluster(clusters, clusterName)
		if !ok {
			return protocol.NewToolResultError(fmt.Sprintf("cluster %q was not found", clusterName)), nil
		}
		clusters = []types.Cluster{cluster}
		uiURL = uiClusterURL(h.hubBaseURL(), cluster.ID, "pods", "")
	}

	found := make([]crashloopPod, 0)
	baseURL := h.hubBaseURL()
	for _, cluster := range clusters {
		pods, err := h.hub.GetPods(ctx, cluster.ID, "")
		if err != nil {
			return toolError("get pods for cluster "+cluster.Name, err), nil
		}
		found = append(found, crashloopPodsWithBaseURL(cluster, pods, baseURL)...)
	}
	return jsonResult(withUIURL(map[string]any{
		"pods":  found,
		"count": len(found),
	}, uiURL))
}

func (h *toolHandlers) getEvents(ctx context.Context, request protocol.CallToolRequest) (*protocol.CallToolResult, error) {
	cluster, result := h.requiredCluster(ctx, request)
	if result != nil {
		return result, nil
	}
	eventType := strings.TrimSpace(request.GetString("type", ""))
	if eventType != "" && !strings.EqualFold(eventType, "Normal") && !strings.EqualFold(eventType, "Warning") {
		return protocol.NewToolResultError("type must be Normal or Warning"), nil
	}
	namespace := strings.TrimSpace(request.GetString("namespace", ""))
	events, err := h.hub.GetEvents(ctx, cluster.ID, namespace)
	if err != nil {
		return toolError("get events", err), nil
	}
	if eventType != "" {
		filtered := make([]types.Event, 0, len(events))
		for _, event := range events {
			if strings.EqualFold(event.Type, eventType) {
				filtered = append(filtered, event)
			}
		}
		events = filtered
	}
	return jsonResult(withUIURL(map[string]any{
		"cluster": cluster,
		"events":  events,
		"count":   len(events),
	}, uiClusterURL(h.hubBaseURL(), cluster.ID, "events", namespace)))
}

func (h *toolHandlers) getPods(ctx context.Context, request protocol.CallToolRequest) (*protocol.CallToolResult, error) {
	cluster, result := h.requiredCluster(ctx, request)
	if result != nil {
		return result, nil
	}
	namespace := strings.TrimSpace(request.GetString("namespace", ""))
	pods, err := h.hub.GetPods(ctx, cluster.ID, namespace)
	if err != nil {
		return toolError("get pods", err), nil
	}
	return jsonResult(withUIURL(map[string]any{
		"cluster": cluster,
		"pods":    pods,
		"count":   len(pods),
	}, uiClusterURL(h.hubBaseURL(), cluster.ID, "pods", namespace)))
}

func (h *toolHandlers) getDeployments(ctx context.Context, request protocol.CallToolRequest) (*protocol.CallToolResult, error) {
	cluster, result := h.requiredCluster(ctx, request)
	if result != nil {
		return result, nil
	}
	namespace := strings.TrimSpace(request.GetString("namespace", ""))
	deployments, err := h.hub.GetDeployments(ctx, cluster.ID, namespace)
	if err != nil {
		return toolError("get deployments", err), nil
	}
	return jsonResult(withUIURL(map[string]any{
		"cluster":     cluster,
		"deployments": deployments,
		"count":       len(deployments),
	}, uiClusterURL(h.hubBaseURL(), cluster.ID, "deployments", namespace)))
}

func (h *toolHandlers) getServices(ctx context.Context, request protocol.CallToolRequest) (*protocol.CallToolResult, error) {
	cluster, result := h.requiredCluster(ctx, request)
	if result != nil {
		return result, nil
	}
	namespace := strings.TrimSpace(request.GetString("namespace", ""))
	services, err := h.hub.GetServices(ctx, cluster.ID, namespace)
	if err != nil {
		return toolError("get services", err), nil
	}
	return jsonResult(withUIURL(map[string]any{
		"cluster":  cluster,
		"services": services,
		"count":    len(services),
	}, uiClusterURL(h.hubBaseURL(), cluster.ID, "services", namespace)))
}

func (h *toolHandlers) getPolicyResults(ctx context.Context, request protocol.CallToolRequest) (*protocol.CallToolResult, error) {
	var scopedCluster *types.Cluster
	clusterID := ""
	if name := strings.TrimSpace(request.GetString("cluster", "")); name != "" {
		clusters, err := h.hub.ListClusters(ctx)
		if err != nil {
			return toolError("list clusters", err), nil
		}
		cluster, ok := findCluster(clusters, name)
		if !ok {
			return protocol.NewToolResultError(fmt.Sprintf("cluster %q was not found", name)), nil
		}
		scopedCluster = &cluster
		clusterID = cluster.ID
	}

	status := strings.ToLower(strings.TrimSpace(request.GetString("status", "")))
	if status != "" && !validPolicyStatus(status) {
		return protocol.NewToolResultError("status must be pass, fail, unknown, or stale"), nil
	}
	severity := strings.ToLower(strings.TrimSpace(request.GetString("severity", "")))
	if severity != "" && !validPolicySeverity(severity) {
		return protocol.NewToolResultError("severity must be low, medium, high, or critical"), nil
	}
	policyID := strings.TrimSpace(request.GetString("policyId", ""))

	res, err := h.hub.GetPolicyResults(ctx, hubclient.PolicyResultsQuery{
		ClusterID: clusterID,
		Status:    status,
		Severity:  severity,
		PolicyID:  policyID,
	})
	if err != nil {
		return toolError("get policy results", err), nil
	}

	payload := map[string]any{
		"results": res.Results,
		"summary": res.Summary,
		"count":   len(res.Results),
	}
	if scopedCluster != nil {
		payload["cluster"] = *scopedCluster
	}
	return jsonResult(withUIURL(payload, uiPageURL(h.hubBaseURL(), "/policies")))
}

func (h *toolHandlers) getAlerts(ctx context.Context, request protocol.CallToolRequest) (*protocol.CallToolResult, error) {
	status := strings.ToLower(strings.TrimSpace(request.GetString("status", "")))
	if status != "" && !validAlertStatus(status) {
		return protocol.NewToolResultError("status must be firing, acknowledged, or resolved"), nil
	}
	limit := request.GetInt("limit", 0)
	if limit < 0 || limit > maxAlertsLimit {
		return protocol.NewToolResultError(fmt.Sprintf("limit must be between 1 and %d (or 0 to use the default)", maxAlertsLimit)), nil
	}

	alerts, err := h.hub.ListAlerts(ctx, hubclient.AlertsQuery{
		Status: status,
		Limit:  limit,
	})
	if err != nil {
		return toolError("get alerts", err), nil
	}
	return jsonResult(withUIURL(map[string]any{
		"alerts": alerts,
		"count":  len(alerts),
	}, uiPageURL(h.hubBaseURL(), "/alerts")))
}

func (h *toolHandlers) diagnoseCluster(ctx context.Context, request protocol.CallToolRequest) (*protocol.CallToolResult, error) {
	cluster, result := h.requiredCluster(ctx, request)
	if result != nil {
		return result, nil
	}
	status, err := h.hub.GetClusterStatus(ctx, cluster.ID)
	if err != nil {
		return toolError("get cluster status", err), nil
	}

	nodes := status.Nodes
	if nodes == nil {
		nodes = make([]types.Node, 0)
	}

	baseURL := h.hubBaseURL()

	var (
		crashloops         = make([]crashloopPod, 0)
		podsWarning        string
		warningEvents      = make([]types.Event, 0)
		eventsWarning      string
		unavailDeployments = make([]types.Deployment, 0)
		deploymentsWarning string
		failingPolicies    = make([]types.PolicyResult, 0)
		policiesWarning    string
		activeAlerts       []types.Alert
		alertWarnings      []string
	)

	var wg sync.WaitGroup
	wg.Add(5)

	go func() {
		defer wg.Done()
		pods, err := h.hub.GetPods(ctx, cluster.ID, "")
		if err != nil {
			podsWarning = fmt.Sprintf("could not load pods: %v", err)
			return
		}
		crashloops = crashloopPodsWithBaseURL(cluster, pods, baseURL)
	}()

	go func() {
		defer wg.Done()
		events, err := h.hub.GetEvents(ctx, cluster.ID, "")
		if err != nil {
			eventsWarning = fmt.Sprintf("could not load events: %v", err)
			return
		}
		for _, event := range events {
			if strings.EqualFold(event.Type, "Warning") {
				warningEvents = append(warningEvents, event)
			}
		}
	}()

	go func() {
		defer wg.Done()
		deployments, err := h.hub.GetDeployments(ctx, cluster.ID, "")
		if err != nil {
			deploymentsWarning = fmt.Sprintf("could not load deployments: %v", err)
			return
		}
		unavailDeployments = unavailableDeployments(deployments)
	}()

	go func() {
		defer wg.Done()
		policyRes, err := h.hub.GetPolicyResults(ctx, hubclient.PolicyResultsQuery{
			ClusterID: cluster.ID,
			Status:    string(types.PolicyFail),
		})
		if err != nil {
			policiesWarning = fmt.Sprintf("could not load policy results: %v", err)
			return
		}
		for _, pr := range policyRes.Results {
			if pr.Status == types.PolicyFail {
				failingPolicies = append(failingPolicies, pr)
			}
		}
	}()

	go func() {
		defer wg.Done()
		activeAlerts, alertWarnings = h.clusterActiveAlerts(ctx, cluster.ID)
	}()

	wg.Wait()

	if err := ctx.Err(); err != nil {
		return toolError("diagnose cluster", err), nil
	}

	diagWarnings := make([]string, 0)
	for _, w := range []string{podsWarning, eventsWarning, deploymentsWarning, policiesWarning} {
		if w != "" {
			diagWarnings = append(diagWarnings, w)
		}
	}
	diagWarnings = append(diagWarnings, alertWarnings...)

	summary := buildDiagnosisSummary(
		cluster,
		nodes,
		crashloops,
		warningEvents,
		unavailDeployments,
		failingPolicies,
		activeAlerts,
		diagWarnings,
	)

	return jsonResult(diagnosis{
		Cluster:                cluster,
		Status:                 status,
		Nodes:                  nodes,
		Crashloops:             crashloops,
		WarningEvents:          warningEvents,
		UnavailableDeployments: unavailDeployments,
		FailingPolicies:        failingPolicies,
		ActiveAlerts:           activeAlerts,
		Summary:                summary,
		UIURL:                  uiClusterURL(baseURL, cluster.ID, "", ""),
		Warnings:               diagWarnings,
	})
}

func (h *toolHandlers) clusterActiveAlerts(ctx context.Context, clusterID string) ([]types.Alert, []string) {
	statuses := []types.AlertStatus{types.AlertStatusFiring, types.AlertStatusAcknowledged}
	type alertFetch struct {
		status types.AlertStatus
		alerts []types.Alert
		err    error
	}
	results := make([]alertFetch, len(statuses))

	var wg sync.WaitGroup
	for i, status := range statuses {
		wg.Add(1)
		go func(idx int, st types.AlertStatus) {
			defer wg.Done()
			alerts, err := h.hub.ListAlerts(ctx, hubclient.AlertsQuery{
				Status: string(st),
				Limit:  diagnoseAlertsLimit,
			})
			results[idx] = alertFetch{status: st, alerts: alerts, err: err}
		}(i, status)
	}
	wg.Wait()

	active := make([]types.Alert, 0)
	warnings := make([]string, 0)
	seen := make(map[string]struct{})
	for _, res := range results {
		if res.err != nil {
			warnings = append(warnings, fmt.Sprintf("could not load %s alerts: %v", res.status, res.err))
			continue
		}
		if len(res.alerts) >= diagnoseAlertsLimit {
			warnings = append(warnings, fmt.Sprintf("%s alerts reached the %d-item query cap; older %s alerts may be omitted", res.status, diagnoseAlertsLimit, res.status))
		}
		for _, alert := range res.alerts {
			if alert.ClusterID != clusterID {
				continue
			}
			if alert.Status != types.AlertStatusFiring && alert.Status != types.AlertStatusAcknowledged {
				continue
			}
			if _, ok := seen[alert.ID]; ok {
				continue
			}
			seen[alert.ID] = struct{}{}
			active = append(active, alert)
		}
	}
	return active, warnings
}

func unavailableDeployments(deployments []types.Deployment) []types.Deployment {
	result := make([]types.Deployment, 0)
	for _, d := range deployments {
		if d.AvailableReplicas < d.DesiredReplicas {
			result = append(result, d)
		}
	}
	return result
}

func buildDiagnosisSummary(
	cluster types.Cluster,
	nodes []types.Node,
	crashloops []crashloopPod,
	warningEvents []types.Event,
	unavailDeployments []types.Deployment,
	failingPolicies []types.PolicyResult,
	activeAlerts []types.Alert,
	warnings []string,
) []string {
	summary := make([]string, 0)

	switch cluster.Health {
	case types.HealthUnreachable:
		summary = append(summary, fmt.Sprintf("Cluster %s is unreachable (agent heartbeat timed out)", cluster.Name))
	case types.HealthDegraded:
		summary = append(summary, fmt.Sprintf("Cluster %s is degraded", cluster.Name))
	case types.HealthUnknown:
		summary = append(summary, fmt.Sprintf("Cluster %s health is unknown", cluster.Name))
	}

	notReadyNodes := make([]string, 0)
	for _, node := range nodes {
		if !node.Ready {
			notReadyNodes = append(notReadyNodes, node.Name)
		}
	}
	if len(notReadyNodes) > 0 {
		summary = append(summary, fmt.Sprintf("%d %s not ready (%s)", len(notReadyNodes), plural(len(notReadyNodes), "node", "nodes"), sampleNames(notReadyNodes, 3)))
	}

	crashing := make([]string, 0)
	restarting := make([]string, 0)
	for _, pod := range crashloops {
		label := qualifiedName(pod.Namespace, pod.Name)
		if strings.EqualFold(pod.Phase, "CrashLoopBackOff") {
			crashing = append(crashing, label)
		} else {
			restarting = append(restarting, label)
		}
	}
	if len(crashing) > 0 {
		summary = append(summary, fmt.Sprintf("%d %s in CrashLoopBackOff (%s)", len(crashing), plural(len(crashing), "pod", "pods"), sampleNames(crashing, 3)))
	}
	if len(restarting) > 0 {
		summary = append(summary, fmt.Sprintf("%d %s restarting repeatedly (%s)", len(restarting), plural(len(restarting), "pod", "pods"), sampleNames(restarting, 3)))
	}

	if len(unavailDeployments) > 0 {
		names := make([]string, 0, len(unavailDeployments))
		for _, d := range unavailDeployments {
			names = append(names, fmt.Sprintf("%s %d/%d", qualifiedName(d.Namespace, d.Name), d.AvailableReplicas, d.DesiredReplicas))
		}
		summary = append(summary, fmt.Sprintf("%d %s unavailable (%s)", len(unavailDeployments), plural(len(unavailDeployments), "deployment", "deployments"), sampleNames(names, 3)))
	}

	if len(failingPolicies) > 0 {
		critHigh := 0
		for _, p := range failingPolicies {
			if p.Severity == types.SeverityCritical || p.Severity == types.SeverityHigh {
				critHigh++
			}
		}
		switch {
		case critHigh > 0 && critHigh == len(failingPolicies):
			summary = append(summary, fmt.Sprintf("%d critical/high %s failing", critHigh, plural(critHigh, "policy check", "policy checks")))
		case critHigh > 0:
			summary = append(summary, fmt.Sprintf("%d %s failing (%d critical/high)", len(failingPolicies), plural(len(failingPolicies), "policy check", "policy checks"), critHigh))
		default:
			summary = append(summary, fmt.Sprintf("%d %s failing", len(failingPolicies), plural(len(failingPolicies), "policy check", "policy checks")))
		}
	}

	if len(activeAlerts) > 0 {
		firing, ack := 0, 0
		for _, alert := range activeAlerts {
			switch alert.Status {
			case types.AlertStatusFiring:
				firing++
			case types.AlertStatusAcknowledged:
				ack++
			}
		}
		switch {
		case firing > 0 && ack > 0:
			summary = append(summary, fmt.Sprintf("%d active alerts (%d firing, %d acknowledged)", len(activeAlerts), firing, ack))
		case firing > 0:
			summary = append(summary, fmt.Sprintf("%d firing %s", firing, plural(firing, "alert", "alerts")))
		default:
			summary = append(summary, fmt.Sprintf("%d acknowledged %s", ack, plural(ack, "alert", "alerts")))
		}
	}

	if len(warningEvents) > 0 {
		summary = append(summary, fmt.Sprintf("%d Kubernetes Warning %s", len(warningEvents), plural(len(warningEvents), "event", "events")))
	}

	if len(summary) == 0 {
		if len(warnings) > 0 {
			summary = append(summary, fmt.Sprintf("No issues detected in available signals for cluster %s (some optional checks could not be completed; see warnings)", cluster.Name))
		} else {
			summary = append(summary, fmt.Sprintf("Cluster %s looks healthy: all nodes ready with no crashlooping pods, unavailable deployments, active alerts, or failing policies", cluster.Name))
		}
	}

	return summary
}

func qualifiedName(namespace, name string) string {
	if namespace == "" {
		return name
	}
	return namespace + "/" + name
}

func plural(n int, singular, pluralForm string) string {
	if n == 1 {
		return singular
	}
	return pluralForm
}

func sampleNames(names []string, limit int) string {
	if len(names) <= limit {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s, +%d more", strings.Join(names[:limit], ", "), len(names)-limit)
}

func (h *toolHandlers) getTimeline(ctx context.Context, request protocol.CallToolRequest) (*protocol.CallToolResult, error) {
	clusterID := ""
	uiURL := uiPageURL(h.hubBaseURL(), "/")
	if name := strings.TrimSpace(request.GetString("cluster", "")); name != "" {
		clusters, err := h.hub.ListClusters(ctx)
		if err != nil {
			return toolError("list clusters", err), nil
		}
		cluster, ok := findCluster(clusters, name)
		if !ok {
			return protocol.NewToolResultError(fmt.Sprintf("cluster %q was not found", name)), nil
		}
		clusterID = cluster.ID
		uiURL = uiClusterURL(h.hubBaseURL(), cluster.ID, "timeline", "")
	}

	query := hubclient.TimelineQuery{
		ClusterID: clusterID,
		Before:    int64(request.GetInt("before", 0)),
		Limit:     request.GetInt("limit", 0),
	}
	if query.Before < 0 {
		return protocol.NewToolResultError("before must be a positive cursor"), nil
	}
	if query.Limit < 0 || query.Limit > 500 {
		return protocol.NewToolResultError("limit must be between 1 and 500"), nil
	}
	if since := strings.TrimSpace(request.GetString("since", "")); since != "" {
		parsed, err := time.Parse(time.RFC3339, since)
		if err != nil {
			return protocol.NewToolResultError("since must be an RFC3339 timestamp"), nil
		}
		query.Since = &parsed
	}
	if until := strings.TrimSpace(request.GetString("until", "")); until != "" {
		parsed, err := time.Parse(time.RFC3339, until)
		if err != nil {
			return protocol.NewToolResultError("until must be an RFC3339 timestamp"), nil
		}
		query.Until = &parsed
	}

	page, err := h.hub.GetTimeline(ctx, query)
	if err != nil {
		return toolError("get timeline", err), nil
	}
	return jsonResult(withUIURL(map[string]any{
		"events":     page.Events,
		"count":      len(page.Events),
		"nextCursor": page.NextCursor,
	}, uiURL))
}

func (h *toolHandlers) listNamespaces(ctx context.Context, request protocol.CallToolRequest) (*protocol.CallToolResult, error) {
	cluster, result := h.requiredCluster(ctx, request)
	if result != nil {
		return result, nil
	}
	namespaces, err := h.hub.ListNamespaces(ctx, cluster.ID)
	if err != nil {
		return toolError("list namespaces", err), nil
	}
	return jsonResult(withUIURL(map[string]any{
		"cluster":    cluster,
		"namespaces": namespaces,
		"count":      len(namespaces),
	}, uiClusterURL(h.hubBaseURL(), cluster.ID, "", "")))
}

type podLogs struct {
	Cluster   types.Cluster `json:"cluster"`
	Namespace string        `json:"namespace"`
	Pod       string        `json:"pod"`
	Container string        `json:"container,omitempty"`
	Previous  bool          `json:"previous"`
	LineCount int           `json:"lineCount"`
	Truncated bool          `json:"truncated,omitempty"`
	Note      string        `json:"note,omitempty"`
	UIURL     string        `json:"uiUrl,omitempty"`
	Logs      string        `json:"logs"`
}

func (h *toolHandlers) getPodLogs(ctx context.Context, request protocol.CallToolRequest) (*protocol.CallToolResult, error) {
	namespace := strings.TrimSpace(request.GetString("namespace", ""))
	pod := strings.TrimSpace(request.GetString("pod", ""))
	if namespace == "" || pod == "" {
		return protocol.NewToolResultError("namespace and pod are required and must be non-empty strings"), nil
	}
	tailLines := request.GetInt("tailLines", defaultPodLogTailLines)
	if tailLines < 1 || tailLines > maxPodLogTailLines {
		return protocol.NewToolResultError(fmt.Sprintf("tailLines must be between 1 and %d", maxPodLogTailLines)), nil
	}
	sinceSeconds := request.GetInt("sinceSeconds", 0)
	if sinceSeconds < 0 {
		return protocol.NewToolResultError("sinceSeconds must be zero or a positive number of seconds"), nil
	}
	cluster, result := h.requiredCluster(ctx, request)
	if result != nil {
		return result, nil
	}

	query := hubclient.PodLogsQuery{
		ClusterID:    cluster.ID,
		Namespace:    namespace,
		Pod:          pod,
		Container:    strings.TrimSpace(request.GetString("container", "")),
		TailLines:    int64(tailLines),
		Previous:     request.GetBool("previous", false),
		SinceSeconds: int64(sinceSeconds),
	}
	lines, err := h.hub.GetPodLogs(ctx, query)
	if err != nil {
		return toolError("get pod logs", err), nil
	}

	kept, truncated := newestLinesWithin(lines, maxPodLogBytes)
	output := podLogs{
		Cluster: cluster, Namespace: namespace, Pod: pod, Container: query.Container,
		Previous: query.Previous, LineCount: len(kept), Truncated: truncated,
		UIURL: uiPodLogsURL(h.hubBaseURL(), cluster.ID, namespace, pod),
		Logs:  strings.Join(kept, "\n"),
	}
	switch {
	case query.Previous && agentIgnoresLogOptions(cluster.AgentVersion):
		output.Note = fmt.Sprintf("agent %s predates %s and ignores previous and sinceSeconds, so these are the current container's logs; upgrade the agent to read the previous instance", cluster.AgentVersion, minLogOptionsAgentVersion)
	case truncated:
		output.Note = fmt.Sprintf("output exceeded %d KiB; dropped the %d oldest lines", maxPodLogBytes>>10, len(lines)-len(kept))
	case len(lines) == 0 && !query.Previous:
		output.Note = "no log output; for a crashlooping container, retry with previous=true"
	case len(lines) == 0:
		output.Note = "no log output"
	}
	return jsonResult(output)
}

// minLogOptionsAgentVersion is the first agent release that honors the
// previous and sinceSeconds log options.
const minLogOptionsAgentVersion = "v0.2.0"

// agentIgnoresLogOptions reports whether an agent version is a known release
// older than minLogOptionsAgentVersion. Development and unparseable versions
// are assumed to be current.
func agentIgnoresLogOptions(agentVersion string) bool {
	version := strings.TrimSpace(agentVersion)
	if version == "" {
		return false
	}
	if !strings.HasPrefix(version, "v") {
		version = "v" + version
	}
	return semver.IsValid(version) && semver.Compare(version, minLogOptionsAgentVersion) < 0
}

// newestLinesWithin keeps the newest lines whose joined size fits in budget
// bytes and reports whether any older lines were dropped.
func newestLinesWithin(lines []string, budget int) ([]string, bool) {
	size := 0
	for i := len(lines) - 1; i >= 0; i-- {
		size += len(lines[i]) + 1
		if size > budget+1 {
			return lines[i+1:], true
		}
	}
	return lines, false
}

func (h *toolHandlers) requiredCluster(ctx context.Context, request protocol.CallToolRequest) (types.Cluster, *protocol.CallToolResult) {
	name, err := request.RequireString("cluster")
	if err != nil || strings.TrimSpace(name) == "" {
		return types.Cluster{}, protocol.NewToolResultError("cluster is required and must be a non-empty string")
	}
	clusters, err := h.hub.ListClusters(ctx)
	if err != nil {
		return types.Cluster{}, toolError("list clusters", err)
	}
	cluster, ok := findCluster(clusters, name)
	if !ok {
		return types.Cluster{}, protocol.NewToolResultError(fmt.Sprintf("cluster %q was not found", name))
	}
	return cluster, nil
}

func findCluster(clusters []types.Cluster, nameOrID string) (types.Cluster, bool) {
	for _, cluster := range clusters {
		if cluster.ID == nameOrID || strings.EqualFold(cluster.Name, nameOrID) {
			return cluster, true
		}
	}
	return types.Cluster{}, false
}

func crashloopPods(cluster types.Cluster, pods []types.Pod) []crashloopPod {
	return crashloopPodsWithBaseURL(cluster, pods, "")
}

func crashloopPodsWithBaseURL(cluster types.Cluster, pods []types.Pod, baseURL string) []crashloopPod {
	found := make([]crashloopPod, 0)
	for _, pod := range pods {
		if strings.EqualFold(pod.Phase, "CrashLoopBackOff") || pod.RestartCount >= highRestartCount {
			found = append(found, crashloopPod{
				ClusterID:   cluster.ID,
				ClusterName: cluster.Name,
				UIURL:       uiPodLogsURL(baseURL, cluster.ID, pod.Namespace, pod.Name),
				Pod:         pod,
			})
		}
	}
	return found
}

func validPolicyStatus(value string) bool {
	switch types.PolicyStatus(value) {
	case types.PolicyPass, types.PolicyFail, types.PolicyUnknown, types.PolicyStale:
		return true
	default:
		return false
	}
}

func validPolicySeverity(value string) bool {
	switch types.PolicySeverity(value) {
	case types.SeverityLow, types.SeverityMedium, types.SeverityHigh, types.SeverityCritical:
		return true
	default:
		return false
	}
}

func validAlertStatus(value string) bool {
	switch types.AlertStatus(value) {
	case types.AlertStatusFiring, types.AlertStatusAcknowledged, types.AlertStatusResolved:
		return true
	default:
		return false
	}
}

func jsonResult(value any) (*protocol.CallToolResult, error) {
	result, err := protocol.NewToolResultJSON(value)
	if err != nil {
		return toolError("encode tool result", err), nil
	}
	return result, nil
}

func toolError(action string, err error) *protocol.CallToolResult {
	return protocol.NewToolResultError(fmt.Sprintf("%s: %v", action, err))
}
