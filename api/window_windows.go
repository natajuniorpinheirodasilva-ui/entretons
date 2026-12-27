package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"github.com/jchv/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

// The window of the app: Windows' own web engine (WebView2) inside a window of ours, which is what lets
// us ask what to do when it is closed. The page side is in web/src/components/AppWindow.tsx.

const (
	windowClass = "EntretonsWindow"

	wmDestroy       = 0x0002
	wmMove          = 0x0003
	wmSize          = 0x0005
	wmSetFocus      = 0x0007
	wmClose         = 0x0010
	wmGetMinMaxInfo = 0x0024
	wmTimer         = 0x0113
	wmLButtonUp     = 0x0202
	wmRButtonUp     = 0x0205
	wmDpiChanged    = 0x02E0
	wmShow          = 0x8000 + 1 // another click on the shortcut
	wmTray          = 0x8000 + 2 // the icon by the clock
	wmQuitNow       = 0x8000 + 3

	swHide    = 0
	swShow    = 5
	swRestore = 9

	menuOpen = 1
	menuQuit = 2
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
)

// The directive keeps what the pointers in args point to alive, and in place, during the call.
//
//go:uintptrescapes
func call(dll *windows.LazyDLL, name string, args ...uintptr) uintptr {
	r, _, _ := dll.NewProc(name).Call(args...)
	return r
}

func text(s string) *uint16 { return windows.StringToUTF16Ptr(s) }

type wndClass struct {
	size, style                        uint32
	proc                               uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background uintptr
	menuName, className                *uint16
	smallIcon                          uintptr
}

type point struct{ x, y int32 }

type rect struct{ left, top, right, bottom int32 }

type winMessage struct {
	window         uintptr
	message        uint32
	wParam, lParam uintptr
	time           uint32
	at             point
}

type minMaxInfo struct{ reserved, maxSize, maxPosition, minTrack, maxTrack point }

type trayIcon struct {
	size             uint32
	window           uintptr
	id, flags        uint32
	message          uint32
	icon             uintptr
	tip              [128]uint16
	state, stateMask uint32
	info             [256]uint16
	version          uint32
	infoTitle        [64]uint16
	infoFlags        uint32
	guid             windows.GUID
	balloonIcon      uintptr
}

type appWindow struct {
	handle uintptr
	icon   uintptr
	web    *edge.Chromium // nil until it is ready
	shown  bool
	asked  bool // to close, with no answer from the page yet
	inTray bool
}

// showRunning brings up the window of the app that is already open, if there is one.
func showRunning() bool {
	window := call(user32, "FindWindowW", uintptr(unsafe.Pointer(text(windowClass))), 0)
	if window == 0 {
		return false
	}
	var process uint32
	call(user32, "GetWindowThreadProcessId", window, uintptr(unsafe.Pointer(&process)))
	call(user32, "AllowSetForegroundWindow", uintptr(process))
	call(user32, "PostMessageW", window, wmShow, 0, 0)
	return true
}

// runWindow shows url until the person closes the app. dataDir is where the web engine keeps its files.
func runWindow(url, icon, dataDir string) error {
	runtime.LockOSThread()                                     // a window only hears from the thread that made it
	call(user32, "SetProcessDpiAwarenessContext", ^uintptr(3)) // sharp on any screen: per monitor, version 2

	w := &appWindow{}
	const fromFile, defaultSize, iconType = 0x10, 0x40, 1
	w.icon = call(user32, "LoadImageW", 0, uintptr(unsafe.Pointer(text(icon))), iconType, 0, 0, fromFile|defaultSize)
	small := call(user32, "LoadImageW", 0, uintptr(unsafe.Pointer(text(icon))), iconType, call(user32, "GetSystemMetrics", 49), call(user32, "GetSystemMetrics", 50), fromFile)
	instance := call(kernel32, "GetModuleHandleW", 0)
	const arrow = 32512
	class := wndClass{
		proc: windows.NewCallback(w.handleMessage), instance: instance, icon: w.icon, smallIcon: small,
		cursor: call(user32, "LoadCursorW", 0, arrow), className: windows.StringToUTF16Ptr(windowClass),
	}
	class.size = uint32(unsafe.Sizeof(class))
	if call(user32, "RegisterClassExW", uintptr(unsafe.Pointer(&class))) == 0 {
		return errors.New("o Windows não aceitou a janela")
	}

	// In the middle of the screen, without covering the taskbar.
	var area rect
	const workArea = 0x30
	call(user32, "SystemParametersInfoW", workArea, 0, uintptr(unsafe.Pointer(&area)), 0)
	dpi := int32(call(user32, "GetDpiForSystem"))
	width := min(1360*dpi/96, (area.right-area.left)*95/100)
	height := min(900*dpi/96, (area.bottom-area.top)*95/100)
	const overlapped, clipChildren = 0x00CF0000, 0x02000000
	w.handle = call(user32, "CreateWindowExW", 0, uintptr(unsafe.Pointer(text(windowClass))), uintptr(unsafe.Pointer(text("Entretons"))), overlapped|clipChildren,
		uintptr(area.left+(area.right-area.left-width)/2), uintptr(area.top+(area.bottom-area.top-height)/2), uintptr(width), uintptr(height),
		0, 0, instance, 0)
	if w.handle == 0 {
		return errors.New("o Windows não abriu a janela")
	}

	// In Portuguese whatever the language of Windows: it decides the dictionary of the spell checker. The
	// library has no option for it, only this variable, which WebView2 reads by itself.
	const extra = "WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS"
	os.Setenv(extra, strings.TrimSpace(os.Getenv(extra)+" --lang=pt-BR"))

	web := edge.NewChromium()
	web.DataPath = dataDir
	web.MessageCallback = w.fromPage
	if !web.Embed(w.handle) {
		call(user32, "DestroyWindow", w.handle)
		return errNoWebView
	}
	w.web = web
	if settings, err := web.GetSettings(); err == nil {
		settings.PutIsStatusBarEnabled(false)
		settings.PutAreDevToolsEnabled(false)
		settings.PutIsZoomControlEnabled(false) // the screens have their own: see useZoomGestures.ts
	}
	web.Resize()
	web.Show() // it starts as the window is, hidden, and then draws nothing
	web.Navigate(url)
	// It appears when the page is ready, so that it does not blink white; or after a while, whatever happens.
	call(user32, "SetTimer", w.handle, 1, 4000, 0)

	var m winMessage
	for int32(call(user32, "GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0)) > 0 {
		call(user32, "TranslateMessage", uintptr(unsafe.Pointer(&m)))
		call(user32, "DispatchMessageW", uintptr(unsafe.Pointer(&m)))
	}
	return nil
}

var errNoWebView = errors.New("falta o WebView2 neste Windows")

func (w *appWindow) handleMessage(window, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmClose:
		w.close()
		return 0
	case wmDestroy:
		w.setTray(false)
		call(user32, "PostQuitMessage", 0)
		return 0
	case wmShow:
		w.show()
		return 0
	case wmQuitNow:
		w.quit()
		return 0
	case wmTimer:
		call(user32, "KillTimer", window, wParam)
		if !w.shown {
			w.show()
		}
		return 0
	case wmTray:
		switch lParam & 0xFFFF {
		case wmLButtonUp:
			w.show()
		case wmRButtonUp:
			w.trayMenu()
		}
		return 0
	case wmGetMinMaxInfo:
		// The system owns this memory: it is not moved nor freed while we are here.
		info := *(**minMaxInfo)(unsafe.Pointer(&lParam))
		info.minTrack = point{420, 480}
		return 0
	case wmDpiChanged:
		to := *(**rect)(unsafe.Pointer(&lParam))
		const noZOrder, noActivate = 0x4, 0x10
		call(user32, "SetWindowPos", window, 0, uintptr(to.left), uintptr(to.top), uintptr(to.right-to.left), uintptr(to.bottom-to.top), noZOrder|noActivate)
		return 0
	}
	if w.web != nil {
		switch msg {
		case wmSize:
			w.web.Resize()
		case wmMove:
			w.web.NotifyParentWindowPositionChanged()
		case wmSetFocus:
			w.web.Focus()
		}
	}
	return call(user32, "DefWindowProcW", window, msg, wParam, lParam)
}

// close asks the page, which shows the choices. Closing again while it does not answer closes for real.
func (w *appWindow) close() {
	if w.web == nil || w.asked {
		w.quit()
		return
	}
	if call(user32, "IsIconic", w.handle) != 0 {
		w.show()
	}
	w.asked = true
	w.web.Eval(`window.entretons ? window.entretons.ask() : window.chrome.webview.postMessage("quit")`)
}

func (w *appWindow) quit() {
	call(user32, "DestroyWindow", w.handle)
}

func (w *appWindow) fromPage(said string) {
	switch said {
	case "asking":
		w.asked = false
	case "quit":
		call(user32, "PostMessageW", w.handle, wmQuitNow, 0, 0) // the web engine is still using what quit destroys
	case "background":
		w.setTray(true)
		call(user32, "ShowWindow", w.handle, swHide)
	case "light", "dark":
		var dark int32
		if said == "dark" {
			dark = 1
		}
		const darkTitleBar = 20
		call(dwmapi, "DwmSetWindowAttribute", w.handle, darkTitleBar, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
		if !w.shown {
			w.show()
		}
	}
}

func (w *appWindow) show() {
	command := uintptr(swShow)
	if call(user32, "IsIconic", w.handle) != 0 {
		command = swRestore
	}
	w.shown = true
	call(user32, "ShowWindow", w.handle, command)
	call(user32, "SetForegroundWindow", w.handle)
	w.setTray(false)
}

// setTray puts or takes the icon by the clock, there while the window is hidden.
func (w *appWindow) setTray(on bool) {
	if on == w.inTray {
		return
	}
	w.inTray = on
	const add, remove, withMessage, withIcon, withTip = 0, 2, 1, 2, 4
	icon := trayIcon{window: w.handle, id: 1, flags: withMessage | withIcon | withTip, message: wmTray, icon: w.icon}
	icon.size = uint32(unsafe.Sizeof(icon))
	copy(icon.tip[:], windows.StringToUTF16("Entretons"))
	action := uintptr(remove)
	if on {
		action = add
	}
	call(shell32, "Shell_NotifyIconW", action, uintptr(unsafe.Pointer(&icon)))
}

func (w *appWindow) trayMenu() {
	menu := call(user32, "CreatePopupMenu")
	defer call(user32, "DestroyMenu", menu)
	call(user32, "AppendMenuW", menu, 0, menuOpen, uintptr(unsafe.Pointer(text("Abrir o Entretons"))))
	call(user32, "AppendMenuW", menu, 0, menuQuit, uintptr(unsafe.Pointer(text("Fechar aplicativo"))))
	var at point
	call(user32, "GetCursorPos", uintptr(unsafe.Pointer(&at)))
	call(user32, "SetForegroundWindow", w.handle) // or the menu would not close with a click elsewhere
	const returnChoice = 0x100
	switch call(user32, "TrackPopupMenu", menu, returnChoice, uintptr(at.x), uintptr(at.y), 0, w.handle, 0) {
	case menuOpen:
		w.show()
	case menuQuit:
		w.web.Eval(`window.entretons ? window.entretons.quit() : window.chrome.webview.postMessage("quit")`)
	}
}

// openBrowser is for a Windows without WebView2: a window of Chrome or Edge, or else the usual browser.
func openBrowser(url string) error {
	for _, root := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
		for _, browser := range []string{`Google\Chrome\Application\chrome.exe`, `Microsoft\Edge\Application\msedge.exe`} {
			path := filepath.Join(os.Getenv(root), browser)
			if _, err := os.Stat(path); err == nil {
				return exec.Command(path, "--app="+url).Start()
			}
		}
	}
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// alert tells what went wrong to someone who has no terminal to read it in.
func alert(message string) {
	const iconError = 0x10
	call(user32, "MessageBoxW", 0, uintptr(unsafe.Pointer(text(message))), uintptr(unsafe.Pointer(text("Entretons"))), iconError)
}
