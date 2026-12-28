package nodetypes

import (
	"bytes"
	"fmt"
	"io"
	"testing"
	"testing/iotest"

	"github.com/qubic/go-qubic/v2/common"
	"github.com/qubic/go-qubic/v2/connector"
	"github.com/stretchr/testify/require"
)

func packet(t *testing.T, typ uint8, payload any) []byte {
	t.Helper()

	body, err := common.BinarySerializeLE(payload)
	require.NoError(t, err)

	header := connector.RequestResponseHeader{Type: typ, DejaVu: 1}
	header.SetSize(uint32(8 + len(body)))
	serialized, err := common.BinarySerializeLE(header)
	require.NoError(t, err)

	return append(serialized, body...)
}

func join(parts ...[]byte) []byte {
	return bytes.Join(parts, nil)
}

func TestComputors_UnmarshallFromReader(t *testing.T) {
	want := Computors{Epoch: 200, PubKeys: [NumberOfComputors][32]byte{{0xAB}}, Signature: [SignatureSize]byte{0xCD}}
	reply := packet(t, ComputorsTypeResponse, want)
	padding := make([]byte, 16)

	for name, input := range map[string][]byte{
		"reply only":         reply,
		"after big packet":   join(packet(t, 8, bytes.Repeat([]byte{0xFF}, 100_000)), reply),
		"after zero packet":  join(packet(t, 8, make([]byte, 100_000)), reply),
		"after empty packet": join(packet(t, 8, []byte{}), reply),
		"after padding":      join(padding, reply),
	} {
		t.Run(name, func(t *testing.T) {
			var got Computors
			require.NoError(t, got.UnmarshallFromReader(iotest.OneByteReader(bytes.NewReader(input))))
			require.Equal(t, want, got)
		})
	}
}

func TestPublicPeers_UnmarshallFromReader(t *testing.T) {
	peers := packet(t, InitialHandshakeTypeResponse, [4][4]byte{{1, 2, 3, 4}, {5, 6, 7, 8}})
	skipped := packet(t, 28, bytes.Repeat([]byte{0xFF}, 1000))
	next := packet(t, connector.EndResponse, []byte{})
	r := iotest.OneByteReader(bytes.NewReader(join(peers, make([]byte, 16), skipped, next)))

	var got PublicPeers
	require.NoError(t, got.UnmarshallFromReader(r))
	require.Equal(t, PublicPeers{"1.2.3.4", "5.6.7.8"}, got)

	rest, err := io.ReadAll(r)
	require.NoError(t, err)
	require.Equal(t, next, rest)
}

func TestUnmarshallFromReader_rejectsSizeBelowHeaderSize(t *testing.T) {
	peers := packet(t, InitialHandshakeTypeResponse, [4][4]byte{{1, 2, 3, 4}})

	for size := byte(0); size < 8; size++ {
		undersized := []byte{size, 0, 0, 28, 1, 0, 0, 0}
		want := fmt.Sprintf("invalid packet size %d", size)

		require.ErrorContains(t, new(Computors).UnmarshallFromReader(bytes.NewReader(undersized)), want)
		require.ErrorContains(t, new(PublicPeers).UnmarshallFromReader(bytes.NewReader(join(peers, undersized))), want)
	}
}

func txStatusPacket(t *testing.T, count int) []byte {
	return packet(t, TxStatusTypeResponse, struct {
		CurrentTick, Tick, TxCount uint32
		MoneyFlew                  [(MaxNumberOfTransactionsPerTick + 7) / 8]byte
		Digests                    [MaxNumberOfTransactionsPerTick][32]byte
	}{CurrentTick: 4300, Tick: 4242, TxCount: uint32(count), Digests: [MaxNumberOfTransactionsPerTick][32]byte{{0xAB}}})
}

func TestTransactionStatus_UnmarshallFromReader(t *testing.T) {
	for _, count := range []int{0, 1, MaxNumberOfTransactionsPerTick} {
		var status TransactionStatus
		require.NoError(t, status.UnmarshallFromReader(bytes.NewReader(txStatusPacket(t, count))))
		require.Equal(t, uint32(4242), status.Tick)
		require.Equal(t, uint32(count), status.TxCount)
		require.Len(t, status.TransactionDigests, count)
		if count > 0 {
			require.Equal(t, [32]byte{0xAB}, status.TransactionDigests[0])
		}
	}

	var status TransactionStatus
	err := status.UnmarshallFromReader(bytes.NewReader(txStatusPacket(t, MaxNumberOfTransactionsPerTick+1)))
	require.ErrorContains(t, err, "invalid tx count 4097")
	require.Nil(t, status.TransactionDigests)
}
