package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/resource"
	"github.com/11DingKing/yangquan-summer-care/internal/pagination"
)

type lots struct{ queryer queryer }

func (r *lots) Create(ctx context.Context, value resource.Lot) error {
	_, err := r.queryer.ExecContext(ctx, `
		INSERT INTO resource_lots(id,tenant_id,depot_id,kind,batch_code,quantity,reserved,expires_at,version,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`, value.ID, value.TenantID, value.DepotID, string(value.Kind), value.BatchCode,
		value.Quantity, value.Reserved, optionalTime(value.ExpiresAt), value.Version, formatTime(value.CreatedAt), formatTime(value.UpdatedAt))
	return mapError(err)
}

func (r *lots) Get(ctx context.Context, tenantID, id string) (resource.Lot, error) {
	return scanLot(r.queryer.QueryRowContext(ctx, lotSelect+` WHERE tenant_id=? AND id=?`, tenantID, id))
}

func (r *lots) Update(ctx context.Context, value resource.Lot, expectedVersion int64) error {
	result, err := r.queryer.ExecContext(ctx, `
		UPDATE resource_lots SET quantity=?,reserved=?,expires_at=?,version=?,updated_at=?
		WHERE tenant_id=? AND id=? AND version=?`, value.Quantity, value.Reserved, optionalTime(value.ExpiresAt),
		value.Version, formatTime(value.UpdatedAt), value.TenantID, value.ID, expectedVersion)
	if err != nil {
		return mapError(err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return common.ErrVersion
	}
	return nil
}

func (r *lots) ListAvailable(ctx context.Context, tenantID, kind string, now time.Time) ([]resource.Lot, error) {
	rows, err := r.queryer.QueryContext(ctx, lotSelect+`
		WHERE tenant_id=? AND kind=? AND quantity>reserved AND (expires_at IS NULL OR expires_at>?)
		ORDER BY CASE WHEN expires_at IS NULL THEN 1 ELSE 0 END,expires_at,created_at`, tenantID, kind, formatTime(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var values []resource.Lot
	for rows.Next() {
		value, err := scanLot(rows)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

const lotSelect = `SELECT id,tenant_id,depot_id,kind,batch_code,quantity,reserved,expires_at,version,created_at,updated_at FROM resource_lots`

func scanLot(row rowScanner) (resource.Lot, error) {
	var value resource.Lot
	var kind, createdAt, updatedAt string
	var expiresAt sql.NullString
	err := row.Scan(&value.ID, &value.TenantID, &value.DepotID, &kind, &value.BatchCode, &value.Quantity,
		&value.Reserved, &expiresAt, &value.Version, &createdAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return resource.Lot{}, common.ErrNotFound
	}
	if err != nil {
		return resource.Lot{}, fmt.Errorf("scan resource lot: %w", err)
	}
	value.Kind = resource.Kind(kind)
	if value.ExpiresAt, err = parseOptionalTime(expiresAt); err != nil {
		return resource.Lot{}, err
	}
	if value.CreatedAt, err = parseTime(createdAt); err != nil {
		return resource.Lot{}, err
	}
	value.UpdatedAt, err = parseTime(updatedAt)
	return value, err
}

type tasks struct{ queryer queryer }

func (r *tasks) Create(ctx context.Context, value resource.Task) error {
	_, err := r.queryer.ExecContext(ctx, `
		INSERT INTO resource_tasks(id,tenant_id,plan_id,zone_id,requested_by,approved_by,vehicle_id,priority,status,attempts,maximum_attempts,next_attempt_at,last_error,lease_token,lease_expires_at,version,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, value.ID, value.TenantID, value.PlanID, value.ZoneID,
		value.RequestedBy, nullableString(value.ApprovedBy), nullableString(value.VehicleID), value.Priority,
		string(value.Status), value.Attempts, value.MaximumAttempts, formatTime(value.NextAttemptAt), value.LastError,
		value.LeaseToken, optionalTime(value.LeaseExpiresAt), value.Version, formatTime(value.CreatedAt), formatTime(value.UpdatedAt))
	if err != nil {
		return mapError(err)
	}
	return r.SaveItems(ctx, value.ID, value.Items)
}

func (r *tasks) Get(ctx context.Context, tenantID, id string) (resource.Task, error) {
	value, err := scanTask(r.queryer.QueryRowContext(ctx, taskSelect+` WHERE tenant_id=? AND id=?`, tenantID, id))
	if err != nil {
		return resource.Task{}, err
	}
	value.Items, err = r.loadItems(ctx, value.ID)
	return value, err
}

func (r *tasks) Update(ctx context.Context, value resource.Task, expectedVersion int64) error {
	result, err := r.queryer.ExecContext(ctx, `
		UPDATE resource_tasks SET approved_by=?,vehicle_id=?,priority=?,status=?,attempts=?,maximum_attempts=?,next_attempt_at=?,last_error=?,lease_token=?,lease_expires_at=?,version=?,updated_at=?
		WHERE tenant_id=? AND id=? AND version=?`, nullableString(value.ApprovedBy), nullableString(value.VehicleID), value.Priority,
		string(value.Status), value.Attempts, value.MaximumAttempts, formatTime(value.NextAttemptAt), value.LastError,
		value.LeaseToken, optionalTime(value.LeaseExpiresAt), value.Version, formatTime(value.UpdatedAt), value.TenantID, value.ID, expectedVersion)
	if err != nil {
		return mapError(err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return common.ErrVersion
	}
	return r.SaveItems(ctx, value.ID, value.Items)
}

func (r *tasks) SaveItems(ctx context.Context, taskID string, items []resource.TaskItem) error {
	if _, err := r.queryer.ExecContext(ctx, `DELETE FROM resource_task_items WHERE task_id=?`, taskID); err != nil {
		return err
	}
	for _, item := range items {
		if _, err := r.queryer.ExecContext(ctx, `INSERT INTO resource_task_items(task_id,kind,quantity,allocated) VALUES(?,?,?,?)`, taskID, string(item.Kind), item.Quantity, item.Allocated); err != nil {
			return mapError(err)
		}
	}
	return nil
}

func (r *tasks) AcquireDue(ctx context.Context, now time.Time, limit int, leaseDuration time.Duration) ([]resource.Task, error) {
	if limit < 1 || leaseDuration <= 0 {
		return nil, common.ErrInvalid
	}
	rows, err := r.queryer.QueryContext(ctx, taskSelect+`
		WHERE status IN ('queued','failed') AND next_attempt_at<=? AND (lease_expires_at IS NULL OR lease_expires_at<=?)
		ORDER BY priority DESC,next_attempt_at,created_at LIMIT ?`, formatTime(now), formatTime(now), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var values []resource.Task
	for rows.Next() {
		value, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		value.Items, err = r.loadItems(ctx, value.ID)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func (r *tasks) List(ctx context.Context, tenantID string, status resource.TaskStatus, page pagination.Request) (pagination.Page[resource.Task], error) {
	page, err := page.Normalize()
	if err != nil {
		return pagination.Page[resource.Task]{}, err
	}
	where := ` WHERE tenant_id=?`
	args := []any{tenantID}
	if status != "" {
		where += ` AND status=?`
		args = append(args, string(status))
	}
	var total int
	if err := r.queryer.QueryRowContext(ctx, `SELECT COUNT(*) FROM resource_tasks`+where, args...).Scan(&total); err != nil {
		return pagination.Page[resource.Task]{}, err
	}
	args = append(args, page.Limit+1)
	rows, err := r.queryer.QueryContext(ctx, taskSelect+where+` ORDER BY updated_at DESC,id DESC LIMIT ?`, args...)
	if err != nil {
		return pagination.Page[resource.Task]{}, err
	}
	defer rows.Close()
	values := make([]resource.Task, 0, page.Limit+1)
	for rows.Next() {
		value, err := scanTask(rows)
		if err != nil {
			return pagination.Page[resource.Task]{}, err
		}
		value.Items, err = r.loadItems(ctx, value.ID)
		if err != nil {
			return pagination.Page[resource.Task]{}, err
		}
		values = append(values, value)
	}
	result := pagination.Page[resource.Task]{Items: values, Total: total}
	if len(values) > page.Limit {
		last := values[page.Limit-1]
		result.Items = values[:page.Limit]
		result.NextCursor, _ = pagination.Encode(pagination.Cursor{Timestamp: last.UpdatedAt, ID: last.ID})
	}
	return result, rows.Err()
}

func (r *tasks) loadItems(ctx context.Context, taskID string) ([]resource.TaskItem, error) {
	rows, err := r.queryer.QueryContext(ctx, `SELECT kind,quantity,allocated FROM resource_task_items WHERE task_id=? ORDER BY kind`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var values []resource.TaskItem
	for rows.Next() {
		var item resource.TaskItem
		var kind string
		if err := rows.Scan(&kind, &item.Quantity, &item.Allocated); err != nil {
			return nil, err
		}
		item.Kind = resource.Kind(kind)
		values = append(values, item)
	}
	return values, rows.Err()
}

const taskSelect = `SELECT id,tenant_id,plan_id,zone_id,requested_by,approved_by,vehicle_id,priority,status,attempts,maximum_attempts,next_attempt_at,last_error,lease_token,lease_expires_at,version,created_at,updated_at FROM resource_tasks`

func scanTask(row rowScanner) (resource.Task, error) {
	var value resource.Task
	var approvedBy, vehicleID, leaseExpiresAt sql.NullString
	var status, nextAttemptAt, createdAt, updatedAt string
	err := row.Scan(&value.ID, &value.TenantID, &value.PlanID, &value.ZoneID, &value.RequestedBy,
		&approvedBy, &vehicleID, &value.Priority, &status, &value.Attempts, &value.MaximumAttempts,
		&nextAttemptAt, &value.LastError, &value.LeaseToken, &leaseExpiresAt, &value.Version, &createdAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return resource.Task{}, common.ErrNotFound
	}
	if err != nil {
		return resource.Task{}, fmt.Errorf("scan resource task: %w", err)
	}
	value.ApprovedBy = approvedBy.String
	value.VehicleID = vehicleID.String
	value.Status = resource.TaskStatus(status)
	if value.NextAttemptAt, err = parseTime(nextAttemptAt); err != nil {
		return resource.Task{}, err
	}
	if value.LeaseExpiresAt, err = parseOptionalTime(leaseExpiresAt); err != nil {
		return resource.Task{}, err
	}
	if value.CreatedAt, err = parseTime(createdAt); err != nil {
		return resource.Task{}, err
	}
	value.UpdatedAt, err = parseTime(updatedAt)
	return value, err
}
