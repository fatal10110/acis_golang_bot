package botwire

import (
	"bytes"
	"math"
	"testing"

	loginpackets "github.com/fatal10110/acis_golang/shared/login/clientpackets"
	gamepackets "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// TestSharedEncodersWriteTheSameBytes compares what each login and handshake
// encoder of the bot writes with what the shared module's writes for the same
// input, before the bot's are replaced (#1144). It goes with the bot's copy.
func TestSharedEncodersWriteTheSameBytes(t *testing.T) {
	compared := 0
	same := func(name string, old []byte, shared func(*wire.Writer)) {
		t.Helper()
		var w wire.Writer
		shared(&w)
		compared++
		if !bytes.Equal(old, w.Bytes()) {
			t.Errorf("%s: bot wrote %x, shared writes %x", name, old, w.Bytes())
		}
	}

	ints := []int32{0, 1, 746, -1, 0x5a5a5a5a, math.MaxInt32, math.MinInt32}
	for _, v := range ints {
		same("AuthGameGuard", EncodeAuthGameGuard(v), func(w *wire.Writer) {
			loginpackets.EncodeAuthGameGuard(w, loginpackets.AuthGameGuard{SessionID: v})
		})
		same("ProtocolVersion", EncodeProtocolVersion(v), func(w *wire.Writer) {
			gamepackets.EncodeProtocolVersion(w, gamepackets.ProtocolVersion{Revision: v})
		})
		same("RequestGameStart", EncodeRequestGameStart(v), func(w *wire.Writer) {
			gamepackets.EncodeRequestGameStart(w, gamepackets.RequestGameStart{Slot: v})
		})
	}
	for _, k := range [][2]int32{{0, 0}, {7, -9}, {math.MaxInt32, math.MinInt32}} {
		same("RequestServerList", EncodeRequestServerList(k[0], k[1]), func(w *wire.Writer) {
			loginpackets.EncodeRequestServerList(w, loginpackets.RequestServerList{SessionKey1: k[0], SessionKey2: k[1]})
		})
		for _, id := range []byte{0, 1, 3, 255} {
			same("RequestServerLogin", EncodeRequestServerLogin(k[0], k[1], id), func(w *wire.Writer) {
				loginpackets.EncodeRequestServerLogin(w, loginpackets.RequestServerLogin{SessionKey1: k[0], SessionKey2: k[1], ServerID: id})
			})
		}
	}

	// Raw RSA has no padding, so one key gives one ciphertext per block.
	// The names and passwords run up to and past their fields.
	priv, _ := newLoginKey(t)
	names := []string{"", "bot7", "BoT7", "abcdefghijklm", "abcdefghijklmn", "abcdefghijklmno", "Üñîçødé-name-past"}
	passwords := []string{"", "secret", "abcdefghijklmno", "abcdefghijklmnop", "abcdefghijklmnopq", "pässwörd-past-its-end"}
	for _, name := range names {
		for _, password := range passwords {
			same("RequestAuthLogin", EncodeRequestAuthLogin(&priv.PublicKey, name, password), func(w *wire.Writer) {
				loginpackets.EncodeRequestAuthLogin(w, loginpackets.RequestAuthLogin{Username: name, Password: password}, &priv.PublicKey)
			})
		}
		keys := SessionKeys{LoginKey1: 1, LoginKey2: -2, PlayKey1: 3, PlayKey2: math.MinInt32}
		same("AuthLogin", EncodeAuthLogin(name, keys), func(w *wire.Writer) {
			gamepackets.EncodeAuthLogin(w, gamepackets.AuthLogin{
				LoginName: name, PlayKey1: keys.PlayKey1, PlayKey2: keys.PlayKey2, LoginKey1: keys.LoginKey1, LoginKey2: keys.LoginKey2,
			})
		})
	}

	// Every character the bot can ask for: EnterGame refuses a class that is
	// not a starting one and an appearance Validate refuses before it sends.
	for _, c := range StartingClasses() {
		for sex := SexMale; sex <= SexFemale; sex++ {
			for style := range maxHairStyle(sex) + 1 {
				for color := range int32(4) {
					for face := range int32(3) {
						a := Appearance{Sex: sex, HairStyle: style, HairColor: color, Face: face}
						if err := a.Validate(); err != nil {
							t.Fatal(err)
						}
						same("RequestCharacterCreate", EncodeRequestCharacterCreate("Bot7ü", c, a), func(w *wire.Writer) {
							gamepackets.EncodeRequestCharacterCreate(w, gamepackets.RequestCharacterCreate{
								Name: "Bot7ü", Race: c.Race, Sex: int8(a.Sex), ClassID: c.ID,
								HairStyle: byte(a.HairStyle), HairColor: byte(a.HairColor), Face: byte(a.Face),
							})
						})
					}
				}
			}
		}
	}

	same("EnterWorld", EncodeEnterWorld(), gamepackets.EncodeEnterWorld)
	same("Logout", EncodeLogout(), gamepackets.EncodeLogout)
	t.Logf("compared %d packets", compared)
}
