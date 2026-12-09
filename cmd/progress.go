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
	"errors"
	"fmt"
	"io"
	"os"
	"sync/atomic"
	"time"

	"github.com/vbauerster/mpb/v8"
	"github.com/vbauerster/mpb/v8/decor"
	"golang.org/x/term"
)

type progress interface {
	increment(duration time.Duration)
	wait()
}

type barProgress struct {
	progress *mpb.Progress
	bar      *mpb.Bar
}

func (bP barProgress) increment(duration time.Duration) {
	bP.bar.EwmaIncrement(duration)
}

func (bP barProgress) wait() {
	bP.progress.Wait()
}

type noopProgress struct {
}

func (nP noopProgress) increment(_ time.Duration) {
	// nothing to do here
}

func (nP noopProgress) wait() {
	// nothing to do here
}

func createBarProgress(name string, total int, out io.Writer) progress {
	p := mpb.New(mpb.WithOutput(out))
	return barProgress{progress: p,
		bar: p.AddBar(int64(total),
			mpb.BarRemoveOnComplete(),
			mpb.PrependDecorators(
				decor.Name(name, decor.WC{W: len(name) + 1, C: decor.DindentRight}),
				decor.OnComplete(decor.EwmaETA(decor.ET_STYLE_GO, 60, decor.WC{W: 4}), "done"),
			),
			mpb.AppendDecorators(decor.Percentage()),
		),
	}
}

// createProgress creates the progress output selected by --progress, rendered
// to out and labeled with name, unless disabled by --no-progress or --silent.
// The progress counts total steps of unit, like files.
func createProgress(name string, unit string, total int, out io.Writer) progress {
	switch resolveProgressMode(progressOutput, noProgress || silent, isTerminal(out)) {
	case progressBar:
		return createBarProgress(name, total, out)
	case progressLog:
		return createLogProgress(name, unit, total, out, time.Duration(progressInterval))
	default:
		return noopProgress{}
	}
}

// progressMode is the value of the --progress flag.
type progressMode string

const (
	progressAuto progressMode = "auto"
	progressBar  progressMode = "bar"
	progressLog  progressMode = "log"
	progressNone progressMode = "none"
)

func (m *progressMode) String() string {
	return string(*m)
}

func (m *progressMode) Set(value string) error {
	switch mode := progressMode(value); mode {
	case progressAuto, progressBar, progressLog, progressNone:
		*m = mode
		return nil
	default:
		return errors.New("must be one of auto, bar, log or none")
	}
}

func (m *progressMode) Type() string {
	return "mode"
}

// positiveDuration is a flag value that accepts only durations above zero.
type positiveDuration time.Duration

func (d *positiveDuration) String() string {
	return time.Duration(*d).String()
}

func (d *positiveDuration) Set(value string) error {
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return err
	}
	if parsed <= 0 {
		return errors.New("must be positive")
	}
	*d = positiveDuration(parsed)
	return nil
}

func (d *positiveDuration) Type() string {
	return "duration"
}

// resolveProgressMode returns the progress mode to use. If disabled is true,
// it returns none. It resolves auto to bar on a terminal and to log otherwise.
func resolveProgressMode(mode progressMode, disabled bool, terminal bool) progressMode {
	switch {
	case disabled:
		return progressNone
	case mode != progressAuto:
		return mode
	case terminal:
		return progressBar
	default:
		return progressLog
	}
}

// isTerminal returns true if out is a file that is connected to a terminal.
func isTerminal(out io.Writer) bool {
	f, ok := out.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

// logProgress writes the progress as plain lines, one on each tick and one on
// wait. It is made for logs of non-interactive shells.
type logProgress struct {
	name      string
	unit      string
	out       io.Writer
	total     int
	now       func() time.Time
	start     time.Time
	stopTicks func()
	stop      chan struct{}
	stopped   chan struct{}
	done      atomic.Int64
}

// newLogProgress returns a log progress of total steps of unit, labeled with
// name, that writes to out on each value of ticks. On wait, it calls stopTicks.
func newLogProgress(name string, unit string, total int, out io.Writer, ticks <-chan time.Time, stopTicks func(), now func() time.Time) *logProgress {
	p := &logProgress{
		name:      name,
		unit:      unit,
		out:       out,
		total:     total,
		now:       now,
		start:     now(),
		stopTicks: stopTicks,
		stop:      make(chan struct{}),
		stopped:   make(chan struct{}),
	}
	go p.writeOnTicks(ticks)
	return p
}

// newTicker creates the ticker of the log progress. Tests replace it to check
// the interval.
var newTicker = time.NewTicker

func createLogProgress(name string, unit string, total int, out io.Writer, interval time.Duration) progress {
	ticker := newTicker(interval)
	return newLogProgress(name, unit, total, out, ticker.C, ticker.Stop, time.Now)
}

func (p *logProgress) writeOnTicks(ticks <-chan time.Time) {
	defer close(p.stopped)
	for {
		select {
		case <-ticks:
			p.writeLine(true)
		case <-p.stop:
			return
		}
	}
}

func (p *logProgress) increment(_ time.Duration) {
	p.done.Add(1)
}

// wait stops the ticks and writes the final line.
func (p *logProgress) wait() {
	p.stopTicks()
	close(p.stop)
	<-p.stopped
	p.writeLine(false)
}

func (p *logProgress) writeLine(withETA bool) {
	done := int(p.done.Load())

	elapsed := p.now().Sub(p.start)
	line := fmt.Sprintf("%s: %d/%d %s (%.1f %%), elapsed %s",
		p.name, done, p.total, p.unit, float64(done)*100/float64(p.total), elapsed.Round(time.Second))
	if withETA {
		line += ", ETA " + p.eta(done, elapsed)
	}
	fmt.Fprintln(p.out, line)
}

// eta estimates the remaining time from the mean time per done step.
func (p *logProgress) eta(done int, elapsed time.Duration) string {
	if done == 0 {
		return "unknown"
	}
	remaining := (elapsed / time.Duration(done)) * time.Duration(p.total-done)
	return remaining.Round(time.Second).String()
}
