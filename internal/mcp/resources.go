package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/1solomonwakhungu/kfleet/internal/mcp/hubclient"
	"github.com/1solomonwakhungu/kfleet/pkg/types"
	protocol "github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
)

const (
	resourceFleetSummaryURI = "kfleet://fleet/summary"
	resourcePoliciesURI     = "kfleet://policies"
)

type resourceHandlers struct {
	hub *hubclient.Client
}

type fleetSummaryUIURLs struct {
	Fleet    string            `json:"fleet,omitempty"`
	Alerts   string            `json:"alerts,omitempty"`
	Policies string            `json:"policies,omitempty"`
	Clusters map[string]string `json:"clusters,omitempty"`
}

type fleetSummaryResource struct {
	Clusters              []types.Cluster     `json:"clusters"`
	ClusterCount          int                 `json:"clusterCount"`
	HealthCounts          map[string]int      `json:"healthCounts"`
	FiringAlertsCount     int                 `json:"firingAlertsCount"`
	FiringAlertsTruncated bool                `json:"firingAlertsTruncated,omitempty"`
	FailingPoliciesCount  int                 `json:"failingPoliciesCount"`
	FailingPolicySummary  types.PolicySummary `json:"failingPolicySummary"`
	UIURLs                fleetSummaryUIURLs  `json:"uiUrls,omitzero"`
	Warnings              []string            `json:"warnings,omitempty"`
}

type policiesCatalogResource struct {
	Policies []types.Policy `json:"policies"`
	Count    int            `json:"count"`
	UIURL    string         `json:"uiUrl,omitempty"`
}

func registerResources(server *mcpserver.MCPServer, hub *hubclient.Client) {
	handlers := &resourceHandlers{hub: hub}

	server.AddResource(
		protocol.NewResource(
			resourceFleetSummaryURI,
			"Fleet Summary",
			protocol.WithResourceDescription("Read-only fleet-wide snapshot combining registered clusters, firing alerts count, failing policy summary, and direct kfleet Web UI links."),
			protocol.WithMIMEType("application/json"),
		),
		handlers.readFleetSummary,
	)

	server.AddResource(
		protocol.NewResource(
			resourcePoliciesURI,
			"Policy Catalog",
			protocol.WithResourceDescription("Catalog of built-in read-only drift and security policies evaluated by the kfleet hub."),
			protocol.WithMIMEType("application/json"),
		),
		handlers.readPolicies,
	)
}

func (h *resourceHandlers) readFleetSummary(ctx context.Context, _ protocol.ReadResourceRequest) ([]protocol.ResourceContents, error) {
	if h == nil || h.hub == nil {
		return nil, errors.New("hub client is not configured")
	}

	clusters, err := h.hub.ListClusters(ctx)
	if err != nil {
		return nil, fmt.Errorf("list clusters: %w", err)
	}
	if clusters == nil {
		clusters = make([]types.Cluster, 0)
	}

	baseURL := h.hub.HubBaseURL()
	healthCounts := make(map[string]int)
	clusterURLs := make(map[string]string, len(clusters))
	for _, cluster := range clusters {
		health := string(cluster.Health)
		if health == "" {
			health = string(types.HealthUnknown)
		}
		healthCounts[health]++
		if u := uiClusterURL(baseURL, cluster.ID, "", ""); u != "" {
			clusterURLs[cluster.ID] = u
		}
	}

	warnings := make([]string, 0)

	firingAlertsCount := 0
	firingAlertsTruncated := false
	if alerts, err := h.hub.ListAlerts(ctx, hubclient.AlertsQuery{
		Status: string(types.AlertStatusFiring),
		Limit:  maxAlertsLimit,
	}); err != nil {
		warnings = append(warnings, fmt.Sprintf("could not load firing alerts: %v", err))
	} else {
		if len(alerts) >= maxAlertsLimit {
			firingAlertsTruncated = true
			warnings = append(warnings, fmt.Sprintf("firing alerts reached the %d-item query cap; firingAlertsCount may be lower than the true total", maxAlertsLimit))
		}
		for _, alert := range alerts {
			if alert.Status == types.AlertStatusFiring {
				firingAlertsCount++
			}
		}
	}

	failingPoliciesCount := 0
	var failingSummary types.PolicySummary
	if policyRes, err := h.hub.GetPolicyResults(ctx, hubclient.PolicyResultsQuery{
		Status: string(types.PolicyFail),
	}); err != nil {
		warnings = append(warnings, fmt.Sprintf("could not load failing policies: %v", err))
	} else {
		failingSummary = policyRes.Summary
		for _, r := range policyRes.Results {
			if r.Status == types.PolicyFail {
				failingPoliciesCount++
			}
		}
	}

	uiURLs := fleetSummaryUIURLs{
		Fleet:    uiPageURL(baseURL, "/"),
		Alerts:   uiPageURL(baseURL, "/alerts"),
		Policies: uiPageURL(baseURL, "/policies"),
	}
	if len(clusterURLs) > 0 {
		uiURLs.Clusters = clusterURLs
	}

	payload := fleetSummaryResource{
		Clusters:              clusters,
		ClusterCount:          len(clusters),
		HealthCounts:          healthCounts,
		FiringAlertsCount:     firingAlertsCount,
		FiringAlertsTruncated: firingAlertsTruncated,
		FailingPoliciesCount:  failingPoliciesCount,
		FailingPolicySummary:  failingSummary,
		UIURLs:                uiURLs,
		Warnings:              warnings,
	}
	return jsonResourceContents(resourceFleetSummaryURI, payload)
}

func (h *resourceHandlers) readPolicies(ctx context.Context, _ protocol.ReadResourceRequest) ([]protocol.ResourceContents, error) {
	if h == nil || h.hub == nil {
		return nil, errors.New("hub client is not configured")
	}

	policies, err := h.hub.ListPolicies(ctx)
	if err != nil {
		return nil, fmt.Errorf("list policies: %w", err)
	}
	payload := policiesCatalogResource{
		Policies: policies,
		Count:    len(policies),
		UIURL:    uiPageURL(h.hub.HubBaseURL(), "/policies"),
	}
	return jsonResourceContents(resourcePoliciesURI, payload)
}

func jsonResourceContents(uri string, payload any) ([]protocol.ResourceContents, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode resource %s: %w", uri, err)
	}
	return []protocol.ResourceContents{
		protocol.TextResourceContents{
			URI:      uri,
			MIMEType: "application/json",
			Text:     string(encoded),
		},
	}, nil
}
