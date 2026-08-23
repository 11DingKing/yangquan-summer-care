package response

import (
	"strings"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
)

type Level string

const (
	LevelIV  Level = "IV"
	LevelIII Level = "III"
	LevelII  Level = "II"
	LevelI   Level = "I"
)

func (l Level) Valid() bool {
	return l == LevelIV || l == LevelIII || l == LevelII || l == LevelI
}

func (l Level) Severity() int {
	switch l {
	case LevelI:
		return 4
	case LevelII:
		return 3
	case LevelIII:
		return 2
	case LevelIV:
		return 1
	default:
		return 0
	}
}

type Status string

const (
	StatusDraft   Status = "draft"
	StatusActive  Status = "active"
	StatusStandby Status = "standby"
	StatusClosed  Status = "closed"
)

type Plan struct {
	ID          string        `json:"id"`
	TenantID    string        `json:"tenant_id"`
	Name        string        `json:"name"`
	StormName   string        `json:"storm_name"`
	Level       Level         `json:"level"`
	Status      Status        `json:"status"`
	ValidWindow common.Window `json:"valid_window"`
	Version     int64         `json:"version"`
	ActivatedAt *time.Time    `json:"activated_at,omitempty"`
	ClosedAt    *time.Time    `json:"closed_at,omitempty"`
	CreatedAt   time.Time     `json:"created_at"`
	UpdatedAt   time.Time     `json:"updated_at"`
}

func NewPlan(id, tenantID, name, stormName string, level Level, window common.Window, now time.Time) (Plan, error) {
	name = common.NormalizeText(name)
	stormName = common.NormalizeText(stormName)
	if !common.ValidID(id) || !common.ValidID(tenantID) || name == "" || stormName == "" || !level.Valid() || window.Validate() != nil {
		return Plan{}, common.ErrInvalid
	}
	return Plan{ID: id, TenantID: tenantID, Name: name, StormName: stormName, Level: level,
		Status: StatusDraft, ValidWindow: window, Version: 1, CreatedAt: now.UTC(), UpdatedAt: now.UTC()}, nil
}

func (p *Plan) Activate(now time.Time) error {
	if p.Status != StatusDraft && p.Status != StatusStandby {
		return common.ErrTransition
	}
	if !p.ValidWindow.Contains(now) {
		return common.ErrInvalid
	}
	value := now.UTC()
	p.Status = StatusActive
	p.ActivatedAt = &value
	p.ClosedAt = nil
	p.Version++
	p.UpdatedAt = value
	return nil
}

func (p *Plan) Standby(now time.Time) error {
	if p.Status != StatusActive {
		return common.ErrTransition
	}
	p.Status = StatusStandby
	p.Version++
	p.UpdatedAt = now.UTC()
	return nil
}

func (p *Plan) Escalate(level Level, now time.Time) error {
	if p.Status != StatusActive || !level.Valid() || level.Severity() <= p.Level.Severity() {
		return common.ErrTransition
	}
	p.Level = level
	p.Version++
	p.UpdatedAt = now.UTC()
	return nil
}

func (p *Plan) Close(now time.Time, openShelters, pendingTasks, openIncidents int) error {
	if p.Status != StatusActive && p.Status != StatusStandby {
		return common.ErrTransition
	}
	if openShelters > 0 || pendingTasks > 0 || openIncidents > 0 {
		return common.ErrConflict
	}
	value := now.UTC()
	p.Status = StatusClosed
	p.ClosedAt = &value
	p.Version++
	p.UpdatedAt = value
	return nil
}

type Zone struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenant_id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Coastal   bool      `json:"coastal"`
	RiskLevel int       `json:"risk_level"`
	CreatedAt time.Time `json:"created_at"`
}

func NewZone(id, tenantID, code, name string, coastal bool, riskLevel int, now time.Time) (Zone, error) {
	code = common.NormalizeCode(code)
	name = strings.TrimSpace(name)
	if !common.ValidID(id) || !common.ValidID(tenantID) || code == "" || name == "" || riskLevel < 1 || riskLevel > 5 {
		return Zone{}, common.ErrInvalid
	}
	return Zone{ID: id, TenantID: tenantID, Code: code, Name: name, Coastal: coastal, RiskLevel: riskLevel, CreatedAt: now.UTC()}, nil
}

type PlanZone struct {
	PlanID   string    `json:"plan_id"`
	ZoneID   string    `json:"zone_id"`
	Priority int       `json:"priority"`
	AddedAt  time.Time `json:"added_at"`
}

func NewPlanZone(plan Plan, zone Zone, priority int, now time.Time) (PlanZone, error) {
	if plan.TenantID != zone.TenantID || plan.Status == StatusClosed || priority < 1 || priority > 100 {
		return PlanZone{}, common.ErrInvalid
	}
	return PlanZone{PlanID: plan.ID, ZoneID: zone.ID, Priority: priority, AddedAt: now.UTC()}, nil
}
