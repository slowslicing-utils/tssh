package session

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestForwardFrames(t *testing.T) {
	peers := make(chan *websocket.Conn, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var u websocket.Upgrader
		c, err := u.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		peers <- c
	}))
	defer srv.Close()
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	peer := <-peers
	defer peer.Close()
	local, app := net.Pipe()
	defer app.Close()
	deadline := time.Now().Add(4 * time.Second)
	app.SetDeadline(deadline)
	peer.SetReadDeadline(deadline)
	errors := make(chan string, 2)
	go func() {
		defer local.Close()
		bridgeForward(ws, local, func(msg string) {
			if msg != "" {
				errors <- msg
			}
		})
		close(errors)
	}()
	send := func(kind uint32, p []byte) {
		t.Helper()
		if err := peer.WriteMessage(websocket.BinaryMessage, encodeAxtMessage(&AxtMessage{Version: "1.00", ChannelID: "demo", MsgType: kind, MsgLength: uint16(len(p)), Payload: p, OutputSeq: 7})); err != nil {
			t.Fatal(err)
		}
	}
	read := func() *AxtMessage {
		t.Helper()
		_, b, err := peer.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		m, err := decodeAxtMessage(b)
		if err != nil || m.ChannelID != "demo" {
			t.Fatal(m, err)
		}
		return m
	}
	send(MsgStatus, []byte{3})
	send(MsgSync, nil)
	if read().MsgType != MsgSync {
		t.Fatal("缺少同步应答")
	}
	req := []byte("GET / HTTP/1.1\r\n\r\n")
	if _, err := app.Write(req); err != nil {
		t.Fatal(err)
	}
	if m := read(); m.MsgType != MsgInput || m.InputSeq != 1 || !bytes.Equal(m.Payload, req) {
		t.Fatal(m)
	}
	out := []byte{0, 255, 1, 2}
	send(MsgOutput, out)
	got := make([]byte, len(out))
	if _, err := io.ReadFull(app, got); err != nil || !bytes.Equal(out, got) {
		t.Fatal(got, err)
	}
	send(MsgStatus, []byte("MessageFormatInvalid"))
	if n, err := app.Read(got); n != 0 || err != io.EOF {
		t.Fatal(n, err)
	}
	if <-errors == "" {
		t.Fatal("未报告协议错误")
	}
}
