package incident_test

import (
	"errors"
	"testing"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/incident"
)

func TestIncidentLifecycleRequiresActionsAndReview(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	value, err := incident.NewIncident("incident_123", "tenant_south", "plan_123", "zone_123", "Road inundation", "Access road is under water", incident.SeverityHigh, "usr_reporter", 2, now)
	if err != nil {
		t.Fatal(err)
	}
	if value.Status != incident.StatusOpen || value.Version != 1 {
		t.Fatalf("incident = %#v", value)
	}
	if err := value.Resolve("cleared", now); !errors.Is(err, common.ErrConflict) {
		t.Fatalf("resolve open = %v", err)
	}
	if err := value.Assign("usr_responder", now); err != nil {
		t.Fatal(err)
	}
	if err := value.Resolve("cleared", now); !errors.Is(err, common.ErrConflict) {
		t.Fatalf("resolve before actions = %v", err)
	}
	if err := value.CompleteAction(now); err != nil {
		t.Fatal(err)
	}
	if err := value.CompleteAction(now); err != nil {
		t.Fatal(err)
	}
	if err := value.CompleteAction(now); !errors.Is(err, common.ErrTransition) {
		t.Fatalf("extra action = %v", err)
	}
	if err := value.Resolve("barriers installed and road reopened", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if value.Status != incident.StatusResolved || value.ResolvedAt == nil {
		t.Fatalf("resolved = %#v", value)
	}
	if err := value.Close(false, false, now); !errors.Is(err, common.ErrConflict) {
		t.Fatalf("close unreviewed = %v", err)
	}
	if err := value.Close(true, true, now); !errors.Is(err, common.ErrConflict) {
		t.Fatalf("close after plan = %v", err)
	}
	if err := value.Close(true, false, now); err != nil {
		t.Fatal(err)
	}
	if value.Status != incident.StatusClosed || value.ClosedAt == nil {
		t.Fatalf("closed = %#v", value)
	}
}

func TestIncidentEscalationOnlyMovesUp(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	value, err := incident.NewIncident("incident_123", "tenant_south", "plan_123", "zone_123", "Flood", "Water rising", incident.SeverityLow, "usr_reporter", 0, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := value.Escalate(incident.SeverityMedium, 1, now); err != nil {
		t.Fatal(err)
	}
	if value.Severity != incident.SeverityMedium || value.RequiredActions != 1 {
		t.Fatalf("escalated = %#v", value)
	}
	if err := value.Escalate(incident.SeverityLow, 0, now); !errors.Is(err, common.ErrTransition) {
		t.Fatalf("de-escalate = %v", err)
	}
	if err := value.Escalate(incident.SeverityCritical, 2, now); err != nil {
		t.Fatal(err)
	}
	if value.Severity != incident.SeverityCritical || value.RequiredActions != 3 {
		t.Fatalf("critical = %#v", value)
	}
}

func TestIncidentActionCompletesIdempotently(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	action, err := incident.NewAction("action_123", "incident_123", incident.ActionEvacuation, "Move residents", "usr_responder", true, now)
	if err != nil {
		t.Fatal(err)
	}
	if action.CompletedAt != nil || !action.Required {
		t.Fatalf("action = %#v", action)
	}
	if err := action.Complete(now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	first := *action.CompletedAt
	if err := action.Complete(now.Add(2 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	if !action.CompletedAt.Equal(first) {
		t.Fatal("second completion changed timestamp")
	}
}

func TestSeverityRanking(t *testing.T) {
	t.Parallel()
	values := []incident.Severity{incident.SeverityLow, incident.SeverityMedium, incident.SeverityHigh, incident.SeverityCritical}
	for index, value := range values {
		if value.Rank() != index+1 {
			t.Fatalf("rank(%s) = %d", value, value.Rank())
		}
	}
	if incident.Severity("unknown").Rank() != 0 {
		t.Fatal("unknown severity ranked")
	}
}
