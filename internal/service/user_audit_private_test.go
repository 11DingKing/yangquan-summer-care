package service_test

import (
  "context"
  "path/filepath"
  "testing"
  "time"
  "github.com/11DingKing/yangquan-summer-care/internal/clock"
  "github.com/11DingKing/yangquan-summer-care/internal/domain/identity"
  "github.com/11DingKing/yangquan-summer-care/internal/service"
  store "github.com/11DingKing/yangquan-summer-care/internal/storage/sqlite"
)

func TestUserDeactivationLeavesAuditTrail(t *testing.T) {
  ctx := context.Background(); now := time.Date(2026,8,23,8,0,0,0,time.UTC)
  db, err := store.Open(ctx, filepath.Join(t.TempDir(), "identity.db")); if err != nil { t.Fatal(err) }; defer db.Close()
  if err := db.SeedTenant(ctx, "tenant_yangquan", "Yangquan", "Asia/Shanghai", now); err != nil { t.Fatal(err) }
  commander, err := identity.NewUser("usr_audit_commander", "tenant_yangquan", "commander-audit", "负责人", "long-password", identity.RoleCommander, now); if err != nil { t.Fatal(err) }
  liaison, err := identity.NewUser("usr_audit_liaison", "tenant_yangquan", "liaison-audit", "联络员", "long-password", identity.RoleLiaison, now); if err != nil { t.Fatal(err) }
  if err := db.Users().Create(ctx, commander); err != nil { t.Fatal(err) }; if err := db.Users().Create(ctx, liaison); err != nil { t.Fatal(err) }
  app, err := service.New(db, clock.NewManual(now), 8*time.Hour); if err != nil { t.Fatal(err) }
  actor := service.Actor{UserID:commander.ID,TenantID:commander.TenantID,Role:commander.Role,RequestID:"audit-deactivate"}
  if err := app.SetUserActive(ctx, actor, liaison.ID, false); err != nil { t.Fatal(err) }
  events, err := db.Audits().ListObject(ctx, commander.TenantID, "user", liaison.ID, 10); if err != nil { t.Fatal(err) }
  if len(events) != 1 || events[0].Action != "user.active.change" { t.Fatalf("deactivation audit missing: %#v", events) }
}
