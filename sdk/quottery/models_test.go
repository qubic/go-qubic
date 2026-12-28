package quottery

import (
	"bytes"
	"testing"

	"github.com/qubic/go-qubic/v2/common"
	"github.com/qubic/go-qubic/v2/connector"
	"github.com/stretchr/testify/require"
)

func TestActiveBets_UnmarshallFromReader(t *testing.T) {
	reply := func(count uint32) *bytes.Reader {
		header := connector.RequestResponseHeader{Type: connector.ContractFunctionResponse}
		header.SetSize(8 + 4 + 1024*4)
		data, err := common.BinarySerializeLE(struct {
			Header connector.RequestResponseHeader
			Bets   ActiveBets
		}{header, ActiveBets{Count: count, BetIDs: [1024]uint32{42}}})
		require.NoError(t, err)

		return bytes.NewReader(data)
	}

	for _, count := range []uint32{0, 1, 1024} {
		var bets ActiveBets
		require.NoError(t, bets.UnmarshallFromReader(reply(count)))
		require.Len(t, ActiveBetsConverter.ToProto(bets).ActiveBetIds, int(count))
	}

	var bets ActiveBets
	require.ErrorContains(t, bets.UnmarshallFromReader(reply(1025)), "invalid bet count 1025")
}
