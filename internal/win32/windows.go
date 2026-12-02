package win32

import (
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Walkable application windows: lets the figure stand and stroll on the top edge
// of ordinary (non-maximized, non-minimized) app windows, like it does on the taskbar.

var (
	dwmapi                       = windows.NewLazySystemDLL("dwmapi.dll")
	procDwmGetWindowAttribute    = dwmapi.NewProc("DwmGetWindowAttribute")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procIsIconic                 = user32.NewProc("IsIconic")
	procIsZoomed                 = user32.NewProc("IsZoomed")
	procGetClassNameW            = user32.NewProc("GetClassNameW")
	procGetWindowLongW           = user32.NewProc("GetWindowLongW")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	enumWindowsCb                = syscall.NewCallback(enumWindowsProc)
	currentPID                   = uint32(windows.GetCurrentProcessId())
	collecting                   *windowTracker
)

const (
	dwmwaExtendedFrameBounds = 9
	dwmwaCloaked             = 14
	gwlExStyle               = -20
	wsExToolWindow           = 0x00000080
	wsExNoActivate           = 0x08000000
)

// SurfaceWindow is one candidate platform, listed in z-order (front to back).
type SurfaceWindow struct {
	HWnd                     uintptr
	Left, Top, Right, Bottom int32
}

type windowTracker struct {
	list     []SurfaceWindow
	lastScan time.Time
	wa       RECT
}

func (t *windowTracker) refresh(wa RECT, minAge time.Duration) {
	if time.Since(t.lastScan) < minAge {
		return
	}
	t.lastScan = time.Now()
	t.wa = wa
	t.list = t.list[:0]
	collecting = t
	_, _, _ = procEnumWindows.Call(enumWindowsCb, 0)
	collecting = nil
}

func enumWindowsProc(hwnd uintptr, _ uintptr) uintptr {
	t := collecting
	if t == nil {
		return 0
	}
	if v, _, _ := procIsWindowVisible.Call(hwnd); v == 0 {
		return 1
	}
	var cloaked uint32
	_, _, _ = procDwmGetWindowAttribute.Call(hwnd, dwmwaCloaked, uintptr(unsafe.Pointer(&cloaked)), 4)
	if cloaked != 0 {
		return 1
	}
	if v, _, _ := procIsIconic.Call(hwnd); v != 0 {
		return 1
	}
	var pid uint32
	_, _, _ = procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == currentPID {
		return 1
	}
	ex, _, _ := procGetWindowLongW.Call(hwnd, uintptr(^uintptr(19))) // GWL_EXSTYLE (-20)
	if uint32(ex)&(wsExToolWindow|wsExNoActivate) != 0 {
		return 1
	}
	var cls [64]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&cls[0])), 64)
	switch syscall.UTF16ToString(cls[:n]) {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd", "Windows.UI.Core.CoreWindow":
		return 1
	}

	var rc RECT
	r, _, _ := procDwmGetWindowAttribute.Call(hwnd, dwmwaExtendedFrameBounds, uintptr(unsafe.Pointer(&rc)), unsafe.Sizeof(rc))
	if r != 0 {
		_, _, _ = procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	}
	w, h := rc.Right-rc.Left, rc.Bottom-rc.Top
	if w < 160 || h < 80 {
		return 1
	}
	// Skip maximized / borderless-fullscreen windows: nothing to stand "on top" of.
	if z, _, _ := procIsZoomed.Call(hwnd); z != 0 {
		return 1
	}
	wa := t.wa
	if rc.Left <= wa.Left && rc.Right >= wa.Right && rc.Top <= wa.Top+2 {
		return 1
	}
	t.list = append(t.list, SurfaceWindow{HWnd: hwnd, Left: rc.Left, Top: rc.Top, Right: rc.Right, Bottom: rc.Bottom})
	return 1
}

// visibleAt reports whether the window's top edge at x is not covered by a window above it in z-order.
func (t *windowTracker) visibleAt(idx int, x int32) bool {
	top := t.list[idx].Top + 2
	for j := 0; j < idx; j++ {
		o := t.list[j]
		if x >= o.Left && x < o.Right && top >= o.Top && top < o.Bottom {
			return false
		}
	}
	return true
}

// find returns the window with the given handle if it can still be stood on at footX.
func (t *windowTracker) find(hwnd uintptr, footX int32) (SurfaceWindow, bool) {
	for i, w := range t.list {
		if w.HWnd == hwnd {
			if footX >= w.Left && footX <= w.Right && t.visibleAt(i, footX) {
				return w, true
			}
			return SurfaceWindow{}, false
		}
	}
	return SurfaceWindow{}, false
}

// nearestBelow finds the highest window top at or below feetY (within `tol` px above) under footX.
func (t *windowTracker) nearestBelow(footX, feetY, tol int32, groundFeetY int32) (SurfaceWindow, bool) {
	best := -1
	for i, w := range t.list {
		if footX < w.Left+8 || footX > w.Right-8 {
			continue
		}
		if w.Top < feetY-tol || w.Top >= groundFeetY-2 {
			continue
		}
		if !t.visibleAt(i, footX) {
			continue
		}
		if best < 0 || w.Top < t.list[best].Top {
			best = i
		}
	}
	if best < 0 {
		return SurfaceWindow{}, false
	}
	return t.list[best], true
}
