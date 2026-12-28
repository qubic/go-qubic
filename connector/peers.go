package connector

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
)

const (
	initialHandshakeTypeResponse = 0
)

type PublicPeers []string

func (pp *PublicPeers) UnmarshallFromReader(r io.Reader) error {
	header, err := ReadHeader(r)
	if err != nil {
		return fmt.Errorf("reading header: %w", err)
	}

	if header.Type != initialHandshakeTypeResponse {
		return fmt.Errorf("Invalid header type, expected %d, found %d", initialHandshakeTypeResponse, header.Type)
	}

	var peers [4][4]byte

	err = binary.Read(r, binary.LittleEndian, &peers)
	if err != nil {
		return fmt.Errorf("reading public peers from reader: %w", err)
	}

	for _, peer := range peers {
		if peer == [4]byte{} {
			continue
		}
		ip := net.IP(peer[:])
		if ip == nil {
			continue
		}

		*pp = append(*pp, ip.String())
	}

	nextHeader, err := ReadHeader(r)
	if err != nil {
		return fmt.Errorf("reading header: %w", err)
	}

	err = nextHeader.SkipPayload(r)
	if err != nil {
		return fmt.Errorf("reading ignored bytes: %w", err)
	}

	return nil
}
