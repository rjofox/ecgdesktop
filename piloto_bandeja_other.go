//go:build !windows && !linux

package main

// Fora do Windows nao ha icone de bandeja: o executavel roda so
// em segundo plano, sem janela e sem abrir navegador. O site e
// aberto pelo atalho "Abrir site ECG" do pacote (ou pelo endereco
// local) e toda informacao aparece unicamente na pagina.
func pilotoTrayStart(url string, server *pilotoServer) func() {
	return func() {}
}
