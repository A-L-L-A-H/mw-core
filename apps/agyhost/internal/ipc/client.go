package ipc

import (
	"encoding/json"
	"net"
)

func unmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

func Dial(name string) (net.Conn, error) {
	return net.Dial("unix", normalizePipeName(name))
}
