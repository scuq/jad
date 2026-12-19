package guestbin

import (
	"runtime"
	"testing"
)

func TestBinaryIsEmbedded(t *testing.T) {
	// ELF on Linux, 64-bit Mach-O on macOS (ADR-015).
	magic := "\x7fELF"
	if runtime.GOOS == "darwin" {
		magic = "\xcf\xfa\xed\xfe"
	}
	if len(Binary) < 4 || string(Binary[:4]) != magic {
		t.Fatalf("the embedded jad-guest is not a binary for %s", runtime.GOOS)
	}
	if len(Hash()) != 16 {
		t.Fatalf("Hash() = %q, want 16 characters", Hash())
	}
}
