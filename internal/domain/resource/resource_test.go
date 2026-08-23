package resource_test

import (
	"errors"
	"testing"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/resource"
)

func TestLotReservationReleaseConsumeAndExpiry(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 22, 6, 0, 0, 0, time.UTC)
	expires := now.Add(48 * time.Hour)
	lot, err := resource.NewLot("lot_123", "tenant_south", "depot_123", resource.KindWater, " batch-22 ", 100, &expires, now)
	if err != nil {
		t.Fatal(err)
	}
	if lot.BatchCode != "BATCH-22" || lot.Available(now) != 100 {
		t.Fatalf("lot = %#v", lot)
	}
	if err := lot.Reserve(60, now); err != nil {
		t.Fatal(err)
	}
	if lot.Reserved != 60 || lot.Available(now) != 40 {
		t.Fatalf("reserved lot = %#v", lot)
	}
	if err := lot.Reserve(41, now); !errors.Is(err, common.ErrCapacity) {
		t.Fatalf("over reserve = %v", err)
	}
	if err := lot.Release(10, now); err != nil {
		t.Fatal(err)
	}
	if lot.Reserved != 50 || lot.Available(now) != 50 {
		t.Fatalf("released lot = %#v", lot)
	}
	if err := lot.Consume(30, now); err != nil {
		t.Fatal(err)
	}
	if lot.Quantity != 70 || lot.Reserved != 20 || lot.Available(now) != 50 {
		t.Fatalf("consumed lot = %#v", lot)
	}
	if got := lot.Available(expires); got != 0 {
		t.Fatalf("expired available = %d", got)
	}
	if err := lot.Reserve(1, expires); !errors.Is(err, common.ErrCapacity) {
		t.Fatalf("reserve expired = %v", err)
	}
}

func TestResourceTaskFullDeliveryLifecycle(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	task, err := resource.NewTask("task_123", "tenant_south", "plan_123", "zone_123", "usr_123", []resource.TaskItem{{Kind: resource.KindWater, Quantity: 20, Allocated: 20}, {Kind: resource.KindFood, Quantity: 10, Allocated: 10}}, 80, 3, now)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != resource.TaskSubmitted || task.Version != 1 {
		t.Fatalf("task = %#v", task)
	}
	if err := task.Approve("usr_cmd", now); err != nil {
		t.Fatal(err)
	}
	if task.Status != resource.TaskApproved || task.ApprovedBy != "usr_cmd" {
		t.Fatalf("approved = %#v", task)
	}
	if err := task.Queue("vehicle-9", now); err != nil {
		t.Fatal(err)
	}
	if task.Status != resource.TaskQueued || task.VehicleID != "vehicle-9" {
		t.Fatalf("queued = %#v", task)
	}
	if err := task.AcquireLease("lease-token", now, time.Minute); err != nil {
		t.Fatal(err)
	}
	if task.LeaseExpiresAt == nil || task.LeaseToken != "lease-token" {
		t.Fatalf("lease = %#v", task)
	}
	if err := task.Start("wrong-token", now); !errors.Is(err, common.ErrLeaseLost) {
		t.Fatalf("wrong lease start = %v", err)
	}
	if err := task.Start("lease-token", now); err != nil {
		t.Fatal(err)
	}
	if task.Status != resource.TaskInTransit {
		t.Fatalf("started = %#v", task)
	}
	if err := task.Deliver("wrong-token", now); !errors.Is(err, common.ErrLeaseLost) {
		t.Fatalf("wrong delivery = %v", err)
	}
	if err := task.Deliver("lease-token", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if task.Status != resource.TaskDelivered || task.LeaseToken != "" || task.LeaseExpiresAt != nil {
		t.Fatalf("delivered = %#v", task)
	}
}

func TestResourceTaskRetryBackoffState(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	task, err := resource.NewTask("task_123", "tenant_south", "plan_123", "zone_123", "usr_123", []resource.TaskItem{{Kind: resource.KindMedicine, Quantity: 2, Allocated: 2}}, 50, 2, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := task.Approve("usr_cmd", now); err != nil {
		t.Fatal(err)
	}
	if err := task.Queue("ambulance-1", now); err != nil {
		t.Fatal(err)
	}
	if err := task.AcquireLease("lease-1", now, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := task.Start("lease-1", now); err != nil {
		t.Fatal(err)
	}
	if err := task.Fail("lease-1", "road flooded", now, 2*time.Minute); err != nil {
		t.Fatal(err)
	}
	if task.Status != resource.TaskQueued || task.Attempts != 1 || !task.NextAttemptAt.Equal(now.Add(2*time.Minute)) {
		t.Fatalf("retry state = %#v", task)
	}
	if err := task.AcquireLease("too-early", now.Add(time.Minute), time.Minute); !errors.Is(err, common.ErrInvalid) {
		t.Fatalf("early retry = %v", err)
	}
	if err := task.AcquireLease("lease-2", now.Add(2*time.Minute), time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := task.Start("lease-2", now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := task.Fail("lease-2", "bridge closed", now.Add(2*time.Minute), 4*time.Minute); err != nil {
		t.Fatal(err)
	}
	if task.Status != resource.TaskFailed || task.Attempts != 2 || !task.NextAttemptAt.IsZero() {
		t.Fatalf("permanent failure = %#v", task)
	}
}

func TestResourceTaskInputIsolationAndValidation(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	items := []resource.TaskItem{{Kind: resource.KindWater, Quantity: 10}}
	task, err := resource.NewTask("task_123", "tenant_south", "plan_123", "zone_123", "usr_123", items, 50, 3, now)
	if err != nil {
		t.Fatal(err)
	}
	items[0].Quantity = 999
	if task.Items[0].Quantity != 10 {
		t.Fatal("task shares caller item slice")
	}
	badItems := [][]resource.TaskItem{
		{},
		{{Kind: resource.Kind("unknown"), Quantity: 1}},
		{{Kind: resource.KindWater, Quantity: 0}},
		{{Kind: resource.KindWater, Quantity: 1}, {Kind: resource.KindWater, Quantity: 2}},
	}
	for index, candidate := range badItems {
		if _, err := resource.NewTask("task_123", "tenant_south", "plan_123", "zone_123", "usr_123", candidate, 50, 3, now); err == nil {
			t.Fatalf("bad items %d accepted", index)
		}
	}
}
