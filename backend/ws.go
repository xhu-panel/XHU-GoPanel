package main

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type wsConn struct {
	conn net.Conn
	w    *bufio.Writer
	r    *bufio.Reader
	send chan []byte
	mu   sync.Mutex
}

type Hub struct {
	mu      sync.Mutex
	clients map[*wsConn]bool
	col     *Collector
}

func NewHub(col *Collector) *Hub {
	return &Hub{clients: map[*wsConn]bool{}, col: col}
}

func (h *Hub) Run() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for range t.C {
		m, s := h.col.Snapshot()
		payload, err := json.Marshal(map[string]interface{}{"metrics": m, "sample": s})
		if err != nil {
			continue
		}
		h.broadcast(payload)
	}
}

func (h *Hub) broadcast(data []byte) {
	h.mu.Lock()
	list := make([]*wsConn, 0, len(h.clients))
	for c := range h.clients {
		list = append(list, c)
	}
	h.mu.Unlock()
	for _, c := range list {
		select {
		case c.send <- data:
		default:
			h.remove(c)
		}
	}
}

func (h *Hub) remove(c *wsConn) {
	h.mu.Lock()
	if h.clients[c] {
		delete(h.clients, c)
	}
	h.mu.Unlock()
	_ = c.conn.Close()
}

func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	c, err := upgradeWS(w, r)
	if err != nil {
		return
	}
	h.mu.Lock()
	h.clients[c] = true
	h.mu.Unlock()
	go h.writer(c)
	h.reader(c)
}

func upgradeWS(w http.ResponseWriter, r *http.Request) (*wsConn, error) {
	key := r.Header.Get("Sec-WebSocket-Key")
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || key == "" {
		fail(w, "需要 WebSocket 升级请求")
		return nil, errors.New("invalid websocket upgrade")
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		fail(w, "不支持 Hijack")
		return nil, errors.New("hijack unsupported")
	}
	conn, rw, err := hj.Hijack()
	if err != nil {
		return nil, err
	}
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	accept := base64.StdEncoding.EncodeToString(sum[:])
	_, err = rw.WriteString("HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n\r\n")
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = rw.Flush()
	return &wsConn{conn: conn, r: rw.Reader, w: rw.Writer, send: make(chan []byte, 4)}, nil
}

func (h *Hub) writer(c *wsConn) {
	for msg := range c.send {
		c.mu.Lock()
		err := writeFrame(c.w, 0x81, msg)
		if err == nil {
			err = c.w.Flush()
		}
		c.mu.Unlock()
		if err != nil {
			h.remove(c)
			return
		}
	}
}

func (h *Hub) reader(c *wsConn) {
	defer h.remove(c)
	for {
		op, data, err := readFrame(c.r)
		if err != nil {
			return
		}
		switch op {
		case 0x8:
			return
		case 0x9:
			c.mu.Lock()
			err = writeFrame(c.w, 0x8A, data)
			if err == nil {
				err = c.w.Flush()
			}
			c.mu.Unlock()
			if err != nil {
				return
			}
		}
	}
}

func writeFrame(w *bufio.Writer, opcode byte, payload []byte) error {
	n := len(payload)
	var header []byte
	switch {
	case n < 126:
		header = []byte{opcode, byte(n)}
	case n < 65536:
		header = make([]byte, 4)
		header[0], header[1] = opcode, 126
		binary.BigEndian.PutUint16(header[2:], uint16(n))
	default:
		header = make([]byte, 10)
		header[0], header[1] = opcode, 127
		binary.BigEndian.PutUint64(header[2:], uint64(n))
	}
	if _, err := w.Write(header); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

func readFrame(r *bufio.Reader) (byte, []byte, error) {
	var h [2]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return 0, nil, err
	}
	opcode := h[0] & 0x0f
	masked := h[1]&0x80 != 0
	length := uint64(h[1] & 0x7f)
	switch length {
	case 126:
		var b [2]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, nil, err
		}
		length = uint64(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, nil, err
		}
		length = binary.BigEndian.Uint64(b[:])
	}
	if length > 1<<20 {
		return 0, nil, io.ErrUnexpectedEOF
	}
	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(r, mask[:]); err != nil {
			return 0, nil, err
		}
	}
	data := make([]byte, length)
	if _, err := io.ReadFull(r, data); err != nil {
		return 0, nil, err
	}
	if masked {
		for i := range data {
			data[i] ^= mask[i%4]
		}
	}
	return opcode, data, nil
}
