package service_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/clock"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/identity"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/response"
	"github.com/11DingKing/yangquan-summer-care/internal/pagination"
	"github.com/11DingKing/yangquan-summer-care/internal/service"
	store "github.com/11DingKing/yangquan-summer-care/internal/storage/sqlite"
)

func TestCommanderPlanListingStaysTenantScoped(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 8, 23, 8, 0, 0, 0, time.UTC)
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "scope.db"))
	if err != nil { t.Fatal(err) }
	defer db.Close()
	if err := db.SeedTenant(ctx, "tenant_yangquan", "Yangquan Mine", "Asia/Shanghai", now); err != nil { t.Fatal(err) }
	if err := db.SeedTenant(ctx, "tenant_pingding", "Pingding Mine", "Asia/Shanghai", now); err != nil { t.Fatal(err) }
	userA, err := identity.NewUser("usr_yangquan", "tenant_yangquan", "commander-a", "阳泉负责人", "long-password", identity.RoleCommander, now)
	if err != nil { t.Fatal(err) }
	userB, err := identity.NewUser("usr_pingding", "tenant_pingding", "commander-b", "平定负责人", "long-password", identity.RoleCommander, now)
	if err != nil { t.Fatal(err) }
	if err := db.Users().Create(ctx, userA); err != nil { t.Fatal(err) }
	if err := db.Users().Create(ctx, userB); err != nil { t.Fatal(err) }
	app, err := service.New(db, clock.NewManual(now), 8*time.Hour)
	if err != nil { t.Fatal(err) }
	actorA := service.Actor{UserID: userA.ID, TenantID: userA.TenantID, Role: userA.Role, RequestID: "scope-a"}
	actorB := service.Actor{UserID: userB.ID, TenantID: userB.TenantID, Role: userB.Role, RequestID: "scope-b"}
	if _, err := app.CreatePlan(ctx, actorA, service.CreatePlanInput{Name: "阳泉课业班", StormName: "暑期托管", Level: response.LevelIV, StartsAt: now, EndsAt: now.Add(72*time.Hour)}); err != nil { t.Fatal(err) }
	if _, err := app.CreatePlan(ctx, actorB, service.CreatePlanInput{Name: "平定非遗班", StormName: "暑期托管", Level: response.LevelIV, StartsAt: now, EndsAt: now.Add(72*time.Hour)}); err != nil { t.Fatal(err) }
	page, err := app.ListPlans(ctx, actorA, "", pagination.Request{Limit: 10})
	if err != nil { t.Fatal(err) }
	if len(page.Items) != 1 || page.Items[0].TenantID != "tenant_yangquan" { t.Fatalf("cross-tenant plans leaked: %#v", page.Items) }
	if page.Total != 1 { t.Fatalf("cross-tenant total leaked: %d", page.Total) }
}
