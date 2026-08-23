package service

import (
	"context"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/identity"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/incident"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/response"
	"github.com/11DingKing/yangquan-summer-care/internal/pagination"
	"github.com/11DingKing/yangquan-summer-care/internal/repository"
)

type ReportIncidentInput struct {
	PlanID          string            `json:"plan_id"`
	ZoneID          string            `json:"zone_id"`
	Title           string            `json:"title"`
	Description     string            `json:"description"`
	Severity        incident.Severity `json:"severity"`
	RequiredActions int               `json:"required_actions"`
}

func (s *Service) ReportIncident(ctx context.Context, actor Actor, input ReportIncidentInput) (incident.Incident, error) {
	if err := ensureContext(ctx); err != nil {
		return incident.Incident{}, err
	}
	if err := actor.Require(identity.RoleCommander, identity.RoleLiaison, identity.RoleDispatcher); err != nil {
		return incident.Incident{}, err
	}
	id, err := common.NewID("incident")
	if err != nil {
		return incident.Incident{}, err
	}
	value, err := incident.NewIncident(id, actor.TenantID, input.PlanID, input.ZoneID, input.Title,
		input.Description, input.Severity, actor.UserID, input.RequiredActions, s.clock.Now())
	if err != nil {
		return incident.Incident{}, err
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) (incident.Incident, error) {
		plan, err := tx.Plans().Get(ctx, actor.TenantID, input.PlanID)
		if err != nil {
			return incident.Incident{}, err
		}
		if plan.Status != response.StatusActive && plan.Status != response.StatusStandby {
			return incident.Incident{}, common.ErrTransition
		}
		zones, err := tx.Zones().ListForPlan(ctx, actor.TenantID, input.PlanID)
		if err != nil {
			return incident.Incident{}, err
		}
		included := false
		for _, zone := range zones {
			if zone.ID == input.ZoneID {
				included = true
				break
			}
		}
		if !included {
			return incident.Incident{}, common.ErrForbidden
		}
		if err := tx.Incidents().Create(ctx, value); err != nil {
			return incident.Incident{}, err
		}
		if err := s.appendAudit(ctx, tx, actor, AuditInput{Action: "incident.report", ObjectType: "incident", ObjectID: value.ID, Result: "succeeded", Details: map[string]any{"severity": value.Severity}}); err != nil {
			return incident.Incident{}, err
		}
		return value, nil
	})
}

func (s *Service) AssignIncident(ctx context.Context, actor Actor, incidentID, assigneeID string, expectedVersion int64) (incident.Incident, error) {
	if err := actor.Require(identity.RoleCommander, identity.RoleLiaison); err != nil {
		return incident.Incident{}, err
	}
	return s.changeIncident(ctx, actor, incidentID, expectedVersion, "incident.assign", func(value *incident.Incident, tx repository.Tx) error {
		user, err := tx.Users().Get(ctx, actor.TenantID, assigneeID)
		if err != nil {
			return err
		}
		if !user.Active || user.Role == identity.RoleAuditor {
			return common.ErrForbidden
		}
		return value.Assign(assigneeID, s.clock.Now())
	})
}

func (s *Service) EscalateIncident(ctx context.Context, actor Actor, incidentID string, severity incident.Severity, additionalActions int, expectedVersion int64) (incident.Incident, error) {
	if err := actor.Require(identity.RoleCommander, identity.RoleLiaison); err != nil {
		return incident.Incident{}, err
	}
	return s.changeIncident(ctx, actor, incidentID, expectedVersion, "incident.escalate", func(value *incident.Incident, _ repository.Tx) error {
		return value.Escalate(severity, additionalActions, s.clock.Now())
	})
}

func (s *Service) AddIncidentAction(ctx context.Context, actor Actor, incidentID string, kind incident.ActionKind, description, assignedTo string, required bool, expectedVersion int64) (incident.Action, error) {
	if err := actor.Require(identity.RoleCommander, identity.RoleLiaison); err != nil {
		return incident.Action{}, err
	}
	id, err := common.NewID("action")
	if err != nil {
		return incident.Action{}, err
	}
	value, err := incident.NewAction(id, incidentID, kind, description, assignedTo, required, s.clock.Now())
	if err != nil {
		return incident.Action{}, err
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) (incident.Action, error) {
		current, err := tx.Incidents().Get(ctx, actor.TenantID, incidentID)
		if err != nil {
			return incident.Action{}, err
		}
		if current.Version != expectedVersion || current.Status == incident.StatusClosed {
			return incident.Action{}, common.ErrVersion
		}
		if _, err := tx.Users().Get(ctx, actor.TenantID, assignedTo); err != nil {
			return incident.Action{}, err
		}
		if err := tx.Actions().Create(ctx, value); err != nil {
			return incident.Action{}, err
		}
		if required {
			version := current.Version
			current.RequiredActions++
			current.Version++
			current.UpdatedAt = s.clock.Now()
			if err := tx.Incidents().Update(ctx, current, version); err != nil {
				return incident.Action{}, err
			}
		}
		if err := s.appendAudit(ctx, tx, actor, AuditInput{Action: "incident.action.add", ObjectType: "incident", ObjectID: incidentID, Result: "succeeded", Details: map[string]any{"action_id": value.ID, "required": required}}); err != nil {
			return incident.Action{}, err
		}
		return value, nil
	})
}

func (s *Service) CompleteIncidentAction(ctx context.Context, actor Actor, incidentID, actionID string, expectedVersion int64) (incident.Incident, error) {
	if err := actor.Require(identity.RoleCommander, identity.RoleLiaison, identity.RoleDispatcher); err != nil {
		return incident.Incident{}, err
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) (incident.Incident, error) {
		current, err := tx.Incidents().Get(ctx, actor.TenantID, incidentID)
		if err != nil {
			return incident.Incident{}, err
		}
		if current.Version != expectedVersion {
			return incident.Incident{}, common.ErrVersion
		}
		actions, err := tx.Actions().List(ctx, incidentID)
		if err != nil {
			return incident.Incident{}, err
		}
		var target *incident.Action
		for index := range actions {
			if actions[index].ID == actionID {
				target = &actions[index]
				break
			}
		}
		if target == nil {
			return incident.Incident{}, common.ErrNotFound
		}
		if target.AssignedTo != actor.UserID && actor.Role != identity.RoleCommander {
			return incident.Incident{}, common.ErrForbidden
		}
		if err := tx.Actions().Complete(ctx, incidentID, actionID, s.clock.Now()); err != nil {
			return incident.Incident{}, err
		}
		if target.Required && target.CompletedAt == nil {
			version := current.Version
			if err := current.CompleteAction(s.clock.Now()); err != nil {
				return incident.Incident{}, err
			}
			if err := tx.Incidents().Update(ctx, current, version); err != nil {
				return incident.Incident{}, err
			}
		}
		if err := s.appendAudit(ctx, tx, actor, AuditInput{Action: "incident.action.complete", ObjectType: "incident", ObjectID: incidentID, Result: "succeeded", Details: map[string]any{"action_id": actionID}}); err != nil {
			return incident.Incident{}, err
		}
		return current, nil
	})
}

func (s *Service) ResolveIncident(ctx context.Context, actor Actor, incidentID, resolution string, expectedVersion int64) (incident.Incident, error) {
	if err := actor.Require(identity.RoleCommander, identity.RoleLiaison); err != nil {
		return incident.Incident{}, err
	}
	return s.changeIncident(ctx, actor, incidentID, expectedVersion, "incident.resolve", func(value *incident.Incident, _ repository.Tx) error {
		return value.Resolve(resolution, s.clock.Now())
	})
}

func (s *Service) CloseIncident(ctx context.Context, actor Actor, incidentID string, reviewed bool, expectedVersion int64) (incident.Incident, error) {
	if err := actor.Require(identity.RoleCommander, identity.RoleAuditor); err != nil {
		return incident.Incident{}, err
	}
	return s.changeIncident(ctx, actor, incidentID, expectedVersion, "incident.close", func(value *incident.Incident, tx repository.Tx) error {
		plan, err := tx.Plans().Get(ctx, actor.TenantID, value.PlanID)
		if err != nil {
			return err
		}
		return value.Close(reviewed, plan.Status == response.StatusClosed, s.clock.Now())
	})
}

func (s *Service) changeIncident(ctx context.Context, actor Actor, incidentID string, expectedVersion int64, action string, mutate func(*incident.Incident, repository.Tx) error) (incident.Incident, error) {
	return transactionResult(ctx, s.store, func(tx repository.Tx) (incident.Incident, error) {
		value, err := tx.Incidents().Get(ctx, actor.TenantID, incidentID)
		if err != nil {
			return incident.Incident{}, err
		}
		if value.Version != expectedVersion {
			return incident.Incident{}, common.ErrVersion
		}
		before := value.Status
		if err := mutate(&value, tx); err != nil {
			return incident.Incident{}, err
		}
		if err := tx.Incidents().Update(ctx, value, expectedVersion); err != nil {
			return incident.Incident{}, err
		}
		if err := s.appendAudit(ctx, tx, actor, AuditInput{Action: action, ObjectType: "incident", ObjectID: value.ID, Result: "succeeded", Details: map[string]any{"before": before, "after": value.Status, "severity": value.Severity}}); err != nil {
			return incident.Incident{}, err
		}
		return value, nil
	})
}

func (s *Service) ListIncidents(ctx context.Context, actor Actor, zoneID string, status incident.Status, page pagination.Request) (pagination.Page[incident.Incident], error) {
	if err := actor.Validate(); err != nil {
		return pagination.Page[incident.Incident]{}, err
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) (pagination.Page[incident.Incident], error) {
		return tx.Incidents().List(ctx, actor.TenantID, zoneID, status, page)
	})
}
