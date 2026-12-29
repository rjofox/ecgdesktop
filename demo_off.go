//go:build !demo

package main

// Versao completa: sem prazo, sem registro de demonstracao.

func startupGate() bool { return true }

func serveUIHTML(base []byte) []byte { return base }
