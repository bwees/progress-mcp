package progress

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func pointer(n float64) *float64 { return &n }

func TestFinishTimeIgnoresWorkBeforeTheFirstSample(t *testing.T) {
	start := time.Now()
	job := Job{Snapshot: Snapshot{State: StateRunning, Total: 100}}

	job = job.apply(Update{Done: pointer(50)}, start)
	assert.Zero(t, job.FinishAt)

	job = job.apply(Update{Done: pointer(60)}, start.Add(10*time.Second))
	assert.Equal(t, start.Add(50*time.Second), job.FinishAt)

	unchanged := job.apply(Update{LastLine: "warning"}, start.Add(12*time.Second))
	assert.Equal(t, job.FinishAt, unchanged.FinishAt)

	complete := job.apply(Update{Done: pointer(100)}, start.Add(50*time.Second))
	assert.Equal(t, StateComplete, complete.State)
}

func TestLogSampler(t *testing.T) {
	tests := map[string]struct {
		log, format string
		want        Update
	}{
		"the latest line wins": {
			"1/3 tests\n2/3 tests\n", "{done}/{total} tests",
			Update{Done: pointer(2), Total: pointer(3), LastLine: "2/3 tests"},
		},
		"carriage returns, commas and decimals": {
			"got 1.5 of 2,048 MB\rgot 1,024.5 of 2,048 MB", "got {done} of {total} MB",
			Update{Done: pointer(1024.5), Total: pointer(2048), LastLine: "got 1,024.5 of 2,048 MB"},
		},
		"regex characters are literal": {
			"[7] (done)\n", "[{done}] (done)",
			Update{Done: pointer(7), LastLine: "[7] (done)"},
		},
		"no match keeps the last line": {
			"compiling\n", "{done}%",
			Update{LastLine: "compiling"},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "log")
			require.NoError(t, os.WriteFile(path, []byte(test.log), 0o600))
			sample, err := logSampler(path, test.format)
			require.NoError(t, err)
			got, err := sample()
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestSourceRejectsBadInput(t *testing.T) {
	for name, source := range map[string]Source{
		"relative path":      {SizeOf: "file"},
		"no done":            {LogPath: "/log", Format: "{total}"},
		"log without format": {LogPath: "/log"},
		"two sources":        {LogPath: "/log", Format: "{done}", SizeOf: "/file"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := source.sampler()
			assert.Error(t, err)
		})
	}
}

func TestResumeContinuesARunningJob(t *testing.T) {
	store, err := NewStore(t.TempDir())
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "download")

	before := NewService(store)
	job, err := before.Start(StartInput{Title: "download", Total: 4, Source: Source{SizeOf: path}})
	require.NoError(t, err)
	before.Close()

	after := NewService(store)
	defer after.Close()
	after.Resume()
	require.NoError(t, os.WriteFile(path, []byte("1234"), 0o600))
	assert.Eventually(t, func() bool {
		got, err := after.Get(job.ID)
		return err == nil && got.State == StateComplete
	}, 3*time.Second, 50*time.Millisecond)
}
