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
