package proto

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

func TestFrameRoundTrip(t *testing.T) {
	var b bytes.Buffer
	if err := Write(&b, TTerm, Term(7, []byte("abc"))); err != nil {
		t.Fatal(err)
	}
	typ, payload, err := Read(&b)
	if err != nil || typ != TTerm {
		t.Fatalf("Read = %v, %v", typ, err)
	}
	id, data, err := SplitTerm(payload)
	if err != nil || id != 7 || string(data) != "abc" {
		t.Fatalf("SplitTerm = %d, %q, %v", id, data, err)
	}
}

func TestReadRefusesBadSizes(t *testing.T) {
	for _, n := range []uint32{0, MaxFrame + 1} {
		var head [5]byte
		binary.BigEndian.PutUint32(head[:], n)
		if _, _, err := Read(bytes.NewReader(head[:])); !errors.Is(err, ErrFrameSize) {
			t.Errorf("length %d: err = %v, want ErrFrameSize", n, err)
		}
	}
	if _, _, err := SplitTerm([]byte{1, 2}); err == nil {
		t.Error("SplitTerm accepted a short payload")
	}
}
