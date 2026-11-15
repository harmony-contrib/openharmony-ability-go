package services

import _ "embed"

//go:embed webfocus.js
var webViewFocusFunction string

// WebViewTabIntoScript enters the first/last sequential focus target, including
// same-origin frames and open shadow roots. An inaccessible browsing context
// remains an opaque frame; JavaScript cannot inspect its internal tab order.
func WebViewTabIntoScript(back bool) string {
	if back {
		return webViewFocusFunction + "(true)"
	}
	return webViewFocusFunction + "(false)"
}
