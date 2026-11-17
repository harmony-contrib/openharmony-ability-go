package services

type FileManager interface {
	TrashItem(path string) (string, error)
	FileIcon(path, extension string, sizePx int) ([]byte, error)
}

type WindowControls interface {
	SetWindowPrivacyMode(windowID int, enabled bool) error
	SetWindowShadow(windowID int, enabled bool, radius float64) error
	WindowTitleButtonRect(windowID int) (Bounds, error)
	SetWindowInputRegion(windowID int, rects []Bounds, reset bool) error
	SetWindowBlur(windowID int, radius float64) error
}

type LocaleRegionInfo struct {
	Locale            string
	PreferredLanguage string
	FirstWeekday      int
	HourCycle         int
}

type PackageMetadata struct {
	Identifier, Name, Version string
}

type NetworkStatusInfo struct {
	Online, Metered bool
}

type PowerStatusInfo struct {
	OnBattery, HasBattery bool
}

type NowPlayingSpec struct {
	Active                 bool
	Title, Artist, Album   string
	State                  string
	Artwork                []byte
	DurationMS, PositionMS int64
	Rate                   float64
	Commands               uint32
}

type SystemEventCallbacks struct {
	StateChanged func(kind string)
	MediaCommand func(command string, positionMS int64)
}

type SystemDetails interface {
	LocaleRegion() (LocaleRegionInfo, error)
	SetAppPreferredLanguage(tag string) (bool, error)
	PackageInfo() (PackageMetadata, error)
	NetworkStatus() (NetworkStatusInfo, error)
	PowerStatus() (PowerStatusInfo, error)
	RequestSuspendDelay(reason string) (int, error)
	CancelSuspendDelay(id int) error
	SetNowPlaying(NowPlayingSpec) error
	WatchSystemEvents(SystemEventCallbacks)
}
