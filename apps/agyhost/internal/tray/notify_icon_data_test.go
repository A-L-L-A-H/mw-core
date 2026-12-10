//go:build windows

package tray

import (
	"reflect"
	"testing"
	"unsafe"
)

func TestNotifyIconDataWLayout(t *testing.T) {
	// NOTIFYICONDATAW (Windows 64-bit) expected total size:
	// cbSize(4) + hWnd(8) + uID(4) + uFlags(4) + uCallbackMessage(4) +
	// hIcon(8) + szTip[128](256) + dwState(4) + dwStateMask(4) +
	// szInfo[256](512) + uVersion/uTimeout(4) + szInfoTitle[64](128) +
	// dwInfoFlags(4) + guidItem(16) + hBalloonIcon(8) = 976 bytes.
	const expectedSize = 976
	if got := unsafe.Sizeof(notifyIconDataW{}); got != expectedSize {
		t.Fatalf("notifyIconDataW size = %d, want %d", got, expectedSize)
	}

	// Verify field offsets match the documented Win32 layout.
	type field struct {
		name string
		off  uintptr
	}
	expected := []field{
		{"CbSize", 0},
		{"Hwnd", 8}, // 4 bytes cbSize + 4 padding before 8-byte-aligned HWND
		{"UID", 16},
		{"UFlags", 20},
		{"UCallbackMessage", 24},
		{"HIcon", 32},
		{"SzTip", 40},
		{"DwState", 296},
		{"DwStateMask", 300},
		{"SzInfo", 304},
		{"UTimeout", 816}, // after SzInfo[256] = 304 + 512
		{"SzInfoTitle", 820},
		{"DwInfoFlags", 948},
		{"GuidItem", 952},
		{"HBalloonIcon", 968},
	}
	typ := reflect.TypeOf(notifyIconDataW{})
	for _, exp := range expected {
		f, ok := typ.FieldByName(exp.name)
		if !ok {
			t.Fatalf("field %q not found", exp.name)
		}
		if f.Offset != exp.off {
			t.Errorf("field %q offset = %d, want %d", exp.name, f.Offset, exp.off)
		}
	}
}
