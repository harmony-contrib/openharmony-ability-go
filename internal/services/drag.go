package services

import (
	"net/url"
	"path/filepath"
	"strings"
)

// LocalFilePaths decodes file URLs and already-local absolute paths. Other
// schemes and remote authorities are not local files.
func LocalFilePaths(uris []string) []string {
	var paths []string
	for _, value := range uris {
		if strings.ContainsRune(value, 0) {
			continue
		}
		if filepath.IsAbs(value) {
			paths = append(paths, value)
			continue
		}
		u, err := url.Parse(value)
		if err == nil && u.Scheme == "file" && (u.Host == "" || u.Host == "localhost") && filepath.IsAbs(u.Path) && !strings.ContainsRune(u.Path, 0) {
			paths = append(paths, u.Path)
		}
	}
	return paths
}

// NativeDragFormat leaves URI lists as a lossless general entry. A typed UDMF
// file URI represents only one file; adapters can add it as an alias on the same
// item, instead of collapsing a list or treating a network URL as a local file.
func NativeDragFormat(mime string) string {
	if mime == "text/uri-list" {
		return mime
	}
	return NativeFormat(mime)
}

func MIMEDragFormat(native string) string {
	if native == "general.hyperlink" {
		return "text/uri-list"
	}
	return MIMEFormat(native)
}
