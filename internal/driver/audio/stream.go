// Package audio serializes a native audio queue without retaining sample buffers.
package audio

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
)

type Stream struct {
	writes             sync.Mutex
	mu                 sync.Mutex
	channels, capacity int
	write              func([]float32) error
	close              func() error
	closed             chan struct{}
	closeErr           error
}

// New wraps an all-or-nothing native write. ErrQueueFull means retry later.
// capacity is in frames. The owner validates positive channels and capacity.
func New(channels, capacity int, write func([]float32) error, close func() error) *Stream {
	return &Stream{channels: channels, capacity: capacity * channels, write: write, close: close, closed: make(chan struct{})}
}
func (s *Stream) Write(samples []float32) error {
	if len(samples)%s.channels != 0 {
		return fmt.Errorf("ability: incomplete audio frame")
	}
	s.writes.Lock()
	defer s.writes.Unlock()
	for {
		s.mu.Lock()
		if s.write == nil {
			s.mu.Unlock()
			return host.ErrClosed
		}
		if len(samples) == 0 {
			s.mu.Unlock()
			return nil
		}
		n := min(len(samples), s.capacity)
		err := s.write(samples[:n])
		s.mu.Unlock()
		if errors.Is(err, host.ErrQueueFull) {
			timer := time.NewTimer(5 * time.Millisecond)
			select {
			case <-s.closed:
				timer.Stop()
				return host.ErrClosed
			case <-timer.C:
			}
			continue
		}
		if err != nil {
			return err
		}
		samples = samples[n:]
	}
}
func (s *Stream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.write != nil {
		close(s.closed)
		s.closeErr = s.close()
		s.write, s.close = nil, nil
	}
	return s.closeErr
}
