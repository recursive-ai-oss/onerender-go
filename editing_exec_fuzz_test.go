package onerender

import "testing"

// FuzzExecCommand plays arbitrary command names and values over a selection:
// nothing panics and the document stays serializable.
func FuzzExecCommand(f *testing.F) {
	f.Add("bold", "", 0, 3)
	f.Add("insertText", "x\u00a0 y", 2, 9)
	f.Add("undo", "", 0, 0)
	f.Add("nonsense", "v", 5, 1)
	f.Fuzz(func(t *testing.T, cmd, val string, a, b int) {
		p, e := execPage(t)
		tx := kid(p, kid(p, e, 0), 0)
		clamp := func(n int) int {
			if n < 0 {
				n = -n
			}
			return n % 14
		}
		p.SetSelection(TextPosition{tx, clamp(a)}, TextPosition{tx, clamp(b)})
		p.ExecCommand(cmd, val)
		p.QueryCommandState(cmd)
		p.QueryCommandEnabled(cmd)
		p.ExecCommand("undo", "")
		_ = execHTML(p, e)
	})
}
