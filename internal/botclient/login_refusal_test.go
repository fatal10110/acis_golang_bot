package botclient

import (
	"errors"
	"testing"

	"github.com/fatal10110/acis_golang/shared/opcode"
)

// TestLoginRefusalOfAnyLength: a refused password halts all logins however
// long its LoginFail is. It never ends the attempt as an undecodable packet,
// which the bot would retry until the server bans the IP.
func TestLoginRefusalOfAnyLength(t *testing.T) {
	blocks := func(p []byte, n int) []byte { return append(p, make([]byte, n-len(p))...) }
	for name, frame := range map[string][]byte{
		"as padded":        blocks(packet(0x01, 3), 16),
		"a block too long": blocks(packet(0x01, 3), 24),
		"more fields":      blocks(packet(0x01, 3, 7, 7, 7), 32),
		"unpadded":         packet(0x01, 3),
	} {
		err := expectLoginReply(frame, opcode.LoginServerLoginOk, "LoginOk")
		if !credentialRefused(err) || errors.Is(err, errDecode) || notReady(err) {
			t.Errorf("%s: err = %v, want a refused credential", name, err)
		}
	}
}
