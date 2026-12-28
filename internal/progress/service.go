package progress

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"sync"
	"time"
)

const (
	SampleInterval = 500 * time.Millisecond

	quietLimit = 24 * time.Hour
	retention  = 30 * 24 * time.Hour
)

var (
	ErrNotFound     = errors.New("job not found")
	ErrInvalidState = errors.New("state must be running, complete, failed or stopped")
)

type StartInput struct {
	Title string  `json:"title" jsonschema:"short name of the job"`
	Total float64 `json:"total,omitempty" jsonschema:"expected final value; omit it if it is unknown or if the log gives it"`
	Unit  string  `json:"unit,omitempty" jsonschema:"unit of the count, such as tests; use bytes with sizeOf"`
	Source
}

type Service struct {
	store  *Store
	ctx    context.Context
	cancel context.CancelFunc

	mu   sync.Mutex
	jobs map[string]Job
}

func NewService(store *Store) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{store: store, ctx: ctx, cancel: cancel, jobs: map[string]Job{}}
}

func (s *Service) Resume() {
	jobs, err := s.store.Load()
	if err != nil {
		slog.Warn("some saved jobs are unreadable", "error", err)
	}
	for _, job := range jobs {
		if time.Since(job.UpdatedAt) > retention {
			if err := s.store.Delete(job.ID); err != nil {
				slog.Warn("cannot delete an old job", "job", job.ID, "error", err)
			}
			continue
		}
		s.mu.Lock()
		s.jobs[job.ID] = job
		s.mu.Unlock()
		if job.State != StateRunning {
			continue
		}
		sample, err := job.Source.sampler()
		if err != nil {
			slog.Warn("cannot resume a job", "job", job.ID, "error", err)
			continue
		}
		go s.watch(job.ID, sample)
	}
}

func (s *Service) Close() { s.cancel() }

func (s *Service) Start(in StartInput) (Snapshot, error) {
	sample, err := in.sampler()
	if err != nil {
		return Snapshot{}, err
	}
	now := time.Now()
	job := Job{
		Snapshot: Snapshot{
			ID: rand.Text(), Title: in.Title, Unit: in.Unit, Total: in.Total,
			State: StateRunning, StartedAt: now, UpdatedAt: now,
		},
		Source: in.Source,
	}
	if err := s.store.Save(job); err != nil {
		return Snapshot{}, err
	}
	s.mu.Lock()
	s.jobs[job.ID] = job
	s.mu.Unlock()
	go s.watch(job.ID, sample)
	return job.Snapshot, nil
}

func (s *Service) Get(id string) (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.jobs[id]
	if !ok {
		return Snapshot{}, ErrNotFound
	}
	return job.Snapshot, nil
}

func (s *Service) Update(id string, update Update) (Snapshot, error) {
	if update.State != "" && !update.State.valid() {
		return Snapshot{}, ErrInvalidState
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.jobs[id]
	if !ok {
		return Snapshot{}, ErrNotFound
	}
	next := job.apply(update, time.Now())
	if next == job {
		return job.Snapshot, nil
	}
	s.jobs[id] = next
	return next.Snapshot, s.store.Save(next)
}

func (s *Service) watch(id string, sample sampler) {
	ticker := time.NewTicker(SampleInterval)
	defer ticker.Stop()
	for {
		job, err := s.Get(id)
		if err != nil || job.State != StateRunning {
			return
		}
		var update Update
		if sample != nil {
			// The file can appear after the job starts, so a read error is not final.
			update, _ = sample()
		}
		if time.Since(job.UpdatedAt) > quietLimit {
			update.State = StateStopped
		}
		if _, err := s.Update(id, update); err != nil {
			slog.Warn("cannot save a job", "job", id, "error", err)
		}
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
