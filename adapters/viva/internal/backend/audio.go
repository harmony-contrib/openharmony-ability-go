package viva

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"github.com/vivaui/viva/audio"
)

type pcmOutputDevice struct {
	stream services.AudioStream
	buf    []float32
}

func (d *pcmOutputDevice) Write(pcm []byte) error {
	if len(pcm) == 0 {
		return nil
	}
	if len(pcm)%2 != 0 {
		return fmt.Errorf("viva: odd PCM byte count %d", len(pcm))
	}
	n := len(pcm) / 2
	if cap(d.buf) < n {
		d.buf = make([]float32, n)
	}
	samples := d.buf[:n]
	for i := range n {
		s := int16(binary.LittleEndian.Uint16(pcm[i*2:]))
		samples[i] = float32(s) / 32768.0
	}
	return d.stream.Write(samples)
}

func (d *pcmOutputDevice) Close() {
	_ = d.stream.Close()
}

type pcmInputDevice struct {
	stream services.AudioInputStream
}

func (d *pcmInputDevice) Read(pcm []byte) (int, error) {
	return d.stream.Read(pcm)
}

func (d *pcmInputDevice) Stop() {
	d.stream.Stop()
}

func (d *pcmInputDevice) Close() {
	_ = d.stream.Close()
}

// InstallAudio wires Viva's audio.Open and audio.OpenInput to OpenHarmony's
// native OHAudio output and capture streams when exposed by the host platform.
func (a *Adapter) InstallAudio() {
	if a.audioRelease != nil {
		a.audioRelease()
		a.audioRelease = nil
	}
	var releaseOut, releaseIn func()
	if native, ok := a.session.Platform().(services.Audio); ok {
		releaseOut = audio.UseOutput(func(format audio.Format) (audio.OutputDevice, error) {
			stream, err := native.OpenAudioStream(format.SampleRate, format.Channels)
			if err != nil {
				if errors.Is(err, host.ErrUnsupported) {
					return nil, fmt.Errorf("%w: %v", audio.ErrUnsupported, err)
				}
				return nil, err
			}
			return &pcmOutputDevice{stream: stream}, nil
		})
	}
	if nativeIn, ok := a.session.Platform().(services.AudioInput); ok {
		releaseIn = audio.UseInput(func(format audio.Format) (audio.InputDevice, error) {
			stream, err := nativeIn.OpenAudioInput(format.SampleRate, format.Channels)
			if err != nil {
				if errors.Is(err, host.ErrUnsupported) {
					return nil, fmt.Errorf("%w: %v", audio.ErrInputUnsupported, err)
				}
				return nil, err
			}
			return &pcmInputDevice{stream: stream}, nil
		})
	}
	if releaseOut != nil || releaseIn != nil {
		a.audioRelease = func() {
			if releaseOut != nil {
				releaseOut()
			}
			if releaseIn != nil {
				releaseIn()
			}
		}
	}
}
