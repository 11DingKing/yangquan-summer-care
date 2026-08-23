package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/identity"
)

type users struct{ queryer queryer }

func (r *users) Create(ctx context.Context, value identity.User) error {
	_, err := r.queryer.ExecContext(ctx, `
		INSERT INTO users(id,tenant_id,username,display_name,password_hash,role,active,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?)`,
		value.ID, value.TenantID, value.Username, value.DisplayName, value.PasswordHash,
		string(value.Role), boolInt(value.Active), formatTime(value.CreatedAt), formatTime(value.UpdatedAt))
	return mapError(err)
}

func (r *users) Get(ctx context.Context, tenantID, id string) (identity.User, error) {
	row := r.queryer.QueryRowContext(ctx, `
		SELECT id,tenant_id,username,display_name,password_hash,role,active,created_at,updated_at
		FROM users WHERE tenant_id=? AND id=?`, tenantID, id)
	return scanUser(row)
}

func (r *users) GetByUsername(ctx context.Context, tenantID, username string) (identity.User, error) {
	row := r.queryer.QueryRowContext(ctx, `
		SELECT id,tenant_id,username,display_name,password_hash,role,active,created_at,updated_at
		FROM users WHERE tenant_id=? AND username=?`, tenantID, username)
	return scanUser(row)
}

func (r *users) SetActive(ctx context.Context, tenantID, id string, active bool, updatedAt time.Time) error {
	result, err := r.queryer.ExecContext(ctx, `UPDATE users SET active=?,updated_at=? WHERE tenant_id=? AND id=?`, boolInt(active), formatTime(updatedAt), tenantID, id)
	if err != nil {
		return mapError(err)
	}
	return requireAffected(result)
}

type rowScanner interface{ Scan(...any) error }

func scanUser(row rowScanner) (identity.User, error) {
	var value identity.User
	var role string
	var active int
	var createdAt, updatedAt string
	err := row.Scan(&value.ID, &value.TenantID, &value.Username, &value.DisplayName, &value.PasswordHash,
		&role, &active, &createdAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.User{}, common.ErrNotFound
	}
	if err != nil {
		return identity.User{}, fmt.Errorf("scan user: %w", err)
	}
	value.Role = identity.Role(role)
	value.Active = active == 1
	value.CreatedAt, err = parseTime(createdAt)
	if err != nil {
		return identity.User{}, err
	}
	value.UpdatedAt, err = parseTime(updatedAt)
	return value, err
}

type sessions struct{ queryer queryer }

func (r *sessions) Create(ctx context.Context, value identity.Session) error {
	var revoked any
	if value.RevokedAt != nil {
		revoked = formatTime(*value.RevokedAt)
	}
	_, err := r.queryer.ExecContext(ctx, `
		INSERT INTO sessions(token_hash,user_id,tenant_id,role,issued_at,expires_at,revoked_at)
		VALUES(?,?,?,?,?,?,?)`, value.TokenHash, value.UserID, value.TenantID, string(value.Role),
		formatTime(value.IssuedAt), formatTime(value.ExpiresAt), revoked)
	return mapError(err)
}

func (r *sessions) Get(ctx context.Context, tokenHash string) (identity.Session, error) {
	var value identity.Session
	var role, issuedAt, expiresAt string
	var revokedAt sql.NullString
	err := r.queryer.QueryRowContext(ctx, `
		SELECT token_hash,user_id,tenant_id,role,issued_at,expires_at,revoked_at
		FROM sessions WHERE token_hash=?`, tokenHash).
		Scan(&value.TokenHash, &value.UserID, &value.TenantID, &role, &issuedAt, &expiresAt, &revokedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.Session{}, common.ErrNotFound
	}
	if err != nil {
		return identity.Session{}, fmt.Errorf("scan session: %w", err)
	}
	value.Role = identity.Role(role)
	if value.IssuedAt, err = parseTime(issuedAt); err != nil {
		return identity.Session{}, err
	}
	if value.ExpiresAt, err = parseTime(expiresAt); err != nil {
		return identity.Session{}, err
	}
	value.RevokedAt, err = parseOptionalTime(revokedAt)
	return value, err
}

func (r *sessions) Revoke(ctx context.Context, tokenHash string, revokedAt time.Time) error {
	result, err := r.queryer.ExecContext(ctx, `UPDATE sessions SET revoked_at=COALESCE(revoked_at,?) WHERE token_hash=?`, formatTime(revokedAt), tokenHash)
	if err != nil {
		return mapError(err)
	}
	return requireAffected(result)
}

func (r *sessions) DeleteExpired(ctx context.Context, before time.Time) (int64, error) {
	result, err := r.queryer.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at<=? OR revoked_at IS NOT NULL`, formatTime(before))
	if err != nil {
		return 0, mapError(err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return count, nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func requireAffected(result sql.Result) error {
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return common.ErrNotFound
	}
	return nil
}
