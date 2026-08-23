package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/shelter"
)

type shelters struct{ queryer queryer }

func (r *shelters) Create(ctx context.Context, value shelter.Shelter) error {
	_, err := r.queryer.ExecContext(ctx, `
		INSERT INTO shelters(id,tenant_id,zone_id,name,address,capacity,reserved,occupied,accessible,medical_support,status,version,opened_at,closed_at,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, value.ID, value.TenantID, value.ZoneID, value.Name, value.Address,
		value.Capacity, value.Reserved, value.Occupied, boolInt(value.Accessible), boolInt(value.MedicalSupport),
		string(value.Status), value.Version, optionalTime(value.OpenedAt), optionalTime(value.ClosedAt), formatTime(value.CreatedAt), formatTime(value.UpdatedAt))
	return mapError(err)
}

func (r *shelters) Get(ctx context.Context, tenantID, id string) (shelter.Shelter, error) {
	return scanShelter(r.queryer.QueryRowContext(ctx, shelterSelect+` WHERE tenant_id=? AND id=?`, tenantID, id))
}

func (r *shelters) Update(ctx context.Context, value shelter.Shelter, expectedVersion int64) error {
	result, err := r.queryer.ExecContext(ctx, `
		UPDATE shelters SET name=?,address=?,capacity=?,reserved=?,occupied=?,accessible=?,medical_support=?,status=?,version=?,opened_at=?,closed_at=?,updated_at=?
		WHERE tenant_id=? AND id=? AND version=?`, value.Name, value.Address, value.Capacity, value.Reserved, value.Occupied,
		boolInt(value.Accessible), boolInt(value.MedicalSupport), string(value.Status), value.Version,
		optionalTime(value.OpenedAt), optionalTime(value.ClosedAt), formatTime(value.UpdatedAt), value.TenantID, value.ID, expectedVersion)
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

func (r *shelters) ReserveCapacity(ctx context.Context, tenantID, id string, people int, expectedVersion int64, updatedAt time.Time) error {
	result, err := r.queryer.ExecContext(ctx, `
		UPDATE shelters SET reserved=reserved+?,status=CASE WHEN reserved+occupied+?=capacity THEN 'full' ELSE status END,version=version+1,updated_at=?
		WHERE tenant_id=? AND id=? AND version=? AND status='open' AND capacity-reserved-occupied>=?`,
		people, people, formatTime(updatedAt), tenantID, id, expectedVersion, people)
	if err != nil {
		return mapError(err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return common.ErrCapacity
	}
	return nil
}

func (r *shelters) ListAvailable(ctx context.Context, tenantID, zoneID string, accessible, medical bool, minimum int) ([]shelter.Shelter, error) {
	rows, err := r.queryer.QueryContext(ctx, shelterSelect+`
		WHERE tenant_id=? AND zone_id=? AND status='open' AND capacity-reserved-occupied>=?
		AND (?=0 OR accessible=1) AND (?=0 OR medical_support=1)
		ORDER BY capacity-reserved-occupied DESC,name`, tenantID, zoneID, minimum, boolInt(accessible), boolInt(medical))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var values []shelter.Shelter
	for rows.Next() {
		value, err := scanShelter(rows)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

const shelterSelect = `SELECT id,tenant_id,zone_id,name,address,capacity,reserved,occupied,accessible,medical_support,status,version,opened_at,closed_at,created_at,updated_at FROM shelters`

func scanShelter(row rowScanner) (shelter.Shelter, error) {
	var value shelter.Shelter
	var accessible, medical int
	var status, createdAt, updatedAt string
	var openedAt, closedAt sql.NullString
	err := row.Scan(&value.ID, &value.TenantID, &value.ZoneID, &value.Name, &value.Address, &value.Capacity,
		&value.Reserved, &value.Occupied, &accessible, &medical, &status, &value.Version,
		&openedAt, &closedAt, &createdAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return shelter.Shelter{}, common.ErrNotFound
	}
	if err != nil {
		return shelter.Shelter{}, fmt.Errorf("scan shelter: %w", err)
	}
	value.Accessible = accessible == 1
	value.MedicalSupport = medical == 1
	value.Status = shelter.ShelterStatus(status)
	if value.OpenedAt, err = parseOptionalTime(openedAt); err != nil {
		return shelter.Shelter{}, err
	}
	if value.ClosedAt, err = parseOptionalTime(closedAt); err != nil {
		return shelter.Shelter{}, err
	}
	if value.CreatedAt, err = parseTime(createdAt); err != nil {
		return shelter.Shelter{}, err
	}
	value.UpdatedAt, err = parseTime(updatedAt)
	return value, err
}

type applications struct{ queryer queryer }

func (r *applications) Create(ctx context.Context, value shelter.Application) error {
	_, err := r.queryer.ExecContext(ctx, `
		INSERT INTO shelter_applications(id,tenant_id,plan_id,zone_id,shelter_id,household_reference,people,needs_accessibility,needs_medical_support,status,version,submitted_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, value.ID, value.TenantID, value.PlanID, value.ZoneID, nullableString(value.ShelterID),
		value.HouseholdReference, value.People, boolInt(value.NeedsAccessibility), boolInt(value.NeedsMedicalSupport),
		string(value.Status), value.Version, formatTime(value.SubmittedAt), formatTime(value.UpdatedAt))
	return mapError(err)
}

func (r *applications) Get(ctx context.Context, tenantID, id string) (shelter.Application, error) {
	return scanApplication(r.queryer.QueryRowContext(ctx, applicationSelect+` WHERE tenant_id=? AND id=?`, tenantID, id))
}

func (r *applications) Update(ctx context.Context, value shelter.Application, expectedVersion int64) error {
	result, err := r.queryer.ExecContext(ctx, `
		UPDATE shelter_applications SET shelter_id=?,people=?,needs_accessibility=?,needs_medical_support=?,status=?,version=?,updated_at=?
		WHERE tenant_id=? AND id=? AND version=?`, nullableString(value.ShelterID), value.People,
		boolInt(value.NeedsAccessibility), boolInt(value.NeedsMedicalSupport), string(value.Status), value.Version,
		formatTime(value.UpdatedAt), value.TenantID, value.ID, expectedVersion)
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

func (r *applications) FindByHousehold(ctx context.Context, tenantID, planID, household string) (shelter.Application, error) {
	return scanApplication(r.queryer.QueryRowContext(ctx, applicationSelect+` WHERE tenant_id=? AND plan_id=? AND household_reference=?`, tenantID, planID, household))
}

const applicationSelect = `SELECT id,tenant_id,plan_id,zone_id,shelter_id,household_reference,people,needs_accessibility,needs_medical_support,status,version,submitted_at,updated_at FROM shelter_applications`

func scanApplication(row rowScanner) (shelter.Application, error) {
	var value shelter.Application
	var shelterID sql.NullString
	var accessible, medical int
	var status, submittedAt, updatedAt string
	err := row.Scan(&value.ID, &value.TenantID, &value.PlanID, &value.ZoneID, &shelterID,
		&value.HouseholdReference, &value.People, &accessible, &medical, &status, &value.Version, &submittedAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return shelter.Application{}, common.ErrNotFound
	}
	if err != nil {
		return shelter.Application{}, err
	}
	value.ShelterID = shelterID.String
	value.NeedsAccessibility = accessible == 1
	value.NeedsMedicalSupport = medical == 1
	value.Status = shelter.ApplicationStatus(status)
	if value.SubmittedAt, err = parseTime(submittedAt); err != nil {
		return shelter.Application{}, err
	}
	value.UpdatedAt, err = parseTime(updatedAt)
	return value, err
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}
