//go:build linux

package main

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// menu da bandeja Linux: so abrir o site e reiniciar a conexao,
// sem desligar/sair
func TestPilotoBandejaLinuxMenuMinimo(t *testing.T) {
	data := dbusMarshal(dbusU(1), pilotoTrayMenuLayout())
	texto := string(data)
	for _, want := range []string{"Abrir o site", "Reiniciar conexão"} {
		if !strings.Contains(texto, want) {
			t.Errorf("menu da bandeja sem %q", want)
		}
	}
	for _, nao := range []string{"Sair", "Desligar", "desativar"} {
		if strings.Contains(texto, nao) {
			t.Errorf("menu da bandeja nao pode ter %q", nao)
		}
	}
	props := dbusMarshal(dbusVal{"a{sv}", (&pilotoTrayLinux{}).properties()})
	if !strings.Contains(string(props), "ECG Piloto") {
		t.Error("propriedades do item sem titulo")
	}
}

// integracao com o barramento da sessao, quando houver um
// (rodar sob dbus-run-session): registra o item e responde
// propriedades, menu e evento de reiniciar
func TestPilotoBandejaLinuxSessao(t *testing.T) {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		t.Skip("sem barramento de sessao neste ambiente")
	}
	server, err := newPilotoServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	reiniciou := make(chan struct{}, 1)
	server.onRestartConnection = func() { reiniciou <- struct{}{} }
	stop := pilotoTrayStart("http://127.0.0.1:8090/", server)
	defer stop()

	client, err := dbusSessionConn()
	if err != nil {
		t.Fatal(err)
	}
	defer client.conn.Close()
	hello := client.call("org.freedesktop.DBus", "/org/freedesktop/DBus",
		"org.freedesktop.DBus", "Hello")
	_ = hello
	// o nome leva o pid deste processo de teste
	dest := "org.kde.StatusNotifierItem-" + strconv.Itoa(os.Getpid()) + "-1"

	callWait := func(iface, member string, args ...dbusVal) dbusMessage {
		serial := client.call(dest, "/StatusNotifierItem", iface, member, args...)
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			msg, err := client.readMessage()
			if err != nil {
				t.Fatalf("ler resposta %s: %v", member, err)
			}
			if msg.typ == 2 && replySerial(msg) == serial {
				return msg
			}
			if msg.typ == 3 && replySerial(msg) == serial {
				t.Fatalf("erro D-Bus em %s: %s", member, msg.fieldStr(4))
			}
		}
		t.Fatalf("sem resposta de %s", member)
		return dbusMessage{}
	}

	// espera o item registrar (Hello do item + RequestName)
	deadline := time.Now().Add(5 * time.Second)
	for {
		serial := client.call(dest, "/StatusNotifierItem",
			"org.freedesktop.DBus.Properties", "Get",
			dbusS("org.kde.StatusNotifierItem"), dbusS("Title"))
		got := false
		for time.Now().Before(deadline) {
			msg, err := client.readMessage()
			if err != nil {
				t.Fatal(err)
			}
			if replySerial(msg) == serial {
				if msg.typ == 2 && strings.Contains(string(msg.body), "ECG Piloto") {
					got = true
				}
				break
			}
		}
		if got {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("item da bandeja nao respondeu propriedades")
		}
		time.Sleep(200 * time.Millisecond)
	}

	layout := callWait("com.canonical.dbusmenu", "GetLayout",
		dbusI(0), dbusI(-1), dbusVal{"as", []dbusVal{}})
	if !strings.Contains(string(layout.body), "Abrir o site") ||
		!strings.Contains(string(layout.body), "Reiniciar conexão") {
		t.Errorf("menu pelo barramento incompleto: %q", layout.body)
	}
	callWait("com.canonical.dbusmenu", "Event",
		dbusI(2), dbusS("clicked"), dbusV(dbusI(0)), dbusU(0))
	select {
	case <-reiniciou:
	case <-time.After(3 * time.Second):
		t.Fatal("evento Reiniciar conexao nao chegou")
	}
}
