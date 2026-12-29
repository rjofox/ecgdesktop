//go:build linux

package main

// Linux, mesma metodologia: servico em segundo plano sempre
// ligado, sem janela e sem abrir navegador sozinho. Se o
// ambiente grafico suportar StatusNotifierItem (KDE, XFCE,
// Cinnamon e outros; GNOME puro pode nao mostrar), fica um
// icone discreto com menu minimo, so dois itens: abrir o site
// e reiniciar a conexao. Sem desligar/sair na interface.
// Informacao do exame, unicamente pelo site. Sem suporte do
// ambiente, nao mostra nada e o servico segue aguardando.
//
// Cliente D-Bus minimo, so com a biblioteca padrao: autentica
// na sessao, registra o item no StatusNotifierWatcher e
// responde propriedades, Activate e o menu (dbusmenu).

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	_ "image/png"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// ---------- valores D-Bus (assinatura + valor) ----------

type dbusVal struct {
	sig string
	val any
}

func dbusS(s string) dbusVal  { return dbusVal{"s", s} }
func dbusO(s string) dbusVal  { return dbusVal{"o", s} }
func dbusB(b bool) dbusVal    { return dbusVal{"b", b} }
func dbusI(i int32) dbusVal   { return dbusVal{"i", i} }
func dbusU(u uint32) dbusVal  { return dbusVal{"u", u} }
func dbusV(v dbusVal) dbusVal { return dbusVal{"v", v} }

func dbusAlign(sig string) int {
	if sig == "" {
		return 1
	}
	switch sig[0] {
	case 'y', 'g':
		return 1
	case 'n', 'q':
		return 2
	case 'b', 'i', 'u', 'h', 's', 'o', 'a':
		return 4
	case 'x', 't', 'd', '(', '{':
		return 8
	}
	return 1
}

// separa a primeira assinatura completa do resto
func dbusSplitSig(sig string) (string, string) {
	if sig == "" {
		return "", ""
	}
	switch sig[0] {
	case 'a':
		elem, rest := dbusSplitSig(sig[1:])
		return "a" + elem, rest
	case '(', '{':
		closeCh := byte(')')
		if sig[0] == '{' {
			closeCh = '}'
		}
		depth := 0
		for i := 0; i < len(sig); i++ {
			if sig[i] == sig[0] {
				depth++
			} else if sig[i] == closeCh {
				depth--
				if depth == 0 {
					return sig[:i+1], sig[i+1:]
				}
			}
		}
		return sig, ""
	default:
		return sig[:1], sig[1:]
	}
}

type dbusWriter struct {
	buf  bytes.Buffer
	base int // deslocamento absoluto na mensagem (alinhamento)
}

func (w *dbusWriter) align(n int) {
	for (w.base+w.buf.Len())%n != 0 {
		w.buf.WriteByte(0)
	}
}
func dbusAlignUp(pos, n int) int {
	if pos%n == 0 {
		return pos
	}
	return pos + n - pos%n
}
func (w *dbusWriter) u32(v uint32) {
	w.align(4)
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	w.buf.Write(b[:])
}
func (w *dbusWriter) str(s string) {
	w.u32(uint32(len(s)))
	w.buf.WriteString(s)
	w.buf.WriteByte(0)
}

func (w *dbusWriter) value(v dbusVal) {
	sig := v.sig
	w.align(dbusAlign(sig))
	switch {
	case sig == "y":
		w.buf.WriteByte(v.val.(byte))
	case sig == "b":
		if v.val.(bool) {
			w.u32(1)
		} else {
			w.u32(0)
		}
	case sig == "i":
		w.u32(uint32(v.val.(int32)))
	case sig == "u":
		w.u32(v.val.(uint32))
	case sig == "s" || sig == "o":
		w.str(v.val.(string))
	case sig == "g":
		w.buf.WriteByte(byte(len(v.val.(string))))
		w.buf.WriteString(v.val.(string))
		w.buf.WriteByte(0)
	case sig == "v":
		inner := v.val.(dbusVal)
		w.value(dbusVal{"g", inner.sig})
		w.value(inner)
	case strings.HasPrefix(sig, "a{"):
		// dicionario: comprimento + entradas alinhadas a 8
		elemSig := sig[1:]
		body := dbusWriter{base: dbusAlignUp(w.base+w.buf.Len()+4, 8)}
		// corpo comeca alinhado a 8 em relacao ao inicio da
		// mensagem; o comprimento ocupa 4 e o preenchimento
		// seguinte leva ao multiplo de 8
		for k, val := range v.val.(map[string]dbusVal) {
			body.align(8)
			body.value(dbusVal{"s", k})
			body.value(dbusV(val)) // a{sv}: valor e variant
			_ = elemSig
		}
		w.u32(uint32(body.buf.Len()))
		w.align(8)
		w.buf.Write(body.buf.Bytes())
	case strings.HasPrefix(sig, "a"):
		elemSig := sig[1:]
		if elemSig == "y" {
			data := v.val.([]byte)
			w.u32(uint32(len(data)))
			w.buf.Write(data)
			return
		}
		body := dbusWriter{base: dbusAlignUp(w.base+w.buf.Len()+4, dbusAlign(elemSig))}
		for _, item := range v.val.([]dbusVal) {
			body.value(item)
		}
		w.u32(uint32(body.buf.Len()))
		w.align(dbusAlign(elemSig))
		w.buf.Write(body.buf.Bytes())
	case strings.HasPrefix(sig, "("):
		inner := sig[1 : len(sig)-1]
		for _, item := range v.val.([]dbusVal) {
			var one string
			one, inner = dbusSplitSig(inner)
			_ = one
			w.value(item)
		}
	}
}

func dbusMarshal(vals ...dbusVal) []byte {
	var w dbusWriter
	for _, v := range vals {
		w.value(v)
	}
	return w.buf.Bytes()
}

// ---------- leitura de mensagens ----------

type dbusReader struct {
	data []byte
	pos  int
}

func (r *dbusReader) align(n int) {
	for r.pos%n != 0 {
		r.pos++
	}
}
func (r *dbusReader) u32() uint32 {
	r.align(4)
	if r.pos+4 > len(r.data) {
		r.pos = len(r.data)
		return 0
	}
	v := binary.LittleEndian.Uint32(r.data[r.pos:])
	r.pos += 4
	return v
}
func (r *dbusReader) str() string {
	n := int(r.u32())
	if r.pos+n > len(r.data) {
		n = len(r.data) - r.pos
	}
	s := string(r.data[r.pos : r.pos+n])
	r.pos += n + 1 // NUL
	return s
}
func (r *dbusReader) value(sig string) dbusVal {
	r.align(dbusAlign(sig))
	switch {
	case sig == "y":
		var b byte
		if r.pos < len(r.data) {
			b = r.data[r.pos]
		}
		r.pos++
		return dbusVal{sig, b}
	case sig == "b":
		return dbusVal{sig, r.u32() != 0}
	case sig == "i":
		return dbusVal{sig, int32(r.u32())}
	case sig == "u":
		return dbusVal{sig, r.u32()}
	case sig == "s" || sig == "o":
		return dbusVal{sig, r.str()}
	case sig == "g":
		var n int
		if r.pos < len(r.data) {
			n = int(r.data[r.pos])
		}
		r.pos++
		s := ""
		if r.pos+n <= len(r.data) {
			s = string(r.data[r.pos : r.pos+n])
		}
		r.pos += n + 1
		return dbusVal{sig, s}
	case sig == "v":
		innerSig := r.value("g").val.(string)
		return dbusVal{sig, r.value(innerSig)}
	case strings.HasPrefix(sig, "a"):
		n := int(r.u32())
		elemSig := sig[1:]
		r.align(dbusAlign(elemSig))
		end := r.pos + n
		if elemSig == "y" {
			data := append([]byte{}, r.data[r.pos:min(end, len(r.data))]...)
			r.pos = end
			return dbusVal{sig, data}
		}
		items := []dbusVal{}
		for r.pos < end && r.pos < len(r.data) {
			items = append(items, r.value(elemSig))
		}
		r.pos = end
		return dbusVal{sig, items}
	case strings.HasPrefix(sig, "(") || strings.HasPrefix(sig, "{"):
		inner := sig[1 : len(sig)-1]
		items := []dbusVal{}
		for inner != "" {
			var one string
			one, inner = dbusSplitSig(inner)
			items = append(items, r.value(one))
		}
		return dbusVal{sig, items}
	}
	return dbusVal{sig, nil}
}

type dbusMessage struct {
	typ    byte
	serial uint32
	fields map[byte]dbusVal
	body   []byte
}

func (m dbusMessage) fieldStr(code byte) string {
	if v, ok := m.fields[code]; ok {
		if inner, ok := v.val.(dbusVal); ok {
			if s, ok := inner.val.(string); ok {
				return s
			}
		}
	}
	return ""
}

func dbusBuildMessage(typ byte, serial uint32, fields map[byte]dbusVal, body []byte) []byte {
	// cabecalho: a(yv) depois dos 12 bytes fixos
	var fw dbusWriter
	fw.buf.Write(make([]byte, 12)) // alinhamento conta do inicio
	entries := dbusWriter{base: 16}
	for code, val := range fields {
		entries.align(8)
		entries.value(dbusVal{"y", code})
		entries.value(dbusV(val))
	}
	fw.u32(uint32(entries.buf.Len()))
	fw.align(8)
	fw.buf.Write(entries.buf.Bytes())
	for fw.buf.Len()%8 != 0 {
		fw.buf.WriteByte(0)
	}
	out := fw.buf.Bytes()
	out[0] = 'l'
	out[1] = typ
	out[2] = 0 // flags
	out[3] = 1 // versao do protocolo
	binary.LittleEndian.PutUint32(out[4:8], uint32(len(body)))
	binary.LittleEndian.PutUint32(out[8:12], serial)
	return append(out, body...)
}

// ---------- conexao com a sessao ----------

type dbusConn struct {
	conn   net.Conn
	serial atomic.Uint32
	mu     sync.Mutex
}

func (c *dbusConn) send(typ byte, fields map[byte]dbusVal, body []byte) uint32 {
	serial := c.serial.Add(1)
	msg := dbusBuildMessage(typ, serial, fields, body)
	c.mu.Lock()
	_, _ = c.conn.Write(msg)
	c.mu.Unlock()
	return serial
}

func (c *dbusConn) call(dest, path, iface, member string, args ...dbusVal) uint32 {
	fields := map[byte]dbusVal{
		1: dbusO(path), 2: dbusS(iface), 3: dbusS(member), 6: dbusS(dest),
	}
	sig := ""
	for _, a := range args {
		sig += a.sig
	}
	if sig != "" {
		fields[8] = dbusVal{"g", sig}
	}
	return c.send(1, fields, dbusMarshal(args...))
}

func (c *dbusConn) reply(orig dbusMessage, args ...dbusVal) {
	fields := map[byte]dbusVal{5: dbusU(orig.serial)}
	if sender := orig.fieldStr(7); sender != "" {
		fields[6] = dbusS(sender)
	}
	sig := ""
	for _, a := range args {
		sig += a.sig
	}
	if sig != "" {
		fields[8] = dbusVal{"g", sig}
	}
	c.send(2, fields, dbusMarshal(args...))
}

func (c *dbusConn) readMessage() (dbusMessage, error) {
	head := make([]byte, 16)
	if _, err := readFull(c.conn, head); err != nil {
		return dbusMessage{}, err
	}
	bodyLen := int(binary.LittleEndian.Uint32(head[4:8]))
	fieldsLen := int(binary.LittleEndian.Uint32(head[12:16]))
	rest := make([]byte, fieldsLen)
	if _, err := readFull(c.conn, rest); err != nil {
		return dbusMessage{}, err
	}
	// cabecalho inteiro alinhado a 8
	total := 16 + fieldsLen
	if pad := (8 - total%8) % 8; pad > 0 {
		if _, err := readFull(c.conn, make([]byte, pad)); err != nil {
			return dbusMessage{}, err
		}
	}
	body := make([]byte, bodyLen)
	if _, err := readFull(c.conn, body); err != nil {
		return dbusMessage{}, err
	}
	// campos: a(yv) a partir do byte 16, entradas alinhadas a 8
	r := &dbusReader{data: append(make([]byte, 16), rest...), pos: 16}
	fields := map[byte]dbusVal{}
	end := 16 + fieldsLen
	for r.pos < end {
		r.align(8)
		if r.pos >= end {
			break
		}
		code := r.value("y").val.(byte)
		fields[code] = r.value("v")
	}
	return dbusMessage{typ: head[1],
		serial: binary.LittleEndian.Uint32(head[8:12]),
		fields: fields, body: body}, nil
}

func readFull(conn net.Conn, buf []byte) (int, error) {
	n := 0
	for n < len(buf) {
		m, err := conn.Read(buf[n:])
		n += m
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

func dbusSessionConn() (*dbusConn, error) {
	addr := os.Getenv("DBUS_SESSION_BUS_ADDRESS")
	if addr == "" {
		runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
		if runtimeDir == "" {
			return nil, fmt.Errorf("sem sessao grafica")
		}
		addr = "unix:path=" + runtimeDir + "/bus"
	}
	var network, address string
	for _, part := range strings.Split(addr, ";") {
		if strings.HasPrefix(part, "unix:") {
			for _, kv := range strings.Split(strings.TrimPrefix(part, "unix:"), ",") {
				if strings.HasPrefix(kv, "path=") {
					network, address = "unix", strings.TrimPrefix(kv, "path=")
				}
				if strings.HasPrefix(kv, "abstract=") {
					network, address = "unix", "@"+strings.TrimPrefix(kv, "abstract=")
				}
			}
		}
	}
	if address == "" {
		return nil, fmt.Errorf("endereco de sessao nao suportado")
	}
	conn, err := net.Dial(network, address)
	if err != nil {
		return nil, err
	}
	uid := strconv.Itoa(os.Getuid())
	hexUID := ""
	for _, b := range []byte(uid) {
		hexUID += fmt.Sprintf("%02x", b)
	}
	if _, err := conn.Write([]byte("\x00AUTH EXTERNAL " + hexUID + "\r\n")); err != nil {
		conn.Close()
		return nil, err
	}
	buf := make([]byte, 256)
	n, err := conn.Read(buf)
	if err != nil || !strings.HasPrefix(string(buf[:n]), "OK ") {
		conn.Close()
		return nil, fmt.Errorf("autenticacao na sessao recusada")
	}
	if _, err := conn.Write([]byte("BEGIN\r\n")); err != nil {
		conn.Close()
		return nil, err
	}
	return &dbusConn{conn: conn}, nil
}

// ---------- item da bandeja ----------

type pilotoTrayLinux struct {
	url    string
	server *pilotoServer
	conn   *dbusConn
}

func pilotoTrayStart(url string, server *pilotoServer) func() {
	t := &pilotoTrayLinux{url: url, server: server}
	done := make(chan struct{})
	go t.loop(done)
	return func() {
		close(done)
		t.connMuClose()
	}
}

var pilotoTrayLinuxConnMu sync.Mutex

func (t *pilotoTrayLinux) connMuClose() {
	pilotoTrayLinuxConnMu.Lock()
	defer pilotoTrayLinuxConnMu.Unlock()
	if t.conn != nil {
		t.conn.conn.Close()
		t.conn = nil
	}
}

func (t *pilotoTrayLinux) loop(done chan struct{}) {
	conn, err := dbusSessionConn()
	if err != nil {
		diagEvent("bandeja Linux: sem sessao grafica, servico segue sem icone")
		return
	}
	pilotoTrayLinuxConnMu.Lock()
	t.conn = conn
	pilotoTrayLinuxConnMu.Unlock()
	defer t.connMuClose()

	// Hello + nome proprio + registro no watcher, se existir
	helloSerial := conn.call("org.freedesktop.DBus", "/org/freedesktop/DBus",
		"org.freedesktop.DBus", "Hello")
	name := fmt.Sprintf("org.kde.StatusNotifierItem-%d-1", os.Getpid())
	registered := false
	for {
		msg, err := conn.readMessage()
		if err != nil {
			return
		}
		select {
		case <-done:
			return
		default:
		}
		if msg.typ == 2 && msg.fieldStr(5) == "" {
			// resposta: confere pelo serial de resposta
		}
		if replySerial(msg) == helloSerial && !registered {
			registered = true
			conn.call("org.freedesktop.DBus", "/org/freedesktop/DBus",
				"org.freedesktop.DBus", "RequestName", dbusS(name), dbusU(0))
			conn.call("org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher",
				"org.kde.StatusNotifierWatcher", "RegisterStatusNotifierItem",
				dbusS(name))
			continue
		}
		if msg.typ == 1 {
			t.handle(conn, msg)
		}
	}
}

func replySerial(msg dbusMessage) uint32 {
	if v, ok := msg.fields[5]; ok {
		if inner, ok := v.val.(dbusVal); ok {
			if n, ok := inner.val.(uint32); ok {
				return n
			}
		}
	}
	return 0
}

func pilotoTrayIconPixmap() dbusVal {
	img, _, err := image.Decode(bytes.NewReader(suporteIconePNG))
	if err != nil {
		return dbusVal{"a(iiay)", []dbusVal{}}
	}
	const size = 32
	b := img.Bounds()
	data := make([]byte, 0, size*size*4)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			sx := b.Min.X + x*b.Dx()/size
			sy := b.Min.Y + y*b.Dy()/size
			r, g, bl, a := img.At(sx, sy).RGBA()
			data = append(data, byte(a>>8), byte(r>>8), byte(g>>8), byte(bl>>8))
		}
	}
	return dbusVal{"a(iiay)", []dbusVal{
		{sig: "(iiay)", val: []dbusVal{dbusI(size), dbusI(size),
			{sig: "ay", val: data}}},
	}}
}

func (t *pilotoTrayLinux) properties() map[string]dbusVal {
	return map[string]dbusVal{
		"Category":   dbusS("ApplicationStatus"),
		"Id":         dbusS("ecg-piloto"),
		"Title":      dbusS("ECG Piloto"),
		"Status":     dbusS("Active"),
		"IconName":   dbusS(""),
		"IconPixmap": pilotoTrayIconPixmap(),
		"ItemIsMenu": dbusB(false),
		"Menu":       dbusO("/MenuBar"),
	}
}

func pilotoTrayMenuLayout() dbusVal {
	item := func(id int32, label string) dbusVal {
		return dbusV(dbusVal{"(ia{sv}av)", []dbusVal{
			dbusI(id),
			{sig: "a{sv}", val: map[string]dbusVal{
				"label": dbusS(label), "enabled": dbusB(true),
				"visible": dbusB(true)}},
			{sig: "av", val: []dbusVal{}},
		}})
	}
	return dbusVal{"(ia{sv}av)", []dbusVal{
		dbusI(0),
		{sig: "a{sv}", val: map[string]dbusVal{}},
		{sig: "av", val: []dbusVal{
			item(1, "Abrir o site"),
			item(2, "Reiniciar conexão"),
		}},
	}}
}

func (t *pilotoTrayLinux) handle(conn *dbusConn, msg dbusMessage) {
	iface := msg.fieldStr(2)
	member := msg.fieldStr(3)
	sig := msg.fieldStr(8)
	r := &dbusReader{data: msg.body}
	args := []dbusVal{}
	for sig != "" {
		var one string
		one, sig = dbusSplitSig(sig)
		args = append(args, r.value(one))
	}
	argStr := func(i int) string {
		if i < len(args) {
			if s, ok := args[i].val.(string); ok {
				return s
			}
		}
		return ""
	}
	argInt := func(i int) int32 {
		if i < len(args) {
			if n, ok := args[i].val.(int32); ok {
				return n
			}
		}
		return 0
	}

	switch {
	case iface == "org.freedesktop.DBus.Properties" && member == "Get":
		props := t.properties()
		if v, ok := props[argStr(1)]; ok {
			conn.reply(msg, dbusV(v))
		} else {
			conn.reply(msg, dbusV(dbusS("")))
		}
	case iface == "org.freedesktop.DBus.Properties" && member == "GetAll":
		conn.reply(msg, dbusVal{"a{sv}", t.properties()})
	case iface == "org.kde.StatusNotifierItem" &&
		(member == "Activate" || member == "SecondaryActivate"):
		openBrowser(t.url)
		conn.reply(msg)
	case iface == "org.kde.StatusNotifierItem" && member == "ContextMenu":
		conn.reply(msg) // o ambiente mostra o menu pelo dbusmenu
	case iface == "com.canonical.dbusmenu" && member == "GetLayout":
		conn.reply(msg, dbusU(1), pilotoTrayMenuLayout())
	case iface == "com.canonical.dbusmenu" && member == "AboutToShow":
		conn.reply(msg, dbusB(false))
	case iface == "com.canonical.dbusmenu" && member == "Event":
		if argStr(1) == "clicked" {
			switch argInt(0) {
			case 1:
				openBrowser(t.url)
			case 2:
				if t.server != nil && t.server.pilotoBusy() {
					openBrowser(t.url) // gravando: aviso fica no site
				} else if t.server != nil && t.server.onRestartConnection != nil {
					t.server.onRestartConnection()
				}
			}
		}
		conn.reply(msg)
	case iface == "org.freedesktop.DBus.Introspectable" && member == "Introspect":
		conn.reply(msg, dbusS(pilotoTrayIntrospection))
	case iface == "org.freedesktop.DBus.Peer" && member == "Ping":
		conn.reply(msg)
	default:
		conn.reply(msg)
	}
}

const pilotoTrayIntrospection = `<!DOCTYPE node PUBLIC "-//freedesktop//DTD D-BUS Object Introspection 1.0//EN" "http://www.freedesktop.org/standards/dbus/1.0/introspect.dtd">
<node>
  <interface name="org.kde.StatusNotifierItem">
    <method name="Activate"><arg type="i" direction="in"/><arg type="i" direction="in"/></method>
    <method name="SecondaryActivate"><arg type="i" direction="in"/><arg type="i" direction="in"/></method>
    <method name="ContextMenu"><arg type="i" direction="in"/><arg type="i" direction="in"/></method>
    <property name="Category" type="s" access="read"/>
    <property name="Id" type="s" access="read"/>
    <property name="Title" type="s" access="read"/>
    <property name="Status" type="s" access="read"/>
    <property name="IconName" type="s" access="read"/>
    <property name="IconPixmap" type="a(iiay)" access="read"/>
    <property name="ItemIsMenu" type="b" access="read"/>
    <property name="Menu" type="o" access="read"/>
  </interface>
  <interface name="com.canonical.dbusmenu">
    <method name="GetLayout"><arg type="i" direction="in"/><arg type="i" direction="in"/><arg type="as" direction="in"/><arg type="u" direction="out"/><arg type="(ia{sv}av)" direction="out"/></method>
    <method name="Event"><arg type="i" direction="in"/><arg type="s" direction="in"/><arg type="v" direction="in"/><arg type="u" direction="in"/></method>
    <method name="AboutToShow"><arg type="i" direction="in"/><arg type="b" direction="out"/></method>
  </interface>
</node>`
