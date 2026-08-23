package sqlite_test

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/audit"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/identity"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/response"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/shelter"
	"github.com/11DingKing/yangquan-summer-care/internal/idempotency"
	"github.com/11DingKing/yangquan-summer-care/internal/pagination"
	"github.com/11DingKing/yangquan-summer-care/internal/repository"
	store "github.com/11DingKing/yangquan-summer-care/internal/storage/sqlite"
)

type fixture struct {
	db   *store.DB
	now  time.Time
	user identity.User
	zone response.Zone
	plan response.Plan
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	ctx := context.Background()
	database, err := store.Open(ctx, filepath.Join(t.TempDir(), "storm.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	now := time.Date(2026, 8, 22, 6, 0, 0, 0, time.UTC)
	if err := database.SeedTenant(ctx, "tenant_south", "South Coast", "Asia/Shanghai", now); err != nil {
		t.Fatal(err)
	}
	user, err := identity.NewUser("usr_commander", "tenant_south", "commander", "Commander", "long-password", identity.RoleCommander, now)
	if err != nil {
		t.Fatal(err)
	}
	zone, err := response.NewZone("zone_coast", "tenant_south", "GD-COAST", "Coast", true, 5, now)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := response.NewPlan("plan_zitan", "tenant_south", "Zitan response", "Zitan", response.LevelIV, common.Window{StartsAt: now, EndsAt: now.Add(72 * time.Hour)}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.WithinTransaction(ctx, func(tx repository.Tx) error {
		if err := tx.Users().Create(ctx, user); err != nil {
			return err
		}
		if err := tx.Zones().Create(ctx, zone); err != nil {
			return err
		}
		if err := tx.Plans().Create(ctx, plan); err != nil {
			return err
		}
		return tx.Zones().AttachToPlan(ctx, response.PlanZone{PlanID: plan.ID, ZoneID: zone.ID, Priority: 1, AddedAt: now})
	}); err != nil {
		t.Fatal(err)
	}
	return fixture{db: database, now: now, user: user, zone: zone, plan: plan}
}

func TestMigrationAndRestartRecovery(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "recovery.db")
	database, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := database.SeedTenant(ctx, "tenant_south", "South Coast", "Asia/Shanghai", now); err != nil {
		t.Fatal(err)
	}
	user, err := identity.NewUser("usr_commander", "tenant_south", "commander", "Commander", "long-password", identity.RoleCommander, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Users().Create(ctx, user); err != nil {
		t.Fatal(err)
	}
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := reopened.Users().Get(ctx, "tenant_south", user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Username != user.Username || got.Role != user.Role || !got.Active {
		t.Fatalf("recovered user = %#v", got)
	}
	if err := reopened.Migrate(ctx); err != nil {
		t.Fatalf("repeat migration: %v", err)
	}
}

func TestTransactionRollsBackProductionAndAuditWritesTogether(t *testing.T) {
	fx := newFixture(t)
	ctx := context.Background()
	sentinel := errors.New("forced audit failure")
	err := fx.db.WithinTransaction(ctx, func(tx repository.Tx) error {
		plan, err := tx.Plans().Get(ctx, fx.plan.TenantID, fx.plan.ID)
		if err != nil {
			return err
		}
		version := plan.Version
		if err := plan.Activate(fx.now.Add(time.Hour)); err != nil {
			return err
		}
		if err := tx.Plans().Update(ctx, plan, version); err != nil {
			return err
		}
		event, err := audit.NewEvent("audit_activate", fx.user.TenantID, fx.user.ID, "plan.activate", "response_plan", plan.ID, "request-1", audit.ResultSucceeded, map[string]any{"status": plan.Status}, fx.now)
		if err != nil {
			return err
		}
		if err := tx.Audits().Append(ctx, event); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("transaction error = %v", err)
	}
	plan, err := fx.db.Plans().Get(ctx, fx.plan.TenantID, fx.plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Status != response.StatusDraft || plan.Version != 1 {
		t.Fatalf("plan leaked after rollback = %#v", plan)
	}
	events, err := fx.db.Audits().ListObject(ctx, fx.user.TenantID, "response_plan", plan.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("audit leaked after rollback: %#v", events)
	}
}

func TestOptimisticPlanUpdateRejectsStaleWriter(t *testing.T) {
	fx := newFixture(t)
	ctx := context.Background()
	first, err := fx.db.Plans().Get(ctx, fx.plan.TenantID, fx.plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	second := first
	if err := first.Activate(fx.now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := fx.db.Plans().Update(ctx, first, 1); err != nil {
		t.Fatal(err)
	}
	if err := second.Activate(fx.now.Add(2 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := fx.db.Plans().Update(ctx, second, 1); !errors.Is(err, common.ErrVersion) {
		t.Fatalf("stale update = %v", err)
	}
	stored, err := fx.db.Plans().Get(ctx, fx.plan.TenantID, fx.plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Version != 2 || stored.Status != response.StatusActive || !stored.UpdatedAt.Equal(first.UpdatedAt) {
		t.Fatalf("stored plan = %#v", stored)
	}
}

func TestConditionalCapacityUpdateAllowsOnlyOneConcurrentReservation(t *testing.T) {
	fx := newFixture(t)
	ctx := context.Background()
	place, err := shelter.NewShelter("shelter_coast", fx.user.TenantID, fx.zone.ID, "Coastal School", "Safe Road", 5, true, true, fx.now)
	if err != nil {
		t.Fatal(err)
	}
	if err := place.Open(fx.now); err != nil {
		t.Fatal(err)
	}
	if err := fx.db.Shelters().Create(ctx, place); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	var wait sync.WaitGroup
	for index := 0; index < 2; index++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			results <- fx.db.Shelters().ReserveCapacity(context.Background(), fx.user.TenantID, place.ID, 4, place.Version, fx.now.Add(time.Minute))
		}()
	}
	close(start)
	wait.Wait()
	close(results)
	var succeeded, rejected int
	for err := range results {
		if err == nil {
			succeeded++
		} else if errors.Is(err, common.ErrCapacity) {
			rejected++
		} else {
			t.Fatalf("unexpected reservation error: %v", err)
		}
	}
	if succeeded != 1 || rejected != 1 {
		t.Fatalf("succeeded=%d rejected=%d", succeeded, rejected)
	}
	stored, err := fx.db.Shelters().Get(ctx, fx.user.TenantID, place.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Reserved != 4 || stored.Occupied != 0 || stored.Available() != 1 {
		t.Fatalf("stored shelter = %#v", stored)
	}
}

func TestIdempotencyScopeSeparatesActorsPathsAndPayloads(t *testing.T) {
	fx := newFixture(t)
	ctx := context.Background()
	scope := idempotency.Scope{TenantID: fx.user.TenantID, ActorID: fx.user.ID, Method: "POST", Path: "/v1/shelter-applications", Key: "request-key-123"}
	record, err := idempotency.NewRecord(scope, map[string]any{"people": 4}, 201, map[string]string{"id": "apply_123"}, fx.now, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := fx.db.Idempotency().Put(ctx, record); err != nil {
		t.Fatal(err)
	}
	stored, err := fx.db.Idempotency().Get(ctx, record.Digest, fx.now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if matches, err := stored.Matches(map[string]any{"people": 4}, fx.now); err != nil || !matches {
		t.Fatalf("same request matches=%v error=%v", matches, err)
	}
	if matches, err := stored.Matches(map[string]any{"people": 5}, fx.now); err != nil || matches {
		t.Fatalf("different request matches=%v error=%v", matches, err)
	}
	if _, err := fx.db.Idempotency().Get(ctx, record.Digest, fx.now.Add(2*time.Hour)); !errors.Is(err, common.ErrNotFound) {
		t.Fatalf("expired record = %v", err)
	}
}

func TestPlanListTotalAndFilterUseSameTenantScope(t *testing.T) {
	fx := newFixture(t)
	ctx := context.Background()
	active := fx.plan
	active.ID = "plan_active"
	active.Name = "Active response"
	active.Status = response.StatusActive
	active.Version = 2
	active.UpdatedAt = fx.now.Add(time.Hour)
	closed := fx.plan
	closed.ID = "plan_closed"
	closed.Name = "Closed response"
	closed.Status = response.StatusClosed
	closed.Version = 4
	closed.UpdatedAt = fx.now.Add(2 * time.Hour)
	if err := fx.db.Plans().Create(ctx, active); err != nil {
		t.Fatal(err)
	}
	if err := fx.db.Plans().Create(ctx, closed); err != nil {
		t.Fatal(err)
	}
	page, err := fx.db.Plans().List(ctx, fx.user.TenantID, response.StatusActive, pagination.Request{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != active.ID {
		t.Fatalf("active page = %#v", page)
	}
	all, err := fx.db.Plans().List(ctx, fx.user.TenantID, "", pagination.Request{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if all.Total != 3 || len(all.Items) != 2 || all.NextCursor == "" {
		t.Fatalf("all page = %#v", all)
	}
}
