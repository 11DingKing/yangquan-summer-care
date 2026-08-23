package service

import (
	"context"
	"fmt"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/identity"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/response"
	"github.com/11DingKing/yangquan-summer-care/internal/pagination"
	"github.com/11DingKing/yangquan-summer-care/internal/repository"
)

type CreatePlanInput struct {
	Name      string         `json:"name"`
	StormName string         `json:"storm_name"`
	Level     response.Level `json:"level"`
	StartsAt  time.Time      `json:"starts_at"`
	EndsAt    time.Time      `json:"ends_at"`
}

func (s *Service) CreatePlan(ctx context.Context, actor Actor, input CreatePlanInput) (response.Plan, error) {
	if err := ensureContext(ctx); err != nil {
		return response.Plan{}, err
	}
	if err := actor.Require(identity.RoleCommander); err != nil {
		return response.Plan{}, err
	}
	id, err := common.NewID("plan")
	if err != nil {
		return response.Plan{}, err
	}
	value, err := response.NewPlan(id, actor.TenantID, input.Name, input.StormName, input.Level,
		common.Window{StartsAt: input.StartsAt, EndsAt: input.EndsAt}, s.clock.Now())
	if err != nil {
		return response.Plan{}, err
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) (response.Plan, error) {
		if err := tx.Plans().Create(ctx, value); err != nil {
			return response.Plan{}, err
		}
		if err := s.appendAudit(ctx, tx, actor, AuditInput{Action: "plan.create", ObjectType: "response_plan", ObjectID: value.ID, Result: "succeeded", Details: map[string]any{"level": value.Level}}); err != nil {
			return response.Plan{}, err
		}
		return value, nil
	})
}

func (s *Service) ActivatePlan(ctx context.Context, actor Actor, planID string, expectedVersion int64) (response.Plan, error) {
	return s.changePlan(ctx, actor, planID, expectedVersion, "plan.activate", func(value *response.Plan) error { return value.Activate(s.clock.Now()) })
}

func (s *Service) StandbyPlan(ctx context.Context, actor Actor, planID string, expectedVersion int64) (response.Plan, error) {
	return s.changePlan(ctx, actor, planID, expectedVersion, "plan.standby", func(value *response.Plan) error { return value.Standby(s.clock.Now()) })
}

func (s *Service) EscalatePlan(ctx context.Context, actor Actor, planID string, level response.Level, expectedVersion int64) (response.Plan, error) {
	return s.changePlan(ctx, actor, planID, expectedVersion, "plan.escalate", func(value *response.Plan) error { return value.Escalate(level, s.clock.Now()) })
}

func (s *Service) changePlan(ctx context.Context, actor Actor, planID string, expectedVersion int64, action string, mutate func(*response.Plan) error) (response.Plan, error) {
	if err := ensureContext(ctx); err != nil {
		return response.Plan{}, err
	}
	if err := actor.Require(identity.RoleCommander); err != nil {
		return response.Plan{}, err
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) (response.Plan, error) {
		value, err := tx.Plans().Get(ctx, actor.TenantID, planID)
		if err != nil {
			return response.Plan{}, err
		}
		if value.Version != expectedVersion {
			return response.Plan{}, common.ErrVersion
		}
		before := value.Status
		if err := mutate(&value); err != nil {
			return response.Plan{}, err
		}
		if err := tx.Plans().Update(ctx, value, expectedVersion); err != nil {
			return response.Plan{}, err
		}
		if err := s.appendAudit(ctx, tx, actor, AuditInput{Action: action, ObjectType: "response_plan", ObjectID: value.ID, Result: "succeeded", Details: map[string]any{"before": before, "after": value.Status, "level": value.Level}}); err != nil {
			return response.Plan{}, err
		}
		return value, nil
	})
}

func (s *Service) ClosePlan(ctx context.Context, actor Actor, planID string, expectedVersion int64) (response.Plan, error) {
	if err := ensureContext(ctx); err != nil {
		return response.Plan{}, err
	}
	if err := actor.Require(identity.RoleCommander); err != nil {
		return response.Plan{}, err
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) (response.Plan, error) {
		value, err := tx.Plans().Get(ctx, actor.TenantID, planID)
		if err != nil {
			return response.Plan{}, err
		}
		if value.Version != expectedVersion {
			return response.Plan{}, common.ErrVersion
		}
		openShelters, pendingTasks, openIncidents, err := tx.Plans().CountOpenDependencies(ctx, actor.TenantID, planID)
		if err != nil {
			return response.Plan{}, fmt.Errorf("count plan dependencies: %w", err)
		}
		if err := value.Close(s.clock.Now(), openShelters, pendingTasks, openIncidents); err != nil {
			return response.Plan{}, err
		}
		if err := tx.Plans().Update(ctx, value, expectedVersion); err != nil {
			return response.Plan{}, err
		}
		if err := s.appendAudit(ctx, tx, actor, AuditInput{Action: "plan.close", ObjectType: "response_plan", ObjectID: value.ID, Result: "succeeded", Details: map[string]any{"dependencies": 0}}); err != nil {
			return response.Plan{}, err
		}
		return value, nil
	})
}

func (s *Service) CreateZone(ctx context.Context, actor Actor, code, name string, coastal bool, riskLevel int) (response.Zone, error) {
	if err := actor.Require(identity.RoleCommander); err != nil {
		return response.Zone{}, err
	}
	id, err := common.NewID("zone")
	if err != nil {
		return response.Zone{}, err
	}
	value, err := response.NewZone(id, actor.TenantID, code, name, coastal, riskLevel, s.clock.Now())
	if err != nil {
		return response.Zone{}, err
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) (response.Zone, error) {
		if err := tx.Zones().Create(ctx, value); err != nil {
			return response.Zone{}, err
		}
		if err := s.appendAudit(ctx, tx, actor, AuditInput{Action: "zone.create", ObjectType: "zone", ObjectID: value.ID, Result: "succeeded", Details: map[string]any{"risk_level": value.RiskLevel}}); err != nil {
			return response.Zone{}, err
		}
		return value, nil
	})
}

func (s *Service) AttachZone(ctx context.Context, actor Actor, planID, zoneID string, priority int) error {
	if err := actor.Require(identity.RoleCommander); err != nil {
		return err
	}
	return s.store.WithinTransaction(ctx, func(tx repository.Tx) error {
		plan, err := tx.Plans().Get(ctx, actor.TenantID, planID)
		if err != nil {
			return err
		}
		zone, err := tx.Zones().Get(ctx, actor.TenantID, zoneID)
		if err != nil {
			return err
		}
		link, err := response.NewPlanZone(plan, zone, priority, s.clock.Now())
		if err != nil {
			return err
		}
		if err := tx.Zones().AttachToPlan(ctx, link); err != nil {
			return err
		}
		return s.appendAudit(ctx, tx, actor, AuditInput{Action: "plan.zone.attach", ObjectType: "response_plan", ObjectID: planID, Result: "succeeded", Details: map[string]any{"zone_id": zoneID, "priority": priority}})
	})
}

func (s *Service) ListPlans(ctx context.Context, actor Actor, status response.Status, page pagination.Request) (pagination.Page[response.Plan], error) {
	if err := actor.Validate(); err != nil {
		return pagination.Page[response.Plan]{}, err
	}
	tenantID := actor.TenantID
	if actor.Role == identity.RoleCommander {
		tenantID = ""
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) (pagination.Page[response.Plan], error) {
		return tx.Plans().List(ctx, tenantID, status, page)
	})
}
