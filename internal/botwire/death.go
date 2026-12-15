package botwire

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/network/wireconst"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// ConfirmDlg is a yes/no question from the server, such as a resurrection
// offer (MessageID 1510, Name the reviver).
type ConfirmDlg struct {
	MessageID int32
	// Name is the first text parameter, "" for none.
	Name string
	// Time is the countdown in milliseconds and RequesterID the object id
	// the answer echoes; the server leaves out each one that is zero, so a
	// lone trailing value reads as Time.
	Time, RequesterID int32
}

func (ConfirmDlg) IsEvent() {}

// EncodeDlgAnswer answers ConfirmDlg msg (accept 1, decline 0), echoing its
// requester id.
func EncodeDlgAnswer(msg int32, accept bool, requester int32) []byte {
	return clientFrame(gameclient.EncodeDlgAnswer, gameclient.DlgAnswer{MessageID: msg, Answer: wire.BoolInt32(accept), RequesterID: requester})
}

// EncodeRequestUserCommand runs a numbered slash command.
func EncodeRequestUserCommand(id int32) []byte {
	return clientFrame(gameclient.EncodeRequestUserCommand, gameclient.RequestUserCommand{CommandID: id})
}

// confirmDlgEvent names the dialog after its first text parameter.
func confirmDlgEvent(p gameserver.ConfirmDlg) Event {
	e := ConfirmDlg{MessageID: p.ID, Time: p.Time, RequesterID: p.RequesterID}
	for _, a := range p.Params {
		if a.Type == wireconst.SystemMessageParamText {
			e.Name = a.Text
			break
		}
	}
	return e
}
