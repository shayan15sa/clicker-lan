//go:build windows

package inject

import (
	"runtime"
	"testing"
	"unsafe"
)

func TestWindowsInputStructSizes(t *testing.T) {
	want := uintptr(40)
	if runtime.GOARCH == "386" || runtime.GOARCH == "arm" {
		want = 28
	}
	if got := unsafe.Sizeof(winMouseInputEvent{}); got != want {
		t.Fatalf("sizeof(winMouseInputEvent) = %d, want %d", got, want)
	}
	if got := unsafe.Sizeof(winKeyboardInputEvent{}); got != want {
		t.Fatalf("sizeof(winKeyboardInputEvent) = %d, want %d", got, want)
	}
}
