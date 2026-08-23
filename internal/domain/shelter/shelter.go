package shelter

import (
	"strings"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
)

type ShelterStatus string

const (
	ShelterPreparing ShelterStatus = "preparing"
	ShelterOpen      ShelterStatus = "open"
	ShelterFull      ShelterStatus = "full"
	ShelterClosed    ShelterStatus = "closed"
)

type Shelter struct {
	ID             string        `json:"id"`
	TenantID       string        `json:"tenant_id"`
	ZoneID         string        `json:"zone_id"`
	Name           string        `json:"name"`
	Address        string        `json:"address"`
	Capacity       int           `json:"capacity"`
	Reserved       int           `json:"reserved"`
	Occupied       int           `json:"occupied"`
	Accessible     bool          `json:"accessible"`
	MedicalSupport bool          `json:"medical_support"`
	Status         ShelterStatus `json:"status"`
	Version        int64         `json:"version"`
	OpenedAt       *time.Time    `json:"opened_at,omitempty"`
	ClosedAt       *time.Time    `json:"closed_at,omitempty"`
	CreatedAt      time.Time     `json:"created_at"`
	UpdatedAt      time.Time     `json:"updated_at"`
}

func NewShelter(id, tenantID, zoneID, name, address string, capacity int, accessible, medical bool, now time.Time) (Shelter, error) {
	name = common.NormalizeText(name)
	address = common.NormalizeText(address)
	if !common.ValidID(id) || !common.ValidID(tenantID) || !common.ValidID(zoneID) || name == "" || address == "" || capacity < 1 {
		return Shelter{}, common.ErrInvalid
	}
	return Shelter{ID: id, TenantID: tenantID, ZoneID: zoneID, Name: name, Address: address,
		Capacity: capacity, Accessible: accessible, MedicalSupport: medical,
		Status: ShelterPreparing, Version: 1, CreatedAt: now.UTC(), UpdatedAt: now.UTC()}, nil
}

func (s Shelter) Available() int {
	value := s.Capacity - s.Reserved - s.Occupied
	if value < 0 {
		return 0
	}
	return value
}

func (s *Shelter) Open(now time.Time) error {
	if s.Status != ShelterPreparing && s.Status != ShelterClosed {
		return common.ErrTransition
	}
	value := now.UTC()
	s.Status = ShelterOpen
	s.OpenedAt = &value
	s.ClosedAt = nil
	s.Version++
	s.UpdatedAt = value
	return nil
}

func (s *Shelter) Reserve(people int, now time.Time) error {
	if s.Status != ShelterOpen || people < 1 {
		return common.ErrTransition
	}
	if s.Available() < people {
		return common.ErrCapacity
	}
	s.Reserved += people
	if s.Available() == 0 {
		s.Status = ShelterFull
	}
	s.Version++
	s.UpdatedAt = now.UTC()
	return nil
}

func (s *Shelter) CheckIn(people int, now time.Time) error {
	if s.Status != ShelterOpen && s.Status != ShelterFull {
		return common.ErrTransition
	}
	if people < 1 || people > s.Reserved {
		return common.ErrInvalid
	}
	s.Reserved -= people
	s.Occupied += people
	if s.Available() > 0 {
		s.Status = ShelterOpen
	}
	s.Version++
	s.UpdatedAt = now.UTC()
	return nil
}

func (s *Shelter) ReleaseReservation(people int, now time.Time) error {
	if people < 1 || people > s.Reserved {
		return common.ErrInvalid
	}
	s.Reserved -= people
	if s.Status == ShelterFull && s.Available() > 0 {
		s.Status = ShelterOpen
	}
	s.Version++
	s.UpdatedAt = now.UTC()
	return nil
}

func (s *Shelter) CheckOut(people int, now time.Time) error {
	if people < 1 || people > s.Occupied {
		return common.ErrInvalid
	}
	s.Occupied -= people
	if s.Status == ShelterFull {
		s.Status = ShelterOpen
	}
	s.Version++
	s.UpdatedAt = now.UTC()
	return nil
}

func (s *Shelter) Close(now time.Time) error {
	if s.Status != ShelterOpen || s.Reserved != 0 || s.Occupied != 0 {
		return common.ErrConflict
	}
	value := now.UTC()
	s.Status = ShelterClosed
	s.ClosedAt = &value
	s.Version++
	s.UpdatedAt = value
	return nil
}

type ApplicationStatus string

const (
	ApplicationSubmitted ApplicationStatus = "submitted"
	ApplicationReserved  ApplicationStatus = "reserved"
	ApplicationCheckedIn ApplicationStatus = "checked_in"
	ApplicationCancelled ApplicationStatus = "cancelled"
	ApplicationCompleted ApplicationStatus = "completed"
)

type Application struct {
	ID                  string            `json:"id"`
	TenantID            string            `json:"tenant_id"`
	PlanID              string            `json:"plan_id"`
	ZoneID              string            `json:"zone_id"`
	ShelterID           string            `json:"shelter_id,omitempty"`
	HouseholdReference  string            `json:"household_reference"`
	People              int               `json:"people"`
	NeedsAccessibility  bool              `json:"needs_accessibility"`
	NeedsMedicalSupport bool              `json:"needs_medical_support"`
	Status              ApplicationStatus `json:"status"`
	Version             int64             `json:"version"`
	SubmittedAt         time.Time         `json:"submitted_at"`
	UpdatedAt           time.Time         `json:"updated_at"`
}

func NewApplication(id, tenantID, planID, zoneID, household string, people int, accessible, medical bool, now time.Time) (Application, error) {
	household = strings.TrimSpace(household)
	if !common.ValidID(id) || !common.ValidID(tenantID) || !common.ValidID(planID) || !common.ValidID(zoneID) || household == "" || people < 1 || people > 30 {
		return Application{}, common.ErrInvalid
	}
	return Application{ID: id, TenantID: tenantID, PlanID: planID, ZoneID: zoneID,
		HouseholdReference: household, People: people, NeedsAccessibility: accessible,
		NeedsMedicalSupport: medical, Status: ApplicationSubmitted, Version: 1,
		SubmittedAt: now.UTC(), UpdatedAt: now.UTC()}, nil
}

func (a *Application) Assign(s Shelter, now time.Time) error {
	if a.Status != ApplicationSubmitted || a.TenantID != s.TenantID || a.ZoneID != s.ZoneID {
		return common.ErrTransition
	}
	if a.NeedsAccessibility && !s.Accessible || a.NeedsMedicalSupport && !s.MedicalSupport {
		return common.ErrInvalid
	}
	if s.Available() < a.People {
		return common.ErrCapacity
	}
	a.ShelterID = s.ID
	a.Status = ApplicationReserved
	a.Version++
	a.UpdatedAt = now.UTC()
	return nil
}

func (a *Application) CheckIn(now time.Time) error {
	if a.Status != ApplicationReserved || a.ShelterID == "" {
		return common.ErrTransition
	}
	a.Status = ApplicationCheckedIn
	a.Version++
	a.UpdatedAt = now.UTC()
	return nil
}

func (a *Application) Cancel(now time.Time) error {
	if a.Status != ApplicationSubmitted && a.Status != ApplicationReserved {
		return common.ErrTransition
	}
	a.Status = ApplicationCancelled
	a.Version++
	a.UpdatedAt = now.UTC()
	return nil
}

func (a *Application) Complete(now time.Time) error {
	if a.Status != ApplicationCheckedIn {
		return common.ErrTransition
	}
	a.Status = ApplicationCompleted
	a.Version++
	a.UpdatedAt = now.UTC()
	return nil
}
