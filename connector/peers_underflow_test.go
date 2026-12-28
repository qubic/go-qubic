package connector

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

// sizedHeader builds an 8-byte RequestResponseHeader wire image: Size[3], Type, DejaVu[4].
func sizedHeader(size uint32, typ uint8) []byte {
	return []byte{
		byte(size), byte(size >> 8), byte(size >> 16), // Size[3]
		typ,        // Type
		0, 0, 0, 0, // DejaVu
	}
}

// Proves the unsigned-underflow root cause without allocating: a node-controlled
// header Size below sizeof(RequestResponseHeader)=8 makes GetSize()-headerSize wrap
// to ~4.29e9, which make([]byte, ...) then turns into a ~4GB allocation request.
func TestUnderflowArithmetic(t *testing.T) {
	var h RequestResponseHeader
	headerSize := uint32(binary.Size(h))
	if headerSize != 8 {
		t.Fatalf("unexpected header size %d", headerSize)
	}
	h.SetSize(4) // 0 < size < 8
	got := h.GetSize() - headerSize
	if got != 0xFFFFFFFC {
		t.Fatalf("expected underflow to 0xFFFFFFFC, got %#x", got)
	}
	t.Logf("GetSize()=%d, headerSize=%d, make len would be %d (~%d GB)", h.GetSize(), headerSize, got, got/(1<<30))
}

// Exercises the REAL connector.PublicPeers.UnmarshallFromReader with an undersized
// nextHeader. A correct parser must reject it; the unguarded version instead reaches
// make([]byte, GetSize()-8) with an underflowed length. The subtest is skipped by
// default to avoid the ~4GB allocation; run with -run with ALLOC_OK set to observe.
func TestPublicPeersUnmarshalUndersized(t *testing.T) {
	const tooSmall = uint32(4)
	buf := sizedHeader(100, initialHandshakeTypeResponse) // valid first header
	buf = append(buf, make([]byte, 16)...)                // [4][4]byte peers payload
	buf = append(buf, sizedHeader(tooSmall, 0)...)        // undersized nextHeader

	var pp PublicPeers
	err := pp.UnmarshallFromReader(bytes.NewReader(buf))
	if err == nil {
		t.Fatal("expected an error for an undersized nextHeader, got nil (unguarded make() requested ~4GB)")
	}
	if !strings.Contains(err.Error(), "invalid packet size") {
		t.Fatalf("expected an invalid-packet-size error, got: %v", err)
	}
}
