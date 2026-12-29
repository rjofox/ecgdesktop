//go:build windows

package main

// Bandeja do sistema no Windows: o ECGPiloto roda so em segundo
// plano, sem janela e sem abrir navegador sozinho. Fica um icone
// discreto perto do relogio, com menu minimo, so dois itens:
// abrir o site e reiniciar a conexao.
// Sem sair e sem desativar
// o iniciar com o Windows na interface: sempre ligado, para nao
// desativarem o sistema no dia a dia. Informacao do exame, so
// pelo site.

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	shell32DLL          = syscall.NewLazyDLL("shell32.dll")
	procShellNotifyIcon = shell32DLL.NewProc("Shell_NotifyIconW")
	procRegisterClassEx = user32DLL.NewProc("RegisterClassExW")
	procCreateWindowEx  = user32DLL.NewProc("CreateWindowExW")
	procDestroyWindow   = user32DLL.NewProc("DestroyWindow")
	procDefWindowProc   = user32DLL.NewProc("DefWindowProcW")
	procGetMessage      = user32DLL.NewProc("GetMessageW")
	procTranslateMsg    = user32DLL.NewProc("TranslateMessage")
	procDispatchMsg     = user32DLL.NewProc("DispatchMessageW")
	procPostMessage     = user32DLL.NewProc("PostMessageW")
	procRegisterWindow  = user32DLL.NewProc("RegisterWindowMessageW")
	procCreatePopupMenu = user32DLL.NewProc("CreatePopupMenu")
	procAppendMenu      = user32DLL.NewProc("AppendMenuW")
	procTrackPopupMenu  = user32DLL.NewProc("TrackPopupMenu")
	procDestroyMenu     = user32DLL.NewProc("DestroyMenu")
	procGetCursorPos    = user32DLL.NewProc("GetCursorPos")
	kernel32DLL         = syscall.NewLazyDLL("kernel32.dll")
	procGetModuleHandle = kernel32DLL.NewProc("GetModuleHandleW")
	procLoadIcon        = user32DLL.NewProc("LoadIconW")
)

const (
	trayWMCallback   = 0x8001 // WM_APP + 1
	trayWMClose      = 0x0010
	trayWMDestroy    = 0x0002
	trayWMLButtonUp  = 0x0202
	trayWMRButtonUp  = 0x0205
	trayWMLButtonDbl = 0x0203
	trayNIMAdd       = 0x00000000
	trayNIMDelete    = 0x00000002
	trayNIFMessage   = 0x00000001
	trayNIFIcon      = 0x00000002
	trayNIFTip       = 0x00000004
	trayMFString     = 0x00000000
	trayMFChecked    = 0x00000008
	trayMFSeparator  = 0x00000800
	trayTPMReturnCmd = 0x00000100
	trayTPMRightBtn  = 0x00000002
	trayMenuOpen     = 1001
	trayMenuRestart  = 1003
)

type trayPoint struct{ X, Y int32 }

type trayMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      trayPoint
	Private uint32
}

type trayWndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type trayNotifyIconData struct {
	Size            uint32
	Hwnd            uintptr
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	TimeoutOrVer    uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GUID            [16]byte
	BalloonIcon     uintptr
}

type pilotoTray struct {
	mu         sync.Mutex
	hwnd       uintptr
	url        string
	server     *pilotoServer
	taskbarMsg uint32
	stopped    bool
}

var pilotoTrayAtual *pilotoTray

func pilotoTrayStart(url string, server *pilotoServer) func() {
	t := &pilotoTray{url: url, server: server}
	pilotoTrayAtual = t
	go t.loop()
	return func() {
		t.mu.Lock()
		hwnd := t.hwnd
		t.stopped = true
		t.mu.Unlock()
		if hwnd != 0 {
			_, _, _ = procPostMessage.Call(hwnd, trayWMClose, 0, 0)
		}
	}
}

func (t *pilotoTray) loop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	instance, _, _ := procGetModuleHandle.Call(0)
	className, _ := syscall.UTF16PtrFromString("ECGPilotoBandeja")
	wc := trayWndClassEx{
		Size:      uint32(unsafe.Sizeof(trayWndClassEx{})),
		WndProc:   syscall.NewCallback(pilotoTrayWndProc),
		Instance:  instance,
		ClassName: className,
	}
	_, _, _ = procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	// janela oculta so para receber os cliques do icone: nunca
	// aparece na tela nem na barra de tarefas
	hwnd, _, _ := procCreateWindowEx.Call(0,
		uintptr(unsafe.Pointer(className)), 0, 0,
		0, 0, 0, 0, 0, 0, instance, 0)
	if hwnd == 0 {
		diagEvent("bandeja do Windows: nao consegui criar a janela oculta do icone")
		return
	}
	t.mu.Lock()
	t.hwnd = hwnd
	stopped := t.stopped
	t.mu.Unlock()
	if stopped {
		_, _, _ = procDestroyWindow.Call(hwnd)
		return
	}
	if name, err := syscall.UTF16PtrFromString("TaskbarCreated"); err == nil {
		m, _, _ := procRegisterWindow.Call(uintptr(unsafe.Pointer(name)))
		t.taskbarMsg = uint32(m)
	}
	t.addIcon(instance)
	defer t.removeIcon()

	var msg trayMsg
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		_, _, _ = procTranslateMsg.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = procDispatchMsg.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (t *pilotoTray) iconData(instance uintptr) trayNotifyIconData {
	icon, _, _ := procLoadIcon.Call(instance, uintptr(windowIconResID))
	if icon == 0 {
		icon, _, _ = procLoadIcon.Call(0, 32512) // IDI_APPLICATION
	}
	nid := trayNotifyIconData{
		Size:            uint32(unsafe.Sizeof(trayNotifyIconData{})),
		Hwnd:            t.hwnd,
		ID:              1,
		Flags:           trayNIFMessage | trayNIFIcon | trayNIFTip,
		CallbackMessage: trayWMCallback,
		Icon:            icon,
	}
	tip, _ := syscall.UTF16FromString("ECG Piloto — agente em segundo plano")
	copy(nid.Tip[:], tip)
	return nid
}

func (t *pilotoTray) addIcon(instance uintptr) {
	nid := t.iconData(instance)
	r, _, _ := procShellNotifyIcon.Call(trayNIMAdd, uintptr(unsafe.Pointer(&nid)))
	if r == 0 {
		diagEvent("bandeja do Windows: icone nao foi aceito pela barra de tarefas")
	}
}

func (t *pilotoTray) removeIcon() {
	nid := trayNotifyIconData{
		Size: uint32(unsafe.Sizeof(trayNotifyIconData{})),
		Hwnd: t.hwnd, ID: 1,
	}
	_, _, _ = procShellNotifyIcon.Call(trayNIMDelete, uintptr(unsafe.Pointer(&nid)))
}

func pilotoTrayWndProc(hwnd, msg, wp, lp uintptr) uintptr {
	t := pilotoTrayAtual
	if t == nil {
		r, _, _ := procDefWindowProc.Call(hwnd, msg, wp, lp)
		return r
	}
	switch {
	case msg == trayWMCallback:
		switch lp {
		case trayWMLButtonDbl:
			openBrowser(t.url)
		case trayWMLButtonUp, trayWMRButtonUp:
			t.menu()
		}
		return 0
	case t.taskbarMsg != 0 && uint32(msg) == t.taskbarMsg:
		instance, _, _ := procGetModuleHandle.Call(0)
		t.addIcon(instance) // Explorer reiniciou: icone volta
		return 0
	case msg == trayWMClose:
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0
	case msg == trayWMDestroy:
		t.removeIcon()
		// sai do loop de mensagens desta thread
		_, _, _ = procPostMessage.Call(hwnd, 0x0012, 0, 0) // WM_QUIT
		return 0
	}
	r, _, _ := procDefWindowProc.Call(hwnd, msg, wp, lp)
	return r
}

func (t *pilotoTray) menu() {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)
	appendItem := func(flags, id uintptr, texto string) {
		p, _ := syscall.UTF16PtrFromString(texto)
		_, _, _ = procAppendMenu.Call(menu, flags, id, uintptr(unsafe.Pointer(p)))
	}
	appendItem(trayMFString, trayMenuOpen, "Abrir o site")
	appendItem(trayMFString, trayMenuRestart, "Reiniciar conexão")

	var pt trayPoint
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForeground.Call(t.hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(menu,
		trayTPMReturnCmd|trayTPMRightBtn,
		uintptr(pt.X), uintptr(pt.Y), 0, t.hwnd, 0)
	switch cmd {
	case trayMenuOpen:
		openBrowser(t.url)
	case trayMenuRestart:
		if t.server != nil && t.server.pilotoBusy() {
			openBrowser(t.url) // gravando: aviso fica no site
			return
		}
		if t.server != nil && t.server.onRestartConnection != nil {
			t.server.onRestartConnection()
		}
	}
}
