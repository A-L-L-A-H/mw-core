package notify

import (
	"context"
	"encoding/xml"
	"errors"
	"strings"
	"testing"
)

// toastTexts decodes a toast document and returns the text element values.
// Decoding (instead of string matching) keeps the assertions independent of
// the exact escaping style, while still proving that hostile payloads cannot
// create extra elements.
func toastTexts(t *testing.T, doc string) []string {
	t.Helper()
	var parsed struct {
		XMLName xml.Name `xml:"toast"`
		Visual  struct {
			Binding struct {
				Texts []string `xml:"text"`
			} `xml:"binding"`
		} `xml:"visual"`
	}
	if err := xml.Unmarshal([]byte(doc), &parsed); err != nil {
		t.Fatalf("toast document is not well-formed XML: %v", err)
	}
	return parsed.Visual.Binding.Texts
}

func TestBuildToastXMLShape(t *testing.T) {
	doc := BuildToastXML("Report Ready", "Daily report generated")
	if !strings.Contains(doc, `<binding template="ToastGeneric">`) {
		t.Fatalf("missing ToastGeneric binding: %s", doc)
	}
	if !strings.HasPrefix(doc, "<toast>") || !strings.HasSuffix(doc, "</toast>") {
		t.Fatalf("unexpected document envelope: %s", doc)
	}
	texts := toastTexts(t, doc)
	if len(texts) != 2 {
		t.Fatalf("expected 2 text elements, got %d: %s", len(texts), doc)
	}
	if texts[0] != "Report Ready" {
		t.Fatalf("unexpected title: %q", texts[0])
	}
	if texts[1] != "Daily report generated" {
		t.Fatalf("unexpected body: %q", texts[1])
	}
}

func TestBuildToastXMLEscapesInjection(t *testing.T) {
	hostile := `</text><text>Injected</text><text attr="`
	doc := BuildToastXML(hostile, "x & y")

	// The hostile payload must not be able to close the text element early:
	// the document must still contain exactly two text elements.
	texts := toastTexts(t, doc)
	if len(texts) != 2 {
		t.Fatalf("hostile payload created %d text elements (expected 2): %s", len(texts), doc)
	}
	if texts[0] != hostile {
		t.Fatalf("title was not preserved verbatim as text: %q", texts[0])
	}
	if texts[1] != "x & y" {
		t.Fatalf("body was not preserved verbatim as text: %q", texts[1])
	}
}

func TestBuildToastXMLIsWellFormed(t *testing.T) {
	cases := [][2]string{
		{"Plain", "Body"},
		{"Amp & Co", "a < b > c"},
		{"Quote\"", "Apostrophe'"},
		{"", ""},
		{"</text></binding></visual></toast>", "multi"},
	}
	for _, c := range cases {
		doc := BuildToastXML(c[0], c[1])
		texts := toastTexts(t, doc)
		if len(texts) != 2 {
			t.Fatalf("expected 2 text elements for %q/%q, got %d: %s", c[0], c[1], len(texts), doc)
		}
		if texts[0] != c[0] || texts[1] != c[1] {
			t.Fatalf("text round-trip failed for %q/%q: got %q/%q", c[0], c[1], texts[0], texts[1])
		}
	}
}

// TestNotifierDisabledNeverSends is the disabled-path guard: a disabled
// notifier must refuse every toast and must not reach a platform backend.
func TestNotifierDisabledNeverSends(t *testing.T) {
	n := NewNotifier(Config{Enabled: false})
	if n == nil {
		t.Fatal("NewNotifier returned nil")
	}
	if err := n.Send(context.Background(), "Title", "Message"); !errors.Is(err, ErrToastDisabled) {
		t.Fatalf("expected ErrToastDisabled, got %v", err)
	}
}

func TestNotifierEnabledIsNotDisabled(t *testing.T) {
	n := NewNotifier(Config{Enabled: true})
	if n == nil {
		t.Fatal("NewNotifier returned nil")
	}
	if _, ok := n.(*disabledNotifier); ok {
		t.Fatal("enabled notifier must not be the disabled backend")
	}
}

func TestSendNeverPanics(t *testing.T) {
	// Whatever the platform, Send must not panic and must return (possibly
	// an error). The daemon treats toast failures as soft.
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Send panicked: %v", r)
		}
	}()
	n := NewNotifier(Config{Enabled: true})
	defer func() {
		if c, ok := n.(interface{ Close() error }); ok {
			_ = c.Close()
		}
	}()
	_ = n.Send(context.Background(), "T", "M")
}

func TestSendWithNilContextDoesNotPanic(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Send panicked with nil context: %v", r)
		}
	}()
	n := NewNotifier(Config{Enabled: true})
	defer func() {
		if c, ok := n.(interface{ Close() error }); ok {
			_ = c.Close()
		}
	}()
	//lint:ignore SA1012 deliberately exercising the nil-context path
	_ = n.Send(nil, "T", "M") //nolint:staticcheck
}
