package botwire

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// clientFrame is the frame of req, opcode first, as the shared module's
// encoder enc writes it.
func clientFrame[T any](enc func(*wire.Writer, T), req T) []byte {
	var w wire.Writer
	enc(&w, req)
	return w.Bytes()
}

// storeMessageFrame is the title message op of a player store: the shared
// encoder takes the opcode, which the three messages do not share.
func storeMessageFrame(op byte, text string) []byte {
	var w wire.Writer
	gameclient.EncodeStoreMessage(&w, gameclient.StoreMessage{Text: text}, op)
	return w.Bytes()
}

// siegeListFrame is the siege attacker or defender list request op.
func siegeListFrame(op byte, castle int32) []byte {
	var w wire.Writer
	gameclient.EncodeRequestSiegeList(&w, gameclient.RequestSiegeList{ID: castle}, op)
	return w.Bytes()
}
