package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/1solomonwakhungu/kfleet/pkg/types"
)

// A cluster that broke again within the cooldown had only a resolved alert,
// so the alerts page showed nothing wrong.
func TestRelapseWithinTheCooldownReopensTheAlert(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "kfleet.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	start := time.Now().UTC().Truncate(time.Second)
	fire := func(id string, at time.Time) bool {
		t.Helper()
		created, err := st.CreateAlertIfDue(ctx, types.Alert{
			ID: id, RuleID: "fleet-health-degraded", RuleName: "degraded", ClusterID: "cluster", ClusterName: "cluster",
			DedupeKey: "key", Health: types.HealthDegraded, Severity: types.AlertSeverityWarning,
			Summary: "degraded", Status: types.AlertStatusFiring, TriggeredAt: at, UpdatedAt: at,
			DeliveryStatus: types.AlertDeliveryDelivered,
		}, 15*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		return created
	}

	fire("first", start)
	if err := st.AcknowledgeAlertForTenant(ctx, "default", "first", "operator", start.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if fire("ignored", start.Add(2*time.Second)) {
		t.Error("a repeated observation created a second alert")
	}
	if alert, err := st.GetAlert(ctx, "first"); err != nil || alert.Status != types.AlertStatusAcknowledged {
		t.Errorf("a repeated observation changed an acknowledged alert to %s (%v)", alert.Status, err)
	}

	if err := st.ResolveClusterAlerts(ctx, "cluster", types.HealthHealthy, start.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if fire("relapse", start.Add(2*time.Minute)) {
		t.Error("a relapse within the cooldown created a second alert, which would send another webhook")
	}
	alert, err := st.GetAlert(ctx, "first")
	if err != nil {
		t.Fatal(err)
	}
	if alert.Status != types.AlertStatusFiring || alert.ResolvedAt != nil || alert.AcknowledgedAt != nil || alert.AcknowledgedBy != "" {
		t.Errorf("after a relapse the alert is %s, resolved %v, acknowledged %v by %q; want firing", alert.Status, alert.ResolvedAt, alert.AcknowledgedAt, alert.AcknowledgedBy)
	}
	if alert.DeliveryStatus != types.AlertDeliveryDelivered {
		t.Errorf("delivery status = %s, want it unchanged", alert.DeliveryStatus)
	}
}
