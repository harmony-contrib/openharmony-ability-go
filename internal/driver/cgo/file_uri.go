//go:build openharmony && cgo

package cgo

/*
#include <stdlib.h>
#include <oh_ability_file_uri.h>
*/
import "C"

import (
	"fmt"
	"net/url"
	"strings"
	"unsafe"
)

func nativeFileURI(value string, toPath bool) (string, error) {
	if len(value) > 1<<20 {
		return "", fmt.Errorf("ability: file URI exceeds limit")
	}
	input, err := cstring(value)
	if err != nil {
		return "", err
	}
	defer C.free(unsafe.Pointer(input))
	var output *C.char
	var status C.int
	if toPath {
		status = C.OHAbility_FileUri_ToPath(input, C.uint(len(value)), &output)
	} else {
		status = C.OHAbility_FileUri_FromPath(input, C.uint(len(value)), &output)
	}
	defer C.free(unsafe.Pointer(output))
	if status != 0 || output == nil {
		return "", fmt.Errorf("ability: file URI conversion failed (%d)", int(status))
	}
	return C.GoString(output), nil
}

// Incoming picker/UDMF URIs can name another bundle. The SDK resolves those
// paths; stripping the authority would incorrectly name our own sandbox.
func nativeFilePath(uri string) (string, error) {
	if strings.HasPrefix(uri, "/") {
		return uri, nil
	}
	return nativeFileURI(uri, true)
}

func clipboardNativeFileURI(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "file" {
		return "", fmt.Errorf("ability: invalid file URI")
	}
	if u.Host != "" && u.Host != "localhost" {
		return raw, nil
	}
	return nativeFileURI(u.Path, false)
}
