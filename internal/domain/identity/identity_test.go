package identity_test

import (
	"errors"
	"testing"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/identity"
)

func TestUserCreationPasswordAndRoles(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 22, 6, 0, 0, 0, time.FixedZone("CST", 8*3600))
	roles := []identity.Role{identity.RoleCommander, identity.RoleLiaison, identity.RoleDispatcher, identity.RoleAuditor}
	for _, role := range roles {
		role := role
		t.Run(string(role), func(t *testing.T) {
			t.Parallel()
			user, err := identity.NewUser("usr_123", "tenant_south", "DutyChief", " Duty   Chief ", "long-password", role, now)
			if err != nil {
				t.Fatal(err)
			}
			if user.Username != "dutychief" {
				t.Fatalf("username = %q", user.Username)
			}
			if user.DisplayName != "Duty Chief" {
				t.Fatalf("display name = %q", user.DisplayName)
			}
			if !user.Active || user.Role != role {
				t.Fatalf("unexpected user: %#v", user)
			}
			if !user.CheckPassword("long-password") {
				t.Fatal("correct password rejected")
			}
			if user.CheckPassword("wrong-password") {
				t.Fatal("wrong password accepted")
			}
			if user.CreatedAt.Location() != time.UTC || user.UpdatedAt.Location() != time.UTC {
				t.Fatal("timestamps not normalized")
			}
		})
	}
	badCases := []struct {
		name, id, tenant, username, display, password string
		role                                          identity.Role
	}{
		{"bad id", "x", "tenant_south", "chief", "Chief", "long-password", identity.RoleCommander},
		{"bad tenant", "usr_123", "x", "chief", "Chief", "long-password", identity.RoleCommander},
		{"short username", "usr_123", "tenant_south", "ab", "Chief", "long-password", identity.RoleCommander},
		{"empty display", "usr_123", "tenant_south", "chief", "", "long-password", identity.RoleCommander},
		{"short password", "usr_123", "tenant_south", "chief", "Chief", "short", identity.RoleCommander},
		{"unknown role", "usr_123", "tenant_south", "chief", "Chief", "long-password", identity.Role("root")},
	}
	for _, test := range badCases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			_, err := identity.NewUser(test.id, test.tenant, test.username, test.display, test.password, test.role, now)
			if !errors.Is(err, common.ErrInvalid) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestSessionLifecycleAndAuthorization(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 22, 6, 0, 0, 0, time.UTC)
	user, err := identity.NewUser("usr_123", "tenant_south", "dispatcher", "Dispatcher", "long-password", identity.RoleDispatcher, now)
	if err != nil {
		t.Fatal(err)
	}
	session, err := identity.NewSession("raw-token", user, now, 8*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if session.TokenHash == "raw-token" || session.TokenHash == "" {
		t.Fatal("raw token stored")
	}
	if !session.ValidAt(now) || !session.ValidAt(now.Add(7*time.Hour)) {
		t.Fatal("valid session rejected")
	}
	if session.ValidAt(now.Add(8 * time.Hour)) {
		t.Fatal("expired session accepted")
	}
	if !session.Allows(identity.RoleDispatcher) || session.Allows(identity.RoleCommander, identity.RoleAuditor) {
		t.Fatal("role authorization mismatch")
	}
	if err := session.Revoke(now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if session.ValidAt(now.Add(2 * time.Hour)) {
		t.Fatal("revoked session accepted")
	}
	first := *session.RevokedAt
	if err := session.Revoke(now.Add(3 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if !session.RevokedAt.Equal(first) {
		t.Fatal("second revoke changed original timestamp")
	}
}

func TestHashFunctionsAreStableAndSeparated(t *testing.T) {
	t.Parallel()
	passwordHash := identity.HashPassword("secret-password")
	if passwordHash != identity.HashPassword("secret-password") {
		t.Fatal("password hash is unstable")
	}
	if passwordHash == identity.HashPassword("different-password") {
		t.Fatal("password hashes collide")
	}
	tokenHash := identity.HashToken("token")
	if tokenHash != identity.HashToken("token") {
		t.Fatal("token hash is unstable")
	}
	if tokenHash == identity.HashToken("other-token") {
		t.Fatal("token hashes collide")
	}
}
