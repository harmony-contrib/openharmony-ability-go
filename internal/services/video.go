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

// VideoNativeFrame is one owned decoder-buffer lease. Release every value
// returned by Frame, including unchanged snapshots. CopyRGBA and UploadGL may
// be called until Release; methods serialize access. Retain gives a new lease.
// UploadGL requires a current GLES3 context and preserves its state.
type VideoNativeFrame interface {
	Retain() VideoNativeFrame
	Release()
	CopyRGBA(dst []byte) []byte
	UploadGL(texture uint32) bool
}

// VideoColorMetadata reads decoder color metadata without importing a texture
// or mapping pixels. It can be used before choosing a presentation surface.
type VideoColorMetadata interface {
	ColorInfo() (VideoColorInfo, error)
}
type VideoColorInfo struct {
	Transfer, Gamut int // Same values as VideoGLFrameInfo.
}

// VideoExtendedUploader preserves HDR luminance and wide colors in an existing
// RGBA16F/RGBA32F texture. Output is premultiplied extended sRGB (signed sRGB
// encoding); RGB 1 represents referenceWhiteNits (1..10000). HLG uses
// hlgPeakNits (400..10000) as its reference display peak, with zero reference
// black. Needs a current GLES3 context and preserves its state.
// It never silently tone maps or falls back to an 8-bit destination. This does
// not negotiate a display's color space or enable HDR presentation by itself.
type VideoExtendedUploader interface {
	UploadExtendedGL(texture uint32, referenceWhiteNits, hlgPeakNits float32) error
}

// VideoGLImporter optionally imports a decoder buffer as an external OES
// texture without a pixel copy or conversion pass. Hold the creating GL context
// current until the returned view is released, including on failed renders.
// Import leaves GL bindings intact; no Go pointer crosses the native boundary.
type VideoGLImporter interface {
	ImportGL() (VideoGLFrame, error)
}

type VideoGLFrame interface {
	Info() VideoGLFrameInfo
	// Release waits for queued GPU reads before returning the decoder buffer.
	// ErrSurfaceLost means the wrong context is current: restore it and retry.
	Release() error
}

type VideoGLFrameInfo struct {
	Texture, Target         uint32
	Width, Height           int
	Rotation, Flip          int // Clockwise quarter turns; source flip 0/1(horizontal)/2(vertical).
	Transfer                int // 0: SDR, 1: PQ, 2: HLG, 3: sRGB, 4: linear.
	Gamut                   int // 0: BT.709, 1: BT.2020, 2: Display P3.
	CropX, CropY            float32
	RangeOffset, RangeScale float32
}

// VideoFrame is an immutable premultiplied RGBA snapshot or an owned native lease.
// Sequence changes only when another decoded frame is published.
type VideoFrame struct {
	Width, Height int
	RGBA          []byte
	Native        VideoNativeFrame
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
