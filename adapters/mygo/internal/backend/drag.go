//go:build mygo_custom_backend && !js

package mygo

import (
	"errors"
	"fmt"
	"image"
	"net/url"
	"slices"
	"strings"

	"github.com/egoist/mygo/backend"
	"github.com/egoist/mygo/transfer"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

type dragState struct {
	formats, accepted []transfer.Format
	incoming          host.Drag
	done              func(transfer.Result)
	operations        transfer.Operation
	session           string
	sourceData        transfer.Data
	syntheticText     bool
}

func (w *window) SetDropFormats(formats []transfer.Format) {
	if w.closed {
		return
	}
	n, ok := w.a.session.Platform().(services.Drag)
	if !ok {
		if len(formats) > 0 {
			w.a.serviceError = backend.ErrUnsupported
		}
		return
	}
	if err := n.SetDropEnabled(len(formats) > 0); err != nil {
		w.a.serviceError = err
		return
	}
	w.dragState.formats = slices.Clone(formats)
}
func (w *window) StartDataDrag(req backend.DragRequest) {
	fail := func(err error) {
		if req.Done != nil {
			req.Done(transfer.Result{Canceled: true, Err: err})
		}
	}
	if w.closed || w.a.closed {
		fail(host.ErrClosed)
		return
	}
	if w.a.dragSource != nil {
		fail(fmt.Errorf("mygo: native drag is still active"))
		return
	}
	native, ok := w.a.session.Platform().(services.Drag)
	if !ok {
		fail(backend.ErrUnsupported)
		return
	}
	text, err := req.Data.Read(transfer.Text)
	if err != nil && !errors.Is(err, transfer.ErrFormat) {
		fail(err)
		return
	}
	files, err := req.Data.Files()
	if err != nil && !errors.Is(err, transfer.ErrFormat) {
		fail(err)
		return
	}
	data := services.DragData{WindowID: uint32(max(0, w.id)), Text: string(text), PointerID: w.a.pointerID}
	for _, file := range files {
		data.URIs = append(data.URIs, (&url.URL{Scheme: "file", Path: file}).String())
	}
	for index, item := range req.Data.Items() {
		formats := item.Formats()
		var uriList []byte
		for _, format := range formats {
			value, err := item.Read(format)
			if err != nil {
				fail(err)
				return
			}
			data.Entries = append(data.Entries, services.DragEntry{Type: string(format), Data: value, Item: uint32(index)})
			if format == transfer.URIList || (format == transfer.FileList && !slices.Contains(formats, transfer.URIList)) {
				uriList = value
			}
		}
		if uriList != nil {
			if !slices.Contains(formats, transfer.URIList) {
				data.Entries = append(data.Entries, services.DragEntry{Type: string(transfer.URIList), Data: uriList, Item: uint32(index)})
			}
			// Preserve the exact list in the record, with a native alias for the
			// common single-file/link item understood by other applications.
			urls, _ := transfer.New(transfer.NewItem(transfer.Bytes(transfer.URIList, uriList))).URLs()
			if len(urls) == 1 && !strings.ContainsAny(urls[0], "\x00\r\n") {
				u, err := url.Parse(urls[0])
				if err == nil && u.Scheme != "" {
					kind := "general.hyperlink"
					if len(services.LocalFilePaths(urls)) == 1 {
						kind = "general.file-uri"
					}
					if !slices.Contains(formats, transfer.Format(kind)) {
						data.Entries = append(data.Entries, services.DragEntry{Type: kind, Data: []byte(urls[0]), Item: uint32(index)})
					}
				}
			}
		}
	}
	if data.Text == "" && len(data.URIs) == 0 && len(data.Entries) == 0 {
		fail(backend.ErrUnsupported)
		return
	}
	if len(req.Preview) > 0 {
		if req.Width <= 0 || req.Height <= 0 || req.Width > 8192 || req.Height > 8192 || len(req.Preview) != req.Width*req.Height*4 {
			fail(fmt.Errorf("mygo: invalid drag preview"))
			return
		}
		data.PreviewRGBA = slices.Clone(req.Preview)
		for i := 0; i < len(data.PreviewRGBA); i += 4 {
			data.PreviewRGBA[i], data.PreviewRGBA[i+2] = data.PreviewRGBA[i+2], data.PreviewRGBA[i]
		}
		data.PreviewWidth, data.PreviewHeight = req.Width, req.Height
		data.PreviewHotX, data.PreviewHotY = float64(req.HotX), float64(req.HotY)
	}
	w.a.dragSource = w
	w.dragState.sourceData, w.dragState.syntheticText = req.Data, false
	w.dragState.done, w.dragState.operations, w.dragState.session = req.Done, req.Operations.Allowed(), req.Session
	if err := native.StartDrag(data); err != nil {
		w.a.dragSource = nil
		w.finishDrag(transfer.Result{Canceled: true, Err: err})
	}
}
func (w *window) finishDrag(result transfer.Result) {
	done := w.dragState.done
	w.dragState.done = nil
	if w.a.dragSource != w {
		w.dragState.sourceData = transfer.Data{}
		w.dragState.syntheticText = false
	}
	if done != nil {
		done(result)
	}
}
func (w *window) CancelDataDrag() {
	if w.a.dragSource == w {
		// Ability C cannot cancel the native gesture. Retain the source guard
		// until DragEnd, while retiring the application's callback immediately.
		w.dragState.session = ""
		w.finishDrag(transfer.Result{Canceled: true, Escaped: true})
	}
}
func (a *Adapter) dragEnded(d host.Drag) {
	w := a.dragSource
	if w == nil {
		return
	}
	a.dragSource = nil
	operation := transfer.Copy
	if d.Operation == 1 {
		operation = transfer.Move
	}
	canceled := d.Result != 0 || (d.Operation != 0 && d.Operation != 1) || w.dragState.operations&operation == 0
	if canceled {
		operation = transfer.None
	}
	surface := a.session.SurfaceFor(max(0, w.id))
	scale := surface.Scale
	if scale <= 0 {
		scale = 1
	}
	x, y := int(d.X+surface.OriginX/scale), int(d.Y+surface.OriginY/scale)
	var pointErr error
	if d.HasGlobalPoint {
		x, y = 0, 0
		space, err := a.displaySpace()
		if err != nil {
			pointErr = err
		} else {
			var ok bool
			x, y, ok = space.GlobalPointer(d.GlobalX, d.GlobalY)
			if !ok {
				pointErr = fmt.Errorf("mygo: drag display unavailable")
			}
		}
	}
	if pointErr != nil {
		a.serviceError = pointErr
	}
	w.finishDrag(transfer.Result{Operation: operation, Canceled: canceled,
		Point: image.Pt(x, y), Err: pointErr})
}
func (w *window) dragEvent(e host.Event) error {
	if len(w.dragState.formats) == 0 {
		return nil
	}
	if e.Kind == host.DragLeave {
		w.handler.SurfaceEvent(backend.SurfaceEvent{Kind: backend.DataDragLeave})
		if len(w.dragState.incoming.URIs) > 0 {
			w.handler.SurfaceEvent(backend.SurfaceEvent{Kind: backend.FileDragLeave})
		}
		w.dragState.incoming, w.dragState.accepted = host.Drag{}, nil
		return nil
	}
	if e.Kind == host.DragEnter || e.Kind == host.DragDrop {
		w.dragState.incoming = e.Drag
	}
	payload := w.dragState.incoming
	paths := services.LocalFilePaths(payload.URIs)
	grouped := map[uint32][]transfer.Representation{}
	seen := map[uint32]map[transfer.Format]bool{}
	var order []uint32
	hasText, hasURIs := false, false
	for _, entry := range payload.Entries {
		format := transfer.Format(entry.Type)
		if format == "" || strings.ContainsAny(entry.Type, "\x00\r\n") {
			continue
		}
		if seen[entry.Item] == nil {
			order = append(order, entry.Item)
			seen[entry.Item] = map[transfer.Format]bool{}
		}
		if seen[entry.Item][format] {
			continue
		}
		seen[entry.Item][format] = true
		grouped[entry.Item] = append(grouped[entry.Item], transfer.Bytes(format, entry.Data))
		hasText = hasText || format == transfer.Text
		hasURIs = hasURIs || format == transfer.URIList || format == transfer.FileList
	}
	var reps []transfer.Representation
	if !hasText && payload.Text != "" && (w.a.dragSource == nil || !w.a.dragSource.dragState.syntheticText) {
		reps = append(reps, transfer.Bytes(transfer.Text, []byte(payload.Text)))
	}
	if !hasURIs && len(paths) > 0 {
		var uris []string
		for _, path := range paths {
			uris = append(uris, (&url.URL{Scheme: "file", Path: path}).String())
		}
		b := []byte(strings.Join(uris, "\r\n"))
		reps = append(reps, transfer.Bytes(transfer.URIList, b), transfer.Bytes(transfer.FileList, b))
	}
	var items []transfer.Item
	if len(reps) > 0 {
		items = append(items, transfer.NewItem(reps...))
	}
	for _, id := range order {
		reps := grouped[id]
		item := transfer.NewItem(reps...)
		if seen[id][transfer.URIList] && !seen[id][transfer.FileList] {
			urls, _ := transfer.New(item).URLs()
			var local []string
			for _, path := range services.LocalFilePaths(urls) {
				local = append(local, (&url.URL{Scheme: "file", Path: path}).String())
			}
			if len(local) > 0 {
				reps = append(reps, transfer.Bytes(transfer.FileList, []byte(strings.Join(local, "\r\n"))))
				item = transfer.NewItem(reps...)
			}
		}
		items = append(items, item)
	}
	data := transfer.New(items...)
	if source := w.a.dragSource; source != nil && len(source.dragState.sourceData.Formats()) > 0 {
		// Preserve source item boundaries and lazy providers, adding any native
		// aliases (for example URIList for FileList) without duplicate formats.
		original := source.dragState.sourceData
		items := original.Items()
		var extra []transfer.Representation
		for _, format := range data.Formats() {
			if !slices.Contains(original.Formats(), format) {
				value, err := data.Read(format)
				if err != nil {
					return err
				}
				extra = append(extra, transfer.Bytes(format, value))
			}
		}
		if len(extra) > 0 {
			items = append(items, transfer.NewItem(extra...))
		}
		data = transfer.New(items...)
	}
	if files, err := data.Files(); err == nil {
		paths = files
	}
	offered := data.Formats()
	suggested := transfer.Copy
	if e.Drag.Operation == 1 {
		suggested = transfer.Move
	}
	query := &backend.DataDragEvent{Offer: transfer.Offer{Formats: offered, Operations: transfer.Copy | transfer.Move, Suggested: suggested}, HasFiles: len(paths) > 0}
	if source := w.a.dragSource; source != nil {
		query.Session = source.dragState.session
		query.Offer.Operations = source.dragState.operations
	}
	kind, fileKind := backend.DataDragOver, backend.FileDragOver
	if e.Kind == host.DragDrop {
		kind, fileKind = backend.DataDrop, backend.FileDrop
		formats := w.dragState.accepted
		if len(formats) == 0 {
			formats = w.dragState.formats
		}
		if len(offered) > 0 {
			var err error
			query.Data, err = data.Materialize(formats)
			if err != nil && !errors.Is(err, transfer.ErrFormat) {
				return err
			}
		}
	}
	ev := backend.SurfaceEvent{Kind: kind, X: e.Drag.X, Y: e.Drag.Y, Mods: w.mods, Drag: query, Files: paths}
	if _, matching := transfer.PreferredFormat(offered, w.dragState.formats...); matching {
		w.handler.SurfaceEvent(ev)
	}
	operation := query.Operation & query.Offer.Operations
	if operation != transfer.Copy && operation != transfer.Move {
		operation = transfer.None
	}
	if operation == transfer.None && len(paths) > 0 && (slices.Contains(w.dragState.formats, transfer.FileList) || slices.Contains(w.dragState.formats, transfer.URIList)) {
		ev.Kind, ev.Drag = fileKind, nil
		if w.handler.SurfaceEvent(ev) {
			operation = transfer.Copy
		}
	}
	w.dragState.accepted = slices.Clone(query.Formats)
	if e.Kind == host.DragDrop {
		w.dragState.incoming, w.dragState.accepted = host.Drag{}, nil
	}
	if operation != transfer.None && !w.closed {
		if native, ok := w.a.session.Platform().(services.Drag); ok {
			value := 0
			if operation == transfer.Move {
				value = 1
			}
			return native.SetDropOperation(value)
		}
	}
	return nil
}
