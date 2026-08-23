package worker_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/clock"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/resource"
	"github.com/11DingKing/yangquan-summer-care/internal/service"
	store "github.com/11DingKing/yangquan-summer-care/internal/storage/sqlite"
	"github.com/11DingKing/yangquan-summer-care/internal/worker"
)

func TestDispatcherStopsWhenContextIsCancelled(t *testing.T) {
	database, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	application, err := service.New(database, clock.System{}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	dispatcher, err := worker.NewDispatcher(application, worker.LocalDelivery{Delay: time.Millisecond}, logger, time.Millisecond, 20*time.Millisecond, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- dispatcher.Run(ctx) }()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("dispatcher error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("dispatcher did not stop after cancellation")
	}
}

func TestLocalDeliveryHonorsCancellationAndVehicleRequirement(t *testing.T) {
	executor := worker.LocalDelivery{Delay: 100 * time.Millisecond}
	result, err := executor.Deliver(context.Background(), resource.Task{})
	if err != nil || result.Delivered || result.Reason == "" {
		t.Fatalf("missing vehicle result=%#v err=%v", result, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result, err = executor.Deliver(ctx, resource.Task{VehicleID: "truck-1"})
	if !errors.Is(err, context.Canceled) || result.Delivered {
		t.Fatalf("cancelled result=%#v err=%v", result, err)
	}
}

func TestDispatcherRejectsUnsafeLeaseConfiguration(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cases := []struct {
		name            string
		poll, lease     time.Duration
		batch, parallel int
	}{
		{"zero poll", 0, time.Second, 1, 1},
		{"lease equals poll", time.Second, time.Second, 1, 1},
		{"zero batch", time.Second, 2 * time.Second, 0, 1},
		{"zero parallelism", time.Second, 2 * time.Second, 1, 0},
	}
	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			if _, err := worker.NewDispatcher(nil, worker.LocalDelivery{}, logger, test.poll, test.lease, test.batch, test.parallel); err == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
}
