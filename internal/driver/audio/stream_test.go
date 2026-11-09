package audio

import (
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
)

func TestRetryAndSplitAtFrameBoundary(t *testing.T) {
	attempts, closes := 0, 0
	var got []float32
	s := New(2, 2, func(samples []float32) error {
		attempts++
		if attempts == 1 {
			return host.ErrQueueFull
		}
		if len(samples) > 4 || len(samples)%2 != 0 {
			t.Fatalf("invalid chunk: %v", samples)
		}
		got = append(got, samples...)
		return nil
	}, func() error { closes++; return nil })
	input := []float32{1, 2, 3, 4, 5, 6}
	if err := s.Write(input); err != nil {
		t.Fatal(err)
	}
	input[0] = 9
	if attempts != 3 || !reflect.DeepEqual(got, []float32{1, 2, 3, 4, 5, 6}) {
		t.Fatal(attempts, got)
	}
	if err := s.Write([]float32{1}); err == nil {
		t.Fatal("accepted partial frame")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	if closes != 1 {
		t.Fatal(closes)
	}
	if err := s.Write(nil); !errors.Is(err, host.ErrClosed) {
		t.Fatal(err)
	}
}
func TestCloseInterruptsFullQueueAndWaitingWriter(t *testing.T) {
	entered := make(chan struct{}, 1)
	closed, nativeClosed := 0, false
	s := New(2, 2, func([]float32) error {
		if nativeClosed {
			t.Error("write after native close")
		}
		select {
		case entered <- struct{}{}:
		default:
		}
		return host.ErrQueueFull
	}, func() error { nativeClosed = true; closed++; return nil })
	results := make(chan error, 2)
	go func() { results <- s.Write(make([]float32, 4)) }()
	<-entered
	go func() { results <- s.Write(make([]float32, 4)) }()
	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() { defer wg.Done(); _ = s.Close() }()
	}
	wg.Wait()
	for range 2 {
		select {
		case err := <-results:
			if !errors.Is(err, host.ErrClosed) {
				t.Fatal(err)
			}
		case <-time.After(time.Second):
			t.Fatal("blocked writer survived close")
		}
	}
	if closed != 1 {
		t.Fatal(closed)
	}
}
func TestNativeErrorsPropagate(t *testing.T) {
	failure := errors.New("device lost")
	s := New(1, 1, func([]float32) error { return failure }, func() error { return failure })
	if !errors.Is(s.Write([]float32{1}), failure) || !errors.Is(s.Close(), failure) || !errors.Is(s.Close(), failure) {
		t.Fatal("lost native error")
	}
}
