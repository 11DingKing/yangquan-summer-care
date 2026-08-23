package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/incident"
	"github.com/11DingKing/yangquan-summer-care/internal/pagination"
)

type incidents struct{ queryer queryer }

func (r *incidents) Create(ctx context.Context, value incident.Incident) error {
	_, err := r.queryer.ExecContext(ctx, `
		INSERT INTO incidents(id,tenant_id,plan_id,zone_id,title,description,severity,status,reporter_id,assignee_id,required_actions,completed_actions,resolution,version,reported_at,resolved_at,closed_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, value.ID, value.TenantID, value.PlanID, value.ZoneID,
		value.Title, value.Description, string(value.Severity), string(value.Status), value.ReporterID, nullableString(value.AssigneeID),
		value.RequiredActions, value.CompletedActions, value.Resolution, value.Version, formatTime(value.ReportedAt),
		optionalTime(value.ResolvedAt), optionalTime(value.ClosedAt), formatTime(value.UpdatedAt))
	return mapError(err)
}

func (r *incidents) Get(ctx context.Context, tenantID, id string) (incident.Incident, error) {
	return scanIncident(r.queryer.QueryRowContext(ctx, incidentSelect+` WHERE tenant_id=? AND id=?`, tenantID, id))
}

func (r *incidents) Update(ctx context.Context, value incident.Incident, expectedVersion int64) error {
	result, err := r.queryer.ExecContext(ctx, `
		UPDATE incidents SET title=?,description=?,severity=?,status=?,assignee_id=?,required_actions=?,completed_actions=?,resolution=?,version=?,resolved_at=?,closed_at=?,updated_at=?
		WHERE tenant_id=? AND id=? AND version=?`, value.Title, value.Description, string(value.Severity), string(value.Status),
		nullableString(value.AssigneeID), value.RequiredActions, value.CompletedActions, value.Resolution, value.Version,
		optionalTime(value.ResolvedAt), optionalTime(value.ClosedAt), formatTime(value.UpdatedAt), value.TenantID, value.ID, expectedVersion)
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

func (r *incidents) List(ctx context.Context, tenantID, zoneID string, status incident.Status, page pagination.Request) (pagination.Page[incident.Incident], error) {
	page, err := page.Normalize()
	if err != nil {
		return pagination.Page[incident.Incident]{}, err
	}
	where := ` WHERE tenant_id=?`
	args := []any{tenantID}
	if zoneID != "" {
		where += ` AND zone_id=?`
		args = append(args, zoneID)
	}
	if status != "" {
		where += ` AND status=?`
		args = append(args, string(status))
	}
	var total int
	if err := r.queryer.QueryRowContext(ctx, `SELECT COUNT(*) FROM incidents`+where, args...).Scan(&total); err != nil {
		return pagination.Page[incident.Incident]{}, err
	}
	args = append(args, page.Limit+1)
	rows, err := r.queryer.QueryContext(ctx, incidentSelect+where+` ORDER BY updated_at DESC,id DESC LIMIT ?`, args...)
	if err != nil {
		return pagination.Page[incident.Incident]{}, err
	}
	defer rows.Close()
	values := make([]incident.Incident, 0, page.Limit+1)
	for rows.Next() {
		value, err := scanIncident(rows)
		if err != nil {
			return pagination.Page[incident.Incident]{}, err
		}
		values = append(values, value)
	}
	result := pagination.Page[incident.Incident]{Items: values, Total: total}
	if len(values) > page.Limit {
		last := values[page.Limit-1]
		result.Items = values[:page.Limit]
		result.NextCursor, _ = pagination.Encode(pagination.Cursor{Timestamp: last.UpdatedAt, ID: last.ID})
	}
	return result, rows.Err()
}

const incidentSelect = `SELECT id,tenant_id,plan_id,zone_id,title,description,severity,status,reporter_id,assignee_id,required_actions,completed_actions,resolution,version,reported_at,resolved_at,closed_at,updated_at FROM incidents`

func scanIncident(row rowScanner) (incident.Incident, error) {
	var value incident.Incident
	var assigneeID, resolvedAt, closedAt sql.NullString
	var severity, status, reportedAt, updatedAt string
	err := row.Scan(&value.ID, &value.TenantID, &value.PlanID, &value.ZoneID, &value.Title, &value.Description,
		&severity, &status, &value.ReporterID, &assigneeID, &value.RequiredActions, &value.CompletedActions,
		&value.Resolution, &value.Version, &reportedAt, &resolvedAt, &closedAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return incident.Incident{}, common.ErrNotFound
	}
	if err != nil {
		return incident.Incident{}, fmt.Errorf("scan incident: %w", err)
	}
	value.AssigneeID = assigneeID.String
	value.Severity = incident.Severity(severity)
	value.Status = incident.Status(status)
	if value.ReportedAt, err = parseTime(reportedAt); err != nil {
		return incident.Incident{}, err
	}
	if value.ResolvedAt, err = parseOptionalTime(resolvedAt); err != nil {
		return incident.Incident{}, err
	}
	if value.ClosedAt, err = parseOptionalTime(closedAt); err != nil {
		return incident.Incident{}, err
	}
	value.UpdatedAt, err = parseTime(updatedAt)
	return value, err
}

type actions struct{ queryer queryer }

func (r *actions) Create(ctx context.Context, value incident.Action) error {
	_, err := r.queryer.ExecContext(ctx, `INSERT INTO incident_actions(id,incident_id,kind,description,assigned_to,required,completed_at,created_at) VALUES(?,?,?,?,?,?,?,?)`,
		value.ID, value.IncidentID, string(value.Kind), value.Description, value.AssignedTo, boolInt(value.Required), optionalTime(value.CompletedAt), formatTime(value.CreatedAt))
	return mapError(err)
}

func (r *actions) Complete(ctx context.Context, incidentID, actionID string, completedAt time.Time) error {
	result, err := r.queryer.ExecContext(ctx, `UPDATE incident_actions SET completed_at=COALESCE(completed_at,?) WHERE incident_id=? AND id=?`, formatTime(completedAt), incidentID, actionID)
	if err != nil {
		return mapError(err)
	}
	return requireAffected(result)
}

func (r *actions) List(ctx context.Context, incidentID string) ([]incident.Action, error) {
	rows, err := r.queryer.QueryContext(ctx, `SELECT id,incident_id,kind,description,assigned_to,required,completed_at,created_at FROM incident_actions WHERE incident_id=? ORDER BY created_at,id`, incidentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var values []incident.Action
	for rows.Next() {
		var value incident.Action
		var kind, createdAt string
		var required int
		var completedAt sql.NullString
		if err := rows.Scan(&value.ID, &value.IncidentID, &kind, &value.Description, &value.AssignedTo, &required, &completedAt, &createdAt); err != nil {
			return nil, err
		}
		value.Kind = incident.ActionKind(kind)
		value.Required = required == 1
		if value.CompletedAt, err = parseOptionalTime(completedAt); err != nil {
			return nil, err
		}
		if value.CreatedAt, err = parseTime(createdAt); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}
