package main

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
)

// Minimal WebSocket server (RFC 6455), just enough to tunnel a VNC TCP
// stream to noVNC in the browser. Binary frames both ways.

type wsConn struct {
	c  net.Conn
	rw *bufio.ReadWriter
	mu sync.Mutex
}

func wsUpgrade(w http.ResponseWriter, r *http.Request) (*wsConn, error) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		return nil, errors.New("not a websocket request")
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		return nil, errors.New("missing key")
	}
	h := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	accept := base64.StdEncoding.EncodeToString(h[:])
	hj, ok := w.(http.Hijacker)
	if !ok {
		return nil, errors.New("hijack not supported")
	}
	c, rw, err := hj.Hijack()
	if err != nil {
		return nil, err
	}
	resp := "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " + accept + "\r\n"
	for _, p := range strings.Split(r.Header.Get("Sec-WebSocket-Protocol"), ",") {
		if strings.TrimSpace(p) == "binary" {
			resp += "Sec-WebSocket-Protocol: binary\r\n"
			break
		}
	}
	resp += "\r\n"
	if _, err := rw.WriteString(resp); err != nil {
		c.Close()
		return nil, err
	}
	rw.Flush()
	return &wsConn{c: c, rw: rw}, nil
}

// readFrame returns the payload of the next data frame (handles ping/close).
func (ws *wsConn) readFrame() ([]byte, error) {
	for {
		var hdr [2]byte
		if _, err := io.ReadFull(ws.rw, hdr[:]); err != nil {
			return nil, err
		}
		op := hdr[0] & 0x0f
		masked := hdr[1]&0x80 != 0
		n := uint64(hdr[1] & 0x7f)
		switch n {
		case 126:
			var b [2]byte
			if _, err := io.ReadFull(ws.rw, b[:]); err != nil {
				return nil, err
			}
			n = uint64(binary.BigEndian.Uint16(b[:]))
		case 127:
			var b [8]byte
			if _, err := io.ReadFull(ws.rw, b[:]); err != nil {
				return nil, err
			}
			n = binary.BigEndian.Uint64(b[:])
		}
		if n > 16<<20 {
			return nil, errors.New("frame too big")
		}
		var mask [4]byte
		if masked {
			if _, err := io.ReadFull(ws.rw, mask[:]); err != nil {
				return nil, err
			}
		}
		payload := make([]byte, n)
		if _, err := io.ReadFull(ws.rw, payload); err != nil {
			return nil, err
		}
		if masked {
			for i := range payload {
				payload[i] ^= mask[i%4]
			}
		}
		switch op {
		case 0x8: // close
			ws.writeFrame(0x8, nil)
			return nil, io.EOF
		case 0x9: // ping
			ws.writeFrame(0xA, payload)
		case 0xA: // pong
		default: // text, binary, continuation
			return payload, nil
		}
	}
}

func (ws *wsConn) writeFrame(op byte, p []byte) error {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	hdr := []byte{0x80 | op}
	switch n := len(p); {
	case n < 126:
		hdr = append(hdr, byte(n))
	case n < 65536:
		hdr = append(hdr, 126, byte(n>>8), byte(n))
	default:
		b := make([]byte, 8)
		binary.BigEndian.PutUint64(b, uint64(n))
		hdr = append(append(hdr, 127), b...)
	}
	if _, err := ws.rw.Write(hdr); err != nil {
		return err
	}
	if _, err := ws.rw.Write(p); err != nil {
		return err
	}
	return ws.rw.Flush()
}

// wsProxy pipes a websocket to a TCP address until either side closes.
func wsProxy(ws *wsConn, addr string) {
	defer ws.c.Close()
	tcp, err := net.Dial("tcp", addr)
	if err != nil {
		ws.writeFrame(0x8, nil)
		return
	}
	defer tcp.Close()
	done := make(chan struct{}, 2)
	go func() {
		buf := make([]byte, 64*1024)
		for {
			n, err := tcp.Read(buf)
			if n > 0 {
				if ws.writeFrame(0x2, buf[:n]) != nil {
					break
				}
			}
			if err != nil {
				break
			}
		}
		done <- struct{}{}
	}()
	go func() {
		for {
			p, err := ws.readFrame()
			if err != nil {
				break
			}
			if _, err := tcp.Write(p); err != nil {
				break
			}
		}
		done <- struct{}{}
	}()
	<-done
}

// sameOrigin blocks websocket connections opened by other web sites.
func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	o = strings.TrimPrefix(strings.TrimPrefix(o, "https://"), "http://")
	return o == r.Host
}
