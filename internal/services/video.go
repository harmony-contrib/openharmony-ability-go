package services

import "time"

type VideoSource struct {
	URL, Path string
	Data      []byte
}
type VideoState uint8

const (
	VideoLoading VideoState = iota
	VideoReady
	VideoBuffering
	VideoEnded
	VideoFailed
)

// VideoFrame is an immutable, tightly packed premultiplied RGBA snapshot.
// Sequence changes only when another decoded frame is published.
type VideoFrame struct {
	Width, Height int
	RGBA          []byte
	Sequence      uint64
}

// VideoPlayer methods are safe from any goroutine. State/Frame/Position read
// snapshots and never wait for native IPC or a graphics fence. SetWake may be
// called from a native worker: it should only request a frame, never block.
type VideoPlayer interface {
	SetWake(func())
	Frame() (VideoFrame, bool)
	State() (VideoState, error)
	Size() (int, int)
	Duration() time.Duration
	Position() time.Duration
	Play()
	Pause()
	Seek(time.Duration)
	SetLoop(bool)
	SetRate(float64)
	SetVolume(float64)
	SetMuted(bool)
	Close() error
}
type Video interface {
	OpenVideo(VideoSource) (VideoPlayer, error)
}
