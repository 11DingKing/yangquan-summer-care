package response_test

import (
	"errors"
	"testing"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/response"
)

func TestPlanLifecycleAndDependencies(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 22, 6, 0, 0, 0, time.UTC)
	plan, err := response.NewPlan("plan_123", "tenant_south", "Coastal joint response", "Zitan", response.LevelIV, common.Window{StartsAt: now, EndsAt: now.Add(72 * time.Hour)}, now)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Status != response.StatusDraft || plan.Version != 1 {
		t.Fatalf("new plan = %#v", plan)
	}
	if err := plan.Standby(now); !errors.Is(err, common.ErrTransition) {
		t.Fatalf("draft standby = %v", err)
	}
	if err := plan.Activate(now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if plan.Status != response.StatusActive || plan.Version != 2 || plan.ActivatedAt == nil {
		t.Fatalf("active plan = %#v", plan)
	}
	if err := plan.Activate(now.Add(2 * time.Hour)); !errors.Is(err, common.ErrTransition) {
		t.Fatalf("second activation = %v", err)
	}
	if err := plan.Escalate(response.LevelIII, now.Add(3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if plan.Level != response.LevelIII || plan.Version != 3 {
		t.Fatalf("escalated plan = %#v", plan)
	}
	if err := plan.Escalate(response.LevelIV, now.Add(4*time.Hour)); !errors.Is(err, common.ErrTransition) {
		t.Fatalf("de-escalation = %v", err)
	}
	if err := plan.Close(now.Add(5*time.Hour), 1, 0, 0); !errors.Is(err, common.ErrConflict) {
		t.Fatalf("close with shelter = %v", err)
	}
	if plan.Status != response.StatusActive {
		t.Fatal("failed close changed state")
	}
	if err := plan.Standby(now.Add(6 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := plan.Close(now.Add(7*time.Hour), 0, 1, 0); !errors.Is(err, common.ErrConflict) {
		t.Fatalf("close with task = %v", err)
	}
	if err := plan.Close(now.Add(8*time.Hour), 0, 0, 1); !errors.Is(err, common.ErrConflict) {
		t.Fatalf("close with incident = %v", err)
	}
	if err := plan.Close(now.Add(9*time.Hour), 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	if plan.Status != response.StatusClosed || plan.ClosedAt == nil {
		t.Fatalf("closed plan = %#v", plan)
	}
}

func TestPlanActivationRespectsWindow(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 22, 6, 0, 0, 0, time.UTC)
	cases := []struct {
		name       string
		activateAt time.Time
		wantError  bool
	}{
		{"before", now.Add(-time.Second), true},
		{"at start", now, false},
		{"inside", now.Add(time.Hour), false},
		{"at end", now.Add(24 * time.Hour), true},
	}
	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			plan, err := response.NewPlan("plan_123", "tenant_south", "Plan", "Zitan", response.LevelIV, common.Window{StartsAt: now, EndsAt: now.Add(24 * time.Hour)}, now)
			if err != nil {
				t.Fatal(err)
			}
			err = plan.Activate(test.activateAt)
			if test.wantError != (err != nil) {
				t.Fatalf("activation error = %v, wantError %v", err, test.wantError)
			}
		})
	}
}

func TestZoneAndPlanZoneEnforceTenantBoundary(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	zone, err := response.NewZone("zone_123", "tenant_south", " gd-leizhou ", "Leizhou Peninsula", true, 5, now)
	if err != nil {
		t.Fatal(err)
	}
	if zone.Code != "GD-LEIZHOU" || !zone.Coastal || zone.RiskLevel != 5 {
		t.Fatalf("zone = %#v", zone)
	}
	plan, err := response.NewPlan("plan_123", "tenant_south", "Plan", "Zitan", response.LevelIV, common.Window{StartsAt: now, EndsAt: now.Add(time.Hour)}, now)
	if err != nil {
		t.Fatal(err)
	}
	link, err := response.NewPlanZone(plan, zone, 10, now)
	if err != nil {
		t.Fatal(err)
	}
	if link.PlanID != plan.ID || link.ZoneID != zone.ID {
		t.Fatalf("link = %#v", link)
	}
	foreign := zone
	foreign.TenantID = "tenant_other"
	if _, err := response.NewPlanZone(plan, foreign, 10, now); !errors.Is(err, common.ErrInvalid) {
		t.Fatalf("cross tenant link = %v", err)
	}
	if _, err := response.NewPlanZone(plan, zone, 0, now); !errors.Is(err, common.ErrInvalid) {
		t.Fatalf("bad priority = %v", err)
	}
}

func TestLevelSeverityOrdering(t *testing.T) {
	t.Parallel()
	ordered := []response.Level{response.LevelIV, response.LevelIII, response.LevelII, response.LevelI}
	for index, level := range ordered {
		if !level.Valid() {
			t.Fatalf("valid level rejected: %s", level)
		}
		if got := level.Severity(); got != index+1 {
			t.Fatalf("severity(%s) = %d", level, got)
		}
	}
	if response.Level("V").Valid() || response.Level("V").Severity() != 0 {
		t.Fatal("unknown level accepted")
	}
}
