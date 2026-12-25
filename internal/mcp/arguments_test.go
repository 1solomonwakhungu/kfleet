package mcp

import (
	"strings"
	"testing"
)

// An argument the server cannot read used to be dropped, so a filter that was
// asked for silently did not apply and the answer covered the whole fleet.
func TestUnreadableArgumentsAreRejected(t *testing.T) {
	hub, _ := newRichFakeHub(t, &richFakeHub{})
	client := newTestClient(t, hub)
	for _, test := range []struct {
		tool      string
		arguments map[string]any
		want      string
	}{
		{"find_crashloop_pods", map[string]any{"cluster": 5}, "cluster must be a string"},
		{"get_pods", map[string]any{"cluster": "production", "namespace": []string{"payments"}}, "namespace must be a string"},
		{"get_alerts", map[string]any{"status": 3}, "status must be a string"},
		{"get_alerts", map[string]any{"limit": "abc"}, "limit must be a whole number"},
		{"get_alerts", map[string]any{"limit": 1.5}, "limit must be a whole number"},
		{"get_recent_events", map[string]any{"before": "x"}, "before must be a whole number"},
		{"get_pod_logs", map[string]any{"cluster": "production", "namespace": "a", "pod": "b", "previous": "yes"}, "previous must be true or false"},
		{"get_events", map[string]any{"cluster": "production", "type": "Warnings"}, "type must be Normal or Warning"},
	} {
		result := callTool(t, client, test.tool, test.arguments)
		if text := resultText(t, result); !result.IsError || !strings.Contains(text, test.want) {
			t.Errorf("%s %v = %q (error %t), want an error containing %q", test.tool, test.arguments, text, result.IsError, test.want)
		}
	}
}

// Clients often send null for an unset option and numbers as text.
func TestReadableArgumentsStayAccepted(t *testing.T) {
	hub, _ := newRichFakeHub(t, &richFakeHub{})
	client := newTestClient(t, hub)
	for _, call := range []struct {
		tool      string
		arguments map[string]any
	}{
		{"get_alerts", map[string]any{"status": "FIRING", "limit": "50"}},
		{"get_alerts", map[string]any{"limit": ""}},
		{"find_crashloop_pods", map[string]any{"cluster": nil, "somethingElse": 1}},
		{"get_policy_results", map[string]any{"severity": ""}},
	} {
		if result := callTool(t, client, call.tool, call.arguments); result.IsError {
			t.Errorf("%s %v error = %s", call.tool, call.arguments, resultText(t, result))
		}
	}
}
