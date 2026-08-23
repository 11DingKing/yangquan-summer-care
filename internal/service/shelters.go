package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/identity"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/response"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/shelter"
	"github.com/11DingKing/yangquan-summer-care/internal/idempotency"
	"github.com/11DingKing/yangquan-summer-care/internal/repository"
)

type CreateShelterInput struct {
	ZoneID         string `json:"zone_id"`
	Name           string `json:"name"`
	Address        string `json:"address"`
	Capacity       int    `json:"capacity"`
	Accessible     bool   `json:"accessible"`
	MedicalSupport bool   `json:"medical_support"`
}

func (s *Service) CreateShelter(ctx context.Context, actor Actor, input CreateShelterInput) (shelter.Shelter, error) {
	if err := ensureContext(ctx); err != nil {
		return shelter.Shelter{}, err
	}
	if err := actor.Require(identity.RoleCommander, identity.RoleLiaison); err != nil {
		return shelter.Shelter{}, err
	}
	id, err := common.NewID("shelter")
	if err != nil {
		return shelter.Shelter{}, err
	}
	value, err := shelter.NewShelter(id, actor.TenantID, input.ZoneID, input.Name, input.Address, input.Capacity, input.Accessible, input.MedicalSupport, s.clock.Now())
	if err != nil {
		return shelter.Shelter{}, err
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) (shelter.Shelter, error) {
		if _, err := tx.Zones().Get(ctx, actor.TenantID, input.ZoneID); err != nil {
			return shelter.Shelter{}, err
		}
		if err := tx.Shelters().Create(ctx, value); err != nil {
			return shelter.Shelter{}, err
		}
		if err := s.appendAudit(ctx, tx, actor, AuditInput{Action: "shelter.create", ObjectType: "shelter", ObjectID: value.ID, Result: "succeeded", Details: map[string]any{"capacity": value.Capacity}}); err != nil {
			return shelter.Shelter{}, err
		}
		return value, nil
	})
}

func (s *Service) OpenShelter(ctx context.Context, actor Actor, shelterID string, expectedVersion int64) (shelter.Shelter, error) {
	return s.changeShelter(ctx, actor, shelterID, expectedVersion, "shelter.open", func(value *shelter.Shelter) error { return value.Open(s.clock.Now()) })
}

func (s *Service) CloseShelter(ctx context.Context, actor Actor, shelterID string, expectedVersion int64) (shelter.Shelter, error) {
	return s.changeShelter(ctx, actor, shelterID, expectedVersion, "shelter.close", func(value *shelter.Shelter) error { return value.Close(s.clock.Now()) })
}

func (s *Service) changeShelter(ctx context.Context, actor Actor, shelterID string, expectedVersion int64, action string, mutate func(*shelter.Shelter) error) (shelter.Shelter, error) {
	if err := actor.Require(identity.RoleCommander, identity.RoleLiaison); err != nil {
		return shelter.Shelter{}, err
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) (shelter.Shelter, error) {
		value, err := tx.Shelters().Get(ctx, actor.TenantID, shelterID)
		if err != nil {
			return shelter.Shelter{}, err
		}
		if value.Version != expectedVersion {
			return shelter.Shelter{}, common.ErrVersion
		}
		before := value.Status
		if err := mutate(&value); err != nil {
			return shelter.Shelter{}, err
		}
		if err := tx.Shelters().Update(ctx, value, expectedVersion); err != nil {
			return shelter.Shelter{}, err
		}
		if err := s.appendAudit(ctx, tx, actor, AuditInput{Action: action, ObjectType: "shelter", ObjectID: shelterID, Result: "succeeded", Details: map[string]any{"before": before, "after": value.Status}}); err != nil {
			return shelter.Shelter{}, err
		}
		return value, nil
	})
}

type SubmitApplicationInput struct {
	PlanID              string `json:"plan_id"`
	ZoneID              string `json:"zone_id"`
	HouseholdReference  string `json:"household_reference"`
	People              int    `json:"people"`
	NeedsAccessibility  bool   `json:"needs_accessibility"`
	NeedsMedicalSupport bool   `json:"needs_medical_support"`
	IdempotencyKey      string `json:"-"`
}

func (s *Service) SubmitApplication(ctx context.Context, actor Actor, input SubmitApplicationInput) (shelter.Application, error) {
	if err := ensureContext(ctx); err != nil {
		return shelter.Application{}, err
	}
	if err := actor.Require(identity.RoleCommander, identity.RoleLiaison); err != nil {
		return shelter.Application{}, err
	}
	id, err := common.NewID("apply")
	if err != nil {
		return shelter.Application{}, err
	}
	value, err := shelter.NewApplication(id, actor.TenantID, input.PlanID, input.ZoneID, input.HouseholdReference,
		input.People, input.NeedsAccessibility, input.NeedsMedicalSupport, s.clock.Now())
	if err != nil {
		return shelter.Application{}, err
	}
	scope := idempotency.Scope{TenantID: actor.TenantID, ActorID: actor.UserID, Method: "POST", Path: "/v1/shelter-applications", Key: input.IdempotencyKey}
	digest, err := scope.Digest()
	if err != nil {
		return shelter.Application{}, err
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) (shelter.Application, error) {
		if existing, err := tx.Idempotency().Get(ctx, digest, s.clock.Now()); err == nil {
			matches, matchErr := existing.Matches(input, s.clock.Now())
			if matchErr != nil {
				return shelter.Application{}, matchErr
			}
			if !matches {
				return shelter.Application{}, common.ErrConflict
			}
			value, err := tx.Applications().FindByHousehold(ctx, actor.TenantID, input.PlanID, input.HouseholdReference)
			return value, err
		} else if !errors.Is(err, common.ErrNotFound) {
			return shelter.Application{}, err
		}
		plan, err := tx.Plans().Get(ctx, actor.TenantID, input.PlanID)
		if err != nil {
			return shelter.Application{}, err
		}
		if plan.Status != response.StatusActive && plan.Status != response.StatusStandby {
			return shelter.Application{}, common.ErrTransition
		}
		if _, err := tx.Zones().Get(ctx, actor.TenantID, input.ZoneID); err != nil {
			return shelter.Application{}, err
		}
		if err := tx.Applications().Create(ctx, value); err != nil {
			return shelter.Application{}, err
		}
		record, err := idempotency.NewRecord(scope, input, 201, map[string]string{"application_id": value.ID}, s.clock.Now(), s.requestTTL)
		if err != nil {
			return shelter.Application{}, err
		}
		if err := tx.Idempotency().Put(ctx, record); err != nil {
			return shelter.Application{}, err
		}
		if err := s.appendAudit(ctx, tx, actor, AuditInput{Action: "shelter_application.submit", ObjectType: "shelter_application", ObjectID: value.ID, Result: "succeeded", Details: map[string]any{"people": value.People}}); err != nil {
			return shelter.Application{}, err
		}
		return value, nil
	})
}

func (s *Service) AssignApplication(ctx context.Context, actor Actor, applicationID, shelterID string, expectedApplicationVersion, expectedShelterVersion int64) (shelter.Application, error) {
	if err := actor.Require(identity.RoleCommander, identity.RoleLiaison); err != nil {
		return shelter.Application{}, err
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) (shelter.Application, error) {
		application, err := tx.Applications().Get(ctx, actor.TenantID, applicationID)
		if err != nil {
			return shelter.Application{}, err
		}
		if application.Version != expectedApplicationVersion {
			return shelter.Application{}, common.ErrVersion
		}
		place, err := tx.Shelters().Get(ctx, actor.TenantID, shelterID)
		if err != nil {
			return shelter.Application{}, err
		}
		if place.Version != expectedShelterVersion {
			return shelter.Application{}, common.ErrVersion
		}
		if err := application.Assign(place, s.clock.Now()); err != nil {
			return shelter.Application{}, err
		}
		if err := tx.Shelters().ReserveCapacity(ctx, actor.TenantID, place.ID, application.People, expectedShelterVersion, s.clock.Now()); err != nil {
			return shelter.Application{}, err
		}
		if err := tx.Applications().Update(ctx, application, expectedApplicationVersion); err != nil {
			return shelter.Application{}, err
		}
		if err := s.appendAudit(ctx, tx, actor, AuditInput{Action: "shelter_application.assign", ObjectType: "shelter_application", ObjectID: application.ID, Result: "succeeded", Details: map[string]any{"shelter_id": shelterID, "people": application.People}}); err != nil {
			return shelter.Application{}, err
		}
		return application, nil
	})
}

func (s *Service) CheckInApplication(ctx context.Context, actor Actor, applicationID string, expectedApplicationVersion, expectedShelterVersion int64) (shelter.Application, error) {
	if err := actor.Require(identity.RoleCommander, identity.RoleLiaison); err != nil {
		return shelter.Application{}, err
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) (shelter.Application, error) {
		application, err := tx.Applications().Get(ctx, actor.TenantID, applicationID)
		if err != nil {
			return shelter.Application{}, err
		}
		if application.Version != expectedApplicationVersion {
			return shelter.Application{}, common.ErrVersion
		}
		place, err := tx.Shelters().Get(ctx, actor.TenantID, application.ShelterID)
		if err != nil {
			return shelter.Application{}, err
		}
		if place.Version != expectedShelterVersion {
			return shelter.Application{}, common.ErrVersion
		}
		beforePlace := place.Version
		if err := application.CheckIn(s.clock.Now()); err != nil {
			return shelter.Application{}, err
		}
		if err := place.CheckIn(application.People, s.clock.Now()); err != nil {
			return shelter.Application{}, err
		}
		if err := tx.Shelters().Update(ctx, place, beforePlace); err != nil {
			return shelter.Application{}, err
		}
		if err := tx.Applications().Update(ctx, application, expectedApplicationVersion); err != nil {
			return shelter.Application{}, err
		}
		if err := s.appendAudit(ctx, tx, actor, AuditInput{Action: "shelter_application.check_in", ObjectType: "shelter_application", ObjectID: application.ID, Result: "succeeded", Details: map[string]any{"shelter_id": place.ID}}); err != nil {
			return shelter.Application{}, err
		}
		return application, nil
	})
}

func (s *Service) CancelApplication(ctx context.Context, actor Actor, applicationID string, expectedApplicationVersion int64) (shelter.Application, error) {
	if err := actor.Require(identity.RoleCommander, identity.RoleLiaison); err != nil {
		return shelter.Application{}, err
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) (shelter.Application, error) {
		application, err := tx.Applications().Get(ctx, actor.TenantID, applicationID)
		if err != nil {
			return shelter.Application{}, err
		}
		if application.Version != expectedApplicationVersion {
			return shelter.Application{}, common.ErrVersion
		}
		previous := application.Status
		if err := application.Cancel(s.clock.Now()); err != nil {
			return shelter.Application{}, err
		}
		if previous == shelter.ApplicationReserved {
			place, err := tx.Shelters().Get(ctx, actor.TenantID, application.ShelterID)
			if err != nil {
				return shelter.Application{}, err
			}
			version := place.Version
			if err := place.ReleaseReservation(application.People, s.clock.Now()); err != nil {
				return shelter.Application{}, err
			}
			if err := tx.Shelters().Update(ctx, place, version); err != nil {
				return shelter.Application{}, err
			}
		}
		if err := tx.Applications().Update(ctx, application, expectedApplicationVersion); err != nil {
			return shelter.Application{}, err
		}
		if err := s.appendAudit(ctx, tx, actor, AuditInput{Action: "shelter_application.cancel", ObjectType: "shelter_application", ObjectID: application.ID, Result: "succeeded", Details: map[string]any{"previous_status": previous}}); err != nil {
			return shelter.Application{}, err
		}
		return application, nil
	})
}

func (s *Service) FindShelters(ctx context.Context, actor Actor, zoneID string, accessible, medical bool, minimum int) ([]shelter.Shelter, error) {
	if err := actor.Validate(); err != nil {
		return nil, err
	}
	if minimum < 1 {
		return nil, fmt.Errorf("minimum people: %w", common.ErrInvalid)
	}
	return transactionResult(ctx, s.store, func(tx repository.Tx) ([]shelter.Shelter, error) {
		return tx.Shelters().ListAvailable(ctx, actor.TenantID, zoneID, accessible, medical, minimum)
	})
}
