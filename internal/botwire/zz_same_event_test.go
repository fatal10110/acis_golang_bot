package botwire

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	s "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// oldDecode is DecodeEvent's path through the bot's own decoders.
func oldDecode(raw []byte) (Event, bool, error) {
	decode := eventDecoders[raw[0]]
	if raw[0] == opcode.GameServerExtended && len(raw) >= 3 {
		decode = extEventDecoders[uint16(raw[1])|uint16(raw[2])<<8]
	}
	if decode == nil {
		return nil, false, nil
	}
	r := wire.NewPacketReader(raw)
	if raw[0] == opcode.GameServerExtended {
		r.Skip(2)
	}
	ev := decode(r)
	if err := r.Err(); err != nil {
		return nil, true, err
	}
	if n := r.Remaining(); n != 0 {
		return nil, true, fmt.Errorf("%w (%d)", ErrTrailingBytes, n)
	}
	return ev, true, nil
}

// fill sets every field of v to a random value: distinct numbers, so a field
// read from another's place differs.
func fill(rng *rand.Rand, v reflect.Value) {
	switch v.Kind() {
	case reflect.Bool:
		v.SetBool(rng.Intn(2) == 1)
	case reflect.Int, reflect.Int32, reflect.Int64:
		v.SetInt(int64(int32(rng.Uint32())))
	case reflect.Int16:
		v.SetInt(int64(int16(rng.Uint32())))
	case reflect.Uint8:
		v.SetUint(uint64(uint8(rng.Uint32())))
	case reflect.Uint16:
		v.SetUint(uint64(uint16(rng.Uint32())))
	case reflect.Float64:
		v.SetFloat(rng.Float64() * 3)
	case reflect.String:
		v.SetString(fmt.Sprintf("s%d", rng.Intn(1000)))
	case reflect.Struct:
		for i := range v.NumField() {
			fill(rng, v.Field(i))
		}
	case reflect.Array:
		for i := range v.Len() {
			fill(rng, v.Index(i))
		}
	case reflect.Slice:
		n := rng.Intn(4)
		v.Set(reflect.Zero(v.Type()))
		if n > 0 {
			v.Set(reflect.MakeSlice(v.Type(), n, n))
			for i := range n {
				fill(rng, v.Index(i))
			}
		}
	default:
		panic(v.Kind().String())
	}
}

func filled[P any](rng *rand.Rand) P {
	var p P
	fill(rng, reflect.ValueOf(&p).Elem())
	return p
}

func enc[P any](encode func(*wire.Writer, P), p P) []byte {
	var w wire.Writer
	encode(&w, p)
	return w.Bytes()
}

func enc0(encode func(*wire.Writer)) []byte {
	var w wire.Writer
	encode(&w)
	return w.Bytes()
}

func TestSharedSocialDecodersGiveTheSameEvent(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	gen := map[byte]func() []byte{
		opcode.GameServerSiegeAttackerList:         func() []byte { return enc(s.EncodeSiegeAttackerList, filled[s.SiegeAttackerList](rng)) },
		opcode.GameServerSiegeDefenderList:         func() []byte { return enc(s.EncodeSiegeDefenderList, filled[s.SiegeDefenderList](rng)) },
		opcode.GameServerPartySpelled:              func() []byte { return enc(s.EncodePartySpelled, filled[s.PartySpelled](rng)) },
		opcode.GameServerAskJoinParty:              func() []byte { return enc(s.EncodeAskJoinParty, filled[s.AskJoinParty](rng)) },
		opcode.GameServerPartyMatchList:            func() []byte { return enc(s.EncodePartyMatchList, filled[s.PartyMatchList](rng)) },
		opcode.GameServerPartyMatchDetail:          func() []byte { return enc(s.EncodePartyMatchDetail, filled[s.PartyMatchDetail](rng)) },
		opcode.GameServerJoinParty:                 func() []byte { return enc(s.EncodeJoinParty, filled[s.JoinParty](rng)) },
		opcode.GameServerPartySmallWindowAll:       func() []byte { return enc(s.EncodePartySmallWindowAll, filled[s.PartySmallWindowAll](rng)) },
		opcode.GameServerPartySmallWindowAdd:       func() []byte { return enc(s.EncodePartySmallWindowAdd, filled[s.PartySmallWindowAdd](rng)) },
		opcode.GameServerPartySmallWindowDeleteAll: func() []byte { return enc0(s.EncodePartySmallWindowDeleteAll) },
		opcode.GameServerPartySmallWindowDelete:    func() []byte { return enc(s.EncodePartySmallWindowDelete, filled[s.PartySmallWindowDelete](rng)) },
		opcode.GameServerPartySmallWindowUpdate:    func() []byte { return enc(s.EncodePartySmallWindowUpdate, filled[s.PartySmallWindowUpdate](rng)) },
		opcode.GameServerPartyMemberPosition:       func() []byte { return enc(s.EncodePartyMemberPosition, filled[s.PartyMemberPosition](rng)) },
		opcode.GameServerNpcHtmlMessage:            func() []byte { return enc(s.EncodeNpcHtmlMessage, filled[s.NpcHtmlMessage](rng)) },
		opcode.GameServerAcquireSkillList:          func() []byte { return enc(s.EncodeAcquireSkillList, filled[s.AcquireSkillList](rng)) },
		opcode.GameServerAcquireSkillInfo:          func() []byte { return enc(s.EncodeAcquireSkillInfo, filled[s.AcquireSkillInfo](rng)) },
		opcode.GameServerAcquireSkillDone:          func() []byte { return enc0(s.EncodeAcquireSkillDone) },
		opcode.GameServerHennaEquipList:            func() []byte { return enc(s.EncodeHennaEquipList, filled[s.HennaEquipList](rng)) },
		opcode.GameServerHennaInfo:                 func() []byte { return enc(s.EncodeHennaInfo, filled[s.HennaInfo](rng)) },

		opcode.GameServerPetStatusShow:       func() []byte { return enc(s.EncodePetStatusShow, filled[s.PetStatusShow](rng)) },
		opcode.GameServerPetInfo:             func() []byte { return enc(s.EncodePetInfo, filled[s.PetInfo](rng)) },
		opcode.GameServerPetStatusUpdate:     func() []byte { return enc(s.EncodePetStatusUpdate, filled[s.PetStatusUpdate](rng)) },
		opcode.GameServerPetDelete:           func() []byte { return enc(s.EncodePetDelete, filled[s.PetDelete](rng)) },
		opcode.GameServerSetSummonRemainTime: func() []byte { return enc(s.EncodeSetSummonRemainTime, filled[s.SetSummonRemainTime](rng)) },

		opcode.GameServerAskJoinPledge:              func() []byte { return enc(s.EncodeAskJoinPledge, filled[s.AskJoinPledge](rng)) },
		opcode.GameServerJoinPledge:                 func() []byte { return enc(s.EncodeJoinPledge, filled[s.JoinPledge](rng)) },
		opcode.GameServerPledgeShowMemberListAll:    func() []byte { return enc(s.EncodePledgeShowMemberListAll, filled[s.PledgeShowMemberListAll](rng)) },
		opcode.GameServerPledgeShowMemberListDelAll: func() []byte { return enc0(s.EncodePledgeShowMemberListDeleteAll) },
	}
	genExt := map[uint16]func() []byte{
		opcode.GameServerExClosePartyRoom:   func() []byte { return enc0(s.EncodeExClosePartyRoom) },
		opcode.GameServerExAskJoinPartyRoom: func() []byte { return enc(s.EncodeExAskJoinPartyRoom, filled[s.ExAskJoinPartyRoom](rng)) },

		opcode.GameServerExOpenMPCC:  func() []byte { return enc0(s.EncodeExOpenMPCC) },
		opcode.GameServerExCloseMPCC: func() []byte { return enc0(s.EncodeExCloseMPCC) },
		opcode.GameServerExMPCCPartyInfoUpdate: func() []byte {
			return enc(s.EncodeExMPCCPartyInfoUpdate, filled[s.ExMPCCPartyInfoUpdate](rng))
		},
		opcode.GameServerExMPCCShowPartyMemberInfo: func() []byte {
			return enc(s.EncodeExMPCCShowPartyMemberInfo, filled[s.ExMPCCShowPartyMemberInfo](rng))
		},
		opcode.GameServerExMultiPartyCommandChannelInfo: func() []byte {
			return enc(s.EncodeExMultiPartyCommandChannelInfo, filled[s.ExMultiPartyCommandChannelInfo](rng))
		},

		opcode.GameServerExDuelAskStart: func() []byte { return enc(s.EncodeExDuelAskStart, filled[s.ExDuelAskStart](rng)) },
		opcode.GameServerExDuelReady:    func() []byte { return enc(s.EncodeExDuelReady, filled[s.ExDuelReady](rng)) },
		opcode.GameServerExDuelStart:    func() []byte { return enc(s.EncodeExDuelStart, filled[s.ExDuelStart](rng)) },
		opcode.GameServerExDuelEnd:      func() []byte { return enc(s.EncodeExDuelEnd, filled[s.ExDuelEnd](rng)) },
		opcode.GameServerExDuelUpdateUserInfo: func() []byte {
			return enc(s.EncodeExDuelUpdateUserInfo, filled[s.ExDuelUpdateUserInfo](rng))
		},

		opcode.GameServerExOlympiadUserInfo: func() []byte { return enc(s.EncodeExOlympiadUserInfo, filled[s.ExOlympiadUserInfo](rng)) },
		opcode.GameServerExOlympiadMode:     func() []byte { return enc(s.EncodeExOlympiadMode, filled[s.ExOlympiadMode](rng)) },
		opcode.GameServerExOlympiadMatchEnd: func() []byte { return enc0(s.EncodeExOlympiadMatchEnd) },
	}
	same := func(raw []byte) {
		t.Helper()
		old, oldOK, oldErr := oldDecode(raw)
		got, ok, err := DecodeEvent(raw)
		if !oldOK || oldErr != nil || err != nil || !ok {
			t.Fatalf("opcode %s % x: old ok %v err %v, new ok %v err %v", opcodeName(raw), raw, oldOK, oldErr, ok, err)
		}
		if !reflect.DeepEqual(old, got) {
			t.Fatalf("opcode %s:\nold %#v\nnew %#v", opcodeName(raw), old, got)
		}
	}
	for op, g := range gen {
		if sharedDecoders[op] == nil || eventDecoders[op] == nil {
			t.Fatalf("opcode %#02x: not in both tables", op)
		}
		for range 2000 {
			same(g())
		}
	}
	for sub, g := range genExt {
		if sharedExtDecoders[sub] == nil || extEventDecoders[sub] == nil {
			t.Fatalf("sub-opcode %#04x: not in both tables", sub)
		}
		for range 2000 {
			same(g())
		}
	}
	// Every opcode both tables hold has a generator.
	for op := range 256 {
		if sharedDecoders[op] != nil && eventDecoders[op] != nil && gen[byte(op)] == nil {
			t.Fatalf("opcode %#02x has no generator", op)
		}
	}
	for sub := range extEventDecoders {
		if sharedExtDecoders[sub] != nil && genExt[sub] == nil {
			t.Fatalf("sub-opcode %#04x has no generator", sub)
		}
	}
	paths, err := filepath.Glob("testdata/recorded/*.bin")
	if err != nil {
		t.Fatal(err)
	}
	more, err := filepath.Glob(filepath.Join("..", "botclient", "testdata", "*", "*.bin"))
	if err != nil {
		t.Fatal(err)
	}
	recorded := 0
	for _, path := range append(paths, more...) {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok, _ := oldDecode(raw); ok {
			same(raw)
			recorded++
		}
	}
	t.Logf("%d opcodes, %d extended, %d recorded frames", len(gen), len(genExt), recorded)
}
