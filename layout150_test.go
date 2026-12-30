package main

import (
	"os"
	"strings"
	"testing"
)

func TestLayout150(t *testing.T) {
	if appVersion != "0.19.11" {
		t.Fatalf("appVersion=%s", appVersion)
	}
	for _, f := range []string{"ui.html", "piloto.html"} {
		b, _ := os.ReadFile(f)
		s := string(b)
		for _, want := range []string{"#073763", "/layout-exato.js", "Manual"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s sem %q", f, want)
			}
		}
	}
	web, _ := os.ReadFile("piloto.html")
	for _, want := range []string{"cfg_signal_quality_enabled", "#btn-record::before"} {
		if !strings.Contains(string(web), want) {
			t.Errorf("web sem %q", want)
		}
	}
	ui, _ := os.ReadFile("ui.html")
	for _, want := range []string{"signal_quality_enabled", "#liveCapture::before"} {
		if !strings.Contains(string(ui), want) {
			t.Errorf("ui sem %q", want)
		}
	}
}
