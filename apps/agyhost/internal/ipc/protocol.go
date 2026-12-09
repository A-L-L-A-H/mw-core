package ipc

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
)

type Envelope struct {
	Type    string         `json:"type"`
	Payload map[string]any `json:"payload,omitempty"`
}

func WriteEnvelope(w io.Writer, e Envelope) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "%s\n", b)
	return err
}

func ReadEnvelope(r io.Reader) (Envelope, error) {
	var e Envelope
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil && err != io.EOF {
		return e, err
	}
	if line == "" {
		return e, io.EOF
	}
	err = json.Unmarshal([]byte(line), &e)
	return e, err
}
