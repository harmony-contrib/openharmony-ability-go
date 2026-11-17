//go:build mygo_custom_backend && !js

package mygo

import (
	"github.com/egoist/mygo/backend"
	"github.com/egoist/mygo/transfer"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
	"slices"
	"strings"
)

type clipboard struct {
	backend.Clipboard
	a        *Adapter
	native   services.Clipboard
	watching bool
	watchGen uint64
}

func (a *Adapter) Clipboard() backend.Clipboard {
	base := a.Base.Clipboard()
	if native, ok := a.session.Platform().(services.Clipboard); ok {
		return &clipboard{Clipboard: base, a: a, native: native}
	}
	return base
}
func (c *clipboard) WatchChanges(changed func()) (func(), error) {
	if c.watching {
		c.watching = false
		_ = c.native.WatchClipboard(nil)
	}
	if changed == nil {
		return func() {}, nil
	}
	c.watchGen++
	gen := c.watchGen
	c.watching = true
	if err := c.native.WatchClipboard(func() {
		if c.a == nil || c.a.session == nil {
			return
		}
		_ = c.a.session.Post(func() {
			if c.watching && c.watchGen == gen && !c.a.closed {
				changed()
			}
		})
	}); err != nil {
		c.watching = false
		return nil, err
	}
	return func() {
		if c.watching && c.watchGen == gen {
			c.watching = false
			_ = c.native.WatchClipboard(nil)
		}
	}, nil
}
func (c *clipboard) ReadData(formats []transfer.Format) (transfer.Data, error) {
	var names []string
	if formats != nil {
		names = make([]string, len(formats))
		for i, f := range formats {
			names[i] = string(f)
		}
	}
	records, err := c.native.ReadClipboard(names)
	if err != nil {
		return transfer.Data{}, err
	}
	var items []transfer.Item
	for _, r := range records {
		var reps []transfer.Representation
		for _, v := range r {
			reps = append(reps, transfer.Bytes(transfer.Format(v.Format), v.Bytes))
		}
		if len(reps) > 0 {
			items = append(items, transfer.NewItem(reps...))
		}
	}
	data := transfer.New(items...)
	if formats != nil && len(items) == 0 {
		return data, transfer.ErrFormat
	}
	return data, nil
}
func (c *clipboard) WriteData(data transfer.Data, concealed bool, released func()) error {
	if concealed {
		return backend.ErrUnsupported
	}
	owned, err := data.Snapshot().Materialize(nil)
	if err != nil {
		return err
	}
	var records []services.Record
	for _, item := range owned.Items() {
		var r services.Record
		for _, f := range item.Formats() {
			bytes, err := item.Read(f)
			if err != nil {
				return err
			}
			r = append(r, services.Representation{Format: string(f), Bytes: bytes})
		}
		records = append(records, r)
	}
	if err := c.native.WriteClipboard(records); err != nil {
		return err
	}
	// SetData eagerly owns its native snapshot; no Go provider survives the call.
	if released != nil {
		released()
	}
	return nil
}
func (c *clipboard) Formats() []transfer.Format {
	values, err := c.native.ClipboardFormats()
	if err != nil {
		return nil
	}
	out := make([]transfer.Format, len(values))
	for i, v := range values {
		out[i] = transfer.Format(v)
	}
	return out
}
func (c *clipboard) Flush() error     { return nil }
func (c *clipboard) Close()           { _ = c.native.WatchClipboard(nil) }
func (c *clipboard) ReadText() string { v, _ := services.ClipboardText(c.native); return v }
func (c *clipboard) WriteText(s string) {
	_ = c.native.WriteClipboard([]services.Record{{{Format: "text/plain", Bytes: []byte(s)}}})
}
func (c *clipboard) ReadHTML() string {
	records, _ := c.native.ReadClipboard([]string{"text/html"})
	var out []string
	for _, r := range records {
		for _, v := range r {
			if v.Format == "text/html" {
				out = append(out, string(v.Bytes))
			}
		}
	}
	return strings.Join(out, "\n")
}
func (c *clipboard) WriteHTML(s string) {
	_ = c.native.WriteClipboard([]services.Record{{{Format: "text/html", Bytes: []byte(s)}}})
}
func (c *clipboard) ReadImage() []byte { v, _ := services.ClipboardImage(c.native); return v }
func (c *clipboard) WriteImage(png []byte) error {
	return c.native.WriteClipboard([]services.Record{{{Format: "image/png", Bytes: slices.Clone(png)}}})
}
func (c *clipboard) Clear()                     { _ = c.native.WriteClipboard(nil) }
func (c *clipboard) AvailableFormats() []string { v, _ := c.native.ClipboardFormats(); return v }
