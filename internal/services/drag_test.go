package services

import "testing"

func TestDragFormatURIsAndNativeAliases(t *testing.T) {
	for _, test := range []struct{ mime, native string }{
		{"text/plain", "general.plain-text"}, {"text/html", "general.html"},
		{"text/uri-list", "text/uri-list"}, {"application/x-binary", "application/x-binary"},
	} {
		if NativeDragFormat(test.mime) != test.native || MIMEDragFormat(test.native) != test.mime {
			t.Fatal(test)
		}
	}
	for _, native := range []string{"general.file-uri", "general.hyperlink"} {
		if MIMEDragFormat(native) != "text/uri-list" {
			t.Fatal(native)
		}
	}
}
