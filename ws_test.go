package main

import (
	"bufio"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A browser-like client sends a masked frame through the websocket tunnel to a
// TCP echo server and must get the same bytes back.
func TestWebSocketProxy(t *testing.T) {
	echo, _ := net.Listen("tcp", "127.0.0.1:0")
	go func() {
		for {
			c, err := echo.Accept()
			if err != nil {
				return
			}
			go io.Copy(c, c)
		}
	}()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := wsUpgrade(w, r)
		if err != nil {
			t.Error(err)
			return
		}
		wsProxy(ws, echo.Addr().String())
	}))
	defer srv.Close()
	c, _ := net.Dial("tcp", strings.TrimPrefix(srv.URL, "http://"))
	c.SetDeadline(time.Now().Add(5 * time.Second))
	c.Write([]byte("GET / HTTP/1.1\r\nHost: x\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Protocol: binary\r\n\r\n"))
	br := bufio.NewReader(c)
	resp, _ := http.ReadResponse(br, nil)
	if resp.StatusCode != 101 || resp.Header.Get("Sec-WebSocket-Accept") != "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=" {
		t.Fatalf("bad handshake: %d %q", resp.StatusCode, resp.Header.Get("Sec-WebSocket-Accept"))
	}
	msg := []byte("RFB 003.008 hello vnc")
	mask := []byte{1, 2, 3, 4}
	frame := []byte{0x82, 0x80 | byte(len(msg))}
	frame = append(frame, mask...)
	for i, b := range msg {
		frame = append(frame, b^mask[i%4])
	}
	c.Write(frame)
	var hdr [2]byte
	io.ReadFull(br, hdr[:])
	n := int(hdr[1] & 0x7f)
	if n == 126 {
		var b [2]byte
		io.ReadFull(br, b[:])
		n = int(binary.BigEndian.Uint16(b[:]))
	}
	got := make([]byte, n)
	io.ReadFull(br, got)
	if hdr[0] != 0x82 || string(got) != string(msg) {
		t.Fatalf("got %x %q", hdr[0], got)
	}
}
