package progress

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const jobFileExt = ".json"

type Store struct{ dir string }

func NewStore(dir string) (*Store, error) {
	return &Store{dir: dir}, os.MkdirAll(dir, 0o700)
}

func (s *Store) path(id string) string { return filepath.Join(s.dir, id+jobFileExt) }

func (s *Store) Save(job Job) error {
	data, err := json.Marshal(job)
	if err != nil {
		return err
	}
	temporary := s.path(job.ID) + ".tmp"
	if err := os.WriteFile(temporary, data, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, s.path(job.ID))
}

func (s *Store) Delete(id string) error { return os.Remove(s.path(id)) }

func (s *Store) Load() ([]Job, error) {
	paths, err := filepath.Glob(s.path("*"))
	if err != nil {
		return nil, err
	}
	var jobs []Job
	var failures error
	for _, path := range paths {
		var job Job
		data, err := os.ReadFile(path)
		if err == nil {
			err = json.Unmarshal(data, &job)
		}
		if err != nil {
			failures = errors.Join(failures, err)
			continue
		}
		jobs = append(jobs, job)
	}
	return jobs, failures
}
