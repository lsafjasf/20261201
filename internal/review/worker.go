package review

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

type Worker struct {
	store    *Store
	reviewer Reviewer
	logger   *slog.Logger
	wake     chan struct{}
}

func NewWorker(store *Store, reviewer Reviewer, logger *slog.Logger) *Worker {
	if logger == nil {
		logger = slog.Default()
	}
	return &Worker{
		store:    store,
		reviewer: reviewer,
		logger:   logger,
		wake:     make(chan struct{}, 1),
	}
}

func (w *Worker) Wake() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *Worker) Run(ctx context.Context) {
	if err := w.store.RequeueInterrupted(); err != nil {
		w.logger.Error("recover interrupted review tasks", "error", err)
	}

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		task, found, err := w.store.ClaimNextTask()
		if err != nil {
			w.logger.Error("claim review task", "error", err)
		} else if found {
			w.process(ctx, task)
			continue
		}

		select {
		case <-ctx.Done():
			return
		case <-w.wake:
		case <-ticker.C:
		}
	}
}

func (w *Worker) process(parent context.Context, task Task) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()

	findings, err := w.reviewer.Review(ctx, task)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(parent.Err(), context.Canceled) {
			return
		}
		if _, failErr := w.store.FailTask(task.ID, "本地审查器执行失败: "+err.Error()); failErr != nil {
			w.logger.Error("mark review task failed", "task", task.ID, "error", failErr)
		}
		return
	}

	if _, err := w.store.CompleteTask(task.ID, findings); err != nil {
		w.logger.Error("complete review task", "task", task.ID, "error", err)
	}
}
