//go:build windows

package main

import (
	"testing"
	"unsafe"
)

func TestCString(t *testing.T) {
	if got := cString(0); got != "" {
		t.Fatalf("cString(0) = %q, want empty", got)
	}
	empty := []byte{0}
	if got := cString(uintptr(unsafe.Pointer(&empty[0]))); got != "" {
		t.Fatalf("cString(empty) = %q, want empty", got)
	}
	raw := append([]byte(`{"text":"你好 世界"}`), 0)
	if got := cString(uintptr(unsafe.Pointer(&raw[0]))); got != `{"text":"你好 世界"}` {
		t.Fatalf("cString(raw) = %q, want JSON", got)
	}
}
