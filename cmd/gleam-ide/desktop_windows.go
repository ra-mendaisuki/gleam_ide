//go:build windows

package main

import (
	_ "embed"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"syscall"
	"unsafe"

	"gleam-ide/internal/server"
)

//go:embed gleam_ide.ico
var embeddedICO []byte

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")

	procCoInitializeEx               = ole32.NewProc("CoInitializeEx")
	procCoCreateInstance             = ole32.NewProc("CoCreateInstance")
	procCoTaskMemFree                = ole32.NewProc("CoTaskMemFree")
	procSetProcessDpiAwarenessCtx    = user32.NewProc("SetProcessDpiAwarenessContext")
	procRegisterClassExW             = user32.NewProc("RegisterClassExW")
	procCreateWindowExW              = user32.NewProc("CreateWindowExW")
	procDefWindowProcW               = user32.NewProc("DefWindowProcW")
	procShowWindow                   = user32.NewProc("ShowWindow")
	procUpdateWindow                 = user32.NewProc("UpdateWindow")
	procGetMessageW                  = user32.NewProc("GetMessageW")
	procTranslateMessage             = user32.NewProc("TranslateMessage")
	procDispatchMessageW             = user32.NewProc("DispatchMessageW")
	procPostMessageW                 = user32.NewProc("PostMessageW")
	procPostQuitMessage              = user32.NewProc("PostQuitMessage")
	procDestroyWindow                = user32.NewProc("DestroyWindow")
	procGetClientRect                = user32.NewProc("GetClientRect")
	procGetWindowRect                = user32.NewProc("GetWindowRect")
	procSetWindowTextW               = user32.NewProc("SetWindowTextW")
	procSetWindowLongPtrW            = user32.NewProc("SetWindowLongPtrW")
	procGetWindowLongPtrW            = user32.NewProc("GetWindowLongPtrW")
	procSetWindowPos                 = user32.NewProc("SetWindowPos")
	procSystemParametersInfoW        = user32.NewProc("SystemParametersInfoW")
	procGetFocus                     = user32.NewProc("GetFocus")
	procSetFocus                     = user32.NewProc("SetFocus")
	procGetWindow                    = user32.NewProc("GetWindow")
	procIsChild                      = user32.NewProc("IsChild")
	procLoadCursorW                  = user32.NewProc("LoadCursorW")
	procLoadImageW                   = user32.NewProc("LoadImageW")
	procCreateIconFromResourceEx     = user32.NewProc("CreateIconFromResourceEx")
	procSendMessageW                 = user32.NewProc("SendMessageW")
	procMessageBoxW                  = user32.NewProc("MessageBoxW")
	procGetModuleHandleW             = kernel32.NewProc("GetModuleHandleW")
	procCreateSolidBrush             = gdi32.NewProc("CreateSolidBrush")
	procDwmSetWindowAttribute        = dwmapi.NewProc("DwmSetWindowAttribute")
	procSHBrowseForFolderW           = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDListW         = shell32.NewProc("SHGetPathFromIDListW")
	procSHCreateItemFromParsingName  = shell32.NewProc("SHCreateItemFromParsingName")
)

const (
	wmDestroy       = 0x0002
	wmMove          = 0x0003
	wmSize          = 0x0005
	wmSetFocus      = 0x0007
	wmClose         = 0x0010
	wmSetIcon       = 0x0080
	wmMoving        = 0x0216
	wmAppDispatch   = 0x8001 // WM_APP + 1: execute queued UI-thread closure

	wsOverlappedWindow = 0x00CF0000
	wsPopup            = 0x80000000
	wsVisible          = 0x10000000
	swShow             = 5
	idcArrow           = 32512
	imageIcon          = 1
	iconSmall          = 0
	iconBig            = 1
	spiGetWorkArea     = 0x0030
	gwlStyle           = ^uintptr(15) // GWL_STYLE = -16
	swpFrameChanged    = 0x0020
	swpNoOwnerZOrder   = 0x0200
	swpNoZOrder        = 0x0004
	gwChild            = 5

	dwmwaUseImmersiveDarkMode = 20
	dwmwaCaptionColor         = 35

	bifReturnOnlyFSDirs = 0x0001
	bifNewDialogStyle   = 0x0040
	bffmInitialized     = 1
	bffmSetSelectionW   = 0x0467 // WM_USER + 103

	fosNoChangeDir     = 0x00000008
	fosPickFolders     = 0x00000020
	fosForceFileSystem = 0x00000040
	fosPathMustExist   = 0x00000800
	sigdnFileSysPath   = 0x80058000
)

type winGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	clsidFileOpenDialog = winGUID{0xDC1C5A9C, 0xE88A, 0x4DDE, [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	iidIFileOpenDialog  = winGUID{0xD57C7288, 0xD4AD, 0x4768, [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}
	iidIShellItem       = winGUID{0x43826D1E, 0xE718, 0x42EE, [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type winRect struct {
	Left, Top, Right, Bottom int32
}

type winPoint struct {
	X, Y int32
}

type winMsg struct {
	HWND    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      winPoint
}

type browseInfoW struct {
	hwndOwner      uintptr
	pidlRoot       uintptr
	pszDisplayName *uint16
	lpszTitle      *uint16
	ulFlags        uint32
	lpfn           uintptr
	lParam         uintptr
	iImage         int32
}

type comVtbl struct {
	QueryInterface uintptr
	AddRef         uintptr
	Release        uintptr
	Invoke         uintptr
}

type comCallbackObj struct {
	vtbl *comVtbl
}

// Package-level state pinned so Go's GC never collects active Win32 / WebView2 COM callbacks.
var (
	uiMu             sync.Mutex
	uiTasks          []func()
	mainHWND         uintptr
	wvController     uintptr
	wvCore           uintptr
	envCompletedObj  *comCallbackObj
	ctrlCompletedObj *comCallbackObj
	isFullscreen     bool
	savedWindowRect  winRect
	savedWindowStyle uintptr
	lastWindowTitle  string
)

func enqueueUITask(fn func()) {
	uiMu.Lock()
	uiTasks = append(uiTasks, fn)
	hwnd := mainHWND
	uiMu.Unlock()
	if hwnd != 0 {
		procPostMessageW.Call(hwnd, wmAppDispatch, 0, 0)
	}
}

func drainUITasks() {
	for {
		uiMu.Lock()
		if len(uiTasks) == 0 {
			uiMu.Unlock()
			return
		}
		task := uiTasks[0]
		uiTasks = uiTasks[1:]
		uiMu.Unlock()
		task()
	}
}

func findWebView2RuntimeDLL() string {
	bases := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "EdgeWebView", "Application"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "EdgeWebView", "Application"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "EdgeWebView", "Application"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application"),
	}
	archDirs := []string{"x64"}
	switch runtime.GOARCH {
	case "arm64":
		archDirs = []string{"arm64", "x64"}
	case "386":
		archDirs = []string{"x86"}
	}
	for _, archDir := range archDirs {
		for _, base := range bases {
			if base == "" {
				continue
			}
			entries, err := os.ReadDir(base)
			if err != nil {
				continue
			}
			var found []string
			for _, e := range entries {
				if !e.IsDir() || len(e.Name()) == 0 || e.Name()[0] < '0' || e.Name()[0] > '9' {
					continue
				}
				cand := filepath.Join(base, e.Name(), "EBWebView", archDir, "EmbeddedBrowserWebView.dll")
				if _, err := os.Stat(cand); err == nil {
					found = append(found, cand)
				}
			}
			if len(found) > 0 {
				sort.Strings(found)
				return found[len(found)-1]
			}
		}
	}
	return ""
}

func showNativeMessageBox(title, message string, flags uintptr) int {
	tPtr, _ := syscall.UTF16PtrFromString(title)
	mPtr, _ := syscall.UTF16PtrFromString(message)
	ret, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(mPtr)), uintptr(unsafe.Pointer(tPtr)), flags)
	return int(ret)
}

func runBrowserFallbackDialog(targetURL string) error {
	const (
		mbYesNo           = 0x00000004
		mbOK              = 0x00000000
		mbIconWarning     = 0x00000030
		mbIconInformation = 0x00000040
		idYes             = 6
	)
	msg := "ネイティブデスクトップウィンドウの表示に必要な「Microsoft Edge WebView2 Runtime」がシステム上で見つかりませんでした。\n\n" +
		"既定の Web ブラウザで Gleam Studio IDE (" + targetURL + ") を開きますか？\n\n" +
		"・[はい]: 既定のブラウザで IDE を開きます\n" +
		"・[いいえ]: 終了します（デスクトップウィンドウで起動するには Microsoft 公式の Edge WebView2 Evergreen Runtime を導入してください）"
	choice := showNativeMessageBox("Gleam Studio IDE — WebView2 Runtime の確認", msg, mbYesNo|mbIconWarning)
	if choice != idYes {
		return nil
	}
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", targetURL).Start()
	runningMsg := "Gleam Studio IDE は既定のブラウザ (" + targetURL + ") で起動中です。\n\n" +
		"開発を終了してローカル IDE サーバーを停止する場合は [OK] を押してください。"
	showNativeMessageBox("Gleam Studio IDE — ローカル実行中", runningMsg, mbOK|mbIconInformation)
	return nil
}

func loadAppIcons(hInst uintptr) (hSmall, hBig uintptr) {
	// 1. Load directly from PE .rsrc Icon Group #1
	hSmall, _, _ = procLoadImageW.Call(hInst, 1, imageIcon, 32, 32, 0)
	hBig, _, _ = procLoadImageW.Call(hInst, 1, imageIcon, 64, 64, 0)
	if hSmall != 0 && hBig != 0 {
		return hSmall, hBig
	}
	// 2. Fallback: construct from embedded gleam_ide.ico bytes
	if s := extractICOFrame(embeddedICO, 32); len(s) > 0 {
		hSmall = createHIcon(s, 32, 32)
	}
	if b := extractICOFrame(embeddedICO, 64); len(b) > 0 {
		hBig = createHIcon(b, 64, 64)
	}
	return hSmall, hBig
}

func extractICOFrame(ico []byte, targetSize int) []byte {
	if len(ico) < 6 {
		return nil
	}
	count := int(binary.LittleEndian.Uint16(ico[4:6]))
	bestOff, bestLen := 0, 0
	for i := 0; i < count; i++ {
		entry := 6 + i*16
		if entry+16 > len(ico) {
			break
		}
		w := int(ico[entry])
		if w == 0 {
			w = 256
		}
		size := int(binary.LittleEndian.Uint32(ico[entry+8 : entry+12]))
		off := int(binary.LittleEndian.Uint32(ico[entry+12 : entry+16]))
		if off+size <= len(ico) {
			if bestLen == 0 || w == targetSize {
				bestOff = off
				bestLen = size
				if w == targetSize {
					break
				}
			}
		}
	}
	if bestLen == 0 {
		return nil
	}
	return ico[bestOff : bestOff+bestLen]
}

func createHIcon(frame []byte, width, height int) uintptr {
	h, _, _ := procCreateIconFromResourceEx.Call(
		uintptr(unsafe.Pointer(&frame[0])),
		uintptr(len(frame)),
		1,
		0x00030000,
		uintptr(width),
		uintptr(height),
		0,
	)
	return h
}

func releaseCOM(obj uintptr) {
	if obj == 0 {
		return
	}
	vtbl := *(*[3]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(obj))))
	syscall.SyscallN(vtbl[2], obj)
}

func utf16PtrToString(ptr uintptr) string {
	if ptr == 0 {
		return ""
	}
	base := unsafe.Pointer(ptr)
	n := 0
	for n < 32768 {
		ch := *(*uint16)(unsafe.Add(base, uintptr(n)*2))
		if ch == 0 {
			break
		}
		n++
	}
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(base), n))
}

// pickFolderModernCOM opens the modern Windows Explorer IFileOpenDialog (FOS_PICKFOLDERS)
// starting directly inside initialDir (the directory where gleam-ide.exe is stored), matching VS Code.
func pickFolderModernCOM(hwndOwner uintptr, initialDir string) (chosen string, handled bool) {
	if procCoCreateInstance.Find() != nil {
		return "", false
	}
	var dlg uintptr
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidFileOpenDialog)),
		0,
		0x17, // CLSCTX_ALL
		uintptr(unsafe.Pointer(&iidIFileOpenDialog)),
		uintptr(unsafe.Pointer(&dlg)),
	)
	if hr != 0 || dlg == 0 {
		return "", false
	}
	defer releaseCOM(dlg)

	dlgVtbl := *(*[28]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(dlg))))

	var opts uint32
	syscall.SyscallN(dlgVtbl[10], dlg, uintptr(unsafe.Pointer(&opts))) // GetOptions
	opts |= fosPickFolders | fosForceFileSystem | fosPathMustExist | fosNoChangeDir
	syscall.SyscallN(dlgVtbl[9], dlg, uintptr(opts)) // SetOptions

	titlePtr, _ := syscall.UTF16PtrFromString("フォルダーを開く — Gleam Studio IDE (IDE格納場所から選択)")
	syscall.SyscallN(dlgVtbl[17], dlg, uintptr(unsafe.Pointer(titlePtr))) // SetTitle
	okLabelPtr, _ := syscall.UTF16PtrFromString("フォルダーを開く")
	syscall.SyscallN(dlgVtbl[18], dlg, uintptr(unsafe.Pointer(okLabelPtr))) // SetOkButtonLabel

	if initialDir != "" && procSHCreateItemFromParsingName.Find() == nil {
		cleanDir := filepath.Clean(initialDir)
		if st, err := os.Stat(cleanDir); err == nil && st.IsDir() {
			dirPtr, _ := syscall.UTF16PtrFromString(cleanDir)
			var folderItem uintptr
			hrItem, _, _ := procSHCreateItemFromParsingName.Call(
				uintptr(unsafe.Pointer(dirPtr)),
				0,
				uintptr(unsafe.Pointer(&iidIShellItem)),
				uintptr(unsafe.Pointer(&folderItem)),
			)
			if hrItem == 0 && folderItem != 0 {
				syscall.SyscallN(dlgVtbl[11], dlg, folderItem)    // SetDefaultFolder
				syscall.SyscallN(dlgVtbl[12], dlg, folderItem)    // SetFolder (always starts inside IDEBaseDir!)
				syscall.SyscallN(dlgVtbl[21], dlg, folderItem, 1) // AddPlace (pins IDEBaseDir at top of left sidebar)
				releaseCOM(folderItem)
			}
		}
	}

	hrShow, _, _ := syscall.SyscallN(dlgVtbl[3], dlg, hwndOwner) // IModalWindow::Show
	if hrShow != 0 {
		// User cancelled dialog (ERROR_CANCELLED = 0x800704C7)
		return "", true
	}

	var resultItem uintptr
	hrRes, _, _ := syscall.SyscallN(dlgVtbl[20], dlg, uintptr(unsafe.Pointer(&resultItem))) // GetResult
	if hrRes != 0 || resultItem == 0 {
		return "", true
	}
	defer releaseCOM(resultItem)

	itemVtbl := *(*[10]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(resultItem))))
	var pszPath uintptr
	hrName, _, _ := syscall.SyscallN(itemVtbl[5], resultItem, sigdnFileSysPath, uintptr(unsafe.Pointer(&pszPath))) // GetDisplayName
	if hrName != 0 || pszPath == 0 {
		return "", true
	}
	defer procCoTaskMemFree.Call(pszPath)

	return utf16PtrToString(pszPath), true
}

var browseFolderInitCallback = syscall.NewCallback(func(hwnd uintptr, uMsg uint32, lParam, lpData uintptr) uintptr {
	if uMsg == bffmInitialized && lpData != 0 {
		procSendMessageW.Call(hwnd, bffmSetSelectionW, 1, lpData)
	}
	return 0
})

func resizeWebViewToClient(hwnd uintptr) {
	if wvController == 0 || hwnd == 0 {
		return
	}
	var rc winRect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	vtbl := *(*[30]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(wvController))))
	syscall.SyscallN(vtbl[6], wvController, uintptr(unsafe.Pointer(&rc))) // put_Bounds
}

// attachDesktopHooks wires native Windows OS Folder Picker, Explorer Reveal, Titlebar, Fullscreen, and Exit into IDEServer.
func attachDesktopHooks(ideServer *server.IDEServer) {
	ideServer.Desktop = server.DesktopHooks{
		IsNativeDesktop: true,
		SetWindowTitle: func(title string) {
			enqueueUITask(func() {
				if mainHWND != 0 && title != "" && title != lastWindowTitle {
					lastWindowTitle = title
					if ptr, err := syscall.UTF16PtrFromString(title); err == nil {
						procSetWindowTextW.Call(mainHWND, uintptr(unsafe.Pointer(ptr)))
					}
				}
			})
		},
		ToggleFullscreen: func() bool {
			done := make(chan bool, 1)
			enqueueUITask(func() {
				if mainHWND == 0 {
					done <- false
					return
				}
				if !isFullscreen {
					savedWindowStyle, _, _ = procGetWindowLongPtrW.Call(mainHWND, gwlStyle)
					procGetWindowRect.Call(mainHWND, uintptr(unsafe.Pointer(&savedWindowRect)))

					var screenRect winRect
					// Full monitor size via GetSystemMetrics SM_CXSCREEN(0) / SM_CYSCREEN(1)
					cx, _, _ := user32.NewProc("GetSystemMetrics").Call(0)
					cy, _, _ := user32.NewProc("GetSystemMetrics").Call(1)
					screenRect.Right = int32(cx)
					screenRect.Bottom = int32(cy)

					procSetWindowLongPtrW.Call(mainHWND, gwlStyle, wsPopup|wsVisible)
					procSetWindowPos.Call(mainHWND, 0, 0, 0, uintptr(screenRect.Right), uintptr(screenRect.Bottom), swpNoOwnerZOrder|swpFrameChanged)
					isFullscreen = true
				} else {
					procSetWindowLongPtrW.Call(mainHWND, gwlStyle, savedWindowStyle|wsVisible)
					w := savedWindowRect.Right - savedWindowRect.Left
					h := savedWindowRect.Bottom - savedWindowRect.Top
					procSetWindowPos.Call(mainHWND, 0, uintptr(savedWindowRect.Left), uintptr(savedWindowRect.Top), uintptr(w), uintptr(h), swpNoOwnerZOrder|swpNoZOrder|swpFrameChanged)
					isFullscreen = false
				}
				resizeWebViewToClient(mainHWND)
				done <- isFullscreen
			})
			return <-done
		},
		PickFolder: func(initialDir string) (string, error) {
			type res struct {
				path string
				err  error
			}
			ch := make(chan res, 1)
			enqueueUITask(func() {
				// 1. Prefer modern VS Code-style Windows Explorer Folder Picker (IFileOpenDialog) opened at initialDir (IDE directory)
				if chosen, handled := pickFolderModernCOM(mainHWND, initialDir); handled {
					ch <- res{path: chosen}
					return
				}

				// 2. Fallback: SHBrowseForFolderW pre-selected to initialDir via BFFM_SETSELECTIONW
				var dispBuf [260]uint16
				var initDirPtr *uint16
				if initialDir != "" {
					initDirPtr, _ = syscall.UTF16PtrFromString(filepath.Clean(initialDir))
				}
				caption, _ := syscall.UTF16PtrFromString("Gleam プロジェクト / ワークスペースのフォルダーを選択してください")
				bi := browseInfoW{
					hwndOwner:      mainHWND,
					pszDisplayName: &dispBuf[0],
					lpszTitle:      caption,
					ulFlags:        bifReturnOnlyFSDirs | bifNewDialogStyle,
					lpfn:           browseFolderInitCallback,
					lParam:         uintptr(unsafe.Pointer(initDirPtr)),
				}
				pidl, _, _ := procSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
				if pidl == 0 {
					ch <- res{path: ""}
					return
				}
				defer procCoTaskMemFree.Call(pidl)
				var pathBuf [520]uint16
				ok, _, _ := procSHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&pathBuf[0])))
				if ok == 0 {
					ch <- res{path: ""}
					return
				}
				ch <- res{path: syscall.UTF16ToString(pathBuf[:])}
			})
			r := <-ch
			return r.path, r.err
		},
		RevealInExplorer: func(absPath string) error {
			info, err := os.Stat(absPath)
			if err == nil && info.IsDir() {
				return exec.Command("explorer.exe", absPath).Start()
			}
			return exec.Command("explorer.exe", "/select,"+absPath).Start()
		},
		QuitApp: func() {
			enqueueUITask(func() {
				if mainHWND != 0 {
					procPostMessageW.Call(mainHWND, wmClose, 0, 0)
				}
			})
		},
	}
}

// runNativeDesktopApp creates a native Win32 Desktop Window hosting WebView2 in-process
// and runs the Win32 message loop until the user closes the IDE window.
func runNativeDesktopApp(targetURL, initialTitle string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// Enable Per-Monitor V2 HiDPI awareness (-4)
	_ = procSetProcessDpiAwarenessCtx.Find()
	if procSetProcessDpiAwarenessCtx.Addr() != 0 {
		procSetProcessDpiAwarenessCtx.Call(^uintptr(3))
	}

	procCoInitializeEx.Call(0, 0x2) // COINIT_APARTMENTTHREADED

	dllPath := findWebView2RuntimeDLL()
	if dllPath == "" {
		return runBrowserFallbackDialog(targetURL)
	}
	wvDLL := syscall.NewLazyDLL(dllPath)
	createEnvProc := wvDLL.NewProc("CreateWebViewEnvironmentWithOptionsInternal")
	if err := createEnvProc.Find(); err != nil {
		return runBrowserFallbackDialog(targetURL)
	}

	hInst, _, _ := procGetModuleHandleW.Call(0)
	hSmallIcon, hBigIcon := loadAppIcons(hInst)
	hCursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	// Calm VS Code #1e1e1e background brush so startup never flashes white!
	darkBrush, _, _ := procCreateSolidBrush.Call(0x001E1E1E)

	className, _ := syscall.UTF16PtrFromString("GleamStudioIDEDesktopWindowClass")

	wndProc := syscall.NewCallback(func(hwnd uintptr, umsg uint32, wparam, lparam uintptr) uintptr {
		switch umsg {
		case wmSize:
			resizeWebViewToClient(hwnd)
			return 0
		case wmMove, wmMoving:
			if wvController != 0 {
				vtbl := *(*[30]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(wvController))))
				syscall.SyscallN(vtbl[23], wvController) // NotifyParentWindowPositionChanged
			}
			return 0
		case wmSetFocus:
			// Preserve WebView2's currently focused DOM element (<textarea>, <input>, IME composition)!
			// Never call ICoreWebView2Controller::MoveFocus(PROGRAMMATIC) on WM_SETFOCUS, because MoveFocus
			// resets Blink's document.activeElement whenever a Windows IME popup closes or the frame regains focus.
			curFocus, _, _ := procGetFocus.Call()
			if curFocus != 0 && curFocus != hwnd {
				if isCh, _, _ := procIsChild.Call(hwnd, curFocus); isCh != 0 {
					return 0
				}
			}
			if childHWND, _, _ := procGetWindow.Call(hwnd, gwChild); childHWND != 0 {
				procSetFocus.Call(childHWND)
				return 0
			}
			return 0
		case wmAppDispatch:
			drainUITasks()
			return 0
		case wmDestroy:
			if wvController != 0 {
				vtbl := *(*[30]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(wvController))))
				syscall.SyscallN(vtbl[24], wvController) // Close
				wvController = 0
			}
			mainHWND = 0
			procPostQuitMessage.Call(0)
			return 0
		}
		ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(umsg), wparam, lparam)
		return ret
	})

	wcx := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   wndProc,
		hInstance:     hInst,
		hIcon:         hBigIcon,
		hIconSm:       hSmallIcon,
		hCursor:       hCursor,
		hbrBackground: darkBrush,
		lpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wcx)))

	// Compute centered desktop window bounds within monitor work area
	var work winRect
	procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&work)), 0)
	workW := int(work.Right - work.Left)
	workH := int(work.Bottom - work.Top)
	if workW <= 0 {
		workW = 1600
		workH = 960
	}
	winW := 1520
	if winW > workW-40 {
		winW = workW - 40
	}
	winH := 920
	if winH > workH-40 {
		winH = workH - 40
	}
	posX := int(work.Left) + (workW-winW)/2
	posY := int(work.Top) + (workH-winH)/2

	titlePtr, _ := syscall.UTF16PtrFromString(initialTitle)
	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(titlePtr)),
		wsOverlappedWindow,
		uintptr(posX),
		uintptr(posY),
		uintptr(winW),
		uintptr(winH),
		0,
		0,
		hInst,
		0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW failed")
	}
	mainHWND = hwnd

	// Apply taskbar & titlebar icons + Windows 11 Immersive Dark Titlebar (#1F1F1F)
	if hSmallIcon != 0 {
		procSendMessageW.Call(hwnd, wmSetIcon, iconSmall, hSmallIcon)
	}
	if hBigIcon != 0 {
		procSendMessageW.Call(hwnd, wmSetIcon, iconBig, hBigIcon)
	}
	if procDwmSetWindowAttribute.Find() == nil {
		darkVal := int32(1)
		procDwmSetWindowAttribute.Call(hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&darkVal)), 4)
		captionColor := uint32(0x001F1F1F)
		procDwmSetWindowAttribute.Call(hwnd, dwmwaCaptionColor, uintptr(unsafe.Pointer(&captionColor)), 4)
	}

	procShowWindow.Call(hwnd, swShow)
	procUpdateWindow.Call(hwnd)

	// Initialize WebView2 COM Environment & Controller inside mainHWND
	qi := syscall.NewCallback(func(this, riid, ppv uintptr) uintptr {
		if ppv != 0 {
			*(*uintptr)(unsafe.Pointer(ppv)) = this
		}
		return 0
	})
	addRef := syscall.NewCallback(func(this uintptr) uintptr { return 1 })
	release := syscall.NewCallback(func(this uintptr) uintptr { return 1 })

	ctrlCompletedObj = &comCallbackObj{
		vtbl: &comVtbl{
			QueryInterface: qi,
			AddRef:         addRef,
			Release:        release,
			Invoke: syscall.NewCallback(func(this, hr, controller uintptr) uintptr {
				if hr != 0 || controller == 0 {
					return 0
				}
				wvController = controller
				cVtbl := *(*[30]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(controller))))
				syscall.SyscallN(cVtbl[1], controller) // AddRef controller!

				var webview uintptr
				syscall.SyscallN(cVtbl[25], controller, uintptr(unsafe.Pointer(&webview))) // get_CoreWebView2
				if webview != 0 {
					wvCore = webview
					wVtbl := *(*[20]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(webview))))
					syscall.SyscallN(wVtbl[1], webview) // AddRef CoreWebView2!

					// Configure desktop-native WebView2 settings (disable browser status bar & browser context menu)
					var settings uintptr
					syscall.SyscallN(wVtbl[3], webview, uintptr(unsafe.Pointer(&settings))) // get_Settings
					if settings != 0 {
						sVtbl := *(*[20]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(settings))))
						syscall.SyscallN(sVtbl[10], settings, 0) // put_IsStatusBarEnabled(FALSE)
						syscall.SyscallN(sVtbl[14], settings, 0) // put_AreDefaultContextMenusEnabled(FALSE)
						syscall.SyscallN(sVtbl[2], settings)     // Release settings
					}

					resizeWebViewToClient(mainHWND)
					syscall.SyscallN(cVtbl[4], controller, 1) // put_IsVisible(TRUE)

					uriPtr, _ := syscall.UTF16PtrFromString(targetURL)
					syscall.SyscallN(wVtbl[5], webview, uintptr(unsafe.Pointer(uriPtr))) // Navigate
				}
				return 0
			}),
		},
	}

	envCompletedObj = &comCallbackObj{
		vtbl: &comVtbl{
			QueryInterface: qi,
			AddRef:         addRef,
			Release:        release,
			Invoke: syscall.NewCallback(func(this, hr, env uintptr) uintptr {
				if hr != 0 || env == 0 {
					return 0
				}
				eVtbl := *(*[10]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(env))))
				syscall.SyscallN(eVtbl[3], env, mainHWND, uintptr(unsafe.Pointer(ctrlCompletedObj))) // CreateCoreWebView2Controller
				return 0
			}),
		},
	}

	userDataFolder := filepath.Join(os.TempDir(), "GleamStudioIDE_DesktopWebView2")
	if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
		userDataFolder = filepath.Join(localAppData, "GleamStudioIDE", "WebView2Data")
	}
	_ = os.MkdirAll(userDataFolder, 0755)
	udfPtr, _ := syscall.UTF16PtrFromString(userDataFolder)

	hr, _, _ := createEnvProc.Call(
		1,
		0,
		uintptr(unsafe.Pointer(udfPtr)),
		0,
		uintptr(unsafe.Pointer(envCompletedObj)),
	)
	if hr != 0 {
		procDestroyWindow.Call(hwnd)
		return runBrowserFallbackDialog(targetURL)
	}

	var m winMsg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	return nil
}
