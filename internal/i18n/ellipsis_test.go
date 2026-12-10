package i18n

import (
	"strings"
	"testing"
)

// statusEllipses are the messages that may end in "…": progress and
// state texts ("Downloading…"), never labels. A button, a menu item, a
// link, a select option or a settings row has no trailing ellipsis
// (user, 2026-11-14): add a status text here, not a label.
var statusEllipses = map[string]bool{
	"Checking…":                  true,
	"Cleaning up…":               true,
	"Downloading in %s…":         true,
	"Downloading…":               true,
	"Inserting…":                 true,
	"Listening…":                 true,
	"Loading the speech model…":  true,
	"Looking for apps…":          true,
	"Measuring…":                 true,
	"Preparing attachments…":     true,
	"Reading the address…":       true,
	"Reading the selection…":     true,
	"Recognising…":               true,
	"Recognizing…":               true,
	"Rewriting the selection…":   true,
	"Starting the microphone…":   true,
	"Starting…":                  true,
	"Testing…":                   true,
	"Thinking…":                  true,
	"Translating the selection…": true,
	"Translating…":               true,
	"Writing…":                   true,
}

// TestNoTrailingEllipsis: no message ends in "…" or "..." in any
// supported language unless it is a status text.
func TestNoTrailingEllipsis(t *testing.T) {
	keys, _ := sourceKeys(t)
	for k := range keys {
		if statusEllipses[k] {
			continue
		}
		if strings.HasSuffix(k, "…") || strings.HasSuffix(k, "...") {
			t.Errorf("%q ends in an ellipsis: a label has none (a status text goes in statusEllipses)", k)
		}
	}
	for _, tag := range Supported() {
		if tag == "en" {
			continue
		}
		m := readLocale(t, tag)
		for k, v := range m {
			if statusEllipses[k] {
				continue
			}
			if strings.HasSuffix(v, "…") || strings.HasSuffix(v, "...") {
				t.Errorf("%s: %q → %q ends in an ellipsis: a label has none (a status text goes in statusEllipses)", tag, k, v)
			}
		}
	}
}
