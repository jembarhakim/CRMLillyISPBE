package worker

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"skripsi-be/internal/models/entities"

	"gorm.io/gorm"
)

// JobSpec defines one periodic background task with exponential backoff retries (FND-03).
type JobSpec struct {
	Name        string
	Interval    time.Duration
	MaxRetries  int
	BaseBackoff time.Duration
	RunImmediately bool
	Run         func(ctx context.Context) (string, error)
}

type Runner struct {
	db   *gorm.DB
	jobs []JobSpec
}

func NewRunner(db *gorm.DB, jobs ...JobSpec) *Runner {
	return &Runner{
		db:   db,
		jobs: jobs,
	}
}

// RunWithRetry executes fn with exponential backoff up to maxRetries retries (1+maxRetries total attempts).
func RunWithRetry(ctx context.Context, maxRetries int, baseBackoff time.Duration, fn func(context.Context) (string, error)) (summary string, attempts int, err error) {
	if maxRetries < 0 {
		maxRetries = 0
	}
	if baseBackoff <= 0 {
		baseBackoff = time.Second
	}

	backoff := baseBackoff
	for attempt := 1; attempt <= maxRetries+1; attempt++ {
		attempts = attempt
		summary, err = fn(ctx)
		if err == nil {
			return summary, attempts, nil
		}
		if attempt > maxRetries {
			return summary, attempts, err
		}
		select {
		case <-ctx.Done():
			return summary, attempts, ctx.Err()
		case <-time.After(backoff):
		}
		backoff *= 2
	}
	return summary, attempts, err
}

func (r *Runner) Start(ctx context.Context) {
	var wg sync.WaitGroup
	for _, spec := range r.jobs {
		job := spec
		if job.Interval <= 0 {
			job.Interval = time.Minute
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			log.Printf("[worker] registered job=%s interval=%s max_retries=%d", job.Name, job.Interval, job.MaxRetries)
			if job.RunImmediately {
				r.executeOne(ctx, job)
			}
			ticker := time.NewTicker(job.Interval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					log.Printf("[worker] stopped job=%s", job.Name)
					return
				case <-ticker.C:
					r.executeOne(ctx, job)
				}
			}
		}()
	}
	wg.Wait()
}

func (r *Runner) executeOne(ctx context.Context, job JobSpec) {
	startedAt := time.Now()
	defer func() {
		if rec := recover(); rec != nil {
			errMsg := fmt.Sprintf("panic: %v", rec)
			log.Printf("[worker] job=%s panic: %s", job.Name, errMsg)
			r.recordLog(job.Name, "error", 1, startedAt, "", &errMsg)
		}
	}()

	summary, attempts, err := RunWithRetry(ctx, job.MaxRetries, job.BaseBackoff, job.Run)
	if err != nil {
		errText := err.Error()
		log.Printf("[worker] job=%s failed attempts=%d err=%v", job.Name, attempts, err)
		r.recordLog(job.Name, "error", attempts, startedAt, summary, &errText)
		return
	}
	if summary != "" {
		log.Printf("[worker] job=%s success attempts=%d summary=%s", job.Name, attempts, summary)
	}
	r.recordLog(job.Name, "success", attempts, startedAt, summary, nil)
}

func (r *Runner) recordLog(jobName, status string, attempts int, startedAt time.Time, summary string, errMsg *string) {
	if r.db == nil {
		return
	}
	finishedAt := time.Now()
	entry := entities.BackgroundJobLog{
		JobName:      jobName,
		Status:       status,
		Attempts:     attempts,
		DurationMs:   finishedAt.Sub(startedAt).Milliseconds(),
		Summary:      summary,
		ErrorMessage: errMsg,
		StartedAt:    startedAt,
		FinishedAt:   finishedAt,
	}
	if err := r.db.Create(&entry).Error; err != nil {
		log.Printf("[worker] failed to persist background_job_logs for %s: %v", jobName, err)
	}
}
