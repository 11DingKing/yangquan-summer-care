package identity

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strings"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
)

type Role string

const (
	RoleCommander  Role = "commander"
	RoleLiaison    Role = "liaison"
	RoleDispatcher Role = "dispatcher"
	RoleAuditor    Role = "auditor"
)

func (r Role) Valid() bool {
	switch r {
	case RoleCommander, RoleLiaison, RoleDispatcher, RoleAuditor:
		return true
	default:
		return false
	}
}

type User struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenant_id"`
	Username     string    `json:"username"`
	DisplayName  string    `json:"display_name"`
	PasswordHash string    `json:"-"`
	Role         Role      `json:"role"`
	Active       bool      `json:"active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func NewUser(id, tenantID, username, displayName, password string, role Role, now time.Time) (User, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	displayName = common.NormalizeText(displayName)
	if !common.ValidID(id) || !common.ValidID(tenantID) || len(username) < 3 || displayName == "" || len(password) < 10 || !role.Valid() {
		return User{}, common.ErrInvalid
	}
	return User{
		ID: id, TenantID: tenantID, Username: username, DisplayName: displayName,
		PasswordHash: HashPassword(password), Role: role, Active: true,
		CreatedAt: now.UTC(), UpdatedAt: now.UTC(),
	}, nil
}

func HashPassword(password string) string {
	digest := sha256.Sum256([]byte(password))
	return hex.EncodeToString(digest[:])
}

func (u User) CheckPassword(password string) bool {
	want := []byte(u.PasswordHash)
	got := []byte(HashPassword(password))
	return len(want) == len(got) && subtle.ConstantTimeCompare(want, got) == 1
}

type Session struct {
	TokenHash string     `json:"-"`
	UserID    string     `json:"user_id"`
	TenantID  string     `json:"tenant_id"`
	Role      Role       `json:"role"`
	IssuedAt  time.Time  `json:"issued_at"`
	ExpiresAt time.Time  `json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
}

func NewSession(rawToken string, user User, issuedAt time.Time, ttl time.Duration) (Session, error) {
	if rawToken == "" || !user.Active || ttl <= 0 {
		return Session{}, common.ErrInvalid
	}
	return Session{
		TokenHash: HashToken(rawToken), UserID: user.ID, TenantID: user.TenantID,
		Role: user.Role, IssuedAt: issuedAt.UTC(), ExpiresAt: issuedAt.UTC().Add(ttl),
	}, nil
}

func HashToken(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}

func (s Session) ValidAt(now time.Time) bool {
	return s.RevokedAt == nil && now.Before(s.ExpiresAt)
}

func (s *Session) Revoke(now time.Time) error {
	if s.RevokedAt != nil {
		return nil
	}
	value := now.UTC()
	s.RevokedAt = &value
	return nil
}

func (s Session) Allows(roles ...Role) bool {
	for _, role := range roles {
		if s.Role == role {
			return true
		}
	}
	return false
}
