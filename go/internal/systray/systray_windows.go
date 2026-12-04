//go:build windows

package systray

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/buildinfo"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/config"
	"gitlab.com/HyperNexusLLC/HyperNexus/internal/eventbus"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Win32 API declarations
var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	pRegisterClassEx  = user32.NewProc("RegisterClassExW")
	pCreateWindowEx   = user32.NewProc("CreateWindowExW")
	pDefWindowProc    = user32.NewProc("DefWindowProcW")
	pGetMessage       = user32.NewProc("GetMessageW")
	pTranslateMessage = user32.NewProc("TranslateMessage")
	pDispatchMessage  = user32.NewProc("DispatchMessageW")
	pPostQuitMessage  = user32.NewProc("PostQuitMessage")
	pShowWindow       = user32.NewProc("ShowWindow")
	pUpdateWindow     = user32.NewProc("UpdateWindow")
	pSetWindowText    = user32.NewProc("SetWindowTextW")
	pSendMessage      = user32.NewProc("SendMessageW")
	pLoadIcon         = user32.NewProc("LoadIconW")
	pDestroyWindow    = user32.NewProc("DestroyWindow")
	pMessageBox       = user32.NewProc("MessageBoxW")

	pCreatePopupMenu     = user32.NewProc("CreatePopupMenu")
	pAppendMenu          = user32.NewProc("AppendMenuW")
	pTrackPopupMenu      = user32.NewProc("TrackPopupMenu")
	pGetCursorPos        = user32.NewProc("GetCursorPos")
	pSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	pDestroyMenu         = user32.NewProc("DestroyMenu")

	pShellNotifyIcon       = shell32.NewProc("Shell_NotifyIconW")
	pRegisterWindowMessage = user32.NewProc("RegisterWindowMessageW")
)

// trayIconGUID is the fixed notification-icon identity shared by every
// kernel process. Without a GUID, Explorer keys icons by (HWND, UID), and
// a force-killed kernel never runs NIM_DELETE - leaving one ghost icon
// per dead process in the tray overflow until hover. With a shared GUID,
// a replacement kernel reuses the same slot and can delete a dead
// predecessor's icon at startup.
var trayIconGUID = windows.GUID{Data1: 0x484E5859, Data2: 0x5452, Data3: 0x4159, Data4: [8]byte{0x4B, 0x45, 0x52, 0x4E, 0x45, 0x4C, 0x30, 0x31}}

const (
	NIM_ADD     = 0
	NIM_MODIFY  = 1
	NIM_DELETE  = 2
	NIF_MESSAGE = 1
	NIF_ICON    = 2
	NIF_TIP     = 4
	NIF_GUID    = 0x00000020

	MF_STRING       = 0x00000000
	MF_GRAYED       = 0x00000001
	MF_SEPARATOR    = 0x00000800
	TPM_LEFTALIGN   = 0x0000
	TPM_RIGHTBUTTON = 0x0002
	TPM_RETURNCMD   = 0x0100

	IDM_DASHBOARD    = 1001
	IDM_LOGS         = 1002
	IDM_EXIT         = 1003
	IDM_INFO_VERSION = 1004
	IDM_INFO_STATUS  = 1005
	IDM_AUTOSTART    = 1006
	IDM_API_INDEX    = 1007
	IDM_LOG_BASE     = 2000 // Base ID for last-10-log menu items (2000-2009)

	MB_YESNO        = 0x00000004
	MB_YESNOCANCEL  = 0x00000003
	MB_ICONQUESTION = 0x00000020
	MB_ICONWARNING  = 0x00000030
	IDYES           = 6
	IDNO            = 7
	IDCANCEL        = 2

	WM_CREATE        = 0x0001
	WM_DESTROY       = 0x0002
	WM_SIZE          = 0x0005
	WM_COMMAND       = 0x0111
	WM_USER          = 0x0400
	WM_TRAY          = WM_USER + 100
	WM_LBUTTONUP     = 0x0202
	WM_RBUTTONUP     = 0x0205
	WM_LBUTTONDBLCLK = 0x0203

	IDI_APPLICATION = 32512
	IDI_INFORMATION = 32516
	IDI_WARNING     = 32515

	WS_OVERLAPPEDWINDOW = 0x00CF0000
	WS_VISIBLE          = 0x10000000
	WS_CHILD            = 0x40000000
	WS_VSCROLL          = 0x00200000
	ES_MULTILINE        = 0x0004
	ES_AUTOVSCROLL      = 0x0040
	ES_READONLY         = 0x0800
)

type WNDCLASSEXW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     windows.Handle
	HIcon         windows.Handle
	HCursor       windows.Handle
	HbrBackground windows.Handle
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       windows.Handle
}

type NOTIFYICONDATAW struct {
	CbSize            uint32
	HWnd              windows.HWND
	UID               uint32
	UFlags            uint32
	UCallbackMessage  uint32
	HIcon             windows.Handle
	SzTip             [128]uint16
	DwState           uint32
	DwStateMask       uint32
	SzInfo            [256]uint16
	UTimeoutOrVersion uint32
	SzInfoTitle       [64]uint16
	DwInfoFlags       uint32
	GuidItem          windows.GUID
	HBalloonIcon      windows.Handle
}

// Global state
var (
	hHiddenWnd      windows.HWND
	hLogWnd         windows.HWND
	hEditWnd        windows.HWND
	hNormalIcon     windows.Handle
	hActivityIcon   windows.Handle
	activityTimeout *time.Timer
	activityMutex   sync.Mutex
	logMutex        sync.Mutex
	logLines        []string
	maxLogLines     = 200
	// trayNID holds the notify-icon so we can remove it on any shutdown path
	// (including os.Exit), preventing Windows "ghost" tray icons.
	trayNID     *NOTIFYICONDATAW
	trayNIDLock sync.Mutex
	// taskbarCreatedMsg is the dynamic message Windows broadcasts when explorer
	// restarts; we re-add the tray icon so it isn't orphaned.
	taskbarCreatedMsg uint32
)

// Icons are preloaded lazily inside runMessageLoop on the actual UI message thread.

// Start launches the system tray helper and message loops
func Start(eb *eventbus.EventBus) {
	addLogLine(fmt.Sprintf("[%s] Kernel v%s tray ready (:7778 -> :7779)", time.Now().Format("15:04:05"), buildinfo.Version))
	go runMessageLoop()

	if eb == nil {
		return
	}

	// Subscribe to eventbus to display logs in real-time
	eb.OnGlobal(func(ev eventbus.SystemEvent) {
		evtStr := strings.ToLower(string(ev.Type))
		if strings.Contains(evtStr, "a2a") || strings.Contains(evtStr, "heartbeat") || strings.Contains(evtStr, "ping") || strings.Contains(evtStr, "status") {
			return
		}
		addLogLine(fmt.Sprintf("[%s] %s (Source: %s)", time.Now().Format("15:04:05"), ev.Type, ev.Source))
		// Treat any eventbus activity as I/O flow
		NotifyActivity("in")
	})
}

// NotifyActivity changes the system tray icon to show activity
func NotifyActivity(dir string) {
	activityMutex.Lock()
	defer activityMutex.Unlock()

	if hHiddenWnd == 0 {
		return
	}

	branding := config.GetBranding()

	// Change icon to warning (flashing) and update tip
	updateTrayIcon(hActivityIcon, fmt.Sprintf("%s - Active I/O (%s)", branding.ProductName, dir))

	if activityTimeout != nil {
		activityTimeout.Stop()
	}

	activityTimeout = time.AfterFunc(300*time.Millisecond, func() {
		activityMutex.Lock()
		defer activityMutex.Unlock()
		updateTrayIcon(hNormalIcon, branding.TrayTooltip)
	})
}

func addLogLine(line string) {
	logMutex.Lock()
	defer logMutex.Unlock()

	logLines = append(logLines, line)
	if len(logLines) > maxLogLines {
		logLines = logLines[len(logLines)-maxLogLines:]
	}

	if hEditWnd != 0 {
		// Update edit window text
		fullText := ""
		for _, l := range logLines {
			fullText += l + "\r\n"
		}
		ptr, _ := syscall.UTF16PtrFromString(fullText)
		pSetWindowText.Call(uintptr(hEditWnd), uintptr(unsafe.Pointer(ptr)))
		// Scroll to end
		const EM_SETSEL = 0x00B1
		const EM_SCROLLCARET = 0x00B7
		pSendMessage.Call(uintptr(hEditWnd), EM_SETSEL, uintptr(len(fullText)), uintptr(len(fullText)))
		pSendMessage.Call(uintptr(hEditWnd), EM_SCROLLCARET, 0, 0)
	}
}

func updateTrayIcon(hIcon windows.Handle, tooltip string) {
	var nid NOTIFYICONDATAW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hHiddenWnd
	nid.UID = 1
	nid.UFlags = NIF_ICON | NIF_TIP | NIF_GUID
	nid.GuidItem = trayIconGUID
	nid.HIcon = hIcon

	copy(nid.SzTip[:], syscall.StringToUTF16(tooltip))

	pShellNotifyIcon.Call(NIM_MODIFY, uintptr(unsafe.Pointer(&nid)))
}

func runMessageLoop() {
	// Initialize icons lazily on the UI thread
	hNormalIcon = getNormalIcon()
	hActivityIcon = getAlertIcon()

	if hNormalIcon == 0 {
		// Fallback to standard system application icon if GDI draw failed or returned null
		hNormalIconRaw, _, _ := pLoadIcon.Call(0, uintptr(IDI_APPLICATION))
		hNormalIcon = windows.Handle(hNormalIconRaw)
	}
	if hActivityIcon == 0 {
		hActivityIconRaw, _, _ := pLoadIcon.Call(0, uintptr(IDI_WARNING))
		hActivityIcon = windows.Handle(hActivityIconRaw)
	}

	hInstance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)

	branding := config.GetBranding()

	// 1. Register hidden message window class
	className, _ := syscall.UTF16PtrFromString(fmt.Sprintf("%sTrayClass", branding.RegistryKey))
	var wc WNDCLASSEXW
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	wc.LpfnWndProc = syscall.NewCallback(hiddenWndProc)
	wc.HInstance = windows.Handle(hInstance)
	wc.LpszClassName = className
	wc.HIcon = hNormalIcon

	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))

	// 2. Create hidden window
	hHiddenWndRaw, _, _ := pCreateWindowEx.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(className)),
		0, 0, 0, 0, 0,
		0, 0, hInstance, 0,
	)
	hHiddenWnd = windows.HWND(hHiddenWndRaw)
	if hHiddenWnd == 0 {
		// Session isolation (non-interactive window stations: services, nohup/shell-
		// launched background runs) makes CreateWindowEx fail. This used to fail
		// SILENTLY — every tray function no-ops on hHiddenWnd==0 with no trace.
		// Logs must not lie: say loudly that the tray is unavailable and why.
		// (Verified 2026-12-03: kernel launched via nohup had no tray window and
		// zero log lines about it.)
		fmt.Printf("[systray] UNAVAILABLE: hidden window creation failed (session isolation?) — tray icon, menu and clean-exit controls are inactive. Run %s interactively from the desktop to enable the tray.\n", config.GetBranding().ProductName)
		return
	}

	// 3. Register notification icon. Delete any stale icon under our GUID
	// first: a previous kernel that was force-killed (exact-PID swap) could
	// not remove its own, and Explorer keeps it as a ghost.
	stale := NOTIFYICONDATAW{}
	stale.CbSize = uint32(unsafe.Sizeof(stale))
	stale.HWnd = hHiddenWnd
	stale.UID = 1
	stale.UFlags = NIF_GUID
	stale.GuidItem = trayIconGUID
	pShellNotifyIcon.Call(NIM_DELETE, uintptr(unsafe.Pointer(&stale)))

	var nid NOTIFYICONDATAW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hHiddenWnd
	nid.UID = 1
	nid.UFlags = NIF_MESSAGE | NIF_ICON | NIF_TIP | NIF_GUID
	nid.GuidItem = trayIconGUID
	nid.UCallbackMessage = WM_TRAY
	nid.HIcon = hNormalIcon
	copy(nid.SzTip[:], syscall.StringToUTF16(branding.TrayTooltip))

	pShellNotifyIcon.Call(NIM_ADD, uintptr(unsafe.Pointer(&nid)))
	trayNIDLock.Lock()
	trayNID = &nid
	trayNIDLock.Unlock()
	// Track explorer restarts so we can re-add the icon (it's orphaned when the
	// taskbar is rebuilt).
	if taskbarName, err := syscall.UTF16PtrFromString("TaskbarCreated"); err == nil {
		if r, _, _ := pRegisterWindowMessage.Call(uintptr(unsafe.Pointer(taskbarName))); r != 0 {
			taskbarCreatedMsg = uint32(r)
		}
	}

	// 4. Register log window class
	logClassName, _ := syscall.UTF16PtrFromString(fmt.Sprintf("%sLogClass", branding.RegistryKey))
	var wcLog WNDCLASSEXW
	wcLog.CbSize = uint32(unsafe.Sizeof(wcLog))
	wcLog.LpfnWndProc = syscall.NewCallback(logWndProc)
	wcLog.HInstance = windows.Handle(hInstance)
	wcLog.LpszClassName = logClassName
	wcLog.HIcon = hNormalIcon
	wcLog.HbrBackground = windows.Handle(6) // COLOR_WINDOW

	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wcLog)))

	// 5. Message Loop
	var msg struct {
		HWnd    windows.HWND
		Message uint32
		WParam  uintptr
		LParam  uintptr
		Time    uint32
		Pt      struct{ X, Y int32 }
	}

	for {
		ret, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}

	// Cleanup icon on exit
	pShellNotifyIcon.Call(NIM_DELETE, uintptr(unsafe.Pointer(&nid)))
}

func hiddenWndProc(hWnd windows.HWND, msg uint32, wParam uintptr, lParam uintptr) uintptr {
	switch msg {
	case WM_TRAY:
		switch lParam {
		case WM_LBUTTONUP, WM_LBUTTONDBLCLK:
			_ = hiddenCommand("cmd", "/c", "start", "http://127.0.0.1:7779/dashboard").Start()
			showLogWindow()
		case WM_RBUTTONUP:
			pSetForegroundWindow.Call(uintptr(hWnd))
			hMenu, _, _ := pCreatePopupMenu.Call()
			branding := config.GetBranding()

			// ── Status Header (non-interactive) ──
			headerText, _ := syscall.UTF16PtrFromString(fmt.Sprintf("%s v%s — Kernel :7778", branding.ProductName, buildinfo.Version))
			pAppendMenu.Call(hMenu, MF_STRING|MF_GRAYED, IDM_INFO_VERSION, uintptr(unsafe.Pointer(headerText)))
			pAppendMenu.Call(hMenu, MF_SEPARATOR, 0, 0)

			// ── Last 10 Log Events (clickable sub-items; copied safely under lock) ──
			last10 := snapshotRecentLogs(10)
			if len(last10) == 0 {
				emptyText, _ := syscall.UTF16PtrFromString("(No recent activity events yet)")
				pAppendMenu.Call(hMenu, MF_STRING|MF_GRAYED, IDM_INFO_STATUS, uintptr(unsafe.Pointer(emptyText)))
			} else {
				for i, line := range last10 {
					display := truncateMenuLine(line, 60)
					itemText, _ := syscall.UTF16PtrFromString(display)
					// IDM_LOG_BASE + i makes each item clickable (opens full log window)
					pAppendMenu.Call(hMenu, MF_STRING, IDM_LOG_BASE+uintptr(i), uintptr(unsafe.Pointer(itemText)))
				}
			}
			pAppendMenu.Call(hMenu, MF_SEPARATOR, 0, 0)

			// ── Navigation ──
			dashboardText, _ := syscall.UTF16PtrFromString("Open Dashboard (:7779)")
			apiIndexText, _ := syscall.UTF16PtrFromString("Open Kernel API Index (:7778)")
			logsText, _ := syscall.UTF16PtrFromString("Show Full Event Logs")
			pAppendMenu.Call(hMenu, MF_STRING, IDM_DASHBOARD, uintptr(unsafe.Pointer(dashboardText)))
			pAppendMenu.Call(hMenu, MF_STRING, IDM_API_INDEX, uintptr(unsafe.Pointer(apiIndexText)))
			pAppendMenu.Call(hMenu, MF_STRING, IDM_LOGS, uintptr(unsafe.Pointer(logsText)))

			pAppendMenu.Call(hMenu, MF_SEPARATOR, 0, 0)

			// ── Auto-Start Toggle ──
			startupLabel := "Enable Auto-Start with Windows"
			if isAutomaticStartupEnabled() {
				startupLabel = "Disable Auto-Start with Windows"
			}
			startupText, _ := syscall.UTF16PtrFromString(startupLabel)
			pAppendMenu.Call(hMenu, MF_STRING, IDM_AUTOSTART, uintptr(unsafe.Pointer(startupText)))

			pAppendMenu.Call(hMenu, MF_SEPARATOR, 0, 0)

			// ── Exit ──
			exitText, _ := syscall.UTF16PtrFromString(fmt.Sprintf("Exit All %s Processes", branding.ProductName))
			pAppendMenu.Call(hMenu, MF_STRING, IDM_EXIT, uintptr(unsafe.Pointer(exitText)))

			var pos struct{ X, Y int32 }
			pGetCursorPos.Call(uintptr(unsafe.Pointer(&pos)))

			cmd, _, _ := pTrackPopupMenu.Call(
				hMenu,
				TPM_LEFTALIGN|TPM_RIGHTBUTTON|TPM_RETURNCMD,
				uintptr(pos.X),
				uintptr(pos.Y),
				0,
				uintptr(hWnd),
				0,
			)

			if cmd >= IDM_LOG_BASE && cmd < IDM_LOG_BASE+10 {
				showLogWindow()
			}

			switch cmd {
			case IDM_DASHBOARD:
				_ = hiddenCommand("cmd", "/c", "start", "http://127.0.0.1:7779/dashboard").Start()
			case IDM_API_INDEX:
				_ = hiddenCommand("cmd", "/c", "start", "http://127.0.0.1:7778/api/index").Start()
			case IDM_LOGS:
				showLogWindow()
			case IDM_AUTOSTART:
				toggleAutomaticStartup()
			case IDM_EXIT:
				// Show dialog asking user what to do with background processes
				title, _ := syscall.UTF16PtrFromString(fmt.Sprintf("%s — Exit Options", branding.ProductName))
				msg, _ := syscall.UTF16PtrFromString(fmt.Sprintf("Do you want to completely quit ALL %s background processes?\n\n"+
					"Click 'Yes' to terminate: watchdog, swarm workers, dashboard (:7779), freellm (leaves sibling MCP stdio sessions intact).\n"+
					"Click 'No' to quit the kernel (:7778) only (background workers keep running).\n"+
					"Click 'Cancel' to stay running.", branding.ProductName))
				resp, _, _ := pMessageBox.Call(0, uintptr(unsafe.Pointer(msg)),
					uintptr(unsafe.Pointer(title)), MB_YESNOCANCEL|MB_ICONQUESTION)
				switch resp {
				case IDYES:
					// Kill background suite + kernel
					go TriggerFullShutdown()
				case IDNO:
					// Remove tray icon cleanly first so Windows doesn't leave a ghost icon, then exit kernel only
					removeTrayIcon()
					os.Exit(0)
				case IDCANCEL:
					// Do nothing, stay running
				}
			}
			pDestroyMenu.Call(hMenu)
		}
		return 0
	case WM_DESTROY:
		pPostQuitMessage.Call(0)
		return 0
	}
	// Explorer restarted (taskbar rebuilt) — re-add our tray icon so it isn't
	// orphaned. (RegisterWindowMessage values are >0xC000; skip when unset.)
	if taskbarCreatedMsg != 0 && msg == taskbarCreatedMsg {
		reAddTrayIcon()
		return 0
	}
	ret, _, _ := pDefWindowProc.Call(uintptr(hWnd), uintptr(msg), wParam, lParam)
	return ret
}

func hiddenCommand(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd
}

// removeTrayIcon deletes the notify icon so Windows doesn't leave a ghost.
// Safe to call on any shutdown path (including before os.Exit).
func removeTrayIcon() {
	trayNIDLock.Lock()
	defer trayNIDLock.Unlock()
	if trayNID != nil {
		pShellNotifyIcon.Call(NIM_DELETE, uintptr(unsafe.Pointer(trayNID)))
		trayNID = nil
	}
}

// reAddTrayIcon re-registers the notify icon after explorer restarts (the icon
// is orphaned when the taskbar rebuilds, leaving the app looking "not running").
func reAddTrayIcon() {
	trayNIDLock.Lock()
	defer trayNIDLock.Unlock()
	if trayNID != nil {
		pShellNotifyIcon.Call(NIM_ADD, uintptr(unsafe.Pointer(trayNID)))
	}
}

// snapshotRecentLogs returns a defensive copy of the most recent n log lines
// so menu rendering never races against concurrent EventBus arrivals.
func snapshotRecentLogs(limit int) []string {
	if limit <= 0 {
		return nil
	}
	logMutex.Lock()
	defer logMutex.Unlock()

	start := 0
	if len(logLines) > limit {
		start = len(logLines) - limit
	}
	out := make([]string, len(logLines)-start)
	copy(out, logLines[start:])
	return out
}

// truncateMenuLine truncates on rune boundaries rather than raw bytes so UTF-8
// glyphs (em-dashes, icons) are never split mid-codepoint before UTF-16 conversion.
func truncateMenuLine(line string, maxRunes int) string {
	if maxRunes <= 3 {
		return line
	}
	runes := []rune(line)
	if len(runes) <= maxRunes {
		return line
	}
	return string(runes[:maxRunes-3]) + "..."
}

// buildBackgroundCleanupScript builds a Win11-24H2-compatible PowerShell CIM
// sweep (`wmic.exe` is removed on modern Windows 11 builds). It strictly targets
// HyperNexus background workers and the `:7779` Next.js dashboard while leaving
// unrelated Node apps and sibling `hypernexus.exe mcp` stdio processes untouched.
func buildBackgroundCleanupScript() string {
	return `Get-CimInstance Win32_Process -ErrorAction SilentlyContinue | Where-Object { ` +
		`$c = $_.CommandLine; if (-not $c) { return $false }; ` +
		`($c -match 'watchdog\.py|swarm_v7\.py|bobbybookmarks_sync\.py|trends_analyzer\.py|autonomous_marketing\.py|trace-arm\.cjs') -or ` +
		`($_.Name -eq 'node.exe' -and ($c -match 'next(\.js|[\\/]+dist[\\/]+bin[\\/]+next)?\s+(dev|start)' -or $c -match 'standalone[\\/]+apps[\\/]+web[\\/]+server\.js') -and ($c -match '7779|apps[\\/]+web|HyperNexus')) ` +
		`} | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }; ` +
		// Port-based dashboard kill: the CIM regex above needs the full standalone
		// path in the command line, but the watchdog starts the dashboard as a bare
		// node server.js (cwd = the standalone dir) and it escaped the sweep
		// (verified 2026-12-03: kernel exited, dashboard survived). The :7779
		// LISTENER is the dashboard by definition — kill by port: precise and
		// launch-style agnostic.
		`Get-NetTCPConnection -LocalPort 7779 -State Listen -ErrorAction SilentlyContinue | ForEach-Object { Stop-Process -Id $_.OwningProcess -Force -ErrorAction SilentlyContinue }`
}

func TriggerFullShutdown() {
	branding := config.GetBranding()

	// Remove the tray icon first so Windows doesn't leave a ghost on exit.
	removeTrayIcon()

	// 1. Terminate named watchdog window & freellm helper if present
	_ = hiddenCommand("taskkill", "/F", "/FI", fmt.Sprintf("WINDOWTITLE eq %s Watchdog", branding.ProductName)).Run()
	_ = hiddenCommand("taskkill", "/F", "/IM", "freellm.exe").Run()

	// 2. Terminate HyperNexus background Python workers & :7779 Next.js dashboard via CIM
	// (replaces legacy wmic calls removed in Windows 11 24H2+ and fixes the '%next-dev%' typo).
	_ = hiddenCommand(
		"powershell.exe",
		"-NoProfile",
		"-NonInteractive",
		"-ExecutionPolicy",
		"Bypass",
		"-Command",
		buildBackgroundCleanupScript(),
	).Run()

	// 3. Exit kernel
	os.Exit(0)
}

func showLogWindow() {
	if hLogWnd != 0 {
		// Just bring to front/restore
		const SW_RESTORE = 9
		pShowWindow.Call(uintptr(hLogWnd), SW_RESTORE)
		return
	}

	branding := config.GetBranding()

	hInstance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	logClassName, _ := syscall.UTF16PtrFromString(fmt.Sprintf("%sLogClass", branding.RegistryKey))
	title, _ := syscall.UTF16PtrFromString(fmt.Sprintf("%s Internal Event Logs", branding.ProductName))

	hLogRaw, _, _ := pCreateWindowEx.Call(
		0,
		uintptr(unsafe.Pointer(logClassName)),
		uintptr(unsafe.Pointer(title)),
		WS_OVERLAPPEDWINDOW,
		100, 100, 600, 400,
		0, 0, hInstance, 0,
	)
	hLogWnd = windows.HWND(hLogRaw)

	pShowWindow.Call(uintptr(hLogWnd), 1) // SW_SHOWNORMAL
	pUpdateWindow.Call(uintptr(hLogWnd))
}

func logWndProc(hWnd windows.HWND, msg uint32, wParam uintptr, lParam uintptr) uintptr {
	switch msg {
	case WM_CREATE:
		// Create the EDIT control
		editClass, _ := syscall.UTF16PtrFromString("EDIT")
		hInstance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)

		hEditRaw, _, _ := pCreateWindowEx.Call(
			0,
			uintptr(unsafe.Pointer(editClass)),
			0,
			WS_CHILD|WS_VISIBLE|WS_VSCROLL|ES_MULTILINE|ES_AUTOVSCROLL|ES_READONLY,
			0, 0, 580, 360,
			uintptr(hWnd),
			1001,
			hInstance,
			0,
		)
		hEditWnd = windows.HWND(hEditRaw)

		// Populate initial logs
		logMutex.Lock()
		fullText := ""
		for _, l := range logLines {
			fullText += l + "\r\n"
		}
		logMutex.Unlock()

		ptr, _ := syscall.UTF16PtrFromString(fullText)
		pSetWindowText.Call(uintptr(hEditWnd), uintptr(unsafe.Pointer(ptr)))
		return 0

	case WM_SIZE:
		// Resize edit control to match client area
		width := int32(lParam & 0xFFFF)
		height := int32((lParam >> 16) & 0xFFFF)
		if hEditWnd != 0 {
			const SWP_NOZORDER = 0x0004
			const SWP_NOMOVE = 0x0002
			pMoveWindow := user32.NewProc("MoveWindow")
			pMoveWindow.Call(uintptr(hEditWnd), 0, 0, uintptr(width), uintptr(height), 1)
		}
		return 0

	case 0x0010: // WM_CLOSE
		pDestroyWindow.Call(uintptr(hWnd))
		return 0

	case WM_DESTROY:
		hLogWnd = 0
		hEditWnd = 0
		return 0
	}
	ret, _, _ := pDefWindowProc.Call(uintptr(hWnd), uintptr(msg), wParam, lParam)
	return ret
}

func isAutomaticStartupEnabled() bool {
	branding := config.GetBranding()
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(branding.RegistryKey)
	return err == nil
}

func toggleAutomaticStartup() {
	branding := config.GetBranding()
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return
	}
	defer k.Close()

	if _, _, err := k.GetStringValue(branding.RegistryKey); err == nil {
		_ = k.DeleteValue(branding.RegistryKey)
	} else {
		execPath, err := os.Executable()
		if err == nil {
			_ = k.SetStringValue(branding.RegistryKey, fmt.Sprintf(`"%s" serve`, execPath))
		}
	}
}
