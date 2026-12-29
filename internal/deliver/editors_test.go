package deliver

import (
	"context"
	"strings"
	"testing"

	"github.com/hehehai/VoxtMini/internal/helper/proto"
)

func TestHidesText(t *testing.T) {
	for id, want := range map[string]bool{
		"com.microsoft.VSCode": true, "com.microsoft.VSCodeInsiders": true, "com.visualstudio.code.oss": true, "com.vscodium": true,
		"com.vscodium.VSCodiumInsiders": true, "com.example.MyVSCodeFork": true,
		"com.todesktop.230313mzl4w4u92": true, // Cursor
		"com.exafunction.windsurf":      true, "com.trae.app": true, "cn.trae.app": true, "com.qoder.app": true, "com.qoder.ide": true,
		"com.google.antigravity": true, " com.microsoft.vscode ": true,

		// Another app built with ToDesktop, and editors that are not Monaco.
		"com.todesktop.210203cqcj00tw1": false, "com.sublimetext.4": false, "dev.zed.Zed": false, "com.jetbrains.goland": false,
		"md.obsidian": false, "com.microsoft.VisualStudio": false, "com.tinyspeck.slackmacgap": false, "com.google.Chrome": false, "": false,
	} {
		if got := HidesText(id); got != want {
			t.Errorf("HidesText(%q) = %v", id, got)
		}
	}
}

// TestInsertHiddenText: in VS Code (issue #180) a paste is not checked and
// never sent twice, whether the session started there or the user went
// there since, for the card's Insert too; it counts as inserted, with the
// auto key where it belongs. Elsewhere the check stays, also after a
// session that started in VS Code.
func TestInsertHiddenText(t *testing.T) {
	code := proto.App{PID: 640, BundleID: "com.microsoft.VSCode", Name: "Code"}
	enter := []proto.KeyPress{{Key: 36}}
	for _, tc := range []struct {
		name    string
		req     Request
		focus   proto.App
		checked bool
		press   int
	}{
		{name: "started there", req: Request{Target: code}, focus: code, press: 1},
		{name: "moved there", req: Request{Target: slack}, focus: code},
		{name: "start app unknown", focus: code},
		{name: "the card's Insert", req: Request{Target: code, AnyEditable: true}, focus: code, press: 1},
		{name: "over a selection", req: Request{Target: code, Replace: true}, focus: code, press: 1},
		{name: "moved away", req: Request{Target: code}, focus: slack, checked: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			io := &fakeIO{focus: []proto.FocusResult{{PID: tc.focus.PID, App: &tc.focus, Role: "AXTextArea", Editable: true}},
				paste: proto.PasteResult{Posted: true, Restored: true}}
			tc.req.Text, tc.req.VerifyMS, tc.req.Press = "hi", DefaultVerifyMS, enter
			res := Insert(context.Background(), io, tc.req)
			if !res.Inserted || res.To.PID != tc.focus.PID || len(io.pasted) != 1 {
				t.Fatalf("result %+v, pasted %+v", res, io.pasted)
			}
			verify, retry := 0, 0
			if tc.checked {
				verify, retry = DefaultVerifyMS, DefaultRetryMS
			}
			if p := io.pasted[0]; p.VerifyMS != verify || p.RetryMS != retry || len(p.Press) != tc.press {
				t.Errorf("params %+v, want verify %d, retry %d, %d keys", p, verify, retry, tc.press)
			}
			if d := res.Diag(); !tc.checked && !strings.Contains(d, "⌘V posted, not checked") {
				t.Errorf("diag %q", d)
			}
		})
	}
}
