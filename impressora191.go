package main

// v0.19.1: impressora do tracado em Configuracao - listar as
// impressoras deste computador, escolher qual imprime o tracado
// (cfg.PrinterName, ja usado ao imprimir) e testar com uma
// pagina de teste do programa, sem dado de paciente.
//
// Windows: lista pelo PowerShell (Win32_Printer, com padrao e
// offline). Linux: lpstat (CUPS). Sem impressora ou sem o
// comando, a tela mostra o aviso e o campo continua editavel
// na mao; nada e inventado.

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

type printerInfo struct {
	Name    string `json:"name"`
	Default bool   `json:"default,omitempty"`
	Offline bool   `json:"offline,omitempty"`
	Status  string `json:"status,omitempty"`
}

// parsePrintersWindows: saida JSON do Win32_Printer (objeto
// unico ou lista).
func parsePrintersWindows(data []byte) ([]printerInfo, error) {
	type winPrinter struct {
		Name          string `json:"Name"`
		Default       bool   `json:"Default"`
		WorkOffline   bool   `json:"WorkOffline"`
		PrinterStatus int    `json:"PrinterStatus"`
	}
	var list []winPrinter
	if err := json.Unmarshal(data, &list); err != nil {
		var one winPrinter
		if err2 := json.Unmarshal(data, &one); err2 != nil {
			return nil, err
		}
		if strings.TrimSpace(one.Name) != "" {
			list = []winPrinter{one}
		}
	}
	out := make([]printerInfo, 0, len(list))
	for _, p := range list {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			continue
		}
		status := ""
		if p.WorkOffline {
			status = "offline"
		}
		out = append(out, printerInfo{Name: name, Default: p.Default,
			Offline: p.WorkOffline, Status: status})
	}
	return out, nil
}

// parsePrintersLinux: saida de "lpstat -p -d".
func parsePrintersLinux(out string) []printerInfo {
	var printers []printerInfo
	def := ""
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "system default destination:") {
			def = strings.TrimSpace(strings.TrimPrefix(line, "system default destination:"))
			continue
		}
		if strings.HasPrefix(line, "printer ") {
			rest := strings.TrimPrefix(line, "printer ")
			name := strings.Fields(rest)
			if len(name) == 0 {
				continue
			}
			offline := strings.Contains(rest, "disabled") ||
				strings.Contains(rest, "not accepting")
			status := ""
			if offline {
				status = "offline"
			}
			printers = append(printers, printerInfo{Name: name[0],
				Offline: offline, Status: status})
		}
	}
	for i := range printers {
		if printers[i].Name == def {
			printers[i].Default = true
		}
	}
	return printers
}

func listPrinters() ([]printerInfo, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	switch runtime.GOOS {
	case "windows":
		script := "Get-CimInstance Win32_Printer | Select-Object Name,Default,WorkOffline,PrinterStatus | ConvertTo-Json -Compress"
		out, err := exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command", script).Output()
		if err != nil {
			return nil, "não consegui listar as impressoras do Windows neste computador."
		}
		printers, err := parsePrintersWindows(out)
		if err != nil {
			return nil, "não consegui ler a lista de impressoras do Windows."
		}
		sortPrinters(printers)
		return printers, ""
	default:
		out, err := exec.CommandContext(ctx, "lpstat", "-p", "-d").Output()
		if err != nil {
			return nil, "nenhuma impressora encontrada neste computador (serviço de impressão/CUPS não respondeu)."
		}
		printers := parsePrintersLinux(string(out))
		sortPrinters(printers)
		return printers, ""
	}
}

func sortPrinters(printers []printerInfo) {
	sort.Slice(printers, func(i, j int) bool {
		if printers[i].Default != printers[j].Default {
			return printers[i].Default
		}
		return strings.ToLower(printers[i].Name) < strings.ToLower(printers[j].Name)
	})
}

func printersStatus() map[string]any {
	printers, aviso := listPrinters()
	if printers == nil {
		printers = []printerInfo{}
	}
	return map[string]any{
		"ok": true, "impressoras": printers,
		"selecionada": strings.TrimSpace(cfg.PrinterName),
		"unidade":     unidadeAtual(), "aviso": aviso,
		"nota": "A impressora escolhida é a que imprime o traçado (Imprimir traçado). Vazio = abrir o PDF no visualizador.",
	}
}

// pagina de teste: folha rosa com grade e um tracado de teste,
// sem paciente. Reusa o PDF A4 paisagem do programa.
func printerTestPDF(printer string) ([]byte, error) {
	const w, h = 1500, 1040
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := color.RGBA{255, 247, 247, 255}
	grid := color.RGBA{246, 202, 202, 255}
	gridStrong := color.RGBA{232, 143, 143, 255}
	ink := color.RGBA{17, 17, 17, 255}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, bg)
		}
	}
	const pxPerMm = 12
	for x := 0; x < w; x += pxPerMm {
		c := grid
		if (x/pxPerMm)%5 == 0 {
			c = gridStrong
		}
		for y := 0; y < h; y++ {
			img.Set(x, y, c)
		}
	}
	for y := 0; y < h; y += pxPerMm {
		c := grid
		if (y/pxPerMm)%5 == 0 {
			c = gridStrong
		}
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	// tracado de teste (onda sintetica, so para conferir a folha)
	mid := h / 2
	for x := 0; x < w-1; x++ {
		t := float64(x) / float64(w) * 10 // 10 s
		phase := math.Mod(t, 1.0)
		v := 0.08 * math.Sin(2*math.Pi*t)
		if phase > 0.46 && phase < 0.50 {
			v += (phase - 0.46) / 0.04 * 1.0 // subida do QRS de teste
		} else if phase >= 0.50 && phase < 0.56 {
			v += 1.0 - (phase-0.50)/0.06*1.25
		} else if phase >= 0.56 && phase < 0.62 {
			v += -0.25 + (phase-0.56)/0.06*0.25
		}
		y := mid - int(v*180)
		for dy := -1; dy <= 1; dy++ {
			if y+dy >= 0 && y+dy < h {
				img.Set(x, y+dy, ink)
			}
		}
	}
	rec := &pendingRecord{number: 0, capturedAt: time.Now()}
	patient := Patient{Name: "TESTE DE IMPRESSORA - " + printer,
		Note: "Pagina de teste do ECG Desktop v" + appVersion + " (sem paciente). Unidade: " + unidadeAtual()}
	return buildPrintPDF(patient, rec, img)
}

// manda um PDF para uma impressora especifica (teste e tracado).
func printPDFToPrinter(path, printer string) (bool, string) {
	printer = strings.TrimSpace(printer)
	if printer == "" || path == "" {
		return false, "escolha uma impressora na lista antes de testar."
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		script := fmt.Sprintf("Start-Process -FilePath '%s' -Verb PrintTo -ArgumentList '%s'",
			strings.ReplaceAll(path, "'", "''"), strings.ReplaceAll(printer, "'", "''"))
		cmd = exec.Command("powershell", "-NoProfile", "-Command", script)
	default:
		cmd = exec.Command("lp", "-d", printer, path)
	}
	if err := cmd.Start(); err != nil {
		return false, "não consegui mandar para a impressora " + printer + ": " + err.Error()
	}
	go func() { _ = cmd.Wait() }()
	return true, "mandado para a impressora " + printer + " (unidade " + unidadeAtual() + ")"
}

func testPrinter(printer string) (map[string]any, int) {
	printer = strings.TrimSpace(printer)
	if printer == "" {
		printer = strings.TrimSpace(cfg.PrinterName)
	}
	if printer == "" {
		return map[string]any{"error": "escolha uma impressora na lista antes de testar."}, 400
	}
	pdf, err := printerTestPDF(printer)
	if err != nil {
		return map[string]any{"error": "não consegui gerar a página de teste: " + err.Error()}, 500
	}
	dir := cfg.OutputFolder
	if strings.TrimSpace(dir) == "" {
		dir = defaultOutput()
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return map[string]any{"error": "não consegui acessar a pasta de exames: " + err.Error()}, 500
	}
	path := filepath.Join(dir, "ECG-Teste-Impressora.pdf")
	if err := os.WriteFile(path, pdf, 0644); err != nil {
		return map[string]any{"error": "não consegui salvar a página de teste: " + err.Error()}, 500
	}
	ok, aviso := printPDFToPrinter(path, printer)
	if !ok {
		return map[string]any{"error": aviso, "path": path}, 502
	}
	diagEvent("teste de impressora mandado para %s", printer)
	return map[string]any{"ok": true, "impressora": printer,
		"mensagem": "Página de teste " + aviso + ". Confira se saiu na folha.",
		"path":     path}, 200
}

func handlePrinters(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	writeJSON(w, 200, printersStatus())
}

func handlePrinterTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		PrinterName string `json:"printer_name"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req)
	out, code := testPrinter(req.PrinterName)
	writeJSON(w, code, out)
}
