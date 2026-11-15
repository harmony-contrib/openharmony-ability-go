package services

// DisplayColorInfo is an owned snapshot for one display. Missing metadata is
// distinct from a known empty capability list. Native values are retained,
// including future values this host does not interpret. Codes use the public
// native display manager's DM_ColorSpace / DM_HDRFormat mapping. Color codes
// are NOT ArkTS ColorSpace or the native-buffer enum: native BT2020_PQ = 3,
// DISPLAY_P3 = 9, SRGB = 10. A capable display does not imply that an EGL
// surface or renderer has negotiated a compatible color output.
type DisplayColorInfo struct {
	ColorSpacesKnown, HDRFormatsKnown bool
	ColorSpaces, HDRFormats           []uint32
}

// DisplayColor queries an exact display without creating a window or GL context.
// Query again after a DisplaysChanged notification; disconnected displays fail.
type DisplayColor interface {
	DisplayColor(displayID int64) (DisplayColorInfo, error)
}
