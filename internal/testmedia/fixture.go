// Package testmedia contains synthetic media shared by validation and demos.
package testmedia

import _ "embed"

// Video is a two-second red/blue H.264 clip. Treat these bytes as immutable.
//
//go:embed video.mp4
var Video []byte
