package guestbin

import "testing"

func TestBinaryIsEmbedded(t *testing.T) {
	if len(Binary) < 4 || string(Binary[:4]) != "\x7fELF" {
		t.Fatal("the embedded aditor-guest is not an ELF binary")
	}
	if len(Hash()) != 16 {
		t.Fatalf("Hash() = %q, want 16 characters", Hash())
	}
}
