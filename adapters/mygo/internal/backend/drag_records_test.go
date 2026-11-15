//go:build mygo_custom_backend && !js

package mygo

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/egoist/mygo/backend"
	"github.com/egoist/mygo/transfer"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
)

func TestExternalDragKeepsTextFileAndAlternateFormatsTogether(t *testing.T) {
	a, w, _, h := capabilityWindow(t)
	w.SetDropFormats([]transfer.Format{transfer.Text, transfer.HTML, transfer.URIList, transfer.FileList})
	var got transfer.Data
	h.onSurface = func(e backend.SurfaceEvent) bool {
		if e.Drag != nil {
			e.Drag.Operation = transfer.Copy
			e.Drag.Formats = []transfer.Format{transfer.Text, transfer.HTML, transfer.URIList, transfer.FileList}
			if e.Kind == backend.DataDrop {
				got = e.Drag.Data
				if !e.Drag.HasFiles || !reflect.DeepEqual(e.Files, []string{"/tmp/one", "/tmp/two"}) {
					t.Fatal(e.Files, e.Drag.HasFiles)
				}
			}
		}
		return true
	}
	payload := host.Drag{Text: "first\nsecond", URIs: []string{"file:///tmp/one", "file:///tmp/two"}, Entries: []host.DragEntry{
		{Type: "text/plain", Data: []byte("first"), Item: 3},
		{Type: "text/html", Data: []byte("<b>first</b>"), Item: 3},
		{Type: "text/uri-list", Data: []byte("file:///tmp/one"), Item: 3},
		{Type: "text/plain", Data: []byte("second"), Item: 9},
		{Type: "text/uri-list", Data: []byte("file:///tmp/two"), Item: 9},
		// Duplicate native aliases must not panic or become a third item.
		{Type: "text/uri-list", Data: []byte("file:///tmp/two"), Item: 9},
	}}
	for _, kind := range []host.EventKind{host.DragEnter, host.DragDrop} {
		if err := a.Event(a.session, host.Event{Kind: kind, WindowID: w.id, Drag: payload}); err != nil {
			t.Fatal(err)
		}
	}
	items := got.Items()
	if len(items) != 2 {
		t.Fatal("legacy summary duplicated grouped data", len(items))
	}
	for i, want := range []string{"first", "second"} {
		text, err := items[i].Read(transfer.Text)
		if err != nil || string(text) != want {
			t.Fatal(i, string(text), err)
		}
	}
	if b, err := items[0].Read(transfer.HTML); err != nil || string(b) != "<b>first</b>" {
		t.Fatal(string(b), err)
	}
}

func TestOutgoingDragPreservesLargeFileSet(t *testing.T) {
	_, w, p, _ := capabilityWindow(t)
	paths := make([]string, 1024)
	for i := range paths {
		paths[i] = fmt.Sprintf("/tmp/file-%d", i)
	}
	data, err := transfer.FileData(paths...)
	if err != nil {
		t.Fatal(err)
	}
	w.StartDataDrag(backend.DragRequest{Data: data, Operations: transfer.Copy})
	if len(p.Drag.Entries) != 3072 || len(p.Drag.URIs) != 1024 {
		t.Fatal(len(p.Drag.Entries), len(p.Drag.URIs))
	}
	for _, e := range p.Drag.Entries {
		if e.Item >= 1024 {
			t.Fatal(e)
		}
	}
}

func TestOutgoingDragKeepsNativeRecordGroupsAndURLLists(t *testing.T) {
	_, w, p, _ := capabilityWindow(t)
	data := transfer.New(
		transfer.NewItem(transfer.Bytes(transfer.Text, []byte("first")), transfer.Bytes(transfer.FileList, []byte("file:///tmp/one"))),
		transfer.NewItem(transfer.Bytes(transfer.Text, []byte("second")), transfer.Bytes(transfer.URIList, []byte("https://example.test/path"))),
		transfer.NewItem(transfer.Bytes(transfer.URIList, []byte("# comment\r\nhttps://one.test\r\nhttps://two.test"))),
	)
	w.StartDataDrag(backend.DragRequest{Data: data, Operations: transfer.Copy})
	groups := map[uint32]map[string]string{}
	for _, e := range p.Drag.Entries {
		if groups[e.Item] == nil {
			groups[e.Item] = map[string]string{}
		}
		if _, exists := groups[e.Item][e.Type]; exists {
			t.Fatal("duplicate representation", e)
		}
		groups[e.Item][e.Type] = string(e.Data)
	}
	if len(groups) != 3 || groups[0]["text/plain"] != "first" || groups[0]["general.file-uri"] != "file:///tmp/one" || groups[0]["text/uri-list"] != "file:///tmp/one" || groups[1]["text/plain"] != "second" || groups[1]["general.hyperlink"] != "https://example.test/path" || groups[2]["text/uri-list"] != "# comment\r\nhttps://one.test\r\nhttps://two.test" {
		t.Fatal(groups)
	}
}
