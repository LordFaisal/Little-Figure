package win32

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"github.com/LordFaisal/Little-Figure/internal/config"
	"github.com/LordFaisal/Little-Figure/internal/render"
	"github.com/LordFaisal/Little-Figure/internal/state"
)

const (
	timerTickID = 1

	// Context / System Tray Menu Command IDs
	cmdSkinHuman       = 1010
	cmdSkinFox         = 1011
	cmdSkinCat         = 1012
	cmdSkinSlime       = 1013
	cmdMoveTaskbar     = 1020
	cmdMoveFreeRoam    = 1021
	cmdMovePinned      = 1022
	cmdLayerOverlay    = 1030
	cmdLayerDeskAlert  = 1031
	cmdLayerDeskOnly   = 1032
	cmdAgentAuto       = 1040
	cmdAgentAGY        = 1041
	cmdAgentClaude     = 1042
	cmdAgentGemini     = 1043
	cmdAgentCodex      = 1044
	cmdScaleSmall      = 1050
	cmdScaleMedium     = 1051
	cmdScaleLarge      = 1052
	cmdMuteIdle        = 1060
	cmdWindowSurf      = 1061
	cmdInstallHooks    = 1070
	cmdDemoThinking    = 1080
	cmdDemoWorking     = 1081
	cmdDemoNeedsAction = 1082
	cmdDemoDone        = 1083
	cmdDemoError       = 1084
	cmdQuit            = 1099
)

type App struct {
	cfg            *config.Config
	store          *state.Store
	onInstallHooks func() string

	hwnd       uintptr
	memDC      uintptr
	dibBitmap  uintptr
	oldBitmap  uintptr
	dibBytes   []byte
	canvas     *image.RGBA
	winW, winH int

	// Desktop coordinates & physics
	posX, posY float64
	velX, velY float64
	isWalking  bool
	facingLeft bool
	walkTimer  float64
	walkPhase  float64
	petTimer   float64
	startTime  time.Time
	lastFrame  time.Time
	lastStatus state.AgentStatus
	timerMs    uint32

	// Drag & mouse interaction
	isDragging  bool
	dragMoved   bool
	dragOffsetX int
	dragOffsetY int
	hoverChoice int
	cursorHand  uintptr
	cursorArrow uintptr
	useHand     bool

	particles   *render.ParticleSystem
	hits        render.HitMap
	loggedFirst bool

	// Window-top surfaces
	winTracker windowTracker
	standOn    uintptr
	pillSide   int
}

var globalApp *App
var mainWndProcPtr = syscall.NewCallback(mainWndProc)

func NewApp(cfg *config.Config, store *state.Store, onInstallHooks func() string) *App {
	app := &App{
		cfg:            cfg,
		store:          store,
		onInstallHooks: onInstallHooks,
		startTime:      time.Now(),
		lastFrame:      time.Now(),
		particles:      render.NewParticleSystem(),
		hoverChoice:    -1,
	}
	store.SetOnChange(func(_ state.Snapshot) {
		if app.hwnd != 0 {
			_, _, _ = procPostMessageW.Call(app.hwnd, WM_STATE_WAKEUP, 0, 0)
		}
	})
	return app
}

func (a *App) Run() error {
	// CRITICAL: Win32 windows and GetMessageW queues are strictly thread-affine!
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	EnablePerMonitorDPI()
	globalApp = a

	hInst, _, _ := procGetModuleHandleW.Call(0)
	a.cursorArrow, _, _ = procLoadCursorW.Call(0, IDC_ARROW)
	a.cursorHand, _, _ = procLoadCursorW.Call(0, IDC_HAND)
	hIcon, _, _ := procLoadIconW.Call(0, IDI_APPLICATION)

	clsName := utf16Ptr("LittleFigureDesktopCompanion")
	wc := WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(WNDCLASSEXW{})),
		LpfnWndProc:   mainWndProcPtr,
		HInstance:     hInst,
		HIcon:         hIcon,
		HCursor:       a.cursorArrow,
		LpszClassName: clsName,
		HIconSm:       hIcon,
	}
	if atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		return err
	}

	snapCfg := a.cfg.Snapshot()
	a.winW, a.winH = render.WindowSize(snapCfg.Scale)

	wa := GetWorkArea()
	if snapCfg.HasPosition {
		a.posX = float64(snapCfg.SavedX)
		a.posY = float64(snapCfg.SavedY)
	} else {
		// Default cozy starting spot: bottom-right above taskbar!
		a.posX = float64(wa.Right) - float64(a.winW) - 48
		a.posY = float64(wa.Bottom) - float64(a.winH) + float64(18*snapCfg.Scale)
	}
	a.clampToScreen(wa, snapCfg)

	exStyle := uintptr(WS_EX_LAYERED | WS_EX_TOOLWINDOW)
	if snapCfg.Layer == config.LayerSmartOverlay {
		exStyle |= WS_EX_TOPMOST
	}

	hwnd, _, err := procCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(clsName)),
		uintptr(unsafe.Pointer(utf16Ptr("Little Figure"))),
		WS_POPUP,
		uintptr(int32(math.Round(a.posX))), uintptr(int32(math.Round(a.posY))),
		uintptr(a.winW), uintptr(a.winH),
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		writeDiag(fmt.Sprintf("CreateWindowExW failed: %v", err))
		return err
	}
	a.hwnd = hwnd

	if err := a.recreateSurface(a.winW, a.winH); err != nil {
		writeDiag(fmt.Sprintf("recreateSurface failed: %v", err))
		return err
	}

	a.addTrayIcon(hIcon)
	defer a.removeTrayIcon()

	a.stepAndPresent()
	_, _, _ = procShowWindow.Call(a.hwnd, SW_SHOWNOACTIVATE)
	a.applyZOrder(snapCfg.Layer, state.StatusIdle)
	a.setFrameInterval(33) // Smooth 30 FPS while greeting!

	var msg MSG
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}

	a.cleanupSurface()
	return nil
}

func (a *App) setFrameInterval(ms uint32) {
	if a.timerMs == ms {
		return
	}
	a.timerMs = ms
	_, _, _ = procSetTimer.Call(a.hwnd, timerTickID, uintptr(ms), 0)
}

func (a *App) recreateSurface(w, h int) error {
	a.cleanupSurface()
	a.winW = w
	a.winH = h
	a.canvas = image.NewRGBA(image.Rect(0, 0, w, h))

	screenDC, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, screenDC)

	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	a.memDC = memDC

	bmi := BITMAPINFO{
		BmiHeader: BITMAPINFOHEADER{
			BiSize:        uint32(unsafe.Sizeof(BITMAPINFOHEADER{})),
			BiWidth:       int32(w),
			BiHeight:      -int32(h), // Negative = top-down DIBSection!
			BiPlanes:      1,
			BiBitCount:    32,
			BiCompression: 0,
			BiSizeImage:   uint32(w * h * 4),
		},
	}
	var bitsPtr unsafe.Pointer
	hBmp, _, err := procCreateDIBSection.Call(
		memDC,
		uintptr(unsafe.Pointer(&bmi)),
		0,
		uintptr(unsafe.Pointer(&bitsPtr)),
		0, 0,
	)
	if hBmp == 0 || bitsPtr == nil {
		return err
	}
	a.dibBitmap = hBmp
	a.oldBitmap, _, _ = procSelectObject.Call(memDC, hBmp)
	a.dibBytes = unsafe.Slice((*byte)(bitsPtr), w*h*4)
	return nil
}

func (a *App) cleanupSurface() {
	if a.memDC != 0 {
		if a.oldBitmap != 0 {
			_, _, _ = procSelectObject.Call(a.memDC, a.oldBitmap)
			a.oldBitmap = 0
		}
		if a.dibBitmap != 0 {
			_, _, _ = procDeleteObject.Call(a.dibBitmap)
			a.dibBitmap = 0
		}
		_, _, _ = procDeleteDC.Call(a.memDC)
		a.memDC = 0
	}
	a.dibBytes = nil
}

func (a *App) applyZOrder(layer config.LayerMode, status state.AgentStatus) {
	if a.hwnd == 0 {
		return
	}
	flags := uintptr(SWP_NOMOVE | SWP_NOSIZE | SWP_NOACTIVATE)
	switch layer {
	case config.LayerDesktopOnly:
		_, _, _ = procSetWindowPos.Call(a.hwnd, HWND_BOTTOM, 0, 0, 0, 0, flags)
	case config.LayerDesktopAlert:
		if status == state.StatusNeedsAction || status == state.StatusWorking || status == state.StatusThinking || status == state.StatusDone || status == state.StatusError {
			if !IsForegroundFullscreen() {
				_, _, _ = procSetWindowPos.Call(a.hwnd, HWND_TOPMOST, 0, 0, 0, 0, flags)
			}
		} else {
			_, _, _ = procSetWindowPos.Call(a.hwnd, HWND_BOTTOM, 0, 0, 0, 0, flags)
		}
	default: // LayerSmartOverlay
		if IsForegroundFullscreen() {
			_, _, _ = procSetWindowPos.Call(a.hwnd, HWND_NOTOPMOST, 0, 0, 0, 0, flags)
		} else {
			_, _, _ = procSetWindowPos.Call(a.hwnd, HWND_TOPMOST, 0, 0, 0, 0, flags)
		}
	}
}

func (a *App) groundTopY(wa RECT, scale float64) float64 {
	// Feet in scene.go sit at (winH - 22*scale), so placing window top at wa.Bottom - winH + 20*scale
	// rests the figure's feet cleanly right along the top edge of the taskbar!
	return float64(wa.Bottom) - float64(a.winH) + 20.0*scale
}

func (a *App) clampToScreen(wa RECT, cfg config.Snapshot) {
	minX := float64(wa.Left) - 16
	maxX := float64(wa.Right) - float64(a.winW) + 16
	if a.posX < minX {
		a.posX = minX
	}
	if a.posX > maxX {
		a.posX = maxX
	}

	minY := float64(wa.Top)
	maxY := a.groundTopY(wa, cfg.Scale)
	if cfg.Movement == config.MoveTaskbar {
		if a.posY > maxY {
			a.posY = maxY
		}
		if a.posY < minY {
			a.posY = minY
		}
	} else {
		if a.posY < minY {
			a.posY = minY
		}
		if a.posY > maxY {
			a.posY = maxY
		}
	}
}

func (a *App) stepAndPresent() {
	now := time.Now()
	dt := now.Sub(a.lastFrame).Seconds()
	if dt <= 0 || dt > 0.15 {
		dt = 0.033
	}
	a.lastFrame = now
	tSec := now.Sub(a.startTime).Seconds()

	snapCfg := a.cfg.Snapshot()
	snap := a.store.Tick(now)

	// Trigger particle bursts on state transitions!
	if snap.Status != a.lastStatus {
		cx := float64(a.winW) * 0.5
		cy := float64(a.winH) - 68*snapCfg.Scale
		if snap.Status == state.StatusDone {
			a.particles.BurstCelebration(cx, cy)
		} else if snap.Status == state.StatusNeedsAction {
			a.particles.Spawn(render.Particle{
				Kind: render.PartQuestion, X: cx + 18*snapCfg.Scale, Y: cy - 8*snapCfg.Scale,
				VY: -18, MaxLife: 0.9, Size: 5, Color: statusColorAlert(),
			})
		}
		a.applyZOrder(snapCfg.Layer, snap.Status)
		a.lastStatus = snap.Status
	}

	// Ambient state particles (sleeping Zzz, working sparks)
	if snap.Status == state.StatusSleeping && rand.Intn(28) == 0 {
		a.particles.Spawn(render.Particle{
			Kind:    render.PartZzz,
			X:       float64(a.winW)*0.5 + 16*snapCfg.Scale,
			Y:       float64(a.winH) - 68*snapCfg.Scale,
			VX:      5,
			VY:      -14,
			MaxLife: 2.1,
			Size:    4,
			Color:   statusColorSleep(),
			Phase:   rand.Float64() * 6.28,
		})
	} else if snap.Status == state.StatusWorking && rand.Intn(14) == 0 {
		a.particles.Spawn(render.Particle{
			Kind:    render.PartSparkle,
			X:       float64(a.winW)*0.5 + (rand.Float64()-0.5)*34*snapCfg.Scale,
			Y:       float64(a.winH) - (42+rand.Float64()*24)*snapCfg.Scale,
			VX:      (rand.Float64() - 0.5) * 16,
			VY:      -18 - rand.Float64()*14,
			MaxLife: 0.65,
			Size:    3.2,
			Color:   statusColorWork(),
		})
	}

	if a.petTimer > 0 {
		a.petTimer = math.Max(0, a.petTimer-dt)
	}

	// Update movement & gravity physics
	wa := GetWorkArea()
	a.updatePhysics(dt, wa, snapCfg, snap)
	a.particles.Update(dt)

	// Eye tracking toward user's mouse cursor!
	var curPt POINT
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&curPt)))
	charScreenX := a.posX + float64(a.winW)*0.5
	charScreenY := a.posY + float64(a.winH) - 60*snapCfg.Scale
	dx := (float64(curPt.X) - charScreenX) / 220.0
	dy := (float64(curPt.Y) - charScreenY) / 220.0
	lookX := math.Max(-1, math.Min(1, dx))
	lookY := math.Max(-1, math.Min(1, dy))

	pose := render.Pose{
		Skin:       snapCfg.Skin,
		Status:     snap.Status,
		SubKind:    snap.SubKind,
		TimeSec:    tSec,
		WalkPhase:  a.walkPhase,
		IsWalking:  a.isWalking,
		IsDragging: a.isDragging,
		PetTimer:   a.petTimer,
		FacingLeft: a.facingLeft,
		LookX:      lookX,
		LookY:      lookY,
		Scale:      snapCfg.Scale,
		PillSide:   a.pillSide,
	}

	a.hits = render.RenderFrame(a.canvas, snap, pose, a.particles, a.hoverChoice)
	render.CopyToBGRA(a.canvas, a.dibBytes)

	// Present 32-bit per-pixel alpha surface via UpdateLayeredWindow!
	screenDC, _, _ := procGetDC.Call(0)
	dstPt := POINT{X: int32(math.Round(a.posX)), Y: int32(math.Round(a.posY))}
	winSz := SIZE{CX: int32(a.winW), CY: int32(a.winH)}
	srcPt := POINT{X: 0, Y: 0}
	blend := BLENDFUNCTION{BlendOp: 0, BlendFlags: 0, SourceConstantAlpha: 255, AlphaFormat: 1}

	ulwRet, _, ulwErr := procUpdateLayeredWindow.Call(
		a.hwnd,
		screenDC,
		uintptr(unsafe.Pointer(&dstPt)),
		uintptr(unsafe.Pointer(&winSz)),
		a.memDC,
		uintptr(unsafe.Pointer(&srcPt)),
		0,
		uintptr(unsafe.Pointer(&blend)),
		ULW_ALPHA,
	)
	_, _, _ = procReleaseDC.Call(0, screenDC)

	if !a.loggedFirst {
		a.loggedFirst = true
		writeDiag(fmt.Sprintf("hwnd=0x%x pos=(%d,%d) size=(%d,%d) workArea=(%d,%d,%d,%d) ulwRet=%d err=%v",
			a.hwnd, dstPt.X, dstPt.Y, winSz.CX, winSz.CY, wa.Left, wa.Top, wa.Right, wa.Bottom, ulwRet, ulwErr))
	}

	// Adaptive framerate to save CPU/battery when sleeping & calm!
	if !a.isDragging && !a.isWalking && a.standOn == 0 && a.petTimer <= 0 && a.particles.Count() == 0 &&
		(snap.Status == state.StatusSleeping || (snap.Status == state.StatusIdle && !snap.BubbleVisible)) {
		a.setFrameInterval(120) // ~8 FPS ultra-low-CPU idle breathing (< 0.05% CPU!)
	} else {
		a.setFrameInterval(33) // Smooth 30 FPS when moving, working, celebrating, or chatting
	}
}

func (a *App) updatePhysics(dt float64, wa RECT, cfg config.Snapshot, snap state.Snapshot) {
	if a.isDragging {
		a.isWalking = false
		a.standOn = 0
		return
	}

	groundY := a.groundTopY(wa, cfg.Scale)
	floorY := groundY
	minX := float64(wa.Left) + 4
	maxX := float64(wa.Right) - float64(a.winW) - 4

	// Window surfaces: stand on the top edge of ordinary app windows (optional)
	if cfg.Movement == config.MoveTaskbar && cfg.WindowSurfaces {
		age := 120 * time.Millisecond
		if a.standOn != 0 || a.posY < groundY-0.5 {
			age = 0
		}
		a.winTracker.refresh(wa, age)
		half := float64(a.winW) * 0.5
		footX := int32(a.posX + half)
		feetOff := float64(a.winH) - 20.0*cfg.Scale // posY + feetOff == feet Y
		var surf SurfaceWindow
		found := false
		if a.standOn != 0 {
			surf, found = a.winTracker.find(a.standOn, footX)
			if !found {
				a.standOn = 0
			}
		}
		if !found {
			surf, found = a.winTracker.nearestBelow(footX, int32(a.posY+feetOff), int32(24*cfg.Scale), int32(groundY+feetOff))
		}
		if found {
			floorY = float64(surf.Top) - feetOff
			inset := 20.0 * cfg.Scale
			minX = float64(surf.Left) + inset - half
			maxX = float64(surf.Right) - inset - half
			if minX > maxX {
				minX, maxX = a.posX, a.posX
			}
			// Standing already (follow the window as it moves) or dipped just below the edge: snap on top.
			if a.posY > floorY || (a.standOn != 0 && a.velY == 0) {
				a.posY = floorY
				a.velY = 0
				a.standOn = surf.HWnd
			}
			if a.posY >= floorY-0.5 {
				a.standOn = surf.HWnd
			}
			// Badge goes to whichever side has more free room (with hysteresis so it doesn't flicker).
			leftRoom := float64(footX - max32(surf.Left, wa.Left))
			rightRoom := float64(min32(surf.Right, wa.Right) - footX)
			if a.pillSide == 0 {
				a.pillSide = 1
			}
			if a.pillSide == 1 && leftRoom > rightRoom+60 {
				a.pillSide = -1
			} else if a.pillSide == -1 && rightRoom > leftRoom+60 {
				a.pillSide = 1
			}
		}
	} else {
		a.standOn = 0
	}
	if a.standOn == 0 {
		a.pillSide = 0
	}

	// Gravity drop when in Taskbar mode and released above the floor (taskbar or a window top)
	if cfg.Movement == config.MoveTaskbar && a.posY < floorY-0.5 {
		a.velY += 980.0 * dt
		a.posY += a.velY * dt
		if a.posY >= floorY {
			a.posY = floorY
			if a.velY > 140 {
				a.velY = -a.velY * 0.28 // Cute bounce on landing!
				a.petTimer = 0.25
			} else {
				a.velY = 0
			}
		}
		a.isWalking = false
		return
	}

	// Pause autonomous strolling while sleeping, focused on work, or waving for user action
	canRoam := cfg.Movement != config.MovePinned &&
		(snap.Status == state.StatusIdle || snap.Status == state.StatusThinking)

	if !canRoam {
		a.isWalking = false
		return
	}

	a.walkTimer -= dt
	if a.walkTimer <= 0 {
		if a.isWalking {
			// Pause and chill for 3..8 seconds
			a.isWalking = false
			a.velX = 0
			a.velY = 0
			a.walkTimer = 3.0 + rand.Float64()*5.5
		} else {
			// Start a gentle stroll!
			a.isWalking = true
			speed := (34.0 + rand.Float64()*20.0) * cfg.Scale
			if rand.Intn(2) == 0 {
				a.facingLeft = true
				a.velX = -speed
			} else {
				a.facingLeft = false
				a.velX = speed
			}
			if cfg.Movement == config.MoveFreeRoam {
				a.velY = (rand.Float64() - 0.5) * speed * 0.75
			} else {
				a.velY = 0
			}
			a.walkTimer = 2.0 + rand.Float64()*3.8
		}
	}

	if a.isWalking {
		a.posX += a.velX * dt
		a.posY += a.velY * dt
		a.walkPhase += dt * 10.5

		if a.posX <= minX {
			a.posX = minX
			a.velX = math.Abs(a.velX)
			a.facingLeft = false
		} else if a.posX >= maxX {
			a.posX = maxX
			a.velX = -math.Abs(a.velX)
			a.facingLeft = true
		}

		if cfg.Movement == config.MoveFreeRoam {
			minY := float64(wa.Top) + 12
			if a.posY <= minY {
				a.posY = minY
				a.velY = math.Abs(a.velY)
			} else if a.posY >= groundY {
				a.posY = groundY
				a.velY = -math.Abs(a.velY)
			}
		} else {
			a.posY = floorY
		}
	}
}

func (a *App) addTrayIcon(hIcon uintptr) {
	nid := NOTIFYICONDATAW{
		CbSize:           uint32(unsafe.Sizeof(NOTIFYICONDATAW{})),
		HWnd:             a.hwnd,
		UID:              1,
		UFlags:           NIF_MESSAGE | NIF_ICON | NIF_TIP,
		UCallbackMessage: WM_TRAYICON,
		HIcon:            hIcon,
	}
	tip, _ := syscall.UTF16FromString("Little Figure — AI Desktop Companion")
	copy(nid.SzTip[:], tip)
	_, _, _ = procShellNotifyIconW.Call(NIM_ADD, uintptr(unsafe.Pointer(&nid)))
}

func (a *App) removeTrayIcon() {
	nid := NOTIFYICONDATAW{
		CbSize: uint32(unsafe.Sizeof(NOTIFYICONDATAW{})),
		HWnd:   a.hwnd,
		UID:    1,
	}
	_, _, _ = procShellNotifyIconW.Call(NIM_DELETE, uintptr(unsafe.Pointer(&nid)))
}

func (a *App) showContextMenu() {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	cfg := a.cfg.Snapshot()
	snap := a.store.Tick(time.Now())

	// Header status item
	statusLine := "● " + snap.AgentLabel + " (" + string(snap.Status) + ")"
	appendItem(menu, MF_STRING|MF_GRAYED, 0, statusLine)
	appendItem(menu, MF_SEPARATOR, 0, "")

	// Character Skin Submenu
	skinMenu, _, _ := procCreatePopupMenu.Call()
	appendCheck(skinMenu, cmdSkinHuman, "Little Human", cfg.Skin == config.SkinHuman)
	appendCheck(skinMenu, cmdSkinFox, "Chibi Fox", cfg.Skin == config.SkinFox)
	appendCheck(skinMenu, cmdSkinCat, "Cozy Cat", cfg.Skin == config.SkinCat)
	appendCheck(skinMenu, cmdSkinSlime, "Jelly Slime", cfg.Skin == config.SkinSlime)
	appendPopup(menu, skinMenu, "Character Skin")

	// Connected Agent Filter Submenu
	agentMenu, _, _ := procCreatePopupMenu.Call()
	appendCheck(agentMenu, cmdAgentAuto, "Auto (All Active Agents)", cfg.AgentFilter == "auto")
	appendCheck(agentMenu, cmdAgentAGY, "Antigravity Only", cfg.AgentFilter == "antigravity")
	appendCheck(agentMenu, cmdAgentClaude, "Claude Code Only", cfg.AgentFilter == "claude")
	appendCheck(agentMenu, cmdAgentGemini, "Gemini CLI Only", cfg.AgentFilter == "gemini")
	appendCheck(agentMenu, cmdAgentCodex, "Codex Only", cfg.AgentFilter == "codex")
	appendPopup(menu, agentMenu, "Connected Agent")

	// Movement Submenu
	moveMenu, _, _ := procCreatePopupMenu.Call()
	appendCheck(moveMenu, cmdMoveTaskbar, "Walk on Taskbar (Gravity)", cfg.Movement == config.MoveTaskbar)
	appendCheck(moveMenu, cmdMoveFreeRoam, "Roam Desktop Freely", cfg.Movement == config.MoveFreeRoam)
	appendCheck(moveMenu, cmdMovePinned, "Stay Put (Pinned)", cfg.Movement == config.MovePinned)
	appendPopup(menu, moveMenu, "Movement Mode")

	// Desktop Layer Submenu
	layerMenu, _, _ := procCreatePopupMenu.Call()
	appendCheck(layerMenu, cmdLayerOverlay, "Smart Overlay (Visible Over Apps)", cfg.Layer == config.LayerSmartOverlay)
	appendCheck(layerMenu, cmdLayerDeskAlert, "Desktop Wallpaper + Pop Up on Alert", cfg.Layer == config.LayerDesktopAlert)
	appendCheck(layerMenu, cmdLayerDeskOnly, "Desktop Wallpaper Only (Behind Apps)", cfg.Layer == config.LayerDesktopOnly)
	appendPopup(menu, layerMenu, "Desktop Layer")

	// Size Submenu
	sizeMenu, _, _ := procCreatePopupMenu.Call()
	appendCheck(sizeMenu, cmdScaleSmall, "Compact (1.0x)", math.Abs(cfg.Scale-1.0) < 0.05)
	appendCheck(sizeMenu, cmdScaleMedium, "Medium (1.25x)", math.Abs(cfg.Scale-1.25) < 0.05)
	appendCheck(sizeMenu, cmdScaleLarge, "Large (1.5x)", math.Abs(cfg.Scale-1.5) < 0.05)
	appendPopup(menu, sizeMenu, "Figure Size")

	// Demo / Preview States Submenu
	demoMenu, _, _ := procCreatePopupMenu.Call()
	appendItem(demoMenu, MF_STRING, cmdDemoThinking, "Preview: Thinking…")
	appendItem(demoMenu, MF_STRING, cmdDemoWorking, "Preview: Doing the Job (Coding)")
	appendItem(demoMenu, MF_STRING, cmdDemoNeedsAction, "Preview: Needs User Action!")
	appendItem(demoMenu, MF_STRING, cmdDemoDone, "Preview: Task Completed!")
	appendItem(demoMenu, MF_STRING, cmdDemoError, "Preview: Error State")
	appendPopup(menu, demoMenu, "Preview States")

	appendCheck(menu, cmdWindowSurf, "Walk on App Windows (Taskbar Mode)", cfg.WindowSurfaces)
	appendCheck(menu, cmdMuteIdle, "Quiet Idle Thoughts", cfg.MutedBubble)
	appendItem(menu, MF_STRING, cmdInstallHooks, "Auto-Connect Local Agent Hooks")
	appendItem(menu, MF_SEPARATOR, 0, "")
	appendItem(menu, MF_STRING, cmdQuit, "Quit Little Figure")

	var pt POINT
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWindow.Call(a.hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(
		menu,
		TPM_RIGHTBUTTON|TPM_BOTTOMALIGN|TPM_RETURNCMD|TPM_NONOTIFY,
		uintptr(pt.X), uintptr(pt.Y),
		0, a.hwnd, 0,
	)
	if cmd != 0 {
		a.handleMenuCommand(int(cmd))
	}
}

func appendItem(menu uintptr, flags uintptr, id uintptr, label string) {
	_, _, _ = procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(utf16Ptr(label))))
}

func appendCheck(menu uintptr, id uintptr, label string, checked bool) {
	fl := uintptr(MF_STRING)
	if checked {
		fl |= MF_CHECKED
	}
	appendItem(menu, fl, id, label)
}

func appendPopup(parent uintptr, sub uintptr, label string) {
	_, _, _ = procAppendMenuW.Call(parent, MF_POPUP, sub, uintptr(unsafe.Pointer(utf16Ptr(label))))
}

func (a *App) handleMenuCommand(cmd int) {
	switch cmd {
	case cmdSkinHuman:
		a.cfg.Update(func(c *config.Config) { c.Skin = config.SkinHuman })
		a.store.Say("Hey! Little Human ready~", state.BubbleSpeech, 3*time.Second)
	case cmdSkinFox:
		a.cfg.Update(func(c *config.Config) { c.Skin = config.SkinFox })
		a.store.Say("Yip! Chibi Fox ready~", state.BubbleSpeech, 3*time.Second)
	case cmdSkinCat:
		a.cfg.Update(func(c *config.Config) { c.Skin = config.SkinCat })
		a.store.Say("Meow~ Cozy Cat here!", state.BubbleSpeech, 3*time.Second)
	case cmdSkinSlime:
		a.cfg.Update(func(c *config.Config) { c.Skin = config.SkinSlime })
		a.store.Say("Boing~ Jelly Slime!", state.BubbleSpeech, 3*time.Second)

	case cmdAgentAuto:
		a.setAgentFilter("auto", "Listening to all active agents!")
	case cmdAgentAGY:
		a.setAgentFilter("antigravity", "Focused on Antigravity!")
	case cmdAgentClaude:
		a.setAgentFilter("claude", "Focused on Claude Code!")
	case cmdAgentGemini:
		a.setAgentFilter("gemini", "Focused on Gemini CLI!")
	case cmdAgentCodex:
		a.setAgentFilter("codex", "Focused on Codex!")

	case cmdMoveTaskbar:
		a.cfg.Update(func(c *config.Config) { c.Movement = config.MoveTaskbar })
		a.store.Say("Walking along your taskbar~", state.BubbleSpeech, 3*time.Second)
	case cmdMoveFreeRoam:
		a.cfg.Update(func(c *config.Config) { c.Movement = config.MoveFreeRoam })
		a.store.Say("Roaming across your desktop!", state.BubbleSpeech, 3*time.Second)
	case cmdMovePinned:
		a.cfg.Update(func(c *config.Config) {
			c.Movement = config.MovePinned
			c.SavedX = int(a.posX)
			c.SavedY = int(a.posY)
			c.HasPosition = true
		})
		a.store.Say("Staying right here!", state.BubbleSpeech, 3*time.Second)

	case cmdLayerOverlay:
		a.cfg.Update(func(c *config.Config) { c.Layer = config.LayerSmartOverlay })
		a.applyZOrder(config.LayerSmartOverlay, a.lastStatus)
		a.store.Say("Always visible overlay active!", state.BubbleSpeech, 3*time.Second)
	case cmdLayerDeskAlert:
		a.cfg.Update(func(c *config.Config) { c.Layer = config.LayerDesktopAlert })
		a.applyZOrder(config.LayerDesktopAlert, a.lastStatus)
		a.store.Say("Resting on desktop, peeking on alerts!", state.BubbleSpeech, 3500*time.Millisecond)
	case cmdLayerDeskOnly:
		a.cfg.Update(func(c *config.Config) { c.Layer = config.LayerDesktopOnly })
		a.applyZOrder(config.LayerDesktopOnly, a.lastStatus)
		a.store.Say("Anchored on your main desktop!", state.BubbleSpeech, 3500*time.Millisecond)

	case cmdScaleSmall:
		a.changeScale(1.0)
	case cmdScaleMedium:
		a.changeScale(1.25)
	case cmdScaleLarge:
		a.changeScale(1.5)

	case cmdWindowSurf:
		a.cfg.Update(func(c *config.Config) { c.WindowSurfaces = !c.WindowSurfaces })
		if a.cfg.Snapshot().WindowSurfaces {
			a.store.Say("I can walk on your windows now!", state.BubbleHappy, 3*time.Second)
		} else {
			a.standOn = 0
			a.store.Say("Back to the taskbar only.", state.BubbleSpeech, 3*time.Second)
		}

	case cmdMuteIdle:
		a.cfg.Update(func(c *config.Config) { c.MutedBubble = !c.MutedBubble })
		sc := a.cfg.Snapshot()
		a.store.SetFilter(sc.AgentFilter, sc.MutedBubble)

	case cmdInstallHooks:
		if a.onInstallHooks != nil {
			msg := a.onInstallHooks()
			a.store.Say(msg, state.BubbleHappy, 5*time.Second)
		}

	case cmdDemoThinking:
		a.store.Apply(state.EventUpdate{Agent: "demo", AgentLabel: "Demo", Status: state.StatusThinking, Bubble: "Hmm, planning steps…"})
	case cmdDemoWorking:
		a.store.Apply(state.EventUpdate{Agent: "demo", AgentLabel: "Demo", Status: state.StatusWorking, SubKind: state.WorkCoding, Bubble: "Writing desktop code…"})
	case cmdDemoNeedsAction:
		a.store.Apply(state.EventUpdate{
			Agent: "demo", AgentLabel: "Demo", Status: state.StatusNeedsAction,
			Bubble: "Need your approval to proceed!", Choices: []string{"Approve", "Dismiss"},
		})
	case cmdDemoDone:
		a.store.Apply(state.EventUpdate{Agent: "demo", AgentLabel: "Demo", Status: state.StatusDone, Bubble: "All done! Task finished!"})
	case cmdDemoError:
		a.store.Apply(state.EventUpdate{Agent: "demo", AgentLabel: "Demo", Status: state.StatusError, Bubble: "Build failed — check logs!"})

	case cmdQuit:
		a.cfg.Update(func(c *config.Config) {
			c.SavedX = int(a.posX)
			c.SavedY = int(a.posY)
			c.HasPosition = true
		})
		_, _, _ = procPostQuitMessage.Call(0)
		return
	}
	a.stepAndPresent()
}

func (a *App) setAgentFilter(f, msg string) {
	a.cfg.Update(func(c *config.Config) { c.AgentFilter = f })
	sc := a.cfg.Snapshot()
	a.store.SetFilter(sc.AgentFilter, sc.MutedBubble)
	a.store.Say(msg, state.BubbleSpeech, 3*time.Second)
}

func (a *App) changeScale(newScale float64) {
	a.cfg.Update(func(c *config.Config) { c.Scale = newScale })
	nw, nh := render.WindowSize(newScale)
	oldH := a.winH
	_ = a.recreateSurface(nw, nh)
	a.posY -= float64(nh - oldH)
	a.clampToScreen(GetWorkArea(), a.cfg.Snapshot())
	a.stepAndPresent()
}

func mainWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	a := globalApp
	if a == nil {
		ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return ret
	}

	switch msg {
	case WM_TIMER, WM_STATE_WAKEUP:
		a.stepAndPresent()
		return 0

	case WM_SETCURSOR:
		if a.useHand {
			_, _, _ = procSetCursor.Call(a.cursorHand)
		} else {
			_, _, _ = procSetCursor.Call(a.cursorArrow)
		}
		return 1

	case WM_MOUSEMOVE:
		mx, my := loword(lParam), hiword(lParam)
		if a.isDragging {
			var cur POINT
			_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&cur)))
			nx := float64(cur.X - int32(a.dragOffsetX))
			ny := float64(cur.Y - int32(a.dragOffsetY))
			if math.Hypot(nx-a.posX, ny-a.posY) > 3 {
				a.dragMoved = true
			}
			a.posX = nx
			a.posY = ny
			a.stepAndPresent()
			return 0
		}

		pt := image.Pt(mx, my)
		prevChoice := a.hoverChoice
		a.hoverChoice = -1
		for idx, cb := range a.hits.Choices {
			if pt.In(cb.Rect) {
				a.hoverChoice = idx
				break
			}
		}
		a.useHand = a.hoverChoice >= 0 || pt.In(a.hits.CharRect)
		if a.hoverChoice != prevChoice {
			a.stepAndPresent()
		}
		return 0

	case WM_LBUTTONDOWN:
		mx, my := loword(lParam), hiword(lParam)
		pt := image.Pt(mx, my)

		// 1. Check interactive choice button click
		for _, cb := range a.hits.Choices {
			if pt.In(cb.Rect) {
				a.store.SubmitChoice(cb.Label)
				a.particles.BurstHearts(float64(a.winW)*0.5, float64(a.winH)*0.6)
				a.stepAndPresent()
				return 0
			}
		}

		// 2. Otherwise start dragging the character (or petting if released without moving!)
		var cur POINT
		_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&cur)))
		a.isDragging = true
		a.dragMoved = false
		a.dragOffsetX = int(cur.X) - int(math.Round(a.posX))
		a.dragOffsetY = int(cur.Y) - int(math.Round(a.posY))
		a.velY = 0
		_, _, _ = procSetCapture.Call(hwnd)
		a.setFrameInterval(16) // 60 FPS ultra-responsive drag!
		return 0

	case WM_LBUTTONUP:
		if a.isDragging {
			a.isDragging = false
			_, _, _ = procReleaseCapture.Call()
			if !a.dragMoved {
				// User petted / clicked the figure!
				a.onPetClicked()
			} else {
				a.cfg.Update(func(c *config.Config) {
					c.SavedX = int(a.posX)
					c.SavedY = int(a.posY)
					c.HasPosition = true
				})
			}
			a.stepAndPresent()
		}
		return 0

	case WM_RBUTTONUP:
		a.showContextMenu()
		return 0

	case WM_TRAYICON:
		ev := uint32(lParam & 0xFFFF)
		if ev == WM_RBUTTONUP || ev == WM_LBUTTONUP {
			a.showContextMenu()
		}
		return 0

	case WM_WINDOWPOSCHANGING:
		// Keep anchored cleanly on Desktop Wallpaper layer when LayerDesktopOnly is active
		cfg := a.cfg.Snapshot()
		if cfg.Layer == config.LayerDesktopOnly && lParam != 0 {
			wp := (*WINDOWPOS)(unsafe.Pointer(lParam))
			wp.HwndInsertAfter = HWND_BOTTOM
		}
		return 0

	case WM_DESTROY:
		_, _, _ = procKillTimer.Call(hwnd, timerTickID)
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func (a *App) onPetClicked() {
	a.petTimer = 0.65
	snap := a.store.Tick(time.Now())
	a.particles.BurstHearts(float64(a.winW)*0.5, float64(a.winH)*0.62)

	if snap.Status == state.StatusSleeping {
		a.store.Apply(state.EventUpdate{
			Agent: "user", Status: state.StatusIdle,
			Bubble: "*yawn* Morning! Ready to help~", BubbleKind: state.BubbleSpeech, DurationMs: 4500,
		})
		return
	}
	if snap.Status == state.StatusNeedsAction {
		a.store.Say("Check "+snap.AgentLabel+" — waiting on you!", state.BubbleAlert, 5*time.Second)
		return
	}
	petLines := []string{
		"Hehe~ that tickles!",
		"Hey there! Ready to build cool things~",
		"Right-click me for skins & modes~",
		"Watching " + snap.AgentLabel + " for you!",
		"Yay, headpats!",
	}
	a.store.Say(petLines[rand.Intn(len(petLines))], state.BubbleSpeech, 4*time.Second)
}

func statusColorAlert() color.NRGBA {
	return color.NRGBA{245, 158, 11, 255}
}

func statusColorSleep() color.NRGBA {
	return color.NRGBA{148, 163, 184, 230}
}

func statusColorWork() color.NRGBA {
	return color.NRGBA{56, 189, 248, 245}
}

func writeDiag(msg string) {
	p := filepath.Join(config.DataDir(), "run.log")
	_ = os.WriteFile(p, []byte(time.Now().Format(time.RFC3339)+" "+msg+"\n"), 0644)
}

func max32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}

func min32(a, b int32) int32 {
	if a < b {
		return a
	}
	return b
}
