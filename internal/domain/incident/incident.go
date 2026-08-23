package incident

import (
	"strings"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
)

type Severity string

const (
	SeverityLow      Severity = "low"
	SeverityMedium   Severity = "medium"
	SeverityHigh     Severity = "high"
	SeverityCritical Severity = "critical"
)

func (s Severity) Rank() int {
	switch s {
	case SeverityLow:
		return 1
	case SeverityMedium:
		return 2
	case SeverityHigh:
		return 3
	case SeverityCritical:
		return 4
	default:
		return 0
	}
}

type Status string

const (
	StatusOpen     Status = "open"
	StatusAssigned Status = "assigned"
	StatusResolved Status = "resolved"
	StatusClosed   Status = "closed"
)

type Incident struct {
	ID               string     `json:"id"`
	TenantID         string     `json:"tenant_id"`
	PlanID           string     `json:"plan_id"`
	ZoneID           string     `json:"zone_id"`
	Title            string     `json:"title"`
	Description      string     `json:"description"`
	Severity         Severity   `json:"severity"`
	Status           Status     `json:"status"`
	ReporterID       string     `json:"reporter_id"`
	AssigneeID       string     `json:"assignee_id,omitempty"`
	RequiredActions  int        `json:"required_actions"`
	CompletedActions int        `json:"completed_actions"`
	Resolution       string     `json:"resolution,omitempty"`
	Version          int64      `json:"version"`
	ReportedAt       time.Time  `json:"reported_at"`
	ResolvedAt       *time.Time `json:"resolved_at,omitempty"`
	ClosedAt         *time.Time `json:"closed_at,omitempty"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

func NewIncident(id, tenantID, planID, zoneID, title, description string, severity Severity, reporterID string, requiredActions int, now time.Time) (Incident, error) {
	title = common.NormalizeText(title)
	description = strings.TrimSpace(description)
	if !common.ValidID(id) || !common.ValidID(tenantID) || !common.ValidID(planID) || !common.ValidID(zoneID) || !common.ValidID(reporterID) || title == "" || description == "" || severity.Rank() == 0 || requiredActions < 0 {
		return Incident{}, common.ErrInvalid
	}
	return Incident{ID: id, TenantID: tenantID, PlanID: planID, ZoneID: zoneID, Title: title,
		Description: description, Severity: severity, Status: StatusOpen, ReporterID: reporterID,
		RequiredActions: requiredActions, Version: 1, ReportedAt: now.UTC(), UpdatedAt: now.UTC()}, nil
}

func (i *Incident) Assign(userID string, now time.Time) error {
	if i.Status != StatusOpen || !common.ValidID(userID) {
		return common.ErrTransition
	}
	i.AssigneeID = userID
	i.Status = StatusAssigned
	i.Version++
	i.UpdatedAt = now.UTC()
	return nil
}

func (i *Incident) Escalate(severity Severity, additionalActions int, now time.Time) error {
	if i.Status == StatusClosed || severity.Rank() <= i.Severity.Rank() || additionalActions < 0 {
		return common.ErrTransition
	}
	i.Severity = severity
	i.RequiredActions += additionalActions
	i.Version++
	i.UpdatedAt = now.UTC()
	return nil
}

func (i *Incident) CompleteAction(now time.Time) error {
	if i.Status != StatusAssigned || i.CompletedActions >= i.RequiredActions {
		return common.ErrTransition
	}
	i.CompletedActions++
	i.Version++
	i.UpdatedAt = now.UTC()
	return nil
}

func (i *Incident) Resolve(resolution string, now time.Time) error {
	resolution = common.NormalizeText(resolution)
	if i.Status != StatusAssigned || resolution == "" || i.CompletedActions != i.RequiredActions {
		return common.ErrConflict
	}
	value := now.UTC()
	i.Status = StatusResolved
	i.Resolution = resolution
	i.ResolvedAt = &value
	i.Version++
	i.UpdatedAt = value
	return nil
}

func (i *Incident) Close(reviewed bool, planClosed bool, now time.Time) error {
	if i.Status != StatusResolved || !reviewed || planClosed {
		return common.ErrConflict
	}
	value := now.UTC()
	i.Status = StatusClosed
	i.ClosedAt = &value
	i.Version++
	i.UpdatedAt = value
	return nil
}

type ActionKind string

const (
	ActionAssessment    ActionKind = "assessment"
	ActionEvacuation    ActionKind = "evacuation"
	ActionMedical       ActionKind = "medical"
	ActionEngineering   ActionKind = "engineering"
	ActionCommunication ActionKind = "communication"
)

type Action struct {
	ID          string     `json:"id"`
	IncidentID  string     `json:"incident_id"`
	Kind        ActionKind `json:"kind"`
	Description string     `json:"description"`
	AssignedTo  string     `json:"assigned_to"`
	Required    bool       `json:"required"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

func NewAction(id, incidentID string, kind ActionKind, description, assignedTo string, required bool, now time.Time) (Action, error) {
	description = common.NormalizeText(description)
	if !common.ValidID(id) || !common.ValidID(incidentID) || description == "" || !common.ValidID(assignedTo) {
		return Action{}, common.ErrInvalid
	}
	return Action{ID: id, IncidentID: incidentID, Kind: kind, Description: description,
		AssignedTo: assignedTo, Required: required, CreatedAt: now.UTC()}, nil
}

func (a *Action) Complete(now time.Time) error {
	if a.CompletedAt != nil {
		return nil
	}
	value := now.UTC()
	a.CompletedAt = &value
	return nil
}
