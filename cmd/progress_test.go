// Copyright 2019 - 2025 The Samply Community
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cmd

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestProgressMode(t *testing.T) {
	for _, value := range []string{"auto", "bar", "log", "none"} {
		t.Run("accepts "+value, func(t *testing.T) {
			var mode progressMode

			assert.NoError(t, mode.Set(value))
			assert.Equal(t, value, mode.String())
		})
	}

	t.Run("rejects an unknown value", func(t *testing.T) {
		mode := progressAuto

		assert.EqualError(t, mode.Set("foo"), "must be one of auto, bar, log or none")
		assert.Equal(t, progressAuto, mode)
	})
}

func TestPositiveDuration(t *testing.T) {
	t.Run("accepts a positive duration", func(t *testing.T) {
		var d positiveDuration

		assert.NoError(t, d.Set("1m"))
		assert.Equal(t, "1m0s", d.String())
	})

	for _, value := range []string{"0s", "-1s"} {
		t.Run("rejects "+value, func(t *testing.T) {
			d := positiveDuration(time.Second)

			assert.EqualError(t, d.Set(value), "must be positive")
			assert.Equal(t, positiveDuration(time.Second), d)
		})
	}

	t.Run("rejects an invalid duration", func(t *testing.T) {
		var d positiveDuration

		assert.Error(t, d.Set("foo"))
	})
}

func TestProgressFlagDefaults(t *testing.T) {
	t.Run("progress is auto", func(t *testing.T) {
		assert.Equal(t, "auto", rootCmd.PersistentFlags().Lookup("progress").DefValue)
	})

	t.Run("progress-interval is 15s", func(t *testing.T) {
		assert.Equal(t, "15s", rootCmd.PersistentFlags().Lookup("progress-interval").DefValue)
	})
}

func TestResolveProgressMode(t *testing.T) {
	for _, test := range []struct {
		name     string
		mode     progressMode
		disabled bool
		terminal bool
		expected progressMode
	}{
		{"auto on a terminal is bar", progressAuto, false, true, progressBar},
		{"auto without a terminal is log", progressAuto, false, false, progressLog},
		{"bar stays bar without a terminal", progressBar, false, false, progressBar},
		{"log stays log on a terminal", progressLog, false, true, progressLog},
		{"none stays none", progressNone, false, true, progressNone},
		{"disabled overrides auto", progressAuto, true, true, progressNone},
		{"disabled overrides bar", progressBar, true, true, progressNone},
		{"disabled overrides log", progressLog, true, false, progressNone},
	} {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.expected, resolveProgressMode(test.mode, test.disabled, test.terminal))
		})
	}
}

func TestCreateProgress(t *testing.T) {
	t.Run("creates a log progress by default if out is no terminal", func(t *testing.T) {
		progress := createProgress("test", "items", 1, io.Discard)
		progress.increment(time.Millisecond)
		progress.wait()

		assert.IsType(t, &logProgress{}, progress)
	})

	t.Run("creates a progress bar with --progress=bar", func(t *testing.T) {
		defer resetFlags(rootCmd, "progress")
		assert.NoError(t, rootCmd.PersistentFlags().Set("progress", "bar"))

		progress := createProgress("test", "items", 1, io.Discard)
		progress.increment(time.Millisecond)
		progress.wait()

		assert.IsType(t, barProgress{}, progress)
	})

	for _, flag := range []string{"no-progress", "silent"} {
		t.Run("creates no progress with --"+flag, func(t *testing.T) {
			defer resetFlags(rootCmd, flag)
			assert.NoError(t, rootCmd.PersistentFlags().Set(flag, "true"))

			assert.IsType(t, noopProgress{}, createProgress("test", "items", 1, io.Discard))
		})
	}

	t.Run("creates no progress with --progress=none", func(t *testing.T) {
		defer resetFlags(rootCmd, "progress")
		assert.NoError(t, rootCmd.PersistentFlags().Set("progress", "none"))

		assert.IsType(t, noopProgress{}, createProgress("test", "items", 1, io.Discard))
	})

	for _, test := range []struct {
		args     []string
		interval time.Duration
	}{
		{nil, 15 * time.Second},
		{[]string{"--progress-interval=1m"}, time.Minute},
	} {
		t.Run(fmt.Sprintf("creates a log progress with ticks every %s", test.interval), func(t *testing.T) {
			defer resetFlags(rootCmd, "progress-interval")
			assert.NoError(t, rootCmd.PersistentFlags().Parse(test.args))
			interval := recordTickerInterval(t)

			createProgress("test", "items", 1, io.Discard).wait()

			assert.Equal(t, test.interval, *interval)
		})
	}
}

// recordTickerInterval replaces newTicker for the duration of the test and
// returns the interval of the last created ticker.
func recordTickerInterval(t *testing.T) *time.Duration {
	var interval time.Duration
	original := newTicker
	t.Cleanup(func() { newTicker = original })
	newTicker = func(d time.Duration) *time.Ticker {
		interval = d
		return original(d)
	}
	return &interval
}

func TestIsTerminal(t *testing.T) {
	t.Run("a buffer is no terminal", func(t *testing.T) {
		assert.False(t, isTerminal(&bytes.Buffer{}))
	})

	t.Run("a regular file is no terminal", func(t *testing.T) {
		f, err := os.Create(filepath.Join(t.TempDir(), "out"))
		assert.NoError(t, err)
		defer f.Close()

		assert.False(t, isTerminal(f))
	})
}

// fakeClock is a clock with a time that the test sets.
type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) advance(d time.Duration) { c.now = c.now.Add(d) }

// signalingWriter is a buffer that signals each write on written.
type signalingWriter struct {
	bytes.Buffer
	written chan struct{}
}

func newSignalingWriter() *signalingWriter {
	return &signalingWriter{written: make(chan struct{}, 10)}
}

func (w *signalingWriter) Write(p []byte) (int, error) {
	n, err := w.Buffer.Write(p)
	w.written <- struct{}{}
	return n, err
}

// tick sends a tick and waits until the progress has written its line.
func tick(ticks chan<- time.Time, out *signalingWriter, now time.Time) {
	ticks <- now
	<-out.written
}

// newTestLogProgress returns a log progress with total files that writes to
// out. The progress writes a line for each value sent to the returned ticks.
func newTestLogProgress(total int, out *signalingWriter, clock *fakeClock) (*logProgress, chan time.Time) {
	ticks := make(chan time.Time)
	return newLogProgress("test", "items", total, out, ticks, func() {}, clock.Now), ticks
}

func TestLogProgress(t *testing.T) {
	start := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

	t.Run("writes only the final line without ticks", func(t *testing.T) {
		out := newSignalingWriter()
		clock := &fakeClock{now: start}
		p, _ := newTestLogProgress(4, out, clock)

		p.increment(time.Second)
		clock.advance(90 * time.Second)
		p.wait()

		assert.Equal(t, "test: 1/4 items (25.0 %), elapsed 1m30s\n", out.String())
	})

	t.Run("writes a line with ETA on each tick", func(t *testing.T) {
		out := newSignalingWriter()
		clock := &fakeClock{now: start}
		p, ticks := newTestLogProgress(875, out, clock)

		for range 120 {
			p.increment(time.Second)
		}
		clock.advance(12*time.Minute + 3*time.Second)
		tick(ticks, out, clock.now)
		for range 755 {
			p.increment(time.Second)
		}
		clock.advance(time.Hour)
		p.wait()

		assert.Equal(t,
			"test: 120/875 items (13.7 %), elapsed 12m3s, ETA 1h15m49s\n"+
				"test: 875/875 items (100.0 %), elapsed 1h12m3s\n",
			out.String())
	})

	t.Run("writes ETA unknown before the first file is done", func(t *testing.T) {
		out := newSignalingWriter()
		clock := &fakeClock{now: start}
		p, ticks := newTestLogProgress(2, out, clock)

		clock.advance(30 * time.Second)
		tick(ticks, out, clock.now)
		p.wait()

		assert.Equal(t,
			"test: 0/2 items (0.0 %), elapsed 30s, ETA unknown\n"+
				"test: 0/2 items (0.0 %), elapsed 30s\n",
			out.String())
	})

	t.Run("writes the ETA of a long upload without overflow", func(t *testing.T) {
		out := newSignalingWriter()
		clock := &fakeClock{now: start}
		p, ticks := newTestLogProgress(1_000_000, out, clock)

		for range 100_000 {
			p.increment(time.Second)
		}
		clock.advance(3 * time.Hour)
		tick(ticks, out, clock.now)
		p.wait()

		assert.Equal(t,
			"test: 100000/1000000 items (10.0 %), elapsed 3h0m0s, ETA 27h0m0s\n"+
				"test: 100000/1000000 items (10.0 %), elapsed 3h0m0s\n",
			out.String())
	})

	t.Run("rounds durations to seconds", func(t *testing.T) {
		out := newSignalingWriter()
		clock := &fakeClock{now: start}
		p, _ := newTestLogProgress(1, out, clock)

		p.increment(time.Second)
		clock.advance(1234 * time.Millisecond)
		p.wait()

		assert.Equal(t, "test: 1/1 items (100.0 %), elapsed 1s\n", out.String())
	})

	t.Run("stops the ticks on wait", func(t *testing.T) {
		var out bytes.Buffer
		clock := &fakeClock{now: start}
		stopped := false
		p := newLogProgress("test", "items", 1, &out, make(chan time.Time), func() { stopped = true }, clock.Now)

		p.wait()

		assert.True(t, stopped)
	})
}
