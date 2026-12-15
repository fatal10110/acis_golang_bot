package botwire

import (
	"bytes"
	"testing"

	gamecipher "github.com/fatal10110/acis_golang/shared/cipher"
)

// Opcodes and field orders in the expected payloads are the server's
// decoders (internal/gameserver/network/clientpackets) and encoders
// (internal/gameserver/network/serverpackets), written out literally.

func TestGameEncoders(t *testing.T) {
	keys := SessionKeys{LoginKey1: 1, LoginKey2: 2, PlayKey1: 3, PlayKey2: 4}
	tests := []struct {
		name string
		got  []byte
		want []byte
	}{
		// revision (protocolversion.go).
		{"ProtocolVersion", EncodeProtocolVersion(746), packet(0x00, 746)},
		// name, playKey2, playKey1, loginKey1, loginKey2 (authlogin.go).
		{"AuthLogin", EncodeAuthLogin("bot7", keys), packet(0x08, "bot7", 4, 3, 1, 2)},
		// name, race, sex, class, six stats, hair style, hair color, face
		// (requestcharactercreate.go).
		{"RequestCharacterCreate", EncodeRequestCharacterCreate("bot7", HumanFighter, Appearance{HairStyle: 1}), packet(0x0b, "bot7", 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0)},
		// slot, uint16, three int32 (requestgamestart.go).
		{"RequestGameStart", EncodeRequestGameStart(2), packet(0x0d, 2, uint16(0), 0, 0, 0)},
	}
	for _, tt := range tests {
		if !bytes.Equal(tt.got, tt.want) {
			t.Errorf("%s = %x, want %x", tt.name, tt.got, tt.want)
		}
	}
}

// versionCheck is the server's VersionCheck: a one, the dynamic key half,
// the crypt flag, then a fixed int32 one (versioncheck.go).
func versionCheck(dynamic []byte, enabled bool) []byte {
	flag := 0
	if enabled {
		flag = 1
	}
	return packet(0x00, byte(1), dynamic, flag, 1)
}

func TestDecodeVersionCheck(t *testing.T) {
	dynamic := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	wantKey := append(append([]byte(nil), dynamic...), gamecipher.StaticKey[:]...)
	tests := []struct {
		name        string
		raw         []byte
		wantEnabled bool
		wantErr     bool
	}{
		{"enabled", versionCheck(dynamic, true), true, false},
		{"disabled", versionCheck(dynamic, false), false, false},
		{"short", versionCheck(dynamic, true)[:17], false, true},
		{"long", append(versionCheck(dynamic, true), 0), false, true},
		{"wrong opcode", append([]byte{0x2e}, versionCheck(dynamic, true)[1:]...), false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key, enabled, err := DecodeVersionCheck(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatal("decoded without error")
				}
				return
			}
			if err != nil || enabled != tt.wantEnabled || !bytes.Equal(key, wantKey) {
				t.Fatalf("= %x, %v, %v; want %x, %v", key, enabled, err, wantKey, tt.wantEnabled)
			}
		})
	}
}
