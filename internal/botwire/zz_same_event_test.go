package botwire

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	s "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/network/wireconst"
	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// oldDecode is DecodeEvent's path through the bot's own decoders.
func oldDecode(raw []byte) (Event, error) {
	r := wire.NewPacketReader(raw)
	ev := eventDecoders[raw[0]](r)
	if err := r.Err(); err != nil {
		return nil, err
	}
	if n := r.Remaining(); n != 0 {
		return nil, fmt.Errorf("%w (%d)", ErrTrailingBytes, n)
	}
	return ev, nil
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

func rparams(rng *rand.Rand, types []int32) []s.SystemMessageParam {
	var out []s.SystemMessageParam
	for range rng.Intn(6) {
		p := filled[s.SystemMessageParam](rng)
		p.Type = types[rng.Intn(len(types))]
		out = append(out, p)
	}
	return out
}

func TestSharedServerDecodersGiveTheSameEvent(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	gen := map[byte]func() []byte{
		opcode.GameServerMoveToLocation:     func() []byte { return enc(s.EncodeMoveToLocation, filled[s.MoveToLocation](rng)) },
		opcode.GameServerDeleteObject:       func() []byte { return enc(s.EncodeDeleteObject, filled[s.DeleteObject](rng)) },
		opcode.GameServerTeleportToLocation: func() []byte { return enc(s.EncodeTeleportToLocation, filled[s.TeleportToLocation](rng)) },
		opcode.GameServerStopMove:           func() []byte { return enc(s.EncodeStopMove, filled[s.StopMove](rng)) },
		opcode.GameServerValidateLocation:   func() []byte { return enc(s.EncodeValidateLocation, filled[s.ValidateLocation](rng)) },
		opcode.GameServerMoveToPawn:         func() []byte { return enc(s.EncodeMoveToPawn, filled[s.MoveToPawn](rng)) },
		opcode.GameServerChangeWaitType:     func() []byte { return enc(s.EncodeChangeWaitType, filled[s.ChangeWaitType](rng)) },
		opcode.GameServerUserInfo: func() []byte {
			p := filled[s.UserInfo](rng)
			return enc(s.EncodeUserInfo, &p)
		},
		opcode.GameServerCharInfo: func() []byte {
			p := filled[s.CharInfo](rng)
			return enc(s.EncodeCharInfo, &p)
		},
		opcode.GameServerNPCInfo: func() []byte {
			p := filled[s.NPCInfo](rng)
			return enc(s.EncodeNPCInfo, &p)
		},
		opcode.GameServerStatusUpdate: func() []byte {
			p := filled[s.StatusUpdate](rng)
			for i := range rng.Intn(14) {
				_ = i
				types := []wireconst.StatusType{9, 10, 11, 12, 13, 14, 15, 18, 24, 27, 33, 34}
				p.Attributes = append(p.Attributes, s.StatusAttribute{Type: types[rng.Intn(len(types))], Value: int(int32(rng.Uint32()))})
			}
			return enc(s.EncodeStatusUpdate, p)
		},
		opcode.GameServerDie:              func() []byte { return enc(s.EncodeDie, filled[s.Die](rng)) },
		opcode.GameServerRevive:           func() []byte { return enc(s.EncodeRevive, filled[s.Revive](rng)) },
		opcode.GameServerMyTargetSelected: func() []byte { return enc(s.EncodeMyTargetSelected, filled[s.MyTargetSelected](rng)) },
		opcode.GameServerTargetUnselected: func() []byte { return enc(s.EncodeTargetUnselected, filled[s.TargetUnselected](rng)) },
		opcode.GameServerSystemMessage: func() []byte {
			return enc(s.EncodeSystemMessage, s.SystemMessage{ID: int32(rng.Uint32()), Params: rparams(rng, []int32{0, 1, 2, 3, 4, 5, 6, 7})})
		},
		opcode.GameServerCreatureSay: func() []byte { return enc(s.EncodeCreatureSay, filled[s.CreatureSay](rng)) },
		opcode.GameServerConfirmDlg: func() []byte {
			p := s.ConfirmDlg{ID: int32(rng.Uint32()), Params: rparams(rng, []int32{0, 7})}
			if rng.Intn(2) == 1 {
				p.Time = int32(rng.Uint32())
			}
			if rng.Intn(2) == 1 {
				p.RequesterID = int32(rng.Uint32())
			}
			return enc(s.EncodeConfirmDlg, p)
		},
		opcode.GameServerDoorInfo:         func() []byte { return enc(s.EncodeDoorInfo, filled[s.DoorInfo](rng)) },
		opcode.GameServerDoorStatusUpdate: func() []byte { return enc(s.EncodeDoorStatusUpdate, filled[s.DoorStatusUpdate](rng)) },
		opcode.GameServerAutoAttackStart:  func() []byte { return enc(s.EncodeAutoAttackStart, filled[s.AutoAttackStart](rng)) },
		opcode.GameServerAutoAttackStop:   func() []byte { return enc(s.EncodeAutoAttackStop, filled[s.AutoAttackStop](rng)) },
		opcode.GameServerAttack: func() []byte {
			p := filled[s.Attack](rng)
			p.Hits = append(p.Hits, filled[s.AttackHit](rng))
			return enc(s.EncodeAttack, p)
		},
		opcode.GameServerMagicSkillUse:      func() []byte { return enc(s.EncodeMagicSkillUse, filled[s.MagicSkillUse](rng)) },
		opcode.GameServerMagicSkillLaunched: func() []byte { return enc(s.EncodeMagicSkillLaunched, filled[s.MagicSkillLaunched](rng)) },
		opcode.GameServerMagicSkillCanceled: func() []byte { return enc(s.EncodeMagicSkillCanceled, filled[s.MagicSkillCanceled](rng)) },
		opcode.GameServerSkillList:          func() []byte { return enc(s.EncodeSkillList, filled[s.SkillList](rng)) },
		opcode.GameServerSkillCoolTime:      func() []byte { return enc(s.EncodeSkillCoolTime, filled[s.SkillCoolTime](rng)) },
		opcode.GameServerRelationChanged:    func() []byte { return enc(s.EncodeRelationChanged, filled[s.RelationChanged](rng)) },
		opcode.GameServerAbnormalStatusUpdate: func() []byte {
			return enc(s.EncodeAbnormalStatusUpdate, filled[s.AbnormalStatusUpdate](rng))
		},
		opcode.GameServerEtcStatusUpdate: func() []byte { return enc(s.EncodeEtcStatusUpdate, filled[s.EtcStatusUpdate](rng)) },
	}
	same := func(raw []byte) {
		t.Helper()
		old, oldErr := oldDecode(raw)
		got, ok, err := DecodeEvent(raw)
		if oldErr != nil || err != nil || !ok {
			t.Fatalf("opcode %#02x % x: old err %v, new ok %v err %v", raw[0], raw, oldErr, ok, err)
		}
		if !reflect.DeepEqual(old, got) {
			t.Fatalf("opcode %#02x:\nold %#v\nnew %#v", raw[0], old, got)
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
	// Every opcode both tables hold has a generator.
	for op := range 256 {
		if sharedDecoders[op] != nil && eventDecoders[op] != nil && gen[byte(op)] == nil {
			t.Fatalf("opcode %#02x has no generator", op)
		}
	}
	for range 2000 {
		raw := gen[opcode.GameServerUserInfo]()
		r := wire.NewPacketReader(raw)
		old := Self{X: r.ReadInt32(), Y: r.ReadInt32(), Z: r.ReadInt32(), Heading: r.ReadInt32(), ObjectID: r.ReadInt32()}
		got, err := DecodeUserInfo(raw)
		if err != nil || !reflect.DeepEqual(old, got) {
			t.Fatalf("DecodeUserInfo: old %#v, new %#v (%v)", old, got, err)
		}
	}
	paths, err := filepath.Glob("testdata/recorded/*.bin")
	if err != nil {
		t.Fatal(err)
	}
	recorded := 0
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if gen[raw[0]] != nil {
			same(raw)
			recorded++
		}
	}
	t.Logf("%d opcodes, %d recorded frames", len(gen), recorded)
}
