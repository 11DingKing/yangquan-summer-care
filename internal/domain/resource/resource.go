package resource

import (
	"strings"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
)

type Kind string

const (
	KindWater      Kind = "water"
	KindFood       Kind = "food"
	KindMedicine   Kind = "medicine"
	KindGenerator  Kind = "generator"
	KindPump       Kind = "pump"
	KindRescueBoat Kind = "rescue_boat"
	KindShelterKit Kind = "shelter_kit"
)

func (k Kind) Valid() bool {
	switch k {
	case KindWater, KindFood, KindMedicine, KindGenerator, KindPump, KindRescueBoat, KindShelterKit:
		return true
	default:
		return false
	}
}

type Lot struct {
	ID        string     `json:"id"`
	TenantID  string     `json:"tenant_id"`
	DepotID   string     `json:"depot_id"`
	Kind      Kind       `json:"kind"`
	BatchCode string     `json:"batch_code"`
	Quantity  int        `json:"quantity"`
	Reserved  int        `json:"reserved"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	Version   int64      `json:"version"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

func NewLot(id, tenantID, depotID string, kind Kind, batchCode string, quantity int, expiresAt *time.Time, now time.Time) (Lot, error) {
	batchCode = common.NormalizeCode(batchCode)
	if !common.ValidID(id) || !common.ValidID(tenantID) || !common.ValidID(depotID) || !kind.Valid() || batchCode == "" || quantity < 1 {
		return Lot{}, common.ErrInvalid
	}
	if expiresAt != nil && !expiresAt.After(now) {
		return Lot{}, common.ErrInvalid
	}
	return Lot{ID: id, TenantID: tenantID, DepotID: depotID, Kind: kind, BatchCode: batchCode,
		Quantity: quantity, ExpiresAt: expiresAt, Version: 1, CreatedAt: now.UTC(), UpdatedAt: now.UTC()}, nil
}

func (l Lot) Available(now time.Time) int {
	if l.ExpiresAt != nil && !now.Before(*l.ExpiresAt) {
		return 0
	}
	value := l.Quantity - l.Reserved
	if value < 0 {
		return 0
	}
	return value
}

func (l *Lot) Reserve(quantity int, now time.Time) error {
	if quantity < 1 || l.Available(now) < quantity {
		return common.ErrCapacity
	}
	l.Reserved += quantity
	l.Version++
	l.UpdatedAt = now.UTC()
	return nil
}

func (l *Lot) Release(quantity int, now time.Time) error {
	if quantity < 1 || quantity > l.Reserved {
		return common.ErrInvalid
	}
	l.Reserved -= quantity
	l.Version++
	l.UpdatedAt = now.UTC()
	return nil
}

func (l *Lot) Consume(quantity int, now time.Time) error {
	if quantity < 1 || quantity > l.Reserved || quantity > l.Quantity {
		return common.ErrInvalid
	}
	l.Reserved -= quantity
	l.Quantity -= quantity
	l.Version++
	l.UpdatedAt = now.UTC()
	return nil
}

type TaskStatus string

const (
	TaskSubmitted TaskStatus = "submitted"
	TaskApproved  TaskStatus = "approved"
	TaskQueued    TaskStatus = "queued"
	TaskInTransit TaskStatus = "in_transit"
	TaskDelivered TaskStatus = "delivered"
	TaskFailed    TaskStatus = "failed"
	TaskCancelled TaskStatus = "cancelled"
)

type TaskItem struct {
	Kind      Kind `json:"kind"`
	Quantity  int  `json:"quantity"`
	Allocated int  `json:"allocated"`
}

func (i TaskItem) Validate() error {
	if !i.Kind.Valid() || i.Quantity < 1 || i.Allocated < 0 || i.Allocated > i.Quantity {
		return common.ErrInvalid
	}
	return nil
}

type Task struct {
	ID              string     `json:"id"`
	TenantID        string     `json:"tenant_id"`
	PlanID          string     `json:"plan_id"`
	ZoneID          string     `json:"zone_id"`
	RequestedBy     string     `json:"requested_by"`
	ApprovedBy      string     `json:"approved_by,omitempty"`
	VehicleID       string     `json:"vehicle_id,omitempty"`
	Items           []TaskItem `json:"items"`
	Priority        int        `json:"priority"`
	Status          TaskStatus `json:"status"`
	Attempts        int        `json:"attempts"`
	MaximumAttempts int        `json:"maximum_attempts"`
	NextAttemptAt   time.Time  `json:"next_attempt_at"`
	LastError       string     `json:"last_error,omitempty"`
	LeaseToken      string     `json:"-"`
	LeaseExpiresAt  *time.Time `json:"lease_expires_at,omitempty"`
	Version         int64      `json:"version"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func NewTask(id, tenantID, planID, zoneID, requestedBy string, items []TaskItem, priority, maximumAttempts int, now time.Time) (Task, error) {
	if !common.ValidID(id) || !common.ValidID(tenantID) || !common.ValidID(planID) || !common.ValidID(zoneID) || !common.ValidID(requestedBy) || len(items) == 0 || priority < 1 || priority > 100 || maximumAttempts < 1 || maximumAttempts > 20 {
		return Task{}, common.ErrInvalid
	}
	seen := make(map[Kind]struct{}, len(items))
	copyItems := make([]TaskItem, len(items))
	for index, item := range items {
		if item.Validate() != nil {
			return Task{}, common.ErrInvalid
		}
		if _, exists := seen[item.Kind]; exists {
			return Task{}, common.ErrAlreadyExists
		}
		seen[item.Kind] = struct{}{}
		copyItems[index] = item
	}
	return Task{ID: id, TenantID: tenantID, PlanID: planID, ZoneID: zoneID, RequestedBy: requestedBy,
		Items: copyItems, Priority: priority, Status: TaskSubmitted, MaximumAttempts: maximumAttempts,
		NextAttemptAt: now.UTC(), Version: 1, CreatedAt: now.UTC(), UpdatedAt: now.UTC()}, nil
}

func (t *Task) Approve(actorID string, now time.Time) error {
	if t.Status != TaskSubmitted || !common.ValidID(actorID) {
		return common.ErrTransition
	}
	for _, item := range t.Items {
		if item.Allocated != item.Quantity {
			return common.ErrCapacity
		}
	}
	t.ApprovedBy = actorID
	t.Status = TaskApproved
	t.Version++
	t.UpdatedAt = now.UTC()
	return nil
}

func (t *Task) Queue(vehicleID string, now time.Time) error {
	if t.Status != TaskApproved || strings.TrimSpace(vehicleID) == "" {
		return common.ErrTransition
	}
	t.VehicleID = vehicleID
	t.Status = TaskQueued
	t.NextAttemptAt = now.UTC()
	t.Version++
	t.UpdatedAt = now.UTC()
	return nil
}

func (t *Task) AcquireLease(token string, now time.Time, duration time.Duration) error {
	if t.Status != TaskQueued && t.Status != TaskFailed {
		return common.ErrTransition
	}
	if t.LeaseExpiresAt != nil && now.Before(*t.LeaseExpiresAt) {
		return common.ErrConflict
	}
	if token == "" || duration <= 0 || now.Before(t.NextAttemptAt) {
		return common.ErrInvalid
	}
	expires := now.UTC().Add(duration)
	t.LeaseToken = token
	t.LeaseExpiresAt = &expires
	t.Version++
	t.UpdatedAt = now.UTC()
	return nil
}

func (t *Task) Start(token string, now time.Time) error {
	if t.LeaseToken == "" || t.LeaseToken != token || t.LeaseExpiresAt == nil || !now.Before(*t.LeaseExpiresAt) {
		return common.ErrLeaseLost
	}
	t.Status = TaskInTransit
	t.Version++
	t.UpdatedAt = now.UTC()
	return nil
}

func (t *Task) Deliver(token string, now time.Time) error {
	if t.Status != TaskInTransit || t.LeaseToken != token {
		return common.ErrLeaseLost
	}
	t.Status = TaskDelivered
	t.LeaseToken = ""
	t.LeaseExpiresAt = nil
	t.LastError = ""
	t.Version++
	t.UpdatedAt = now.UTC()
	return nil
}

func (t *Task) Fail(token, reason string, now time.Time, backoff time.Duration) error {
	if t.Status != TaskInTransit || t.LeaseToken != token || strings.TrimSpace(reason) == "" || backoff < 0 {
		return common.ErrLeaseLost
	}
	t.Attempts++
	t.LastError = common.NormalizeText(reason)
	t.LeaseToken = ""
	t.LeaseExpiresAt = nil
	if t.Attempts >= t.MaximumAttempts {
		t.Status = TaskFailed
		t.NextAttemptAt = time.Time{}
	} else {
		t.Status = TaskQueued
		t.NextAttemptAt = now.UTC().Add(backoff)
	}
	t.Version++
	t.UpdatedAt = now.UTC()
	return nil
}

func (t *Task) Cancel(now time.Time) error {
	if t.Status != TaskSubmitted && t.Status != TaskApproved && t.Status != TaskQueued {
		return common.ErrTransition
	}
	t.Status = TaskCancelled
	t.LeaseToken = ""
	t.LeaseExpiresAt = nil
	t.Version++
	t.UpdatedAt = now.UTC()
	return nil
}
