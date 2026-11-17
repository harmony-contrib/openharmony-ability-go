//go:build openharmony && cgo

package cgo

/*
#include <stdlib.h>
#include "clipboard.h"
*/
import "C"
import (
	"fmt"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"net/url"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"
	"unsafe"
)

var clipboardWatch = struct {
	sync.Mutex
	values map[*Platform]func()
}{values: map[*Platform]func(){}}

func clipboardError(code C.int) error {
	if code == 0 {
		return nil
	}
	if code == -4 || code == 201 {
		return services.ErrDenied
	}
	return fmt.Errorf("ability clipboard: native error %d", int(code))
}
func (p *Platform) ReadClipboard(formats []string) ([]services.Record, error) {
	var code C.int
	c := C.og_clip_open(0, &code)
	if c == nil {
		return nil, clipboardError(code)
	}
	defer C.og_clip_close(c)
	var out []services.Record
	total := 0
	for i := 0; i < int(C.og_clip_records(c)); i++ {
		var record services.Record
		seen := map[string]bool{}
		n := int(C.og_clip_types(c, C.int(i)))
		if n < 0 {
			return nil, fmt.Errorf("ability clipboard: too many formats")
		}
		for j := 0; j < n; j++ {
			native := C.og_clip_type(c, C.int(i), C.int(j))
			if native == nil {
				continue
			}
			mime := services.MIMEFormat(C.GoString(native))
			if formats != nil && !slices.Contains(formats, mime) {
				continue
			}
			if seen[mime] {
				continue
			}
			var data *C.uchar
			var size C.uint
			if rc := C.og_clip_read(c, C.int(i), native, &data, &size); rc != 0 {
				C.free(unsafe.Pointer(data))
				return nil, clipboardError(rc)
			}
			if data == nil || uint64(size) > 64<<20 {
				C.free(unsafe.Pointer(data))
				return nil, fmt.Errorf("ability clipboard: invalid native data")
			}
			total += int(size)
			if total > 64<<20 {
				C.free(unsafe.Pointer(data))
				return nil, fmt.Errorf("ability clipboard: content exceeds limit")
			}
			bytes := C.GoBytes(unsafe.Pointer(data), C.int(size))
			C.free(unsafe.Pointer(data))
			if mime == "text/uri-list" {
				path, err := nativeFilePath(string(bytes))
				if err != nil {
					return nil, err
				}
				bytes = []byte((&url.URL{Scheme: "file", Path: path}).String())
			}
			record = append(record, services.Representation{Format: mime, Bytes: bytes})
			seen[mime] = true
		}
		if len(record) > 0 {
			out = append(out, record)
		}
	}
	return out, nil
}
func (p *Platform) WriteClipboard(records []services.Record) error {
	var err error
	records, err = services.ClipboardFileRecords(records)
	if err != nil {
		return err
	}
	if len(records) > 512 {
		return fmt.Errorf("ability clipboard: too many records")
	}
	var code C.int
	c := C.og_clip_open(1, &code)
	if c == nil {
		return clipboardError(code)
	}
	defer C.og_clip_close(c)
	total := 0
	for _, record := range records {
		if len(record) == 0 || len(record) > 512 {
			return fmt.Errorf("ability clipboard: invalid record")
		}
		if err := clipboardError(C.og_clip_add_record(c)); err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, v := range record {
			if v.Format == "text/uri-list" {
				uri, err := clipboardNativeFileURI(string(v.Bytes))
				if err != nil {
					return err
				}
				v.Bytes = []byte(uri)
			}
			native := services.NativeFormat(v.Format)
			total += len(v.Bytes)
			if native == "" || strings.ContainsRune(native, 0) || len(native) > 1024 || seen[native] || total > 64<<20 {
				return fmt.Errorf("ability clipboard: invalid representations")
			}
			seen[native] = true
			text := v.Format == "text/plain" || v.Format == "text/html"
			if text && (!utf8.Valid(v.Bytes) || slices.Contains(v.Bytes, byte(0))) {
				return fmt.Errorf("ability clipboard: text must be UTF-8 without NUL")
			}
			if !text && len(v.Bytes) == 0 {
				return fmt.Errorf("ability clipboard: native opaque data cannot be empty")
			}
			name := C.CString(native)
			data := C.CBytes(v.Bytes)
			rc := C.og_clip_add(c, name, (*C.uchar)(data), C.uint(len(v.Bytes)))
			C.free(unsafe.Pointer(name))
			C.free(data)
			if err := clipboardError(rc); err != nil {
				return err
			}
		}
	}
	return clipboardError(C.og_clip_commit(c))
}
func (p *Platform) ClipboardFormats() ([]string, error) {
	var code C.int
	c := C.og_clip_open(2, &code)
	if c == nil {
		return nil, clipboardError(code)
	}
	defer C.og_clip_close(c)
	n := int(C.og_clip_types(c, -1))
	if n < 0 {
		return nil, fmt.Errorf("ability clipboard: too many formats")
	}
	var formats []string
	for i := 0; i < n; i++ {
		name := C.og_clip_type(c, -1, C.int(i))
		if name != nil {
			mime := services.MIMEFormat(C.GoString(name))
			if !slices.Contains(formats, mime) {
				formats = append(formats, mime)
			}
		}
	}
	return formats, nil
}
func (p *Platform) WatchClipboard(notify func()) error {
	clipboardWatch.Lock()
	defer clipboardWatch.Unlock()
	_, active := clipboardWatch.values[p]
	if active == (notify != nil) {
		if active {
			clipboardWatch.values[p] = notify
		}
		return nil
	}
	if err := clipboardError(C.og_clip_watch(C.int(map[bool]int{true: 1, false: 0}[notify != nil]))); err != nil {
		return err
	}
	if notify == nil {
		delete(clipboardWatch.values, p)
	} else {
		clipboardWatch.values[p] = notify
	}
	return nil
}

//export GoAbilityClipboardChanged
func GoAbilityClipboardChanged() {
	if s := activeSession(); s != nil {
		_ = s.Post(func() {
			p, ok := s.Platform().(*Platform)
			if !ok {
				return
			}
			clipboardWatch.Lock()
			notify := clipboardWatch.values[p]
			clipboardWatch.Unlock()
			if notify != nil {
				notify()
			}
		})
	}
}
