package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/audit"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/idempotency"
)

type audits struct{ queryer queryer }

func (r *audits) Append(ctx context.Context, value audit.Event) error {
	_, err := r.queryer.ExecContext(ctx, `INSERT INTO audit_events(id,tenant_id,actor_id,action,object_type,object_id,result,request_id,details,occurred_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		value.ID, value.TenantID, value.ActorID, value.Action, value.ObjectType, value.ObjectID,
		string(value.Result), value.RequestID, []byte(value.Details), formatTime(value.OccurredAt))
	return mapError(err)
}

func (r *audits) ListObject(ctx context.Context, tenantID, objectType, objectID string, limit int) ([]audit.Event, error) {
	if limit < 1 || limit > 500 {
		return nil, common.ErrInvalid
	}
	rows, err := r.queryer.QueryContext(ctx, `SELECT id,tenant_id,actor_id,action,object_type,object_id,result,request_id,details,occurred_at FROM audit_events WHERE tenant_id=? AND object_type=? AND object_id=? ORDER BY occurred_at DESC,id DESC LIMIT ?`, tenantID, objectType, objectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var values []audit.Event
	for rows.Next() {
		var value audit.Event
		var result, occurredAt string
		if err := rows.Scan(&value.ID, &value.TenantID, &value.ActorID, &value.Action, &value.ObjectType,
			&value.ObjectID, &result, &value.RequestID, &value.Details, &occurredAt); err != nil {
			return nil, err
		}
		value.Result = audit.Result(result)
		if value.OccurredAt, err = parseTime(occurredAt); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

type idempotencyRecords struct{ queryer queryer }

func (r *idempotencyRecords) Get(ctx context.Context, digest string, now time.Time) (idempotency.Record, error) {
	var value idempotency.Record
	var createdAt, expiresAt string
	err := r.queryer.QueryRowContext(ctx, `SELECT digest,request_hash,status_code,response,created_at,expires_at FROM idempotency_records WHERE digest=? AND expires_at>?`, digest, formatTime(now)).
		Scan(&value.Digest, &value.RequestHash, &value.StatusCode, &value.Response, &createdAt, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return idempotency.Record{}, common.ErrNotFound
	}
	if err != nil {
		return idempotency.Record{}, err
	}
	if value.CreatedAt, err = parseTime(createdAt); err != nil {
		return idempotency.Record{}, err
	}
	value.ExpiresAt, err = parseTime(expiresAt)
	return value, err
}

func (r *idempotencyRecords) Put(ctx context.Context, value idempotency.Record) error {
	_, err := r.queryer.ExecContext(ctx, `INSERT INTO idempotency_records(digest,request_hash,status_code,response,created_at,expires_at) VALUES(?,?,?,?,?,?)`,
		value.Digest, value.RequestHash, value.StatusCode, []byte(value.Response), formatTime(value.CreatedAt), formatTime(value.ExpiresAt))
	return mapError(err)
}

func (r *idempotencyRecords) DeleteExpired(ctx context.Context, before time.Time) (int64, error) {
	result, err := r.queryer.ExecContext(ctx, `DELETE FROM idempotency_records WHERE expires_at<=?`, formatTime(before))
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
