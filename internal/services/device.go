package services

// BatteryStatus describes the device battery state. Level is in [0, 1], or
// negative when unknown.
type BatteryStatus struct {
	Level    float64
	Charging bool
	LowPower bool
}

// ShareRequest describes content for the system share sheet.
type ShareRequest struct {
	Text, URL string
	Paths     []string
	X, Y      float64
}

// Device provides mobile/handheld device services (haptics, battery, system
// bars, orientations, system share).
type Device interface {
	PlayHaptic(kind string) error
	BatteryStatus() (BatteryStatus, error)
	SetSystemBars(windowID int, style string, hidden bool) error
	SetOrientations(mask uint32) error
	Share(req ShareRequest) error
}
