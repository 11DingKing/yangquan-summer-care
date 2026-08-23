package sqlite

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/repository"
)

//go:embed migration.sql
var migrationSQL string

type DB struct {
	db *sql.DB
}

func Open(ctx context.Context, path string) (*DB, error) {
	if strings.TrimSpace(path) == "" {
		return nil, common.ErrInvalid
	}
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}
	dsn := path
	if path == ":memory:" {
		dsn = "file:summer-care?mode=memory&cache=shared"
	}
	separator := "?"
	if strings.Contains(dsn, "?") {
		separator = "&"
	}
	dsn += separator + "_foreign_keys=on&_busy_timeout=5000&_journal_mode=WAL&_txlock=immediate"
	database, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	database.SetMaxOpenConns(8)
	database.SetMaxIdleConns(4)
	database.SetConnMaxIdleTime(5 * time.Minute)
	value := &DB{db: database}
	if err := value.Ping(ctx); err != nil {
		database.Close()
		return nil, err
	}
	if err := value.Migrate(ctx); err != nil {
		database.Close()
		return nil, err
	}
	return value, nil
}

func (d *DB) Close() error { return d.db.Close() }

func (d *DB) Ping(ctx context.Context) error {
	if err := d.db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping sqlite: %w", err)
	}
	return nil
}

func (d *DB) Migrate(ctx context.Context) error {
	if _, err := d.db.ExecContext(ctx, migrationSQL); err != nil {
		return fmt.Errorf("apply migration: %w", err)
	}
	_, err := d.db.ExecContext(ctx, `INSERT OR IGNORE INTO schema_migrations(version, applied_at) VALUES(1, ?)`, formatTime(time.Now().UTC()))
	if err != nil {
		return fmt.Errorf("record migration: %w", err)
	}
	return nil
}

func (d *DB) SeedTenant(ctx context.Context, id, name, timezone string, now time.Time) error {
	_, err := d.db.ExecContext(ctx, `INSERT INTO tenants(id,name,timezone,active,created_at) VALUES(?,?,?,?,?) ON CONFLICT(id) DO NOTHING`, id, name, timezone, 1, formatTime(now))
	return mapError(err)
}

func (d *DB) SeedDepot(ctx context.Context, id, tenantID, zoneID, name string, now time.Time) error {
	_, err := d.db.ExecContext(ctx, `INSERT INTO depots(id,tenant_id,zone_id,name,active,created_at) VALUES(?,?,?,?,?,?) ON CONFLICT(id) DO NOTHING`, id, tenantID, zoneID, name, 1, formatTime(now))
	return mapError(err)
}

func (d *DB) WithinTransaction(ctx context.Context, fn func(repository.Tx) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	tx, err := d.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	wrapped := &transaction{queryer: tx}
	if err := fn(wrapped); err != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			return errors.Join(err, fmt.Errorf("rollback transaction: %w", rollbackErr))
		}
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

func (d *DB) Users() repository.Users               { return &users{queryer: d.db} }
func (d *DB) Sessions() repository.Sessions         { return &sessions{queryer: d.db} }
func (d *DB) Plans() repository.Plans               { return &plans{queryer: d.db} }
func (d *DB) Zones() repository.Zones               { return &zones{queryer: d.db} }
func (d *DB) Shelters() repository.Shelters         { return &shelters{queryer: d.db} }
func (d *DB) Applications() repository.Applications { return &applications{queryer: d.db} }
func (d *DB) Lots() repository.Lots                 { return &lots{queryer: d.db} }
func (d *DB) Tasks() repository.Tasks               { return &tasks{queryer: d.db} }
func (d *DB) Incidents() repository.Incidents       { return &incidents{queryer: d.db} }
func (d *DB) Actions() repository.Actions           { return &actions{queryer: d.db} }
func (d *DB) Audits() repository.Audits             { return &audits{queryer: d.db} }
func (d *DB) Idempotency() repository.Idempotency   { return &idempotencyRecords{queryer: d.db} }

type queryer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type transaction struct{ queryer queryer }

func (t *transaction) Users() repository.Users       { return &users{queryer: t.queryer} }
func (t *transaction) Sessions() repository.Sessions { return &sessions{queryer: t.queryer} }
func (t *transaction) Plans() repository.Plans       { return &plans{queryer: t.queryer} }
func (t *transaction) Zones() repository.Zones       { return &zones{queryer: t.queryer} }
func (t *transaction) Shelters() repository.Shelters { return &shelters{queryer: t.queryer} }
func (t *transaction) Applications() repository.Applications {
	return &applications{queryer: t.queryer}
}
func (t *transaction) Lots() repository.Lots           { return &lots{queryer: t.queryer} }
func (t *transaction) Tasks() repository.Tasks         { return &tasks{queryer: t.queryer} }
func (t *transaction) Incidents() repository.Incidents { return &incidents{queryer: t.queryer} }
func (t *transaction) Actions() repository.Actions     { return &actions{queryer: t.queryer} }
func (t *transaction) Audits() repository.Audits       { return &audits{queryer: t.queryer} }
func (t *transaction) Idempotency() repository.Idempotency {
	return &idempotencyRecords{queryer: t.queryer}
}

func mapError(err error) error {
	if err == nil {
		return nil
	}
	text := strings.ToLower(err.Error())
	switch {
	case strings.Contains(text, "unique constraint"):
		return fmt.Errorf("sqlite constraint: %w", common.ErrAlreadyExists)
	case strings.Contains(text, "foreign key constraint"):
		return fmt.Errorf("sqlite reference: %w", common.ErrInvalid)
	case strings.Contains(text, "check constraint"):
		return fmt.Errorf("sqlite invariant: %w", common.ErrInvalid)
	case strings.Contains(text, "database is locked"):
		return fmt.Errorf("sqlite busy: %w", common.ErrConflict)
	default:
		return err
	}
}

func formatTime(value time.Time) string { return value.UTC().Format(time.RFC3339Nano) }

func parseTime(value string) (time.Time, error) { return time.Parse(time.RFC3339Nano, value) }

func parseOptionalTime(value sql.NullString) (*time.Time, error) {
	if !value.Valid {
		return nil, nil
	}
	parsed, err := parseTime(value.String)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}
