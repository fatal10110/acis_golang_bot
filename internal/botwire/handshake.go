package botwire

import (
	"fmt"

	gamecipher "github.com/fatal10110/acis_golang/shared/cipher"
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// The game server's handshake packets, from ProtocolVersion to the UserInfo
// of the EnterWorld burst. The layouts are the shared module's
// (shared/network); this file turns them into the bot's types. UserInfo is a
// character packet: DecodeUserInfo still reads it from the bot's own layout.

// Self is the bot's own character as the EnterWorld burst described it.
type Self struct {
	// Name is the character's, the one selected or created.
	Name string
	// Slots is how many characters the account held once this one was
	// chosen: CharSelectInfo's count, after the creation if there was one.
	Slots    int
	ObjectID int32
	X, Y, Z  int32
	Heading  int32
	// Burst holds copies of the EnterWorld frames that preceded UserInfo
	// (objects already in sight among them), in arrival order.
	Burst [][]byte
	// UserInfo is a copy of the burst's UserInfo frame. NewWorld replays
	// it after Burst.
	UserInfo []byte
}

// DecodeVersionCheck returns the full cipher key (the dynamic half the
// packet carries plus the static half) and whether the server enabled crypt.
func DecodeVersionCheck(raw []byte) ([]byte, bool, error) {
	p, err := gameserver.DecodeVersionCheck(raw)
	if err != nil {
		return nil, false, fmt.Errorf("first game packet is not VersionCheck (%d bytes): %w", len(raw), err)
	}
	key := make([]byte, gamecipher.KeySize)
	n := copy(key, p.Key[:])
	copy(key[n:], gamecipher.StaticKey[:])
	return key, p.CipherEnabled, nil
}

// DecodeAuthLoginFail returns why the game server refused the session keys.
func DecodeAuthLoginFail(raw []byte) (int32, error) {
	p, err := gameserver.DecodeAuthLoginFail(raw)
	return int32(p.Reason), err
}

// DecodeCharCreateOk checks a CharCreateOk.
func DecodeCharCreateOk(raw []byte) error { return gameserver.DecodeCharCreateOk(raw) }

// DecodeCharCreateFail returns why a character creation was refused.
func DecodeCharCreateFail(raw []byte) (int32, error) {
	p, err := gameserver.DecodeCharCreateFail(raw)
	return int32(p.Reason), err
}

// DecodeCharSelected returns the name of the character CharSelected echoes.
func DecodeCharSelected(raw []byte) (string, error) {
	p, err := gameserver.DecodeCharSelected(raw)
	return p.Name, err
}

// DecodeUserInfo reads the leading position and object id of UserInfo.
func DecodeUserInfo(raw []byte) (Self, error) {
	r := wire.NewPacketReader(raw)
	var s Self
	s.X, s.Y, s.Z = r.ReadInt32(), r.ReadInt32(), r.ReadInt32()
	s.Heading = r.ReadInt32()
	s.ObjectID = r.ReadInt32()
	if err := r.Err(); err != nil {
		return Self{}, fmt.Errorf("decode UserInfo: %w", err)
	}
	return s, nil
}

// EncodeProtocolVersion writes the client's protocol revision.
func EncodeProtocolVersion(revision int32) []byte {
	var w wire.Writer
	gameclient.EncodeProtocolVersion(&w, gameclient.ProtocolVersion{Revision: revision})
	return w.Bytes()
}

// EncodeAuthLogin writes the account name and the session keys.
func EncodeAuthLogin(account string, k SessionKeys) []byte {
	var w wire.Writer
	gameclient.EncodeAuthLogin(&w, gameclient.AuthLogin{
		LoginName: account,
		PlayKey1:  k.PlayKey1, PlayKey2: k.PlayKey2,
		LoginKey1: k.LoginKey1, LoginKey2: k.LoginKey2,
	})
	return w.Bytes()
}

// EncodeRequestCharacterCreate asks for a character named name of class c
// with appearance a; the six stat fields are ignored by the server. a passes
// Validate: the shared packet holds the sex in an int8 and the hair and face
// in a byte each, as the server reads them.
func EncodeRequestCharacterCreate(name string, c StartingClass, a Appearance) []byte {
	var w wire.Writer
	gameclient.EncodeRequestCharacterCreate(&w, gameclient.RequestCharacterCreate{
		Name: name, Race: c.Race, Sex: int8(a.Sex), ClassID: c.ID,
		HairStyle: byte(a.HairStyle), HairColor: byte(a.HairColor), Face: byte(a.Face),
	})
	return w.Bytes()
}

// EncodeRequestGameStart selects the character in slot.
func EncodeRequestGameStart(slot int32) []byte {
	var w wire.Writer
	gameclient.EncodeRequestGameStart(&w, gameclient.RequestGameStart{Slot: slot})
	return w.Bytes()
}
