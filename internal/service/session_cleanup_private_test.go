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
  "github.com/11DingKing/yangquan-summer-care/internal/service"
  store "github.com/11DingKing/yangquan-summer-care/internal/storage/sqlite"
)

func TestCleanupRemovesExpiredSessions(t *testing.T) {
  ctx := context.Background(); now := time.Date(2026,8,23,8,0,0,0,time.UTC)
  db, err := store.Open(ctx, filepath.Join(t.TempDir(), "sessions.db")); if err != nil { t.Fatal(err) }; defer db.Close()
  if err := db.SeedTenant(ctx, "tenant_clean", "Clean", "Asia/Shanghai", now); err != nil { t.Fatal(err) }
  user, err := identity.NewUser("usr_clean", "tenant_clean", "cleaner", "Cleaner", "long-password", identity.RoleCommander, now); if err != nil { t.Fatal(err) }; if err := db.Users().Create(ctx, user); err != nil { t.Fatal(err) }
  clk := clock.NewManual(now); app, err := service.New(db, clk, time.Hour); if err != nil { t.Fatal(err) }
  login, err := app.Login(ctx, service.LoginInput{TenantID:user.TenantID, Username:user.Username, Password:"long-password"}); if err != nil { t.Fatal(err) }
  clk.Advance(2*time.Hour)
  removed, err := app.CleanupIdentity(ctx); if err != nil { t.Fatal(err) }
  if removed != 1 { t.Fatalf("expired sessions were not removed: count=%d err=%v", removed, err) }
  if _, err := app.Authenticate(ctx, login.Token, "after-cleanup"); !errors.Is(err, common.ErrUnauthorized) { t.Fatalf("expired token still accepted: %v", err) }
}
