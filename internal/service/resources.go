package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/identity"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/resource"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/response"
	"github.com/11DingKing/yangquan-summer-care/internal/pagination"
	"github.com/11DingKing/yangquan-summer-care/internal/repository"
)

type CreateTaskInput struct {
	PlanID          string              `json:"plan_id"`
	ZoneID          string              `json:"zone_id"`
	Items           []resource.TaskItem `json:"items"`
	Priority        int                 `json:"priority"`
	MaximumAttempts int                 `json:"maximum_attempts"`
}

func (s *Service) CreateResourceTask(ctx context.Context, actor Actor, input CreateTaskInput) (resource.Task, error) {
	if err := ensureContext(ctx); err != nil {
		return resource.Task{}, err
	}
	if err := actor.Require(identity.RoleCommander, identity.RoleLiaison); err != nil {
		return resource.Task{}, err
	}
	id, err := common.NewID("task")
	if err != nil {
		return resource.Task{}, err
	}
	value, err := resource.NewTask(id, actor.TenantID, input.PlanID, input.ZoneID, actor.UserID, input.Items, input.Priority, input.MaximumAttempts, s.clock.Now())
	if err != nil {
		return resource.Task{}, err
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) (resource.Task, error) {
		plan, err := tx.Plans().Get(ctx, actor.TenantID, input.PlanID)
		if err != nil {
			return resource.Task{}, err
		}
		if plan.Status != response.StatusActive && plan.Status != response.StatusStandby {
			return resource.Task{}, common.ErrTransition
		}
		if _, err := tx.Zones().Get(ctx, actor.TenantID, input.ZoneID); err != nil {
			return resource.Task{}, err
		}
		if err := tx.Tasks().Create(ctx, value); err != nil {
			return resource.Task{}, err
		}
		if err := s.appendAudit(ctx, tx, actor, AuditInput{Action: "resource_task.submit", ObjectType: "resource_task", ObjectID: value.ID, Result: "succeeded", Details: map[string]any{"items": len(value.Items), "priority": value.Priority}}); err != nil {
			return resource.Task{}, err
		}
		return value, nil
	})
}

func (s *Service) ApproveResourceTask(ctx context.Context, actor Actor, taskID string, expectedVersion int64) (resource.Task, error) {
	if err := actor.Require(identity.RoleCommander); err != nil {
		return resource.Task{}, err
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) (resource.Task, error) {
		task, err := tx.Tasks().Get(ctx, actor.TenantID, taskID)
		if err != nil {
			return resource.Task{}, err
		}
		if task.Version != expectedVersion {
			return resource.Task{}, common.ErrVersion
		}
		lotVersions := make(map[string]int64)
		allocatedLots := make(map[resource.Kind][]resource.Lot)
		for itemIndex := range task.Items {
			needed := task.Items[itemIndex].Quantity - task.Items[itemIndex].Allocated
			lots, err := tx.Lots().ListAvailable(ctx, actor.TenantID, string(task.Items[itemIndex].Kind), s.clock.Now())
			if err != nil {
				return resource.Task{}, err
			}
			for lotIndex := range lots {
				if needed == 0 {
					break
				}
				available := lots[lotIndex].Available(s.clock.Now())
				quantity := available
				if quantity > needed {
					quantity = needed
				}
				if quantity == 0 {
					continue
				}
				lotVersions[lots[lotIndex].ID] = lots[lotIndex].Version
				if err := lots[lotIndex].Reserve(quantity, s.clock.Now()); err != nil {
					return resource.Task{}, err
				}
				if err := tx.Lots().Update(ctx, lots[lotIndex], lotVersions[lots[lotIndex].ID]); err != nil {
					return resource.Task{}, err
				}
				allocatedLots[task.Items[itemIndex].Kind] = append(allocatedLots[task.Items[itemIndex].Kind], lots[lotIndex])
				task.Items[itemIndex].Allocated += quantity
				needed -= quantity
			}
			if needed != 0 {
				return resource.Task{}, fmt.Errorf("resource %s short by %d: %w", task.Items[itemIndex].Kind, needed, common.ErrCapacity)
			}
		}
		if err := task.Approve(actor.UserID, s.clock.Now()); err != nil {
			return resource.Task{}, err
		}
		if err := tx.Tasks().Update(ctx, task, expectedVersion); err != nil {
			return resource.Task{}, err
		}
		if err := s.appendAudit(ctx, tx, actor, AuditInput{Action: "resource_task.approve", ObjectType: "resource_task", ObjectID: task.ID, Result: "succeeded", Details: map[string]any{"allocated_kinds": len(allocatedLots)}}); err != nil {
			return resource.Task{}, err
		}
		return task, nil
	})
}

func (s *Service) QueueResourceTask(ctx context.Context, actor Actor, taskID, vehicleID string, expectedVersion int64) (resource.Task, error) {
	if err := actor.Require(identity.RoleCommander, identity.RoleDispatcher); err != nil {
		return resource.Task{}, err
	}
	return s.changeResourceTask(ctx, actor, taskID, expectedVersion, "resource_task.queue", func(task *resource.Task) error { return task.Queue(vehicleID, s.clock.Now()) })
}

func (s *Service) CancelResourceTask(ctx context.Context, actor Actor, taskID string, expectedVersion int64) (resource.Task, error) {
	if err := actor.Require(identity.RoleCommander, identity.RoleDispatcher); err != nil {
		return resource.Task{}, err
	}
	return s.changeResourceTask(ctx, actor, taskID, expectedVersion, "resource_task.cancel", func(task *resource.Task) error { return task.Cancel(s.clock.Now()) })
}

func (s *Service) changeResourceTask(ctx context.Context, actor Actor, taskID string, expectedVersion int64, action string, mutate func(*resource.Task) error) (resource.Task, error) {
	return transactionResult(ctx, s.store, func(tx repository.Tx) (resource.Task, error) {
		task, err := tx.Tasks().Get(ctx, actor.TenantID, taskID)
		if err != nil {
			return resource.Task{}, err
		}
		if task.Version != expectedVersion {
			return resource.Task{}, common.ErrVersion
		}
		before := task.Status
		if err := mutate(&task); err != nil {
			return resource.Task{}, err
		}
		if err := tx.Tasks().Update(ctx, task, expectedVersion); err != nil {
			return resource.Task{}, err
		}
		if err := s.appendAudit(ctx, tx, actor, AuditInput{Action: action, ObjectType: "resource_task", ObjectID: task.ID, Result: "succeeded", Details: map[string]any{"before": before, "after": task.Status}}); err != nil {
			return resource.Task{}, err
		}
		return task, nil
	})
}

type DeliveryResult struct {
	Delivered bool
	Reason    string
}

type DeliveryExecutor interface {
	Deliver(context.Context, resource.Task) (DeliveryResult, error)
}

func (s *Service) AcquireResourceTasks(ctx context.Context, limit int, leaseDuration time.Duration) ([]resource.Task, error) {
	if err := ensureContext(ctx); err != nil {
		return nil, err
	}
	if limit < 1 || limit > 100 || leaseDuration <= 0 {
		return nil, common.ErrInvalid
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) ([]resource.Task, error) {
		candidates, err := tx.Tasks().AcquireDue(ctx, s.clock.Now(), limit, leaseDuration)
		if err != nil {
			return nil, err
		}
		acquired := make([]resource.Task, 0, len(candidates))
		for _, task := range candidates {
			token, err := randomToken()
			if err != nil {
				return nil, err
			}
			version := task.Version
			if err := task.AcquireLease(token, s.clock.Now(), leaseDuration); err != nil {
				if errors.Is(err, common.ErrConflict) {
					continue
				}
				return nil, err
			}
			if err := tx.Tasks().Update(ctx, task, version); err != nil {
				if errors.Is(err, common.ErrVersion) {
					continue
				}
				return nil, err
			}
			acquired = append(acquired, task)
		}
		return acquired, nil
	})
}

func (s *Service) ExecuteResourceTask(ctx context.Context, task resource.Task, executor DeliveryExecutor) error {
	if err := ensureContext(ctx); err != nil {
		return err
	}
	if executor == nil {
		return common.ErrInvalid
	}
	leaseToken := task.LeaseToken
	if leaseToken == "" {
		return common.ErrLeaseLost
	}
	if err := s.store.WithinTransaction(ctx, func(tx repository.Tx) error {
		current, err := tx.Tasks().Get(ctx, task.TenantID, task.ID)
		if err != nil {
			return err
		}
		version := current.Version
		if current.LeaseToken != leaseToken {
			return common.ErrLeaseLost
		}
		if err := current.Start(leaseToken, s.clock.Now()); err != nil {
			return err
		}
		return tx.Tasks().Update(ctx, current, version)
	}); err != nil {
		return err
	}

	result, deliveryErr := executor.Deliver(ctx, task)
	return s.store.WithinTransaction(ctx, func(tx repository.Tx) error {
		current, err := tx.Tasks().Get(ctx, task.TenantID, task.ID)
		if err != nil {
			return err
		}
		version := current.Version
		if current.LeaseToken != leaseToken {
			return common.ErrLeaseLost
		}
		if deliveryErr == nil && result.Delivered {
			if err := current.Deliver(leaseToken, s.clock.Now()); err != nil {
				return err
			}
			if err := tx.Tasks().Update(ctx, current, version); err != nil {
				return err
			}
			actor := Actor{UserID: current.RequestedBy, TenantID: current.TenantID, Role: identity.RoleDispatcher, RequestID: "worker-" + current.ID}
			return s.appendAudit(ctx, tx, actor, AuditInput{Action: "resource_task.deliver", ObjectType: "resource_task", ObjectID: current.ID, Result: "succeeded", Details: map[string]any{"vehicle_id": current.VehicleID}})
		}
		reason := result.Reason
		if deliveryErr != nil {
			reason = deliveryErr.Error()
		}
		if reason == "" {
			reason = "delivery rejected"
		}
		backoff := retryBackoff(current.Attempts + 1)
		if err := current.Fail(leaseToken, reason, s.clock.Now(), backoff); err != nil {
			return err
		}
		return tx.Tasks().Update(ctx, current, version)
	})
}

func retryBackoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	if attempt > 8 {
		attempt = 8
	}
	return time.Duration(1<<(attempt-1)) * time.Minute
}

func (s *Service) ListResourceTasks(ctx context.Context, actor Actor, status resource.TaskStatus, page pagination.Request) (pagination.Page[resource.Task], error) {
	if err := actor.Validate(); err != nil {
		return pagination.Page[resource.Task]{}, err
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) (pagination.Page[resource.Task], error) {
		return tx.Tasks().List(ctx, actor.TenantID, status, page)
	})
}
