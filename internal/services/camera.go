package services

// CameraOptions configures an NDK camera capture session.
type CameraOptions struct {
	Front        bool
	TargetWidth  int
	TargetHeight int
}

// CameraNativeFrame is an owned camera preview buffer lease backed by
// OH_NativeImage / OH_NativeBuffer. Release every value returned by Frame().
type CameraNativeFrame interface {
	Retain() CameraNativeFrame
	Release()
	Size() (int, int)
	CopyRGBA(dst []byte) []byte
	ImportGL() (VideoGLFrame, error)
}

// CameraFrame is one camera preview frame snapshot or owned native lease.
type CameraFrame struct {
	Width, Height int
	RGBA          []byte
	Native        CameraNativeFrame
	Sequence      uint64
}

// CameraSession represents an active live camera preview and photo capture session.
type CameraSession interface {
	SetWake(func())
	Size() (int, int)
	Frame() (CameraFrame, bool)
	TakePhoto(outputPath string) error
	Close() error
}

// Camera opens native NDK camera sessions with external texture preview.
type Camera interface {
	OpenCamera(CameraOptions) (CameraSession, error)
}
