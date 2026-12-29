package connector

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/require"
)

func packet(t *testing.T, typ uint8, payload []byte) []byte {
	t.Helper()

	header := RequestResponseHeader{Type: typ, DejaVu: 1}
	header.SetSize(uint32(8 + len(payload)))
	serialized, err := binarySerialize(header)
	require.NoError(t, err)

	return append(serialized, payload...)
}

func peersPacket(t *testing.T) []byte {
	return packet(t, initialHandshakeTypeResponse, []byte{1, 2, 3, 4, 5, 6, 7, 8, 0, 0, 0, 0, 9, 9, 9, 9})
}

func join(parts ...[]byte) []byte {
	return bytes.Join(parts, nil)
}

func TestReadHeaderAndSkipPayload(t *testing.T) {
	next := packet(t, EndResponse, nil)

	for _, payloadSize := range []int{0, 1, 100_000, 0xFFFFFF - 8} {
		for _, padding := range []int{0, 8, 16, maxZeroPadding} {
			t.Run(fmt.Sprintf("payload %d, padding %d", payloadSize, padding), func(t *testing.T) {
				skipped := packet(t, 1, bytes.Repeat([]byte{0xFF}, payloadSize))
				r := iotest.HalfReader(bytes.NewReader(join(make([]byte, padding), skipped, next)))

				header, err := ReadHeader(r)
				require.NoError(t, err)
				require.Equal(t, uint8(1), header.Type)
				require.NoError(t, header.SkipPayload(r))

				rest, err := io.ReadAll(r)
				require.NoError(t, err)
				require.Equal(t, next, rest)
			})
		}
	}
}

func TestReadHeader_rejectsSizeBelowHeaderSize(t *testing.T) {
	for size := byte(0); size < 8; size++ {
		_, err := ReadHeader(bytes.NewReader([]byte{size, 0, 0, 1, 1, 0, 0, 0}))
		require.ErrorContains(t, err, fmt.Sprintf("invalid packet size %d", size))

		header := RequestResponseHeader{Size: [3]uint8{size}}
		require.ErrorContains(t, header.SkipPayload(bytes.NewReader(nil)), fmt.Sprintf("invalid packet size %d", size))
	}
}

func TestReadHeader_tooMuchZeroPadding(t *testing.T) {
	input := join(make([]byte, maxZeroPadding+8), packet(t, 1, nil))

	_, err := ReadHeader(bytes.NewReader(input))
	require.ErrorIs(t, err, errTooMuchZeroPadding)
}

func TestSkipPayload_truncated(t *testing.T) {
	r := bytes.NewReader(packet(t, 1, make([]byte, 100))[:107])
	header, err := ReadHeader(r)
	require.NoError(t, err)
	require.ErrorIs(t, header.SkipPayload(r), io.ErrUnexpectedEOF)
}

// The node sends its peers and the first reply with zero padding in front, and the
// reply in two segments. The next reply is only read correctly if the first one was
// read to its end.
func TestConnHandler_paddingAndSplitPackets(t *testing.T) {
	padding, peers := make([]byte, 16), peersPacket(t)
	firstReply := packet(t, 28, bytes.Repeat([]byte{0x11}, 16))
	secondReply := packet(t, 28, []byte{1, 2, 3, 4})

	client, node := net.Pipe()
	defer client.Close()
	defer node.Close()

	go func() {
		request := make([]byte, 8)
		_, _ = io.ReadFull(node, request)
		for _, segment := range [][]byte{padding, peers, padding, firstReply[:10], firstReply[10:]} {
			_, _ = node.Write(segment)
		}
		_, _ = io.ReadFull(node, request)
		_, _ = node.Write(secondReply)
	}()

	handler, err := newConnHandler(client, 5*time.Second)
	require.NoError(t, err)
	require.Equal(t, []string{"1.2.3.4", "5.6.7.8", "9.9.9.9"}, handler.peers)

	var reply rawReply
	require.NoError(t, handler.handleCoreRequest(t.Context(), initialHandshakeTypeRequest, nil, &reply))
	require.Equal(t, rawReply(secondReply), reply)
}

type rawReply []byte

func (rr *rawReply) UnmarshallFromReader(r io.Reader) error {
	*rr = make([]byte, 12)
	_, err := io.ReadFull(r, *rr)

	return err
}
