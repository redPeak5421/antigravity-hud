//go:build windows

package imgviewer

import (
	"context"
	"flag"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/i18n"
	"github.com/redpeak5421/antigravity-hud/internal/media"
	"github.com/redpeak5421/antigravity-hud/internal/term"
)

var (
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")
	modUser32   = syscall.NewLazyDLL("user32.dll")
	modGdi32    = syscall.NewLazyDLL("gdi32.dll")
	modDwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	modGdiplus  = syscall.NewLazyDLL("gdiplus.dll")

	procGetModuleHandleW              = modKernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW              = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW               = modUser32.NewProc("CreateWindowExW")
	procDestroyWindow                 = modUser32.NewProc("DestroyWindow")
	procDefWindowProcW                = modUser32.NewProc("DefWindowProcW")
	procGetMessageW                   = modUser32.NewProc("GetMessageW")
	procTranslateMessage              = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW              = modUser32.NewProc("DispatchMessageW")
	procPostQuitMessage               = modUser32.NewProc("PostQuitMessage")
	procPostMessageW                  = modUser32.NewProc("PostMessageW")
	procShowWindow                    = modUser32.NewProc("ShowWindow")
	procUpdateWindow                  = modUser32.NewProc("UpdateWindow")
	procSetWindowPos                  = modUser32.NewProc("SetWindowPos")
	procSetWindowTextW                = modUser32.NewProc("SetWindowTextW")
	procGetClientRect                 = modUser32.NewProc("GetClientRect")
	procInvalidateRect                = modUser32.NewProc("InvalidateRect")
	procBeginPaint                    = modUser32.NewProc("BeginPaint")
	procEndPaint                      = modUser32.NewProc("EndPaint")
	procDrawTextW                     = modUser32.NewProc("DrawTextW")
	procLoadCursorW                   = modUser32.NewProc("LoadCursorW")
	procSetCursor                     = modUser32.NewProc("SetCursor")
	procSetCapture                    = modUser32.NewProc("SetCapture")
	procReleaseCapture                = modUser32.NewProc("ReleaseCapture")
	procScreenToClient                = modUser32.NewProc("ScreenToClient")
	procTrackMouseEvent               = modUser32.NewProc("TrackMouseEvent")
	procGetKeyState                   = modUser32.NewProc("GetKeyState")
	procGetForegroundWindow           = modUser32.NewProc("GetForegroundWindow")
	procSetForegroundWindow           = modUser32.NewProc("SetForegroundWindow")
	procSetFocus                      = modUser32.NewProc("SetFocus")
	procIsWindow                      = modUser32.NewProc("IsWindow")
	procGetCursorPos                  = modUser32.NewProc("GetCursorPos")
	procMonitorFromWindow             = modUser32.NewProc("MonitorFromWindow")
	procMonitorFromPoint              = modUser32.NewProc("MonitorFromPoint")
	procGetMonitorInfoW               = modUser32.NewProc("GetMonitorInfoW")
	procGetDpiForWindow               = modUser32.NewProc("GetDpiForWindow")
	procSetProcessDpiAwarenessContext = modUser32.NewProc("SetProcessDpiAwarenessContext")
	procSetThreadDpiAwarenessContext  = modUser32.NewProc("SetThreadDpiAwarenessContext")
	procSetProcessDPIAware            = modUser32.NewProc("SetProcessDPIAware")
	procGetProcessWindowStation       = modUser32.NewProc("GetProcessWindowStation")
	procGetUserObjectInformationW     = modUser32.NewProc("GetUserObjectInformationW")

	procCreateCompatibleDC     = modGdi32.NewProc("CreateCompatibleDC")
	procDeleteDC               = modGdi32.NewProc("DeleteDC")
	procCreateDIBSection       = modGdi32.NewProc("CreateDIBSection")
	procSelectObject           = modGdi32.NewProc("SelectObject")
	procDeleteObject           = modGdi32.NewProc("DeleteObject")
	procBitBlt                 = modGdi32.NewProc("BitBlt")
	procCreateFontW            = modGdi32.NewProc("CreateFontW")
	procSetBkMode              = modGdi32.NewProc("SetBkMode")
	procSetTextColor           = modGdi32.NewProc("SetTextColor")
	procGetTextExtentPoint32W  = modGdi32.NewProc("GetTextExtentPoint32W")
	procGdiFlush               = modGdi32.NewProc("GdiFlush")

	procDwmSetWindowAttribute = modDwmapi.NewProc("DwmSetWindowAttribute")

	procGdiplusStartup         = modGdiplus.NewProc("GdiplusStartup")
	procGdiplusShutdown        = modGdiplus.NewProc("GdiplusShutdown")
	procGdipCreateBitmapFromFl = modGdiplus.NewProc("GdipCreateBitmapFromFile")
	procGdipDisposeImage       = modGdiplus.NewProc("GdipDisposeImage")
	procGdipGetImageWidth      = modGdiplus.NewProc("GdipGetImageWidth")
	procGdipGetImageHeight     = modGdiplus.NewProc("GdipGetImageHeight")
	procGdipBitmapLockBits     = modGdiplus.NewProc("GdipBitmapLockBits")
	procGdipBitmapUnlockBits   = modGdiplus.NewProc("GdipBitmapUnlockBits")
)

const (
	winClassHDViewer = "AntigravityHUDHDViewerW"

	csVRedraw = 0x0001
	csHRedraw = 0x0002
	csDblClks = 0x0008

	wsOverlappedWindow = 0x00CF0000
	wsClipChildren     = 0x02000000
	wsClipSiblings     = 0x04000000

	swShowNormal = 1

	hwndTopmost   = ^uintptr(0) // (HWND)-1
	hwndNoTopmost = ^uintptr(1) // (HWND)-2
	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpShowWindow = 0x0040

	wmDestroy        = 0x0002
	wmSize           = 0x0005
	wmPaint          = 0x000F
	wmClose          = 0x0010
	wmEraseBkgnd     = 0x0014
	wmSetCursor      = 0x0020
	wmKeyDown        = 0x0100
	wmMouseMove      = 0x0200
	wmLButtonDown    = 0x0201
	wmLButtonUp      = 0x0202
	wmLButtonDblClk  = 0x0203
	wmMouseWheel     = 0x020A
	wmMouseHWheel    = 0x020E
	wmCaptureChanged = 0x0215
	wmMouseLeave     = 0x02A3
	wmDPIChanged     = 0x02E0
	wmAppReload      = 0x8001
	wmAppClose       = 0x8002

	htClient = 1
	tmeLeave = 0x00000002

	idcArrow   = 32512
	idcSizeAll = 32646
	idcHand    = 32649

	vkBack     = 0x08
	vkTab      = 0x09
	vkReturn   = 0x0D
	vkShift    = 0x10
	vkControl  = 0x11
	vkEscape   = 0x1B
	vkSpace    = 0x20
	vkPrior    = 0x21
	vkNext     = 0x22
	vkHome     = 0x24
	vkLeft     = 0x25
	vkUp       = 0x26
	vkRight    = 0x27
	vkDown     = 0x28
	vkDelete   = 0x2E
	vkAdd      = 0x6B
	vkSubtract = 0x6D
	vkOemPlus  = 0xBB
	vkOemMinus = 0xBD
	vkOem4     = 0xDB // '['
	vkOem6     = 0xDD // ']'

	biRGB         = 0
	dibRGBColors  = 0
	srcCopy       = 0x00CC0020
	bkTransparent = 1
	fwNormal      = 400
	fwSemiBold    = 600
	clearTypeQual = 5
	defaultChar   = 1

	dtLeft       = 0x00000000
	dtCenter     = 0x00000001
	dtVCenter    = 0x00000004
	dtSingleLine = 0x00000020
	dtNoPrefix   = 0x00000800
	dtEndEllips  = 0x00008000

	monitorDefaultToNearest = 2
	uoiFlags                = 1
	wsfVisible              = 0x0001

	dwmwaDarkMode   = 20
	dwmwaDarkMode19 = 19
	dwmwaCornerPref = 33
	dwmwcpRound     = 2

	dpiAwarePerMonitorV2 = ^uintptr(3) // (DPI_AWARENESS_CONTEXT)-4

	gpPixelFormat32bppARGB = 0x26200A
	gpImageLockModeRead    = 1
)

type (
	winPoint struct{ X, Y int32 }
	winRect  struct{ Left, Top, Right, Bottom int32 }
	winSize  struct{ CX, CY int32 }
	winMsg   struct {
		Hwnd     uintptr
		Message  uint32
		WParam   uintptr
		LParam   uintptr
		Time     uint32
		Pt       winPoint
		LPrivate uint32
	}
	winWndClassExW struct {
		CbSize        uint32
		Style         uint32
		LpfnWndProc   uintptr
		CbClsExtra    int32
		CbWndExtra    int32
		HInstance     uintptr
		HIcon         uintptr
		HCursor       uintptr
		HbrBackground uintptr
		LpszMenuName  *uint16
		LpszClassName *uint16
		HIconSm       uintptr
	}
	winPaintStruct struct {
		HDC        uintptr
		FErase     int32
		RcPaint    winRect
		FRestore   int32
		FIncUpdate int32
		RgbRes     [32]byte
	}
	winBitmapInfoHeader struct {
		BiSize          uint32
		BiWidth         int32
		BiHeight        int32
		BiPlanes        uint16
		BiBitCount      uint16
		BiCompression   uint32
		BiSizeImage     uint32
		BiXPelsPerMeter int32
		BiYPelsPerMeter int32
		BiClrUsed       uint32
		BiClrImportant  uint32
	}
	winBitmapInfo struct {
		BmiHeader winBitmapInfoHeader
		BmiColors [1]uint32
	}
	winMonitorInfo struct {
		CbSize    uint32
		RcMonitor winRect
		RcWork    winRect
		DwFlags   uint32
	}
	winTrackMouseEvent struct {
		CbSize      uint32
		DwFlags     uint32
		HwndTrack   uintptr
		DwHoverTime uint32
	}
	winUserObjectFlags struct {
		FInherit  int32
		FReserved int32
		DwFlags   uint32
	}
	gpStartupInput struct {
		GdiplusVersion           uint32
		DebugEventCallback       uintptr
		SuppressBackgroundThread int32
		SuppressExternalCodecs   int32
	}
	gpRect       struct{ X, Y, Width, Height int32 }
	gpBitmapData struct {
		Width       uint32
		Height      uint32
		Stride      int32
		PixelFormat int32
		Scan0       unsafe.Pointer
		Reserved    uintptr
	}
)

var (
	hdClassOnce    sync.Once
	hdClassErr     error
	hdCreateMu     sync.Mutex
	hdCreating     *winHDViewer
	hdViewerMap    sync.Map // hwnd(uintptr) -> *winHDViewer
	hdWndProcCB    = syscall.NewCallback(winHDWndProc)
)

type winHDViewer struct {
	st            *State
	vp            hdViewport
	curImg        *hdImageBGRA
	curErr        error
	scaledCache   hdScaledCache
	buttons       []hdButton
	hoveredBtnID  string
	trackingLeave bool

	hwndMu sync.Mutex
	hwnd   uintptr
	prevFg uintptr
	dpi    int

	clientW, clientH int
	topH, botH       int

	memDC   uintptr
	dibBmp  uintptr
	oldBmp  uintptr
	dibPix  []byte
	bufW    int
	bufH    int
	fontReg uintptr
	fontBld uintptr
	fontSm  uintptr

	curArrow   uintptr
	curHand    uintptr
	curSizeAll uintptr

	dragging  bool
	dragLastX int
	dragLastY int
}

func bgraColor(r, g, b uint8) uint32  { return 0xFF000000 | uint32(r)<<16 | uint32(g)<<8 | uint32(b) }
func gdiColor(r, g, b uint8) uintptr  { return uintptr(uint32(r) | uint32(g)<<8 | uint32(b)<<16) }
func scaleDPI(px, dpi int) int        { if dpi <= 0 { dpi = 96 }; return max(1, (px*dpi+48)/96) }
func lowordS16(v uintptr) int         { return int(int16(uint16(v & 0xFFFF))) }
func hiwordS16(v uintptr) int         { return int(int16(uint16((v >> 16) & 0xFFFF))) }

func isGoTestBinary() bool {
	if os.Getenv("AGY_HUD_ALLOW_TEST_GUI") == "1" {
		return false
	}
	if flag.Lookup("test.v") != nil {
		return true
	}
	if exe, err := os.Executable(); err == nil {
		lo := strings.ToLower(exe)
		if strings.HasSuffix(lo, ".test.exe") || strings.HasSuffix(lo, ".test") {
			return true
		}
	}
	return false
}

func isGUIViewerDisabled() bool {
	if strings.TrimSpace(os.Getenv("AGY_HUD_NO_GUI_VIEWER")) == "1" {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("AGY_HUD_GUI_VIEWER"))) {
	case "0", "false", "off", "never":
		return true
	}
	return false
}

func hasInteractiveDesktop() bool {
	hw, _, _ := procGetProcessWindowStation.Call()
	if hw == 0 {
		return false
	}
	var flags winUserObjectFlags
	var needed uint32
	r, _, _ := procGetUserObjectInformationW.Call(hw, uoiFlags, uintptr(unsafe.Pointer(&flags)), unsafe.Sizeof(flags), uintptr(unsafe.Pointer(&needed)))
	if r == 0 {
		return false
	}
	return flags.DwFlags&wsfVisible != 0
}

func CanSpawnNativeHDViewer() bool {
	return !isGUIViewerDisabled() && !isGoTestBinary() && hasInteractiveDesktop()
}

func CanUseNativeHDWindow(out io.Writer) bool {
	if !CanSpawnNativeHDViewer() {
		return false
	}
	f, ok := out.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

func isExplicitWindowProto(p string) bool {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "window", "gui", "native", "win32":
		return true
	}
	return false
}

func shouldUseNativeHDWindow(opts Options, outFD int, resolvedProto string) bool {
	if opts.Dump || isGUIViewerDisabled() || isGoTestBinary() || !hasInteractiveDesktop() {
		return false
	}
	if opts.ForceGUI {
		return true
	}
	p := strings.ToLower(strings.TrimSpace(opts.Protocol))
	ep := strings.ToLower(strings.TrimSpace(os.Getenv("AGY_HUD_IMAGE_PROTOCOL")))
	if isExplicitWindowProto(p) || ((p == "" || p == "auto") && isExplicitWindowProto(ep)) {
		return outFD >= 0 && term.IsTerminal(outFD)
	}
	if (p != "" && p != "auto") || (ep != "" && ep != "auto") {
		return false
	}
	return !isHD(resolvedProto) && outFD >= 0 && term.IsTerminal(outFD)
}

func decodeImageOSFallback(path string) (image.Image, error) {
	if strings.TrimSpace(path) == "" || procGdiplusStartup.Find() != nil {
		return nil, media.ErrUnsupportedImage
	}
	var token uintptr
	si := gpStartupInput{GdiplusVersion: 1}
	st, _, _ := procGdiplusStartup.Call(uintptr(unsafe.Pointer(&token)), uintptr(unsafe.Pointer(&si)), 0)
	if st != 0 || token == 0 {
		return nil, media.ErrUnsupportedImage
	}
	defer procGdiplusShutdown.Call(token)

	up, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	var bmp uintptr
	st, _, _ = procGdipCreateBitmapFromFl.Call(uintptr(unsafe.Pointer(up)), uintptr(unsafe.Pointer(&bmp)))
	if st != 0 || bmp == 0 {
		return nil, media.ErrUnsupportedImage
	}
	defer procGdipDisposeImage.Call(bmp)

	var w, h uint32
	if r, _, _ := procGdipGetImageWidth.Call(bmp, uintptr(unsafe.Pointer(&w))); r != 0 || w == 0 {
		return nil, media.ErrUnsupportedImage
	}
	if r, _, _ := procGdipGetImageHeight.Call(bmp, uintptr(unsafe.Pointer(&h))); r != 0 || h == 0 {
		return nil, media.ErrUnsupportedImage
	}
	rect := gpRect{0, 0, int32(w), int32(h)}
	var bd gpBitmapData
	st, _, _ = procGdipBitmapLockBits.Call(bmp, uintptr(unsafe.Pointer(&rect)), gpImageLockModeRead, gpPixelFormat32bppARGB, uintptr(unsafe.Pointer(&bd)))
	if st != 0 || bd.Scan0 == nil {
		return nil, media.ErrUnsupportedImage
	}
	defer procGdipBitmapUnlockBits.Call(bmp, uintptr(unsafe.Pointer(&bd)))

	iw, ih := int(w), int(h)
	absStride := int(bd.Stride)
	if absStride < 0 {
		absStride = -absStride
	}
	if absStride < iw*4 {
		return nil, media.ErrUnsupportedImage
	}
	out := image.NewNRGBA(image.Rect(0, 0, iw, ih))
	if bd.Stride <= 0 {
		return nil, media.ErrUnsupportedImage
	}
	raw := unsafe.Slice((*byte)(bd.Scan0), ih*absStride)
	for y := range ih {
		sr := raw[y*absStride:]
		dr := out.Pix[y*out.Stride:]
		for x := range iw {
			so, do := x*4, x*4
			dr[do] = sr[so+2]   // R
			dr[do+1] = sr[so+1] // G
			dr[do+2] = sr[so]   // B
			dr[do+3] = sr[so+3] // A
		}
	}
	return out, nil
}

func isConsoleReader(in io.Reader) bool {
	f, ok := in.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

func registerHDWindowClass(hInst uintptr) error {
	hdClassOnce.Do(func() {
		cn, err := syscall.UTF16PtrFromString(winClassHDViewer)
		if err != nil {
			hdClassErr = err
			return
		}
		cur, _, _ := procLoadCursorW.Call(0, idcArrow)
		wc := winWndClassExW{
			Style:         csHRedraw | csVRedraw | csDblClks,
			LpfnWndProc:   hdWndProcCB,
			HInstance:     hInst,
			HCursor:       cur,
			LpszClassName: cn,
		}
		wc.CbSize = uint32(unsafe.Sizeof(wc))
		atom, _, regErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 {
			hdClassErr = fmt.Errorf("imgviewer: RegisterClassExW failed: %w", regErr)
		}
	})
	return hdClassErr
}

func activeMonitorWorkArea(prevFg uintptr) winRect {
	var hMon uintptr
	if prevFg != 0 {
		hMon, _, _ = procMonitorFromWindow.Call(prevFg, monitorDefaultToNearest)
	}
	if hMon == 0 {
		var pt winPoint
		if r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); r != 0 {
			ptPacked := uintptr(uint32(pt.X)) | (uintptr(uint32(pt.Y)) << 32)
			hMon, _, _ = procMonitorFromPoint.Call(ptPacked, monitorDefaultToNearest)
		}
	}
	if hMon != 0 {
		var mi winMonitorInfo
		mi.CbSize = uint32(unsafe.Sizeof(mi))
		if r, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi))); r != 0 {
			if mi.RcWork.Right > mi.RcWork.Left && mi.RcWork.Bottom > mi.RcWork.Top {
				return mi.RcWork
			}
		}
	}
	return winRect{0, 0, 1920, 1080}
}

func runNativeHDWindow(ctx context.Context, st *State, in io.Reader) error {
	if st == nil {
		return fmt.Errorf("imgviewer: nil state")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// Enable Per-Monitor-V2 DPI Awareness on this process/thread so 4K/HiDPI screens render at 1:1 physical pixels.
	if procSetProcessDpiAwarenessContext.Find() == nil {
		_, _, _ = procSetProcessDpiAwarenessContext.Call(dpiAwarePerMonitorV2)
	} else if procSetProcessDPIAware.Find() == nil {
		_, _, _ = procSetProcessDPIAware.Call()
	}
	var prevThreadDPI uintptr
	if procSetThreadDpiAwarenessContext.Find() == nil {
		prevThreadDPI, _, _ = procSetThreadDpiAwarenessContext.Call(dpiAwarePerMonitorV2)
		if prevThreadDPI != 0 {
			defer procSetThreadDpiAwarenessContext.Call(prevThreadDPI)
		}
	}

	hInst, _, _ := procGetModuleHandleW.Call(0)
	if err := registerHDWindowClass(hInst); err != nil {
		return err
	}

	prevFg, _, _ := procGetForegroundWindow.Call()
	work := activeMonitorWorkArea(prevFg)

	v := &winHDViewer{
		st:     st,
		vp:     newHDViewport(),
		prevFg: prevFg,
		dpi:    96,
	}
	v.curArrow, _, _ = procLoadCursorW.Call(0, idcArrow)
	v.curHand, _, _ = procLoadCursorW.Call(0, idcHand)
	v.curSizeAll, _, _ = procLoadCursorW.Call(0, idcSizeAll)
	v.loadCurrentImage(true)

	workW := max(640, int(work.Right-work.Left))
	workH := max(480, int(work.Bottom-work.Top))
	winW := workW * 86 / 100
	winH := workH * 86 / 100
	if v.curImg != nil && v.curImg.W > 0 && v.curImg.H > 0 {
		minW, minH := min(workW*90/100, 960), min(workH*90/100, 680)
		maxW, maxH := workW*88/100, workH*88/100
		wantW := v.curImg.W + 40
		wantH := v.curImg.H + 140
		winW = min(maxW, max(minW, wantW))
		winH = min(maxH, max(minH, wantH))
	}
	winX := int(work.Left) + (workW-winW)/2
	winY := int(work.Top) + (workH-winH)/2

	clsPtr, _ := syscall.UTF16PtrFromString(winClassHDViewer)
	titlePtr, _ := syscall.UTF16PtrFromString(v.windowTitle())

	hdCreateMu.Lock()
	hdCreating = v
	hwnd, _, createErr := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(clsPtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		wsOverlappedWindow|wsClipChildren|wsClipSiblings,
		uintptr(int32(winX)),
		uintptr(int32(winY)),
		uintptr(int32(winW)),
		uintptr(int32(winH)),
		0, 0, hInst, 0,
	)
	hdCreating = nil
	hdCreateMu.Unlock()
	if hwnd == 0 {
		return fmt.Errorf("imgviewer: CreateWindowExW failed: %w", createErr)
	}
	v.setHWND(hwnd)
	hdViewerMap.Store(hwnd, v)
	defer func() {
		hdViewerMap.Delete(hwnd)
		v.destroyResources()
	}()

	// Query real monitor DPI and create crisp ClearType fonts.
	if procGetDpiForWindow.Find() == nil {
		if d, _, _ := procGetDpiForWindow.Call(hwnd); d >= 72 && d <= 480 {
			v.dpi = int(d)
		}
	}
	v.rebuildFonts()
	v.applyDWMTheme(hwnd)

	// Bring cleanly above Warp Terminal without staying permanently topmost; ALWAYS use swShowNormal (never SW_SHOWDEFAULT).
	_, _, _ = procSetWindowPos.Call(hwnd, hwndTopmost, uintptr(int32(winX)), uintptr(int32(winY)), uintptr(int32(winW)), uintptr(int32(winH)), swpShowWindow)
	_, _, _ = procSetWindowPos.Call(hwnd, hwndNoTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize)
	_, _, _ = procShowWindow.Call(hwnd, swShowNormal)
	_, _, _ = procUpdateWindow.Call(hwnd)
	_, _, _ = procSetForegroundWindow.Call(hwnd)
	_, _, _ = procSetFocus.Call(hwnd)

	wCtx, wCancel := context.WithCancel(ctx)
	var watchWG sync.WaitGroup
	sigCh := term.WatchTerminationSignals(wCtx)
	watchCh, _ := term.WatchPaths(wCtx, core.StagedMediaDir(st.SessionID), core.SessionStateDir(), core.PrimaryUserConfigPath())

	watchWG.Add(1)
	go func() {
		defer watchWG.Done()
		for {
			select {
			case <-wCtx.Done():
				v.postMsg(wmAppClose)
				return
			case <-sigCh:
				v.postMsg(wmAppClose)
				return
			case _, ok := <-watchCh:
				if !ok {
					watchCh = nil
					continue
				}
				v.postMsg(wmAppReload)
			}
		}
	}()

	// In a wrapped session the mouse release following the opening click can
	// arrive as several reads. A lone ESC byte is not necessarily the Esc key.
	if in != nil && !isConsoleReader(in) {
		go func() {
			for ev := range term.StartInputReader(wCtx, in) {
				if closesHDViewer(ev) {
					v.postMsg(wmAppClose)
					return
				}
			}
		}()
	}

	var msg winMsg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}

	wCancel()
	watchWG.Wait()
	return nil
}

func closesHDViewer(ev term.InputEvent) bool {
	if ev.Kind != term.EventKey {
		return false
	}
	k := ev.Key
	return k.Code == term.KeyEsc || k.Code == term.KeyCtrlC ||
		(k.Code == term.KeyRune && !k.Alt && !k.Ctrl && (k.Rune == 'q' || k.Rune == 'Q'))
}

func (v *winHDViewer) setHWND(h uintptr) {
	v.hwndMu.Lock()
	v.hwnd = h
	v.hwndMu.Unlock()
}

func (v *winHDViewer) postMsg(msg uint32) {
	v.hwndMu.Lock()
	h := v.hwnd
	v.hwndMu.Unlock()
	if h != 0 {
		_, _, _ = procPostMessageW.Call(h, uintptr(msg), 0, 0)
	}
}

func (v *winHDViewer) applyDWMTheme(hwnd uintptr) {
	if procDwmSetWindowAttribute.Find() != nil {
		return
	}
	var dark int32 = 1
	r, _, _ := procDwmSetWindowAttribute.Call(hwnd, dwmwaDarkMode, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
	if r != 0 {
		_, _, _ = procDwmSetWindowAttribute.Call(hwnd, dwmwaDarkMode19, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
	}
	var corner int32 = dwmwcpRound
	_, _, _ = procDwmSetWindowAttribute.Call(hwnd, dwmwaCornerPref, uintptr(unsafe.Pointer(&corner)), unsafe.Sizeof(corner))
}

func (v *winHDViewer) rebuildFonts() {
	if v.fontReg != 0 {
		_, _, _ = procDeleteObject.Call(v.fontReg)
		v.fontReg = 0
	}
	if v.fontBld != 0 {
		_, _, _ = procDeleteObject.Call(v.fontBld)
		v.fontBld = 0
	}
	if v.fontSm != 0 {
		_, _, _ = procDeleteObject.Call(v.fontSm)
		v.fontSm = 0
	}
	face, _ := syscall.UTF16PtrFromString("Segoe UI")
	mk := func(px, weight int) uintptr {
		h := -int32(scaleDPI(px, v.dpi))
		f, _, _ := procCreateFontW.Call(
			uintptr(h), 0, 0, 0, uintptr(weight),
			0, 0, 0, defaultChar, 0, 0, clearTypeQual, 0,
			uintptr(unsafe.Pointer(face)),
		)
		return f
	}
	v.fontReg = mk(14, fwNormal)
	v.fontBld = mk(14, fwSemiBold)
	v.fontSm = mk(12, fwNormal)
}

func (v *winHDViewer) destroyBackbuffer() {
	if v.memDC != 0 {
		if v.oldBmp != 0 {
			_, _, _ = procSelectObject.Call(v.memDC, v.oldBmp)
			v.oldBmp = 0
		}
		_, _, _ = procDeleteDC.Call(v.memDC)
		v.memDC = 0
	}
	if v.dibBmp != 0 {
		_, _, _ = procDeleteObject.Call(v.dibBmp)
		v.dibBmp = 0
	}
	v.dibPix, v.bufW, v.bufH = nil, 0, 0
}

func (v *winHDViewer) destroyResources() {
	v.destroyBackbuffer()
	if v.fontReg != 0 {
		_, _, _ = procDeleteObject.Call(v.fontReg)
		v.fontReg = 0
	}
	if v.fontBld != 0 {
		_, _, _ = procDeleteObject.Call(v.fontBld)
		v.fontBld = 0
	}
	if v.fontSm != 0 {
		_, _, _ = procDeleteObject.Call(v.fontSm)
		v.fontSm = 0
	}
}

func (v *winHDViewer) ensureBackbuffer(hdc uintptr, w, h int) bool {
	if w <= 0 || h <= 0 {
		return false
	}
	if v.memDC != 0 && v.dibBmp != 0 && v.bufW == w && v.bufH == h && len(v.dibPix) == w*h*4 {
		return true
	}
	v.destroyBackbuffer()
	memDC, _, _ := procCreateCompatibleDC.Call(hdc)
	if memDC == 0 {
		return false
	}
	var bi winBitmapInfo
	bi.BmiHeader = winBitmapInfoHeader{
		BiSize:        uint32(unsafe.Sizeof(bi.BmiHeader)),
		BiWidth:       int32(w),
		BiHeight:      -int32(h), // negative = top-down DIB
		BiPlanes:      1,
		BiBitCount:    32,
		BiCompression: biRGB,
	}
	var bits unsafe.Pointer
	bmp, _, _ := procCreateDIBSection.Call(memDC, uintptr(unsafe.Pointer(&bi)), dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		_, _, _ = procDeleteDC.Call(memDC)
		return false
	}
	oldBmp, _, _ := procSelectObject.Call(memDC, bmp)
	v.memDC, v.dibBmp, v.oldBmp = memDC, bmp, oldBmp
	v.bufW, v.bufH = w, h
	v.dibPix = unsafe.Slice((*byte)(bits), w*h*4)
	return true
}

func (v *winHDViewer) currentItem() *ViewerItem {
	if v.st == nil || len(v.st.Items) == 0 {
		return nil
	}
	v.st.Selected = min(len(v.st.Items)-1, max(0, v.st.Selected))
	return &v.st.Items[v.st.Selected]
}

func (v *winHDViewer) loadCurrentImage(resetViewport bool) {
	if resetViewport {
		v.vp.SetFit()
	}
	cur := v.currentItem()
	if cur == nil {
		v.curImg, v.curErr = nil, nil
		return
	}
	if info, err := os.Stat(cur.Path); err == nil {
		if v.curImg != nil && v.curImg.Path == cur.Path && v.curImg.Mtime == info.ModTime().UnixNano() && v.curImg.Size == info.Size() {
			v.curErr = nil
			return
		}
	}
	img, mtime, sz, err := v.st.loadDecodedImage(*cur)
	if err != nil {
		v.curImg, v.curErr = nil, err
		return
	}
	v.curImg = newHDImageBGRA(cur.Path, mtime, sz, img)
	v.curErr = nil
	if v.curImg != nil && (cur.Width <= 0 || cur.Height <= 0) {
		cur.Width, cur.Height = v.curImg.W, v.curImg.H
	}
}

func (v *winHDViewer) canvasMetrics() (topH, botH, canvasW, canvasH int) {
	topH = scaleDPI(46, v.dpi)
	botH = scaleDPI(32, v.dpi)
	if v.st != nil && len(v.st.Items) > 1 {
		botH = scaleDPI(62, v.dpi)
	}
	canvasW = max(1, v.clientW)
	canvasH = max(1, v.clientH-topH-botH)
	return
}

func (v *winHDViewer) zoomLabel(cat i18n.Catalog) string {
	if v.curImg == nil {
		return "100%"
	}
	_, _, cw, ch := v.canvasMetrics()
	eff := v.vp.EffectiveScale(v.curImg.W, v.curImg.H, cw, ch)
	pct := int(math.Round(eff * 100))
	if v.vp.FitMode {
		return fmt.Sprintf("%s %d%%", cat.ViewerBtnFit, pct)
	}
	if math.Abs(eff-1.0) <= 0.005 {
		return "1:1 (100%)"
	}
	return fmt.Sprintf("%d%%", pct)
}

func (v *winHDViewer) windowTitle() string {
	cat := i18n.Lookup(v.st.Config.Language)
	cur := v.currentItem()
	if cur == nil {
		return cat.ViewerTitle + " — Antigravity HUD"
	}
	var b strings.Builder
	b.WriteString(cat.ViewerTitle)
	b.WriteString(fmt.Sprintf(" [%d/%d] · %s", v.st.Selected+1, len(v.st.Items), cur.Name))
	if cur.Width > 0 && cur.Height > 0 {
		b.WriteString(fmt.Sprintf(" (%d×%d", cur.Width, cur.Height))
		if cur.Bytes > 0 {
			b.WriteString(" · ")
			b.WriteString(fmtBytes(cur.Bytes))
		}
		b.WriteString(" · ")
		b.WriteString(v.zoomLabel(cat))
		b.WriteString(")")
	}
	b.WriteString(" — Antigravity HUD")
	return b.String()
}

func (v *winHDViewer) updateWindowTitle(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	if tp, err := syscall.UTF16PtrFromString(v.windowTitle()); err == nil {
		_, _, _ = procSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(tp)))
	}
}

func hdFooterHint(lang string) string {
	switch core.NormalizeLanguage(lang) {
	case "zh-CN":
		return "滚轮缩放 · 双击/Space 切换 1:1 原图 · 拖拽平移 · ←/→ 切图 · P 固定 · X 删除 · Esc 关闭"
	case "zh-TW":
		return "滾輪縮放 · 雙擊/Space 切換 1:1 原圖 · 拖曳平移 · ←/→ 切圖 · P 釘選 · X 刪除 · Esc 關閉"
	case "ja":
		return "ホイール拡大縮小 · ダブルクリック/Space 1:1原寸 · ドラッグ移動 · ←/→ 切替 · P 固定 · X 削除 · Esc 閉じる"
	case "ko":
		return "휠 확대/축소 · 더블클릭/Space 1:1 원본 · 드래그 이동 · ←/→ 전환 · P 고정 · X 삭제 · Esc 닫기"
	case "ru":
		return "Колесо: зум · Двойной клик/Space: 1:1 · Перетаскивание: сдвиг · ←/→: перекл. · P: закрепить · X: удалить · Esc: закрыть"
	case "fr":
		return "Molette: zoom · Double-clic/Space: 1:1 · Glisser: déplacer · ←/→: image · P: épingler · X: suppr. · Esc: fermer"
	case "de":
		return "Mausrad: Zoom · Doppelklick/Space: 1:1 · Ziehen: Schwenken · ←/→: Wechsel · P: Anheften · X: Löschen · Esc: Schließen"
	default:
		return "Wheel: Zoom · Double-click/Space: 1:1 Original · Drag: Pan · ←/→: Prev/Next · P: Pin · X: Delete · Esc: Close"
	}
}

func measureTextW(hdc, font uintptr, s string) int {
	if s == "" {
		return 0
	}
	u16, err := syscall.UTF16FromString(s)
	if err != nil || len(u16) <= 1 {
		return 0
	}
	old, _, _ := procSelectObject.Call(hdc, font)
	var sz winSize
	_, _, _ = procGetTextExtentPoint32W.Call(hdc, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&sz)))
	if old != 0 {
		_, _, _ = procSelectObject.Call(hdc, old)
	}
	return int(sz.CX)
}

func drawTextRectW(hdc, font, color uintptr, s string, x, y, w, h int, flags uint32) {
	if s == "" || w <= 0 || h <= 0 {
		return
	}
	u16, err := syscall.UTF16FromString(s)
	if err != nil || len(u16) <= 1 {
		return
	}
	old, _, _ := procSelectObject.Call(hdc, font)
	_, _, _ = procSetTextColor.Call(hdc, color)
	rc := winRect{int32(x), int32(y), int32(x + w), int32(y + h)}
	_, _, _ = procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&rc)), uintptr(flags))
	if old != 0 {
		_, _, _ = procSelectObject.Call(hdc, old)
	}
}

func (v *winHDViewer) layoutButtons(cat i18n.Catalog) (metaRightLimit int) {
	v.buttons = v.buttons[:0]
	cur := v.currentItem()
	topH, botH, cw, ch := v.canvasMetrics()
	v.topH, v.botH = topH, botH

	padX := scaleDPI(10, v.dpi)
	gap := scaleDPI(6, v.dpi)
	btnH := scaleDPI(28, v.dpi)
	btnY := (topH - btnH) / 2
	margin := scaleDPI(12, v.dpi)

	eff := 1.0
	if v.curImg != nil {
		eff = v.vp.EffectiveScale(v.curImg.W, v.curImg.H, cw, ch)
	}
	is1to1 := !v.vp.FitMode && math.Abs(eff-1.0) <= 0.005

	type spec struct {
		id, lbl, uri   string
		active, danger bool
	}
	var specs []spec
	if len(v.st.Items) > 1 {
		specs = append(specs,
			spec{"hd:prev", "◀", "viewer://nav/prev", false, false},
			spec{"hd:next", "▶", "viewer://nav/next", false, false},
		)
	}
	if cur != nil {
		specs = append(specs,
			spec{"hd:zoom-out", "−", "viewer://zoom/out", false, false},
			spec{"hd:zoom-in", "+", "viewer://zoom/in", false, false},
			spec{"hd:zoom-1to1", "1:1", "viewer://zoom/actual", is1to1, false},
			spec{"hd:zoom-fit", cat.ViewerBtnFit, "viewer://zoom/fit", v.vp.FitMode, false},
		)
		if cur.Kind == "staged" {
			pinLbl := "📌 " + cat.ViewerBtnPin
			if cur.Pinned {
				pinLbl = "📌 " + cat.ViewerBtnPinned
			}
			specs = append(specs, spec{"hd:pin", pinLbl, "viewer://item/pin", cur.Pinned, false})
		}
		specs = append(specs, spec{"hd:delete", "🗑 " + cat.BtnDelete, "viewer://item/delete", false, true})
	}
	specs = append(specs, spec{"hd:close", "✕ " + cat.BtnClose, "viewer://close", false, true})

	// Lay out buttons right-to-left in the top toolbar so metadata gets all remaining left width.
	minBtnW := scaleDPI(30, v.dpi)
	rightX := v.clientW - margin
	topBtns := make([]hdButton, 0, len(specs))
	for i := len(specs) - 1; i >= 0; i-- {
		sp := specs[i]
		tw := measureTextW(v.memDC, v.fontBld, sp.lbl)
		bw := max(minBtnW, tw+padX*2)
		if rightX-bw < margin && len(topBtns) > 0 {
			break
		}
		bx := rightX - bw
		topBtns = append(topBtns, hdButton{
			ID: sp.id, Label: sp.lbl, ActionURI: sp.uri,
			Active: sp.active, Danger: sp.danger,
			X: bx, Y: btnY, W: bw, H: btnH,
		})
		rightX = bx - gap
	}
	for i := len(topBtns) - 1; i >= 0; i-- {
		v.buttons = append(v.buttons, topBtns[i])
	}
	metaRightLimit = max(margin, rightX)

	// Optional filmstrip row in bottom bar when multiple images exist.
	if len(v.st.Items) > 1 {
		filmY := v.clientH - botH + scaleDPI(6, v.dpi)
		filmH := scaleDPI(24, v.dpi)
		fx := margin
		maxFilmX := v.clientW - margin
		for i, it := range v.st.Items {
			pin := ""
			if it.Pinned {
				pin = "📌"
			}
			name := it.Name
			if len([]rune(name)) > 20 {
				rs := []rune(name)
				name = string(rs[:19]) + "…"
			}
			lbl := fmt.Sprintf("#%d%s %s", i+1, pin, name)
			if i == v.st.Selected {
				lbl = "▶ " + lbl
			}
			bw := measureTextW(v.memDC, v.fontSm, lbl) + scaleDPI(16, v.dpi)
			if fx+bw > maxFilmX && fx > margin {
				break
			}
			bw = min(bw, max(scaleDPI(48, v.dpi), maxFilmX-fx))
			v.buttons = append(v.buttons, hdButton{
				ID:        "hd:film:" + strconv.Itoa(i),
				Label:     lbl,
				ActionURI: "viewer://nav/select/" + strconv.Itoa(i),
				Active:    i == v.st.Selected,
				X:         fx, Y: filmY, W: bw, H: filmH,
			})
			fx += bw + gap
		}
	}
	return metaRightLimit
}

func (v *winHDViewer) paintFrame(hdc uintptr) {
	var rc winRect
	_, _, _ = procGetClientRect.Call(v.hwnd, uintptr(unsafe.Pointer(&rc)))
	v.clientW, v.clientH = int(rc.Right-rc.Left), int(rc.Bottom-rc.Top)
	if !v.ensureBackbuffer(hdc, v.clientW, v.clientH) {
		return
	}
	cat := i18n.Lookup(v.st.Config.Language)
	topH, botH, cw, ch := v.canvasMetrics()
	stride := v.bufW * 4
	metaRight := v.layoutButtons(cat)

	// --- Pass 1: Direct CPU writes into 32-bit BGRA backbuffer ---
	barBg := bgraColor(0x1A, 0x1F, 0x2B)
	borderCol := bgraColor(0x2D, 0x37, 0x48)
	fillRectBGRA(v.dibPix, stride, v.bufW, v.bufH, 0, 0, v.bufW, topH, barBg)
	fillRectBGRA(v.dibPix, stride, v.bufW, v.bufH, 0, topH-1, v.bufW, 1, borderCol)

	botY := max(topH, v.bufH-botH)
	fillRectBGRA(v.dibPix, stride, v.bufW, v.bufH, 0, botY, v.bufW, v.bufH-botY, barBg)
	fillRectBGRA(v.dibPix, stride, v.bufW, v.bufH, 0, botY, v.bufW, 1, borderCol)

	BlitHDCanvasBGRA(v.dibPix, stride, v.bufW, v.bufH, 0, topH, cw, ch, v.curImg, &v.scaledCache, &v.vp)

	// Button pill fills, borders, and hover accent underlines
	btnBg := bgraColor(0x25, 0x2C, 0x3B)
	btnBdr := bgraColor(0x37, 0x41, 0x55)
	btnHoverBg := bgraColor(0x2E, 0x3A, 0x52)
	btnActBg := bgraColor(0x1B, 0x3A, 0x56)
	btnDangerHover := bgraColor(0x4C, 0x1D, 0x29)
	accentCol := bgraColor(0x38, 0xBD, 0xF8)
	dangerCol := bgraColor(0xF4, 0x3F, 0x5E)

	for _, b := range v.buttons {
		hov := b.ID == v.hoveredBtnID
		fill, bdr := btnBg, btnBdr
		if b.Active {
			fill, bdr = btnActBg, accentCol
		}
		if hov {
			if b.Danger {
				fill, bdr = btnDangerHover, dangerCol
			} else {
				fill, bdr = btnHoverBg, accentCol
			}
		}
		fillRectBGRA(v.dibPix, stride, v.bufW, v.bufH, b.X, b.Y, b.W, b.H, fill)
		strokeRectBGRA(v.dibPix, stride, v.bufW, v.bufH, b.X, b.Y, b.W, b.H, 1, bdr)
		if hov {
			ul := accentCol
			if b.Danger {
				ul = dangerCol
			}
			fillRectBGRA(v.dibPix, stride, v.bufW, v.bufH, b.X+2, b.Y+b.H-2, max(0, b.W-4), 2, ul)
		}
	}

	// --- Pass 2: GDI ClearType text pass over updated DIB ---
	_, _, _ = procGdiFlush.Call()
	_, _, _ = procSetBkMode.Call(v.memDC, bkTransparent)

	colText := gdiColor(0xE2, 0xE8, 0xF0)
	colMuted := gdiColor(0x94, 0xA3, 0xB8)
	colAccent := gdiColor(0x38, 0xBD, 0xF8)
	colOK := gdiColor(0x34, 0xD3, 0x99)
	colWarn := gdiColor(0xFB, 0xBF, 0x24)
	colDanger := gdiColor(0xFB, 0x71, 0x85)

	margin := scaleDPI(14, v.dpi)
	cur := v.currentItem()
	if cur != nil {
		title := fmt.Sprintf("[%d/%d] %s", v.st.Selected+1, len(v.st.Items), cur.Name)
		metaParts := make([]string, 0, 4)
		if cur.Width > 0 && cur.Height > 0 {
			metaParts = append(metaParts, fmt.Sprintf("%d×%d", cur.Width, cur.Height))
		}
		if cur.Bytes > 0 {
			metaParts = append(metaParts, fmtBytes(cur.Bytes))
		}
		if cur.EstTokens > 0 {
			metaParts = append(metaParts, fmt.Sprintf("~%d %s", cur.EstTokens, cat.UnitTokShort))
		}
		metaParts = append(metaParts, v.zoomLabel(cat))
		meta := strings.Join(metaParts, " · ")

		avail := max(0, metaRight-margin)
		if avail > scaleDPI(40, v.dpi) {
			tw := min(avail, measureTextW(v.memDC, v.fontBld, title)+scaleDPI(12, v.dpi))
			drawTextRectW(v.memDC, v.fontBld, colAccent, title, margin, 0, tw, topH, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix|dtEndEllips)
			remX := margin + tw + scaleDPI(6, v.dpi)
			if remW := metaRight - remX; remW > scaleDPI(40, v.dpi) {
				drawTextRectW(v.memDC, v.fontReg, colMuted, meta, remX, 0, remW, topH, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix|dtEndEllips)
			}
		}
	} else {
		drawTextRectW(v.memDC, v.fontBld, colAccent, cat.ViewerTitle, margin, 0, max(0, metaRight-margin), topH, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix|dtEndEllips)
	}

	// Draw button labels
	for _, b := range v.buttons {
		col := colText
		if b.Danger {
			col = colDanger
		} else if b.Active {
			col = colAccent
		}
		f := v.fontBld
		if strings.HasPrefix(b.ID, "hd:film:") {
			f = v.fontSm
		}
		drawTextRectW(v.memDC, f, col, b.Label, b.X+2, b.Y, max(0, b.W-4), b.H, dtCenter|dtVCenter|dtSingleLine|dtNoPrefix|dtEndEllips)
	}

	// Empty or decode error fallback message centered on canvas
	if cur == nil {
		drawTextRectW(v.memDC, v.fontReg, colMuted, cat.Tab3MediaEmpty, margin, topH, max(0, cw-margin*2), ch, dtCenter|dtVCenter|dtSingleLine|dtNoPrefix|dtEndEllips)
	} else if v.curErr != nil || v.curImg == nil {
		msg := "⚠ " + cat.LightboxDecodeError + " · " + cur.Name
		drawTextRectW(v.memDC, v.fontBld, colWarn, msg, margin, topH, max(0, cw-margin*2), ch, dtCenter|dtVCenter|dtSingleLine|dtNoPrefix|dtEndEllips)
	}

	// Bottom status & hint row
	footH := scaleDPI(30, v.dpi)
	footY := v.bufH - footH
	hint := hdFooterHint(v.st.Config.Language)
	if stMsg := strings.TrimSpace(v.st.StatusMsg); stMsg != "" {
		stText := "✓ " + stMsg
		stW := min(max(0, v.bufW-margin*2), measureTextW(v.memDC, v.fontSm, stText)+scaleDPI(16, v.dpi))
		drawTextRectW(v.memDC, v.fontSm, colOK, stText, margin, footY, stW, footH, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix|dtEndEllips)
		if remX := margin + stW + scaleDPI(8, v.dpi); v.bufW-margin-remX > scaleDPI(80, v.dpi) {
			drawTextRectW(v.memDC, v.fontSm, colMuted, "·  "+hint, remX, footY, v.bufW-margin-remX, footH, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix|dtEndEllips)
		}
	} else {
		drawTextRectW(v.memDC, v.fontSm, colMuted, hint, margin, footY, max(0, v.bufW-margin*2), footH, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix|dtEndEllips)
	}

	// --- Pass 3: Single flicker-free BitBlt to window DC ---
	_, _, _ = procBitBlt.Call(hdc, 0, 0, uintptr(v.bufW), uintptr(v.bufH), v.memDC, 0, 0, srcCopy)
}

func (v *winHDViewer) hitButton(x, y int) (hdButton, bool) {
	for i := len(v.buttons) - 1; i >= 0; i-- {
		if v.buttons[i].Contains(x, y) {
			return v.buttons[i], true
		}
	}
	return hdButton{}, false
}

func (v *winHDViewer) inCanvas(x, y int) bool {
	topH, botH, _, _ := v.canvasMetrics()
	return x >= 0 && x < v.clientW && y >= topH && y < v.clientH-botH
}

func (v *winHDViewer) isPannable() bool {
	if v.curImg == nil {
		return false
	}
	_, _, cw, ch := v.canvasMetrics()
	return v.vp.IsPannable(v.curImg.W, v.curImg.H, cw, ch)
}

func (v *winHDViewer) redraw(hwnd uintptr) {
	v.updateWindowTitle(hwnd)
	_, _, _ = procInvalidateRect.Call(hwnd, 0, 0)
}

func (v *winHDViewer) execAction(hwnd uintptr, uri string) {
	if rest, ok := strings.CutPrefix(uri, "viewer://nav/select/"); ok {
		if idx, err := strconv.Atoi(rest); err == nil && v.st.selectItem(idx) {
			v.loadCurrentImage(true)
			v.redraw(hwnd)
		}
		return
	}
	_, _, cw, ch := v.canvasMetrics()
	switch uri {
	case "viewer://close":
		_, _, _ = procDestroyWindow.Call(hwnd)
	case "viewer://nav/prev":
		if v.st.stepItem(-1) {
			v.loadCurrentImage(true)
			v.redraw(hwnd)
		}
	case "viewer://nav/next":
		if v.st.stepItem(1) {
			v.loadCurrentImage(true)
			v.redraw(hwnd)
		}
	case "viewer://zoom/in":
		if v.curImg != nil && v.vp.StepZoom(1, v.curImg.W, v.curImg.H, cw, ch) {
			v.st.StatusMsg = v.zoomLabel(i18n.Lookup(v.st.Config.Language))
			v.redraw(hwnd)
		}
	case "viewer://zoom/out":
		if v.curImg != nil && v.vp.StepZoom(-1, v.curImg.W, v.curImg.H, cw, ch) {
			v.st.StatusMsg = v.zoomLabel(i18n.Lookup(v.st.Config.Language))
			v.redraw(hwnd)
		}
	case "viewer://zoom/fit":
		if v.curImg != nil {
			v.vp.SetFit()
			v.st.StatusMsg = v.zoomLabel(i18n.Lookup(v.st.Config.Language))
			v.redraw(hwnd)
		}
	case "viewer://zoom/actual":
		if v.curImg != nil {
			v.vp.ZoomToAt(1.0, cw/2, ch/2, v.curImg.W, v.curImg.H, cw, ch)
			v.st.StatusMsg = "1:1 (100%)"
			v.redraw(hwnd)
		}
	case "viewer://item/pin":
		if v.st.togglePin() {
			v.redraw(hwnd)
		}
	case "viewer://item/delete":
		if v.st.deleteSelected() {
			if v.st.QuitRequested || len(v.st.Items) == 0 {
				_, _, _ = procDestroyWindow.Call(hwnd)
				return
			}
			v.loadCurrentImage(true)
			v.redraw(hwnd)
		}
	}
}

func keyDownMod(vk uintptr) bool {
	s, _, _ := procGetKeyState.Call(vk)
	return int16(s) < 0
}

func (v *winHDViewer) handleKeyDown(hwnd uintptr, vk uintptr) {
	ctrl := keyDownMod(vkControl)
	shift := keyDownMod(vkShift)
	_, _, cw, ch := v.canvasMetrics()
	panDelta := float64(scaleDPI(96, v.dpi))

	if ctrl {
		if vk == 'W' || vk == 'C' || vk == 'Q' {
			v.execAction(hwnd, "viewer://close")
		} else if vk == '0' {
			v.execAction(hwnd, "viewer://zoom/fit")
		} else if vk == '1' {
			v.execAction(hwnd, "viewer://zoom/actual")
		} else if vk == vkOemPlus || vk == vkAdd {
			v.execAction(hwnd, "viewer://zoom/in")
		} else if vk == vkOemMinus || vk == vkSubtract {
			v.execAction(hwnd, "viewer://zoom/out")
		}
		return
	}

	switch vk {
	case vkEscape, vkReturn, 'Q':
		v.execAction(hwnd, "viewer://close")
	case vkDelete, vkBack, 'X':
		v.execAction(hwnd, "viewer://item/delete")
	case vkTab:
		if shift {
			v.execAction(hwnd, "viewer://nav/prev")
		} else {
			v.execAction(hwnd, "viewer://nav/next")
		}
	case vkPrior, vkOem4:
		v.execAction(hwnd, "viewer://nav/prev")
	case vkNext, vkOem6, 'N':
		v.execAction(hwnd, "viewer://nav/next")
	case vkOemPlus, vkAdd:
		v.execAction(hwnd, "viewer://zoom/in")
	case vkOemMinus, vkSubtract:
		v.execAction(hwnd, "viewer://zoom/out")
	case '0', 'F', vkHome:
		v.execAction(hwnd, "viewer://zoom/fit")
	case vkSpace, 'Z':
		if v.curImg != nil {
			v.vp.ToggleFitOrActualAt(cw/2, ch/2, v.curImg.W, v.curImg.H, cw, ch)
			v.st.StatusMsg = v.zoomLabel(i18n.Lookup(v.st.Config.Language))
			v.redraw(hwnd)
		}
	case 'P':
		v.execAction(hwnd, "viewer://item/pin")
	case vkLeft, 'H':
		if v.isPannable() {
			if v.vp.PanByPixels(panDelta, 0, v.curImg.W, v.curImg.H, cw, ch) {
				v.redraw(hwnd)
			}
		} else {
			v.execAction(hwnd, "viewer://nav/prev")
		}
	case vkRight, 'L':
		if v.isPannable() {
			if v.vp.PanByPixels(-panDelta, 0, v.curImg.W, v.curImg.H, cw, ch) {
				v.redraw(hwnd)
			}
		} else {
			v.execAction(hwnd, "viewer://nav/next")
		}
	case vkUp, 'K':
		if v.isPannable() {
			if v.vp.PanByPixels(0, panDelta, v.curImg.W, v.curImg.H, cw, ch) {
				v.redraw(hwnd)
			}
		} else {
			v.execAction(hwnd, "viewer://nav/prev")
		}
	case vkDown, 'J':
		if v.isPannable() {
			if v.vp.PanByPixels(0, -panDelta, v.curImg.W, v.curImg.H, cw, ch) {
				v.redraw(hwnd)
			}
		} else {
			v.execAction(hwnd, "viewer://nav/next")
		}
	case 'W':
		if v.isPannable() && v.vp.PanByPixels(0, panDelta, v.curImg.W, v.curImg.H, cw, ch) {
			v.redraw(hwnd)
		}
	case 'S':
		if v.isPannable() && v.vp.PanByPixels(0, -panDelta, v.curImg.W, v.curImg.H, cw, ch) {
			v.redraw(hwnd)
		}
	case 'A':
		if v.isPannable() && v.vp.PanByPixels(panDelta, 0, v.curImg.W, v.curImg.H, cw, ch) {
			v.redraw(hwnd)
		}
	case 'D':
		if v.isPannable() {
			if v.vp.PanByPixels(-panDelta, 0, v.curImg.W, v.curImg.H, cw, ch) {
				v.redraw(hwnd)
			}
		} else {
			v.execAction(hwnd, "viewer://item/delete")
		}
	default:
		if vk >= '1' && vk <= '9' {
			if len(v.st.Items) <= 1 && vk == '1' {
				v.execAction(hwnd, "viewer://zoom/actual")
			} else if v.st.selectItem(int(vk - '1')) {
				v.loadCurrentImage(true)
				v.redraw(hwnd)
			}
		}
	}
}

func winHDWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	var v *winHDViewer
	if val, ok := hdViewerMap.Load(hwnd); ok {
		v = val.(*winHDViewer)
	} else if hdCreating != nil {
		v = hdCreating
		v.hwnd = hwnd
		hdViewerMap.Store(hwnd, v)
	}
	if v == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	}

	switch msg {
	case wmEraseBkgnd:
		return 1

	case wmSize:
		v.clientW, v.clientH = lowordS16(lParam), hiwordS16(lParam)
		if v.curImg != nil {
			_, _, cw, ch := v.canvasMetrics()
			v.vp.ClampPan(v.curImg.W, v.curImg.H, cw, ch)
		}
		v.redraw(hwnd)
		return 0

	case wmDPIChanged:
		if nd := int(wParam & 0xFFFF); nd >= 72 && nd <= 480 {
			v.dpi = nd
			v.rebuildFonts()
			v.redraw(hwnd)
		}
		return 0

	case wmPaint:
		var ps winPaintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			v.paintFrame(hdc)
			_, _, _ = procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		}
		return 0

	case wmSetCursor:
		if lowordS16(lParam) == htClient {
			cur := v.curArrow
			if v.dragging {
				cur = v.curSizeAll
			} else if v.hoveredBtnID != "" {
				cur = v.curHand
			} else if v.isPannable() {
				cur = v.curSizeAll
			}
			if cur != 0 {
				_, _, _ = procSetCursor.Call(cur)
				return 1
			}
		}

	case wmMouseMove:
		mx, my := lowordS16(lParam), hiwordS16(lParam)
		if !v.trackingLeave {
			tme := winTrackMouseEvent{DwFlags: tmeLeave, HwndTrack: hwnd}
			tme.CbSize = uint32(unsafe.Sizeof(tme))
			_, _, _ = procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			v.trackingLeave = true
		}
		if v.dragging {
			dx, dy := float64(mx-v.dragLastX), float64(my-v.dragLastY)
			v.dragLastX, v.dragLastY = mx, my
			if v.curImg != nil {
				_, _, cw, ch := v.canvasMetrics()
				if v.vp.PanByPixels(dx, dy, v.curImg.W, v.curImg.H, cw, ch) {
					_, _, _ = procInvalidateRect.Call(hwnd, 0, 0)
				}
			}
			return 0
		}
		nh := ""
		if b, ok := v.hitButton(mx, my); ok {
			nh = b.ID
		}
		if nh != v.hoveredBtnID {
			v.hoveredBtnID = nh
			_, _, _ = procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0

	case wmMouseLeave:
		v.trackingLeave = false
		if v.hoveredBtnID != "" {
			v.hoveredBtnID = ""
			_, _, _ = procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0

	case wmLButtonDown:
		_, _, _ = procSetFocus.Call(hwnd)
		mx, my := lowordS16(lParam), hiwordS16(lParam)
		if b, ok := v.hitButton(mx, my); ok {
			v.execAction(hwnd, b.ActionURI)
			return 0
		}
		if v.inCanvas(mx, my) && v.isPannable() {
			v.dragging, v.dragLastX, v.dragLastY = true, mx, my
			_, _, _ = procSetCapture.Call(hwnd)
			if v.curSizeAll != 0 {
				_, _, _ = procSetCursor.Call(v.curSizeAll)
			}
		}
		return 0

	case wmLButtonUp:
		if v.dragging {
			v.dragging = false
			_, _, _ = procReleaseCapture.Call()
		}
		return 0

	case wmCaptureChanged:
		v.dragging = false
		return 0

	case wmLButtonDblClk:
		mx, my := lowordS16(lParam), hiwordS16(lParam)
		if b, ok := v.hitButton(mx, my); ok {
			if b.ActionURI == "viewer://zoom/in" || b.ActionURI == "viewer://zoom/out" || b.ActionURI == "viewer://nav/prev" || b.ActionURI == "viewer://nav/next" {
				v.execAction(hwnd, b.ActionURI)
			}
			return 0
		}
		if v.inCanvas(mx, my) && v.curImg != nil {
			topH, _, cw, ch := v.canvasMetrics()
			v.vp.ToggleFitOrActualAt(mx, my-topH, v.curImg.W, v.curImg.H, cw, ch)
			v.st.StatusMsg = v.zoomLabel(i18n.Lookup(v.st.Config.Language))
			v.redraw(hwnd)
		}
		return 0

	case wmMouseWheel:
		if v.curImg == nil {
			return 0
		}
		delta := hiwordS16(wParam)
		if delta == 0 {
			return 0
		}
		pt := winPoint{int32(lowordS16(lParam)), int32(hiwordS16(lParam))}
		_, _, _ = procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
		topH, _, cw, ch := v.canvasMetrics()
		cx := min(cw, max(0, int(pt.X)))
		cy := min(ch, max(0, int(pt.Y)-topH))
		factor := math.Pow(1.22, float64(delta)/120.0)
		v.vp.ZoomByFactorAt(factor, cx, cy, v.curImg.W, v.curImg.H, cw, ch)
		v.st.StatusMsg = v.zoomLabel(i18n.Lookup(v.st.Config.Language))
		v.redraw(hwnd)
		return 0

	case wmMouseHWheel:
		if v.curImg != nil && v.isPannable() {
			delta := hiwordS16(wParam)
			_, _, cw, ch := v.canvasMetrics()
			step := -float64(delta) / 120.0 * float64(scaleDPI(96, v.dpi))
			if v.vp.PanByPixels(step, 0, v.curImg.W, v.curImg.H, cw, ch) {
				v.redraw(hwnd)
			}
		}
		return 0

	case wmKeyDown:
		v.handleKeyDown(hwnd, wParam)
		return 0

	case wmAppReload:
		prevPath := ""
		if cur := v.currentItem(); cur != nil {
			prevPath = cur.Path
		}
		v.st.Reload()
		newPath := ""
		if cur := v.currentItem(); cur != nil {
			newPath = cur.Path
		}
		v.loadCurrentImage(newPath != prevPath)
		v.redraw(hwnd)
		return 0

	case wmAppClose, wmClose:
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0

	case wmDestroy:
		v.setHWND(0)
		v.destroyResources()
		if v.prevFg != 0 {
			if ok, _, _ := procIsWindow.Call(v.prevFg); ok != 0 {
				_, _, _ = procSetForegroundWindow.Call(v.prevFg)
			}
		}
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}
