// Package services defines optional platform capabilities consumed by adapters.
// It exposes owned domain values; native handles never cross this boundary.
package services

import "errors"

var ErrDenied = errors.New("ability: system service access denied")

type Representation struct {
	Format string
	Bytes  []byte
}
type Record []Representation
type Clipboard interface {
	ReadClipboard(formats []string) ([]Record, error)
	WriteClipboard([]Record) error
	ClipboardFormats() ([]string, error)
	WatchClipboard(func()) error
}

var formats = map[string]string{
	"text/plain": "general.plain-text", "text/html": "general.html", "text/uri-list": "general.file-uri",
	"image/png": "general.png", "image/jpeg": "general.jpeg", "image/gif": "general.gif", "image/webp": "general.webp",
	"image/bmp": "com.microsoft.bmp", "image/tiff": "general.tiff", "image/svg+xml": "general.svg",
}

func NativeFormat(mime string) string {
	if v, ok := formats[mime]; ok {
		return v
	}
	return mime
}
func MIMEFormat(native string) string {
	if native == "openharmony.pixel-map" || native == "pixelMap" {
		return "image/png"
	}
	for m, n := range formats {
		if n == native {
			return m
		}
	}
	return native
}
