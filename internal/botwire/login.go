package botwire

import (
	"bytes"
	"crypto/rsa"
	"fmt"
	"net"
	"strconv"

	commoncrypt "github.com/fatal10110/acis_golang/shared/crypt"
	loginclient "github.com/fatal10110/acis_golang/shared/login/clientpackets"
	logincrypt "github.com/fatal10110/acis_golang/shared/login/crypt"
	loginserver "github.com/fatal10110/acis_golang/shared/login/serverpackets"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// The login server's packets: what the login client reads and sends from Init
// to PlayOk. The layouts are the shared module's (shared/login); this file
// turns them into the bot's types. A decoder takes a decrypted frame, its
// filler and checksum included.

// SessionKeys are the login and play key pairs the login server hands out;
// the game server checks them against the login server on AuthLogin.
type SessionKeys struct {
	LoginKey1, LoginKey2 int32
	PlayKey1, PlayKey2   int32
}

// ServerEntry is one row of the login server's ServerList.
type ServerEntry struct {
	ID     byte
	Addr   string
	Online bool
}

// Init is the login server's first packet: the session id, the RSA key the
// credentials are encrypted with and the Blowfish key of the rest of the
// session.
type Init struct {
	SessionID   int32
	PublicKey   *rsa.PublicKey
	BlowfishKey []byte
}

// decodeLogin cuts a login frame to the payload it carries and decodes that.
// It fails on a frame that is not the length the login crypt pads the packet
// to.
func decodeLogin[T any](frame []byte, decode func([]byte) (T, error)) (T, error) {
	payload, err := loginserver.Unpad(frame)
	if err != nil {
		var zero T
		return zero, err
	}
	return decode(payload)
}

// DecodeInit decrypts the first login packet in place and parses it.
func DecodeInit(frame []byte) (Init, error) {
	if err := logincrypt.DecryptFirst(frame); err != nil {
		return Init{}, err
	}
	p, err := decodeLogin(frame, loginserver.DecodeInit)
	if err != nil {
		return Init{}, fmt.Errorf("first login packet is not Init: %w", err)
	}
	pub, err := commoncrypt.UnscrambleModulus(p.ScrambledModulus)
	if err != nil {
		return Init{}, err
	}
	return Init{SessionID: p.SessionID, PublicKey: pub, BlowfishKey: bytes.Clone(p.BlowfishKey)}, nil
}

// DecodeLoginOk returns the login key pair of LoginOk.
func DecodeLoginOk(frame []byte) (key1, key2 int32, err error) {
	p, err := decodeLogin(frame, loginserver.DecodeLoginOk)
	return p.SessionKey1, p.SessionKey2, err
}

// DecodePlayOk returns the play key pair of PlayOk.
func DecodePlayOk(frame []byte) (key1, key2 int32, err error) {
	p, err := decodeLogin(frame, loginserver.DecodePlayOk)
	return p.SessionKey1, p.SessionKey2, err
}

// DecodeServerList returns the rows of ServerList.
func DecodeServerList(frame []byte) ([]ServerEntry, error) {
	p, err := decodeLogin(frame, loginserver.DecodeServerList)
	if err != nil {
		return nil, fmt.Errorf("decode ServerList: %w", err)
	}
	servers := make([]ServerEntry, 0, len(p.Servers))
	for _, s := range p.Servers {
		addr := net.JoinHostPort(net.IP(s.IP[:]).String(), strconv.Itoa(int(s.Port)))
		servers = append(servers, ServerEntry{ID: s.ID, Addr: addr, Online: s.Online})
	}
	return servers, nil
}

// The three refusals are read from the head of the frame, the opcode and the
// reason, whatever follows. The credential breaker counts a LoginFail, so a
// refusal of an unexpected length must still be read as one, never as an
// undecodable packet the bot retries. The reason of a frame too short to
// carry it is 0.

// LoginFailReason is the reason of a LoginFail.
func LoginFailReason(frame []byte) int32 {
	p, _ := loginserver.DecodeLoginFail(head(frame, 5))
	return int32(p.Reason)
}

// PlayFailReason is the reason of a PlayFail.
func PlayFailReason(frame []byte) int32 {
	p, _ := loginserver.DecodePlayFail(head(frame, 2))
	return int32(p.Reason)
}

// AccountKickedReason is the reason of an AccountKicked.
func AccountKickedReason(frame []byte) int32 {
	p, _ := loginserver.DecodeAccountKicked(head(frame, 5))
	return int32(p.Reason)
}

// head is the first n bytes of frame, or all of a shorter one.
func head(frame []byte, n int) []byte { return frame[:min(len(frame), n)] }

// EncodeAuthGameGuard writes the session id, then four zero GameGuard words.
func EncodeAuthGameGuard(sessionID int32) []byte {
	var w wire.Writer
	loginclient.EncodeAuthGameGuard(&w, loginclient.AuthGameGuard{SessionID: sessionID})
	return w.Bytes()
}

// EncodeRequestAuthLogin RSA-encrypts (no padding) the credential block
// with the session's public key. Longer names and passwords are truncated
// to their fields.
func EncodeRequestAuthLogin(pub *rsa.PublicKey, account, password string) []byte {
	var w wire.Writer
	loginclient.EncodeRequestAuthLogin(&w, loginclient.RequestAuthLogin{Username: account, Password: password}, pub)
	return w.Bytes()
}

// EncodeRequestServerList writes the login key pair.
func EncodeRequestServerList(key1, key2 int32) []byte {
	var w wire.Writer
	loginclient.EncodeRequestServerList(&w, loginclient.RequestServerList{SessionKey1: key1, SessionKey2: key2})
	return w.Bytes()
}

// EncodeRequestServerLogin writes the login key pair and the chosen server.
func EncodeRequestServerLogin(key1, key2 int32, serverID byte) []byte {
	var w wire.Writer
	loginclient.EncodeRequestServerLogin(&w, loginclient.RequestServerLogin{SessionKey1: key1, SessionKey2: key2, ServerID: serverID})
	return w.Bytes()
}
