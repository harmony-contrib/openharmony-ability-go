package services

import "testing"

func TestClipboardFileRecords(t *testing.T) {
	source := []Record{{{Format: "text/uri-list", Bytes: []byte("# files\r\nfile:///tmp/a%20b\r\nfile://bundle/data/c\r\n")}, {Format: "text/plain", Bytes: []byte("files")}}}
	got, err := ClipboardFileRecords(source)
	if err != nil || len(got) != 2 || len(got[0]) != 2 || string(got[0][0].Bytes) != "file:///tmp/a%20b" || string(got[1][0].Bytes) != "file://bundle/data/c" {
		t.Fatal(got, err)
	}
	if string(source[0][0].Bytes) != "# files\r\nfile:///tmp/a%20b\r\nfile://bundle/data/c\r\n" {
		t.Fatal("input changed")
	}
	for _, invalid := range []string{"", "# comment", "https://example.test/a", "file:///tmp/a\x00", "file:"} {
		if _, err := ClipboardFileRecords([]Record{{{Format: "text/uri-list", Bytes: []byte(invalid)}}}); err == nil {
			t.Fatalf("accepted %q", invalid)
		}
	}
}
