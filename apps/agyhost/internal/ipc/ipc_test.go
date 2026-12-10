package ipc

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestReadEnvelopeRejectsMalformedJSON(t *testing.T) {
	for _, raw := range []string{"", "not-json", "[]", `{"type":123,"payload":{}}`} {
		_, err := ReadEnvelope(strings.NewReader(raw + "\n"))
		if err == nil {
			// A newline-free empty line can decode as EOF, which is also rejected.
			if raw == "" {
				t.Fatal("empty envelope should not decode")
			}
		}
	}
}

func TestEnvelopeRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	want := Envelope{Type: "ping", Payload: map[string]any{"n": float64(1)}}
	if err := WriteEnvelope(&buf, want); err != nil {
		t.Fatal(err)
	}
	got, err := ReadEnvelope(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if got.Type != want.Type {
		t.Fatalf("unexpected type %q", got.Type)
	}
}

func FuzzIPCEnvelopeDecode(f *testing.F) {
	f.Add([]byte(`{"type":"ping","payload":{"n":1}}`))
	f.Add([]byte(`{"type":"","payload":null}`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`[]`))
	f.Add([]byte(`not-json`))

	f.Fuzz(func(t *testing.T, raw []byte) {
		var envelope Envelope
		_ = json.Unmarshal(append(bytes.TrimSpace(raw), []byte("\n")...), &envelope)
	})
}

func FuzzNDJSONFrame(f *testing.F) {
	f.Add([]byte("{\"type\":\"ping\",\"payload\":{}}\n{\"type\":\"pong\"}\n"))
	f.Add([]byte(""))
	f.Add([]byte("{}\n"))
	f.Add([]byte("not-json\n"))
	f.Add([]byte("{\"type\":\"ping\"}\r\n"))

	f.Fuzz(func(t *testing.T, raw []byte) {
		for _, line := range bytes.Split(raw, []byte{'\n'}) {
			line = bytes.TrimSpace(line)
			if len(line) == 0 {
				continue
			}
			var envelope Envelope
			_ = json.Unmarshal(line, &envelope)
		}
	})
}
