package progress

import (
	"cmp"
	"time"
)

type State string

const (
	StateRunning  State = "running"
	StateComplete State = "complete"
	StateFailed   State = "failed"
	StateStopped  State = "stopped"
)

func (s State) valid() bool {
	switch s {
	case StateRunning, StateComplete, StateFailed, StateStopped:
		return true
	}
	return false
}

type Snapshot struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Unit      string    `json:"unit"`
	Done      float64   `json:"done"`
	Total     float64   `json:"total"`
	State     State     `json:"state"`
	LastLine  string    `json:"lastLine"`
	StartedAt time.Time `json:"startedAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	FinishAt  time.Time `json:"finishAt,omitzero"`
}

type Update struct {
	Done     *float64 `json:"done,omitempty"`
	Total    *float64 `json:"total,omitempty"`
	State    State    `json:"state,omitempty"`
	LastLine string   `json:"lastLine,omitempty"`
}

// Job adds the data that must stay on this machine, such as file paths.
type Job struct {
	Snapshot
	Source    Source    `json:"source"`
	FirstDone float64   `json:"firstDone"`
	FirstSeen time.Time `json:"firstSeen,omitzero"`
}

func (j Job) apply(u Update, now time.Time) Job {
	next := j
	if u.Total != nil {
		next.Total = *u.Total
	}
	if u.Done != nil {
		next.Done = *u.Done
		if next.FirstSeen.IsZero() {
			next.FirstDone, next.FirstSeen = next.Done, now
		}
	}
	next.LastLine = cmp.Or(u.LastLine, next.LastLine)
	next.State = cmp.Or(u.State, next.State)
	if next.State == StateRunning && next.Total > 0 && next.Done >= next.Total {
		next.State = StateComplete
	}
	if next == j {
		return j
	}
	next.UpdatedAt = now
	if next.Done != j.Done || next.Total != j.Total {
		next.FinishAt = next.estimateFinish(now)
	}
	return next
}

func (j Job) estimateFinish(now time.Time) time.Time {
	progress, remaining := j.Done-j.FirstDone, j.Total-j.Done
	if progress <= 0 || remaining <= 0 {
		return time.Time{}
	}
	elapsed := now.Sub(j.FirstSeen)
	return now.Add(time.Duration(float64(elapsed) * remaining / progress))
}
