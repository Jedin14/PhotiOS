//go:build !cli

package core

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// byteBudget limits how much memory files waiting to be checked may use.
type byteBudget struct {
	mu    sync.Mutex
	free  int64
	total int64
	freed chan struct{}
}

func newByteBudget(total int64) *byteBudget {
	return &byteBudget{free: total, total: total, freed: make(chan struct{}, 1)}
}

// acquire waits until n bytes are free. Only one goroutine may acquire.
func (b *byteBudget) acquire(ctx context.Context, n int64) error {
	for {
		b.mu.Lock()
		if b.free >= min(n, b.total) {
			b.free -= n
			b.mu.Unlock()
			return nil
		}
		b.mu.Unlock()
		select {
		case <-b.freed:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (b *byteBudget) release(n int64) {
	if n == 0 {
		return
	}
	b.mu.Lock()
	b.free += n
	b.mu.Unlock()
	select {
	case b.freed <- struct{}{}:
	default:
	}
}

// backgroundWriter writes in its own goroutine, so that the phone can already
// send the next part of a file while the last one is being saved.
type backgroundWriter struct {
	chunks chan []byte
	spare  chan []byte
	done   chan struct{}
	err    error // set before done is closed
}

func newBackgroundWriter(w io.Writer) *backgroundWriter {
	b := &backgroundWriter{
		chunks: make(chan []byte, 4),
		spare:  make(chan []byte, 6),
		done:   make(chan struct{}),
	}
	go func() {
		defer close(b.done)
		for chunk := range b.chunks {
			if _, err := w.Write(chunk); err != nil {
				b.err = err
				return
			}
			select {
			case b.spare <- chunk:
			default:
			}
		}
	}()
	return b
}

func (b *backgroundWriter) Write(p []byte) (int, error) {
	var chunk []byte
	select {
	case chunk = <-b.spare:
	default:
	}
	chunk = append(chunk[:0], p...)
	select {
	case b.chunks <- chunk:
		return len(p), nil
	case <-b.done:
		return 0, b.err
	}
}

// close waits for everything to be written.
func (b *backgroundWriter) close() error {
	close(b.chunks)
	<-b.done
	return b.err
}

// scanTiming records where the time in a scan went.
type scanTiming struct {
	files    int
	bytes    int64
	listing  time.Duration
	reading  time.Duration
	total    time.Duration
	fetching time.Duration
	fetchAt  time.Time
}

// speedMeter works out the transfer speed over the last few seconds.
type speedMeter struct {
	samples []speedSample
}

type speedSample struct {
	at    time.Time
	bytes int64
}

func (m *speedMeter) perSecond(bytes int64, now time.Time) int64 {
	const window = 6 * time.Second
	m.samples = append(m.samples, speedSample{now, bytes})
	for len(m.samples) > 2 && now.Sub(m.samples[1].at) > window {
		m.samples = m.samples[1:]
	}
	first := m.samples[0]
	elapsed := now.Sub(first.at).Seconds()
	if elapsed < 0.5 {
		return 0
	}
	return int64(float64(bytes-first.bytes) / elapsed)
}

// meter counts bytes as they arrive from the phone.
func (s *phoneScan) meter() io.Writer {
	return writerFunc(func(p []byte) (int, error) {
		s.mu.Lock()
		s.timing.bytes += int64(len(p))
		s.fileDone += int64(len(p))
		s.mu.Unlock()
		return len(p), nil
	})
}

type writerFunc func(p []byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func (s *phoneScan) beginFile(size int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileDone, s.fileSize = 0, size
	s.timing.fetchAt = time.Now()
}

func (s *phoneScan) endFile(item scanItem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileDone, s.fileSize = 0, 0
	s.timing.fetching += time.Since(s.timing.fetchAt)
	s.progress.BytesDone += item.size()
	if s.progress.LargeLeft > 0 {
		s.progress.LargeLeft--
	} else if !item.file.modified.IsZero() && item.file.size <= maxMemoryFile {
		s.progress.CheckedTo = item.file.modified.UnixMilli()
	}
}

// writeReport saves where the time went, to find out what makes a scan slow. It
// holds no file names.
func (s *phoneScan) writeReport() {
	t := s.timing
	speed := 0.0
	if t.fetching > 0 {
		speed = float64(t.bytes) / t.fetching.Seconds() / (1 << 20)
	}
	report := fmt.Sprintf(`Last scan: %s
Device: %s (%s)
Result: %d items, %d new, %d backed up, %d unreadable, %d unchecked %s %s
Listing: %d files in %s
Reading: %.1f MB in %s, %.1f MB/s
Total: %s
Converting: %v
`,
		time.Now().Format(time.DateTime), s.device.Name, s.device.Kind,
		s.result.Total, s.result.Unsynced, s.result.Synced, s.result.Unreadable, s.result.Unchecked, s.result.Problem, s.result.Detail,
		t.files, t.listing.Round(time.Millisecond),
		float64(t.bytes)/(1<<20), t.fetching.Round(time.Millisecond), speed,
		t.total.Round(time.Millisecond), s.progress.Converting)
	if err := os.MkdirAll(appDataDir(), 0o755); err == nil {
		_ = os.WriteFile(filepath.Join(appDataDir(), "last_scan.txt"), []byte(report), 0o600)
	}
}
