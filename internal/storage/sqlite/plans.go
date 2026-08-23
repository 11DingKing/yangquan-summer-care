package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/response"
	"github.com/11DingKing/yangquan-summer-care/internal/pagination"
)

type plans struct{ queryer queryer }

func (r *plans) Create(ctx context.Context, value response.Plan) error {
	_, err := r.queryer.ExecContext(ctx, `
		INSERT INTO response_plans(id,tenant_id,name,storm_name,level,status,starts_at,ends_at,version,activated_at,closed_at,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, value.ID, value.TenantID, value.Name, value.StormName,
		string(value.Level), string(value.Status), formatTime(value.ValidWindow.StartsAt), formatTime(value.ValidWindow.EndsAt),
		value.Version, optionalTime(value.ActivatedAt), optionalTime(value.ClosedAt), formatTime(value.CreatedAt), formatTime(value.UpdatedAt))
	return mapError(err)
}

func (r *plans) Get(ctx context.Context, tenantID, id string) (response.Plan, error) {
	row := r.queryer.QueryRowContext(ctx, planSelect+` WHERE tenant_id=? AND id=?`, tenantID, id)
	return scanPlan(row)
}

func (r *plans) Update(ctx context.Context, value response.Plan, expectedVersion int64) error {
	result, err := r.queryer.ExecContext(ctx, `
		UPDATE response_plans SET name=?,storm_name=?,level=?,status=?,starts_at=?,ends_at=?,version=?,activated_at=?,closed_at=?,updated_at=?
		WHERE tenant_id=? AND id=? AND version=?`, value.Name, value.StormName, string(value.Level), string(value.Status),
		formatTime(value.ValidWindow.StartsAt), formatTime(value.ValidWindow.EndsAt), value.Version,
		optionalTime(value.ActivatedAt), optionalTime(value.ClosedAt), formatTime(value.UpdatedAt), value.TenantID, value.ID, expectedVersion)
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

func (r *plans) List(ctx context.Context, tenantID string, status response.Status, page pagination.Request) (pagination.Page[response.Plan], error) {
	page, err := page.Normalize()
	if err != nil {
		return pagination.Page[response.Plan]{}, err
	}
	args := []any{}
	where := ``
	if tenantID != "" {
		args = append(args, tenantID)
		where = ` WHERE tenant_id=?`
	}
	if status != "" {
		if where == `` {
			where = ` WHERE status=?`
		} else {
			where += ` AND status=?`
		}
		args = append(args, string(status))
	}
	var total int
	if err := r.queryer.QueryRowContext(ctx, `SELECT COUNT(*) FROM response_plans`+where, args...).Scan(&total); err != nil {
		return pagination.Page[response.Plan]{}, err
	}
	order := strings.ToUpper(page.Order)
	queryArgs := append(append([]any{}, args...), page.Limit+1)
	rows, err := r.queryer.QueryContext(ctx, planSelect+where+` ORDER BY updated_at `+order+`, id `+order+` LIMIT ?`, queryArgs...)
	if err != nil {
		return pagination.Page[response.Plan]{}, err
	}
	defer rows.Close()
	values := make([]response.Plan, 0, page.Limit+1)
	for rows.Next() {
		value, err := scanPlan(rows)
		if err != nil {
			return pagination.Page[response.Plan]{}, err
		}
		values = append(values, value)
	}
	result := pagination.Page[response.Plan]{Items: values, Total: total}
	if len(values) > page.Limit {
		last := values[page.Limit-1]
		result.Items = values[:page.Limit]
		result.NextCursor, _ = pagination.Encode(pagination.Cursor{Timestamp: last.UpdatedAt, ID: last.ID})
	}
	return result, rows.Err()
}

func (r *plans) CountOpenDependencies(ctx context.Context, tenantID, planID string) (int, int, int, error) {
	var shelterCount, taskCount, incidentCount int
	err := r.queryer.QueryRowContext(ctx, `
		SELECT
		 (SELECT COUNT(*) FROM shelter_applications WHERE tenant_id=? AND plan_id=? AND status IN ('reserved','checked_in')),
		 (SELECT COUNT(*) FROM resource_tasks WHERE tenant_id=? AND plan_id=? AND status NOT IN ('delivered','failed','cancelled')),
		 (SELECT COUNT(*) FROM incidents WHERE tenant_id=? AND plan_id=? AND status != 'closed')`,
		tenantID, planID, tenantID, planID, tenantID, planID).Scan(&shelterCount, &taskCount, &incidentCount)
	return shelterCount, taskCount, incidentCount, err
}

const planSelect = `SELECT id,tenant_id,name,storm_name,level,status,starts_at,ends_at,version,activated_at,closed_at,created_at,updated_at FROM response_plans`

func scanPlan(row rowScanner) (response.Plan, error) {
	var value response.Plan
	var level, status, startsAt, endsAt, createdAt, updatedAt string
	var activatedAt, closedAt sql.NullString
	err := row.Scan(&value.ID, &value.TenantID, &value.Name, &value.StormName, &level, &status,
		&startsAt, &endsAt, &value.Version, &activatedAt, &closedAt, &createdAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return response.Plan{}, common.ErrNotFound
	}
	if err != nil {
		return response.Plan{}, fmt.Errorf("scan response plan: %w", err)
	}
	value.Level = response.Level(level)
	value.Status = response.Status(status)
	if value.ValidWindow.StartsAt, err = parseTime(startsAt); err != nil {
		return response.Plan{}, err
	}
	if value.ValidWindow.EndsAt, err = parseTime(endsAt); err != nil {
		return response.Plan{}, err
	}
	if value.ActivatedAt, err = parseOptionalTime(activatedAt); err != nil {
		return response.Plan{}, err
	}
	if value.ClosedAt, err = parseOptionalTime(closedAt); err != nil {
		return response.Plan{}, err
	}
	if value.CreatedAt, err = parseTime(createdAt); err != nil {
		return response.Plan{}, err
	}
	value.UpdatedAt, err = parseTime(updatedAt)
	return value, err
}

func optionalTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return formatTime(*value)
}

type zones struct{ queryer queryer }

func (r *zones) Create(ctx context.Context, value response.Zone) error {
	_, err := r.queryer.ExecContext(ctx, `INSERT INTO zones(id,tenant_id,code,name,coastal,risk_level,created_at) VALUES(?,?,?,?,?,?,?)`,
		value.ID, value.TenantID, value.Code, value.Name, boolInt(value.Coastal), value.RiskLevel, formatTime(value.CreatedAt))
	return mapError(err)
}

func (r *zones) Get(ctx context.Context, tenantID, id string) (response.Zone, error) {
	return scanZone(r.queryer.QueryRowContext(ctx, `SELECT id,tenant_id,code,name,coastal,risk_level,created_at FROM zones WHERE tenant_id=? AND id=?`, tenantID, id))
}

func (r *zones) AttachToPlan(ctx context.Context, value response.PlanZone) error {
	_, err := r.queryer.ExecContext(ctx, `INSERT INTO plan_zones(plan_id,zone_id,priority,added_at) VALUES(?,?,?,?)`, value.PlanID, value.ZoneID, value.Priority, formatTime(value.AddedAt))
	return mapError(err)
}

func (r *zones) ListForPlan(ctx context.Context, tenantID, planID string) ([]response.Zone, error) {
	rows, err := r.queryer.QueryContext(ctx, `SELECT z.id,z.tenant_id,z.code,z.name,z.coastal,z.risk_level,z.created_at FROM zones z JOIN plan_zones pz ON pz.zone_id=z.id JOIN response_plans p ON p.id=pz.plan_id WHERE z.tenant_id=? AND p.id=? ORDER BY pz.priority,z.code`, tenantID, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var values []response.Zone
	for rows.Next() {
		value, err := scanZone(rows)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func scanZone(row rowScanner) (response.Zone, error) {
	var value response.Zone
	var coastal int
	var createdAt string
	err := row.Scan(&value.ID, &value.TenantID, &value.Code, &value.Name, &coastal, &value.RiskLevel, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return response.Zone{}, common.ErrNotFound
	}
	if err != nil {
		return response.Zone{}, err
	}
	value.Coastal = coastal == 1
	value.CreatedAt, err = parseTime(createdAt)
	return value, err
}
