//go:build windows

package main

// Janela propria no Windows via WebView2 embutido (biblioteca
// github.com/jchv/go-webview2, vendorizada no projeto). Nao abre
// aba nem janela de navegador: e a janela do programa, com titulo
// e icone proprios na barra de tarefas. Fechar a janela encerra o
// processo liberando o aparelho; com gravacao em andamento ou
// registro nao salvo, pede confirmacao antes. Sem barra superior
// nem botao de fechar na tela: fecha so pela janela.
//
// Sem o runtime do WebView2 no computador, mostra mensagem clara
// em portugues com o que fazer e so abre no navegador se a pessoa
// escolher isso no dialogo -- nunca em silencio.

import (
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
)

var (
	user32DLL           = syscall.NewLazyDLL("user32.dll")
	procMessageBoxW     = user32DLL.NewProc("MessageBoxW")
	procSetWindowLongW  = user32DLL.NewProc("SetWindowLongPtrW")
	procCallWindowProcW = user32DLL.NewProc("CallWindowProcW")
	procShowWindow      = user32DLL.NewProc("ShowWindow")
	procSetForeground   = user32DLL.NewProc("SetForegroundWindow")
	procIsIconic        = user32DLL.NewProc("IsIconic")
	procBringToTop      = user32DLL.NewProc("BringWindowToTop")
)

const (
	mbOK            = 0x00000000
	mbYesNo         = 0x00000004
	mbIconWarning   = 0x00000030
	mbIconInfo      = 0x00000040
	idYes           = 6
	wmClose         = 0x0010
	gwlpWndProc     = -4
	swRestore       = 9
	swShow          = 5
	windowTitle     = "ECG Desktop"
	windowIconResID = 1 // icone.rc: 1 ICON "icone.ico"
)

func messageBox(text, title string, flags uintptr) uintptr {
	t, _ := syscall.UTF16PtrFromString(text)
	ti, _ := syscall.UTF16PtrFromString(title)
	r, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(ti)), flags)
	return r
}

// pasta de dados do WebView2 fora da pasta do exe (que pode ser
// somente leitura): %LOCALAPPDATA%\ECGDesktop\WebView2
func webViewDataPath() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "ECGDesktop", "WebView2")
	_ = os.MkdirAll(dir, 0755)
	return dir
}

var origWndProc uintptr

// subclass da janela: fechar com gravacao/registro nao salvo pede
// confirmacao; o resto vai para o procedimento original da janela.
func appWndProc(hwnd, msg, wp, lp uintptr) uintptr {
	if msg == wmClose && (dynRecording() || pendingCount() > 0) {
		text := "Ha registro(s) capturado(s) ainda nao salvo(s). Fechar agora perde esses registros.\n\nFechar o programa mesmo assim?"
		if dynRecording() {
			text = "Ha uma registro de exame em andamento. Fechar agora pode perder esse exame.\n\nFechar o programa mesmo assim?"
		}
		if messageBox(text, windowTitle, mbYesNo|mbIconWarning) != idYes {
			return 0 // nao fecha
		}
	}
	r, _, _ := procCallWindowProcW.Call(origWndProc, hwnd, msg, wp, lp)
	return r
}

// runAppWindow abre a janela do programa e bloqueia ate ela fechar
// (ai encerra o processo). Retorna (true, false) se a janela rodou;
// (false, true) se a pessoa escolheu abrir no navegador desta vez
// (runtime ausente); (false, false) se desistiu.
func runAppWindow(url string) (bool, bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	version, err := webviewloader.GetInstalledVersion()
	if err != nil || version == "" {
		diagEvent("janela do programa: runtime do WebView2 nao encontrado (versao=%q erro=%v)", version, err)
		answer := messageBox(
			"O ECG Desktop abre em janela propria usando o componente Microsoft Edge WebView2, que nao foi encontrado neste computador.\n\n"+
				"Para usar a janela do programa, instale o \"Microsoft Edge WebView2 Runtime\" (gratuito, no site da Microsoft) e abra o ECG Desktop de novo.\n\n"+
				"Quer abrir a tela no navegador so desta vez?",
			windowTitle, mbYesNo|mbIconWarning)
		return false, answer == idYes
	}
	diagEvent("janela do programa: WebView2 runtime %s", version)

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:  webViewDataPath(),
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  windowTitle,
			Width:  1280,
			Height: 860,
			Center: true,
			IconId: windowIconResID,
		},
	})
	if w == nil {
		diagEvent("janela do programa: nao consegui criar a janela WebView2")
		answer := messageBox(
			"Nao consegui abrir a janela do programa neste computador.\n\nQuer abrir a tela no navegador so desta vez?",
			windowTitle, mbYesNo|mbIconWarning)
		return false, answer == idYes
	}
	hwnd := uintptr(w.Window())

	// confirmacao ao fechar com exame nao salvo
	cb := syscall.NewCallback(appWndProc)
	gwlp := gwlpWndProc
	origWndProc, _, _ = procSetWindowLongW.Call(hwnd, uintptr(gwlp), cb)

	// segunda abertura traz esta janela para frente
	registerShowWindow(func() bool {
		w.Dispatch(func() {
			// minimizado: restaura; depois traz para frente
			if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
				_, _, _ = procShowWindow.Call(hwnd, swRestore)
			} else {
				_, _, _ = procShowWindow.Call(hwnd, swShow)
			}
			_, _, _ = procBringToTop.Call(hwnd)
			_, _, _ = procSetForeground.Call(hwnd)
		})
		return true
	})

	// a tela sabe que esta na janela do programa (downloads e PDF
	// sem aba de navegador)
	w.Init("window.__ecgDesktopApp=true;")
	w.Navigate(url)
	diagEvent("janela do programa aberta (sem navegador)")
	w.Run() // volta quando a janela fecha
	shutdownProgram("janela do programa fechada")
	return true, false
}

// segunda abertura com instancia antiga (sem janela) rodando: avisa
// em vez de abrir navegador por cima.
func notifyOldInstance() {
	messageBox(
		"O ECG Desktop ja esta aberto numa versao anterior (na tela do navegador).\n\nFeche a janela daquela versao e abra esta de novo para usar a janela do programa.",
		windowTitle, mbOK|mbIconInfo)
}

// piloto unificado sem console: erro de subida aparece em caixa de
// mensagem simples, nao some numa janela preta
func notifyPilotoError(err error) {
	messageBox(
		"Nao consegui abrir o sistema de ECG.\n\n"+err.Error()+
			"\n\nFeche o programa se ele ja estiver aberto e tente de novo.",
		"ECG — Plataforma de Laudos (Piloto)", mbOK|mbIconWarning)
}
