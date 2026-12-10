package ipc

import (
	"bufio"
	"net"
	"strings"
)

type Handler func(Envelope) (Envelope, error)

func Serve(listener net.Listener, h Handler) error {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return err
		}
		go handleConn(conn, h)
	}
}

func handleConn(conn net.Conn, h Handler) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		var env Envelope
		if err := jsonUnmarshal([]byte(line), &env); err != nil {
			continue
		}
		resp, err := h(env)
		if err != nil {
			resp = Envelope{Type: "error", Payload: map[string]any{"message": err.Error()}}
		}
		_ = WriteEnvelope(conn, resp)
	}
}

func jsonUnmarshal(b []byte, v any) error {
	return unmarshal(b, v)
}

func normalizePipeName(name string) string {
	return strings.TrimSpace(name)
}
