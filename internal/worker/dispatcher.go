package worker

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/resource"
	"github.com/11DingKing/yangquan-summer-care/internal/service"
)

type Dispatcher struct {
	service       *service.Service
	executor      service.DeliveryExecutor
	logger        *slog.Logger
	pollInterval  time.Duration
	leaseDuration time.Duration
	batchSize     int
	parallelism   int
	sem           chan struct{}
	wait          sync.WaitGroup
}

func NewDispatcher(application *service.Service, executor service.DeliveryExecutor, logger *slog.Logger, poll, lease time.Duration, batchSize, parallelism int) (*Dispatcher, error) {
	if application == nil || executor == nil || logger == nil || poll <= 0 || lease <= poll || batchSize < 1 || parallelism < 1 {
		return nil, errors.New("invalid dispatcher configuration")
	}
	return &Dispatcher{service: application, executor: executor, logger: logger,
		pollInterval: poll, leaseDuration: lease, batchSize: batchSize,
		parallelism: parallelism, sem: make(chan struct{}, parallelism)}, nil
}

func (d *Dispatcher) Run(ctx context.Context) error {
	ticker := time.NewTicker(d.pollInterval)
	defer ticker.Stop()
	defer d.wait.Wait()
	for {
		if err := d.poll(ctx); err != nil && !errors.Is(err, context.Canceled) {
			d.logger.ErrorContext(ctx, "dispatcher poll failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (d *Dispatcher) poll(ctx context.Context) error {
	available := d.parallelism - len(d.sem)
	if available <= 0 {
		return nil
	}
	limit := d.batchSize
	if limit > available {
		limit = available
	}
	tasks, err := d.service.AcquireResourceTasks(ctx, limit, d.leaseDuration)
	if err != nil {
		return err
	}
	for _, task := range tasks {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case d.sem <- struct{}{}:
		}
		d.wait.Add(1)
		go d.execute(ctx, task)
	}
	return nil
}

func (d *Dispatcher) execute(parent context.Context, task resource.Task) {
	defer d.wait.Done()
	defer func() { <-d.sem }()
	deadline := d.leaseDuration * 3 / 4
	ctx, cancel := context.WithTimeout(parent, deadline)
	defer cancel()
	if err := d.service.ExecuteResourceTask(ctx, task, d.executor); err != nil {
		d.logger.WarnContext(ctx, "resource task execution failed", "task_id", task.ID, "error", err)
		return
	}
	d.logger.InfoContext(ctx, "resource task execution completed", "task_id", task.ID)
}

type LocalDelivery struct {
	Delay time.Duration
}

func (d LocalDelivery) Deliver(ctx context.Context, task resource.Task) (service.DeliveryResult, error) {
	if task.VehicleID == "" {
		return service.DeliveryResult{Reason: "vehicle is not assigned"}, nil
	}
	delay := d.Delay
	if delay <= 0 {
		delay = 10 * time.Millisecond
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return service.DeliveryResult{}, ctx.Err()
	case <-timer.C:
		return service.DeliveryResult{Delivered: true}, nil
	}
}
