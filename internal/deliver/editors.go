package deliver

import "strings"

// HidesText says whether an app is VS Code or one of its forks, whose
// editor (Monaco) keeps its text out of Accessibility while no screen
// reader is on: the focused element reads as empty before and after a
// paste (VS Code 1.149, issue #180). There a paste's check can only be
// wrong, and a second ⌘V puts the text in twice, so Insert does neither.
// Monaco elsewhere (a web page, another Electron app) is the helper's to
// notice, by the element's class (PasteChecker.hidesText).
//
// These editors also copy the whole line on an empty selection:
// session.AllowCopy starts from this list.
func HidesText(bundleID string) bool {
	id := strings.ToLower(strings.TrimSpace(bundleID))
	if id == cursorID || strings.Contains(id, "vscode") || strings.Contains(id, "vscodium") {
		return true
	}
	for _, p := range monacoPrefixes {
		if strings.HasPrefix(id, p) {
			return true
		}
	}
	return false
}

// cursorID is Cursor, by its whole id: ToDesktop builds many other apps
// under com.todesktop, chats and notes that the check reads well.
const cursorID = "com.todesktop.230313mzl4w4u92"

// monacoPrefixes are VS Code's own builds and its forks Windsurf
// (Exafunction), Trae, Qoder and Antigravity, in lower case.
var monacoPrefixes = []string{"com.visualstudio.code", "com.exafunction.", "com.trae.", "cn.trae.", "com.qoder.", "com.google.antigravity"}
