package win32

import (
	"testing"
	"time"
)

func TestEnumerateWindows(t *testing.T) {
	var tr windowTracker
	tr.refresh(GetWorkArea(), time.Nanosecond)
	t.Logf("found %d walkable windows", len(tr.list))
	for _, w := range tr.list {
		t.Logf("%x top=%d x=%d..%d", w.HWnd, w.Top, w.Left, w.Right)
		if w.Right-w.Left < 160 {
			t.Fatal("too small")
		}
	}
}
