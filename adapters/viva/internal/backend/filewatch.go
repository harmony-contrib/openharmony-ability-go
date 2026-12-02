package viva

import (
	"encoding/binary"
	"strings"

	"github.com/vivaui/viva/host/filewatch"
)

const (
	inotifyEventHeaderSize = 16
	inotifyMaskCreate      = 0x00000100
	inotifyMaskMovedTo     = 0x00000080
	inotifyMaskDeleteSelf  = 0x00000400
	inotifyMaskMoveSelf    = 0x00000800
	inotifyMaskUnmount     = 0x00002000
	inotifyMaskQOverflow   = 0x00004000
	inotifyMaskIgnored     = 0x00008000
	inotifyMaskIsDir       = 0x40000000
)

// platformFileWatchOpener is populated on OpenHarmony/Linux with the native
// inotify implementation.
var platformFileWatchOpener filewatch.Opener

func fileWatchSkipped(skip func(string) bool, rel string) bool {
	if skip == nil {
		return false
	}
	for rel != "" {
		part, rest, _ := strings.Cut(rel, "/")
		if skip(part) {
			return true
		}
		rel = rest
	}
	return false
}

// parseInotifyBuffer decodes Linux/OpenHarmony inotify_event records and
// dispatches change notifications into sink. It is pure Go so unit tests on
// any OS can exercise the exact wire decoding and directory tracking rules.
func parseInotifyBuffer(buf []byte, tree bool, skip func(string) bool, wds map[int32]string, sink filewatch.Sink, onSubDir func(rel string)) {
	for len(buf) >= inotifyEventHeaderSize {
		wd := int32(binary.NativeEndian.Uint32(buf[0:4]))
		mask := binary.NativeEndian.Uint32(buf[4:8])
		length := int(binary.NativeEndian.Uint32(buf[12:16]))
		end := inotifyEventHeaderSize + length
		if end > len(buf) {
			sink.Resync()
			return
		}
		dir, known := wds[wd]
		switch {
		case mask&inotifyMaskQOverflow != 0:
			sink.Resync()
		case mask&inotifyMaskIgnored != 0:
			if known && dir == "" {
				sink.Resync()
			}
			delete(wds, wd)
		case !known:
		case mask&(inotifyMaskDeleteSelf|inotifyMaskMoveSelf|inotifyMaskUnmount) != 0:
			if dir == "" {
				sink.Resync()
			}
		case length > 0:
			name := buf[inotifyEventHeaderSize:end]
			for i, c := range name {
				if c == 0 {
					name = name[:i]
					break
				}
			}
			if len(name) > 0 {
				rel := string(name)
				if dir != "" {
					rel = dir + "/" + rel
				}
				if tree {
					if mask&inotifyMaskIsDir != 0 && mask&(inotifyMaskCreate|inotifyMaskMovedTo) != 0 && !fileWatchSkipped(skip, rel) && onSubDir != nil {
						onSubDir(rel)
					}
					sink.Post(rel)
				} else if dir == "" {
					sink.Post(rel)
				}
			}
		}
		buf = buf[end:]
	}
}

// InstallFileWatch wires Viva's host/filewatch opener to the native inotify
// backend on OpenHarmony/Linux so app.WatchDirectory and app.WatchTree deliver
// kernel file change events without polling.
func (a *Adapter) InstallFileWatch() {
	a.installFileWatchWith(platformFileWatchOpener)
}

func (a *Adapter) installFileWatchWith(opener filewatch.Opener) {
	if a.fileWatchRelease != nil {
		a.fileWatchRelease()
		a.fileWatchRelease = nil
	}
	if opener == nil {
		return
	}
	a.fileWatchRelease = filewatch.UseOpener(opener)
}
