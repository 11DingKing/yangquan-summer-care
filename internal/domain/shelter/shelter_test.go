package shelter_test

import (
	"errors"
	"testing"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/shelter"
)

func newShelter(t *testing.T, capacity int) shelter.Shelter {
	t.Helper()
	now := time.Date(2026, 8, 22, 6, 0, 0, 0, time.UTC)
	value, err := shelter.NewShelter("shelter_123", "tenant_south", "zone_123", "Coastal School", "1 Safe Road", capacity, true, true, now)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func TestShelterCapacityLifecycle(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 22, 6, 0, 0, 0, time.UTC)
	value := newShelter(t, 10)
	if value.Status != shelter.ShelterPreparing || value.Available() != 10 {
		t.Fatalf("new shelter = %#v", value)
	}
	if err := value.Reserve(1, now); !errors.Is(err, common.ErrTransition) {
		t.Fatalf("reserve before open = %v", err)
	}
	if err := value.Open(now); err != nil {
		t.Fatal(err)
	}
	if value.Version != 2 || value.OpenedAt == nil {
		t.Fatalf("opened = %#v", value)
	}
	if err := value.Reserve(6, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if value.Reserved != 6 || value.Available() != 4 || value.Status != shelter.ShelterOpen {
		t.Fatalf("reservation = %#v", value)
	}
	if err := value.Reserve(5, now); !errors.Is(err, common.ErrCapacity) {
		t.Fatalf("over reserve = %v", err)
	}
	if value.Reserved != 6 {
		t.Fatal("failed reserve changed capacity")
	}
	if err := value.Reserve(4, now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if value.Status != shelter.ShelterFull || value.Available() != 0 {
		t.Fatalf("full shelter = %#v", value)
	}
	if err := value.CheckIn(3, now.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if value.Reserved != 7 || value.Occupied != 3 || value.Status != shelter.ShelterFull {
		t.Fatalf("partial check-in = %#v", value)
	}
	if err := value.ReleaseReservation(2, now.Add(4*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if value.Status != shelter.ShelterOpen || value.Available() != 2 {
		t.Fatalf("release = %#v", value)
	}
	if err := value.Close(now); !errors.Is(err, common.ErrConflict) {
		t.Fatalf("close occupied = %v", err)
	}
	if err := value.CheckOut(3, now.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := value.ReleaseReservation(5, now.Add(6*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if value.Reserved != 0 || value.Occupied != 0 || value.Available() != 10 {
		t.Fatalf("empty shelter = %#v", value)
	}
	if err := value.Close(now.Add(7 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	if value.Status != shelter.ShelterClosed || value.ClosedAt == nil {
		t.Fatalf("closed shelter = %#v", value)
	}
}

func TestShelterRejectsInvalidMutationsWithoutStateChange(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	cases := []struct {
		name   string
		mutate func(*shelter.Shelter) error
		target error
	}{
		{"zero reservation", func(v *shelter.Shelter) error { return v.Reserve(0, now) }, common.ErrTransition},
		{"check in without reservation", func(v *shelter.Shelter) error { _ = v.Open(now); return v.CheckIn(1, now) }, common.ErrInvalid},
		{"release without reservation", func(v *shelter.Shelter) error { _ = v.Open(now); return v.ReleaseReservation(1, now) }, common.ErrInvalid},
		{"checkout empty", func(v *shelter.Shelter) error { _ = v.Open(now); return v.CheckOut(1, now) }, common.ErrInvalid},
	}
	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			value := newShelter(t, 5)
			err := test.mutate(&value)
			if !errors.Is(err, test.target) {
				t.Fatalf("error = %v, want %v", err, test.target)
			}
		})
	}
}

func TestApplicationEligibilityAndLifecycle(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	application, err := shelter.NewApplication("apply_123", "tenant_south", "plan_123", "zone_123", "household-9", 4, true, true, now)
	if err != nil {
		t.Fatal(err)
	}
	place := newShelter(t, 10)
	if err := place.Open(now); err != nil {
		t.Fatal(err)
	}
	if err := application.Assign(place, now); err != nil {
		t.Fatal(err)
	}
	if application.Status != shelter.ApplicationReserved || application.ShelterID != place.ID {
		t.Fatalf("assigned = %#v", application)
	}
	if err := application.Assign(place, now); !errors.Is(err, common.ErrTransition) {
		t.Fatalf("second assign = %v", err)
	}
	if err := application.CheckIn(now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if application.Status != shelter.ApplicationCheckedIn {
		t.Fatalf("check in = %#v", application)
	}
	if err := application.Cancel(now); !errors.Is(err, common.ErrTransition) {
		t.Fatalf("cancel checked in = %v", err)
	}
	if err := application.Complete(now.Add(2 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	if application.Status != shelter.ApplicationCompleted {
		t.Fatalf("complete = %#v", application)
	}
}

func TestApplicationRejectsUnsuitableShelters(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	base, err := shelter.NewApplication("apply_123", "tenant_south", "plan_123", "zone_123", "household", 4, true, true, now)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		mutate func(*shelter.Shelter)
		target error
	}{
		{"foreign tenant", func(v *shelter.Shelter) { v.TenantID = "tenant_other" }, common.ErrTransition},
		{"foreign zone", func(v *shelter.Shelter) { v.ZoneID = "zone_other" }, common.ErrTransition},
		{"not accessible", func(v *shelter.Shelter) { v.Accessible = false }, common.ErrInvalid},
		{"no medical", func(v *shelter.Shelter) { v.MedicalSupport = false }, common.ErrInvalid},
		{"capacity short", func(v *shelter.Shelter) { v.Capacity = 3 }, common.ErrCapacity},
	}
	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			application := base
			place := newShelter(t, 10)
			if err := place.Open(now); err != nil {
				t.Fatal(err)
			}
			test.mutate(&place)
			err := application.Assign(place, now)
			if !errors.Is(err, test.target) {
				t.Fatalf("error = %v, want %v", err, test.target)
			}
			if application.Status != shelter.ApplicationSubmitted || application.ShelterID != "" {
				t.Fatal("failed assignment changed application")
			}
		})
	}
}
