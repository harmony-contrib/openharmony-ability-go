//go:build openharmony && cgo

package cgo

/*
#include "audio_input_bridge.h"
#include <oh_ability_error.h>
*/
import "C"

import (
	"fmt"
	"io"
	"sync"
	"unsafe"

	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

type audioInputStream struct {
	mu      sync.Mutex
	native  *C.OGAudioInput
	stopped bool
	closing bool
	wg      sync.WaitGroup
}

func (s *audioInputStream) Read(pcm []byte) (int, error) {
	if len(pcm) == 0 {
		return 0, nil
	}
	s.mu.Lock()
	if s.closing || s.stopped || s.native == nil {
		s.mu.Unlock()
		return 0, io.EOF
	}
	native := s.native
	s.wg.Add(1)
	s.mu.Unlock()
	defer s.wg.Done()

	var n C.size_t
	code := C.og_audio_input_read(native, (*C.uint8_t)(unsafe.Pointer(&pcm[0])), C.size_t(len(pcm)), &n)
	if code == C.OH_ABILITY_ERROR_CANCELLED {
		return 0, io.EOF
	}
	if code != C.OH_ABILITY_ERROR_OK {
		return int(n), pluginError(int(code), "read audio input")
	}
	return int(n), nil
}

func (s *audioInputStream) Stop() {
	s.mu.Lock()
	s.stopped = true
	native := s.native
	if native == nil || s.closing {
		s.mu.Unlock()
		return
	}
	s.wg.Add(1)
	s.mu.Unlock()
	defer s.wg.Done()

	C.og_audio_input_stop(native)
}

func (s *audioInputStream) Close() error {
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		return nil
	}
	s.stopped = true
	s.closing = true
	native := s.native
	s.mu.Unlock()

	if native != nil {
		C.og_audio_input_stop(native)
		s.wg.Wait()
		s.mu.Lock()
		s.native = nil
		s.mu.Unlock()
		C.og_audio_input_close(native)
	}
	return nil
}

func (*Platform) OpenAudioInput(sampleRate, channels int) (services.AudioInputStream, error) {
	if sampleRate < 8000 || sampleRate > 192000 || channels < 1 || channels > 2 {
		return nil, fmt.Errorf("ability: invalid audio input format")
	}
	var native *C.OGAudioInput
	if err := pluginError(int(C.og_audio_input_open(C.int32_t(sampleRate), C.int32_t(channels), &native)), "open audio input"); err != nil {
		return nil, err
	}
	return &audioInputStream{native: native}, nil
}

var _ services.AudioInput = (*Platform)(nil)
