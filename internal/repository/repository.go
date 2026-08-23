package repository

import (
	"context"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/audit"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/identity"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/incident"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/resource"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/response"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/shelter"
	"github.com/11DingKing/yangquan-summer-care/internal/idempotency"
	"github.com/11DingKing/yangquan-summer-care/internal/pagination"
)

type Tx interface {
	Users() Users
	Sessions() Sessions
	Plans() Plans
	Zones() Zones
	Shelters() Shelters
	Applications() Applications
	Lots() Lots
	Tasks() Tasks
	Incidents() Incidents
	Actions() Actions
	Audits() Audits
	Idempotency() Idempotency
}

type Transactor interface {
	WithinTransaction(ctx context.Context, fn func(Tx) error) error
}

type Users interface {
	Create(ctx context.Context, value identity.User) error
	Get(ctx context.Context, tenantID, id string) (identity.User, error)
	GetByUsername(ctx context.Context, tenantID, username string) (identity.User, error)
	SetActive(ctx context.Context, tenantID, id string, active bool, updatedAt time.Time) error
}

type Sessions interface {
	Create(ctx context.Context, value identity.Session) error
	Get(ctx context.Context, tokenHash string) (identity.Session, error)
	Revoke(ctx context.Context, tokenHash string, revokedAt time.Time) error
	DeleteExpired(ctx context.Context, before time.Time) (int64, error)
}

type Plans interface {
	Create(ctx context.Context, value response.Plan) error
	Get(ctx context.Context, tenantID, id string) (response.Plan, error)
	Update(ctx context.Context, value response.Plan, expectedVersion int64) error
	List(ctx context.Context, tenantID string, status response.Status, page pagination.Request) (pagination.Page[response.Plan], error)
	CountOpenDependencies(ctx context.Context, tenantID, planID string) (shelters, tasks, incidents int, err error)
}

type Zones interface {
	Create(ctx context.Context, value response.Zone) error
	Get(ctx context.Context, tenantID, id string) (response.Zone, error)
	AttachToPlan(ctx context.Context, value response.PlanZone) error
	ListForPlan(ctx context.Context, tenantID, planID string) ([]response.Zone, error)
}

type Shelters interface {
	Create(ctx context.Context, value shelter.Shelter) error
	Get(ctx context.Context, tenantID, id string) (shelter.Shelter, error)
	Update(ctx context.Context, value shelter.Shelter, expectedVersion int64) error
	ReserveCapacity(ctx context.Context, tenantID, id string, people int, expectedVersion int64, updatedAt time.Time) error
	ListAvailable(ctx context.Context, tenantID, zoneID string, accessible, medical bool, minimum int) ([]shelter.Shelter, error)
}

type Applications interface {
	Create(ctx context.Context, value shelter.Application) error
	Get(ctx context.Context, tenantID, id string) (shelter.Application, error)
	Update(ctx context.Context, value shelter.Application, expectedVersion int64) error
	FindByHousehold(ctx context.Context, tenantID, planID, household string) (shelter.Application, error)
}

type Lots interface {
	Create(ctx context.Context, value resource.Lot) error
	Get(ctx context.Context, tenantID, id string) (resource.Lot, error)
	Update(ctx context.Context, value resource.Lot, expectedVersion int64) error
	ListAvailable(ctx context.Context, tenantID, kind string, now time.Time) ([]resource.Lot, error)
}

type Tasks interface {
	Create(ctx context.Context, value resource.Task) error
	Get(ctx context.Context, tenantID, id string) (resource.Task, error)
	Update(ctx context.Context, value resource.Task, expectedVersion int64) error
	SaveItems(ctx context.Context, taskID string, items []resource.TaskItem) error
	AcquireDue(ctx context.Context, now time.Time, limit int, leaseDuration time.Duration) ([]resource.Task, error)
	List(ctx context.Context, tenantID string, status resource.TaskStatus, page pagination.Request) (pagination.Page[resource.Task], error)
}

type Incidents interface {
	Create(ctx context.Context, value incident.Incident) error
	Get(ctx context.Context, tenantID, id string) (incident.Incident, error)
	Update(ctx context.Context, value incident.Incident, expectedVersion int64) error
	List(ctx context.Context, tenantID, zoneID string, status incident.Status, page pagination.Request) (pagination.Page[incident.Incident], error)
}

type Actions interface {
	Create(ctx context.Context, value incident.Action) error
	Complete(ctx context.Context, incidentID, actionID string, completedAt time.Time) error
	List(ctx context.Context, incidentID string) ([]incident.Action, error)
}

type Audits interface {
	Append(ctx context.Context, value audit.Event) error
	ListObject(ctx context.Context, tenantID, objectType, objectID string, limit int) ([]audit.Event, error)
}

type Idempotency interface {
	Get(ctx context.Context, digest string, now time.Time) (idempotency.Record, error)
	Put(ctx context.Context, value idempotency.Record) error
	DeleteExpired(ctx context.Context, before time.Time) (int64, error)
}
