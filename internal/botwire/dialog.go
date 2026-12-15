package botwire

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// NpcHtmlMessage opens a dialog: the HTML page of object ObjectID, or of
// item ItemID when an item opened it.
type NpcHtmlMessage struct {
	ObjectID int32
	HTML     string
	ItemID   int32
}

func (NpcHtmlMessage) IsEvent() {}

// decodeNpcHtmlMessage: object id, the page, item id
// (serverpackets/npchtmlmessage.go).
func decodeNpcHtmlMessage(r *wire.Reader) Event {
	return NpcHtmlMessage{ObjectID: r.ReadInt32(), HTML: r.ReadString(), ItemID: r.ReadInt32()}
}

// EncodeRequestBypassToServer sends bypass command cmd
// (clientpackets/html.go).
func EncodeRequestBypassToServer(cmd string) []byte {
	return clientFrame(gameclient.EncodeRequestBypassToServer, gameclient.RequestBypassToServer{Command: cmd})
}

// EncodeSendBypassBuildCmd is a GM's admin command: cmd is the command line
// without its leading "//" (server clientpackets/admin.go, one string). The
// server runs it only for a character of enough access level
// (network/admin.go sendBypassBuildCmd). Only the e2e harness's GM client
// sends it.
func EncodeSendBypassBuildCmd(cmd string) []byte {
	return clientFrame(gameclient.EncodeSendBypassBuildCmd, gameclient.SendBypassBuildCmd{Command: cmd})
}

func npcHtmlMessageEvent(p gameserver.NpcHtmlMessage) Event {
	return NpcHtmlMessage{ObjectID: p.ObjectID, HTML: p.HTML, ItemID: p.ItemID}
}
