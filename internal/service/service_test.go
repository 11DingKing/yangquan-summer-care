package service_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/clock"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/identity"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/resource"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/response"
	"github.com/11DingKing/yangquan-summer-care/internal/pagination"
	"github.com/11DingKing/yangquan-summer-care/internal/service"
	store "github.com/11DingKing/yangquan-summer-care/internal/storage/sqlite"
)

type serviceFixture struct {
	ctx   context.Context
	db    *store.DB
	app   *service.Service
	clk   *clock.Manual
	actor service.Actor
	now   time.Time
}

func newServiceFixture(t *testing.T) serviceFixture {
	t.Helper()
	ctx := context.Background()
	now := time.Date(2026, 8, 22, 6, 0, 0, 0, time.UTC)
	database, err := store.Open(ctx, filepath.Join(t.TempDir(), "service.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := database.SeedTenant(ctx, "tenant_south", "South Coast", "Asia/Shanghai", now); err != nil {
		t.Fatal(err)
	}
	clockValue := clock.NewManual(now)
	application, err := service.New(database, clockValue, 8*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	user, err := identity.NewUser("usr_commander", "tenant_south", "commander", "Commander", "long-password", identity.RoleCommander, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Users().Create(ctx, user); err != nil {
		t.Fatal(err)
	}
	return serviceFixture{ctx: ctx, db: database, app: application, clk: clockValue, actor: service.Actor{UserID: user.ID, TenantID: user.TenantID, Role: user.Role, RequestID: "service-test"}, now: now}
}

func TestServicePlanZoneShelterWorkflow(t *testing.T) {
	fx := newServiceFixture(t)
	plan, err := fx.app.CreatePlan(fx.ctx, fx.actor, service.CreatePlanInput{Name: "Zitan response", StormName: "Zitan", Level: response.LevelIV, StartsAt: fx.now, EndsAt: fx.now.Add(72 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	zone, err := fx.app.CreateZone(fx.ctx, fx.actor, "GD-COAST", "Coast", true, 5)
	if err != nil {
		t.Fatal(err)
	}
	if err := fx.app.AttachZone(fx.ctx, fx.actor, plan.ID, zone.ID, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := fx.app.ActivatePlan(fx.ctx, fx.actor, plan.ID, plan.Version); err != nil {
		t.Fatal(err)
	}
	place, err := fx.app.CreateShelter(fx.ctx, fx.actor, service.CreateShelterInput{ZoneID: zone.ID, Name: "Coastal School", Address: "Safe Road", Capacity: 20, Accessible: true, MedicalSupport: true})
	if err != nil {
		t.Fatal(err)
	}
	place, err = fx.app.OpenShelter(fx.ctx, fx.actor, place.ID, place.Version)
	if err != nil {
		t.Fatal(err)
	}
	application, err := fx.app.SubmitApplication(fx.ctx, fx.actor, service.SubmitApplicationInput{PlanID: plan.ID, ZoneID: zone.ID, HouseholdReference: "household-1", People: 4, NeedsAccessibility: true, NeedsMedicalSupport: true, IdempotencyKey: "idempotency-1"})
	if err != nil {
		t.Fatal(err)
	}
	application, err = fx.app.AssignApplication(fx.ctx, fx.actor, application.ID, place.ID, application.Version, place.Version)
	if err != nil {
		t.Fatal(err)
	}
	if application.Status != "reserved" {
		t.Fatalf("application = %#v", application)
	}
	if _, err := fx.app.SubmitApplication(fx.ctx, fx.actor, service.SubmitApplicationInput{PlanID: plan.ID, ZoneID: zone.ID, HouseholdReference: "household-1", People: 4, NeedsAccessibility: true, NeedsMedicalSupport: true, IdempotencyKey: "idempotency-1"}); err != nil {
		t.Fatal("idempotent replay should return existing application: ", err)
	}
	if _, err := fx.app.ClosePlan(fx.ctx, fx.actor, plan.ID, 2); !errors.Is(err, common.ErrConflict) {
		t.Fatalf("close with reserved application = %v", err)
	}
	application, err = fx.app.CancelApplication(fx.ctx, fx.actor, application.ID, application.Version)
	if err != nil {
		t.Fatal(err)
	}
	if application.Status != "cancelled" {
		t.Fatalf("cancelled = %#v", application)
	}
}

func TestServiceSetUserActiveRecordsAuditOnDeactivateAndReactivate(t *testing.T) {
	fx := newServiceFixture(t)
	ctx := fx.ctx

	liaison, err := identity.NewUser("usr_liaison", fx.actor.TenantID, "liaison", "Liaison", "long-password", identity.RoleLiaison, fx.now)
	if err != nil {
		t.Fatal(err)
	}
	if err := fx.db.Users().Create(ctx, liaison); err != nil {
		t.Fatal(err)
	}

	if err := fx.app.SetUserActive(ctx, fx.actor, liaison.ID, false); err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	if err := fx.app.SetUserActive(ctx, fx.actor, liaison.ID, true); err != nil {
		t.Fatalf("reactivate: %v", err)
	}

	events, err := fx.db.Audits().ListObject(ctx, fx.actor.TenantID, "user", liaison.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 audit events, got %d: %#v", len(events), events)
	}
	if events[0].Action != "user.active.change" || events[0].ActorID != fx.actor.UserID {
		t.Fatalf("reactivate event = %#v", events[0])
	}
	if events[1].Action != "user.active.change" {
		t.Fatalf("deactivate event = %#v", events[1])
	}

	got, err := fx.db.Users().Get(ctx, fx.actor.TenantID, liaison.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Active {
		t.Fatalf("user should be active after reactivation: %#v", got)
	}
}

func TestServiceContextCancellationStopsBeforeMutation(t *testing.T) {
	fx := newServiceFixture(t)
	ctx, cancel := context.WithCancel(fx.ctx)
	cancel()
	if _, err := fx.app.CreatePlan(ctx, fx.actor, service.CreatePlanInput{Name: "Should not persist", StormName: "Zitan", Level: response.LevelIV, StartsAt: fx.now, EndsAt: fx.now.Add(time.Hour)}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled create = %v", err)
	}
	page, err := fx.app.ListPlans(fx.ctx, fx.actor, "", pagination.Request{Limit: 10})
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("cancelled create changed plans: page=%#v err=%v", page, err)
	}
}

func TestServiceResourceApprovalAndWorkerLease(t *testing.T) {
	fx := newServiceFixture(t)
	plan, err := fx.app.CreatePlan(fx.ctx, fx.actor, service.CreatePlanInput{Name: "Resource plan", StormName: "Zitan", Level: response.LevelIV, StartsAt: fx.now, EndsAt: fx.now.Add(72 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	zone, err := fx.app.CreateZone(fx.ctx, fx.actor, "GD-RESOURCE", "Resource zone", false, 4)
	if err != nil {
		t.Fatal(err)
	}
	if err := fx.app.AttachZone(fx.ctx, fx.actor, plan.ID, zone.ID, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := fx.app.ActivatePlan(fx.ctx, fx.actor, plan.ID, plan.Version); err != nil {
		t.Fatal(err)
	}
	lot, err := resource.NewLot("lot_water", fx.actor.TenantID, "depot_123", resource.KindWater, "WATER-1", 100, nil, fx.now)
	if err != nil {
		t.Fatal(err)
	}
	if err := fx.db.SeedDepot(fx.ctx, "depot_123", fx.actor.TenantID, zone.ID, "Central depot", fx.now); err != nil {
		t.Fatal(err)
	}
	if err := fx.db.Lots().Create(fx.ctx, lot); err != nil {
		t.Fatal(err)
	}
	task, err := fx.app.CreateResourceTask(fx.ctx, fx.actor, service.CreateTaskInput{PlanID: plan.ID, ZoneID: zone.ID, Items: []resource.TaskItem{{Kind: resource.KindWater, Quantity: 30}}, Priority: 80, MaximumAttempts: 2})
	if err != nil {
		t.Fatal(err)
	}
	task, err = fx.app.ApproveResourceTask(fx.ctx, fx.actor, task.ID, task.Version)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != resource.TaskApproved || task.Items[0].Allocated != 30 {
		t.Fatalf("approved task = %#v", task)
	}
	task, err = fx.app.QueueResourceTask(fx.ctx, fx.actor, task.ID, "truck-1", task.Version)
	if err != nil {
		t.Fatal(err)
	}
	acquired, err := fx.app.AcquireResourceTasks(fx.ctx, 1, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if len(acquired) != 1 || acquired[0].LeaseToken == "" {
		t.Fatalf("acquired = %#v", acquired)
	}
}
