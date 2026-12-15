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
func oldDecode(raw []byte) (Event, error) {
	r := wire.NewPacketReader(raw)
	decode := eventDecoders[raw[0]]
	if raw[0] == opcode.GameServerExtended {
		decode = extEventDecoders[r.ReadUint16()]
	}
	ev := decode(r)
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

func TestSharedServerDecodersGiveTheSameEvent(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	gen := map[byte]func() []byte{
		opcode.GameServerChooseInventoryItem:   func() []byte { return enc(s.EncodeChooseInventoryItem, filled[s.ChooseInventoryItem](rng)) },
		opcode.GameServerEnchantResult:         func() []byte { return enc(s.EncodeEnchantResult, filled[s.EnchantResult](rng)) },
		opcode.GameServerSpawnItem:             func() []byte { return enc(s.EncodeSpawnItem, filled[s.SpawnItem](rng)) },
		opcode.GameServerDropItem:              func() []byte { return enc(s.EncodeDropItem, filled[s.DropItem](rng)) },
		opcode.GameServerGetItem:               func() []byte { return enc(s.EncodeGetItem, filled[s.GetItem](rng)) },
		opcode.GameServerItemList:              func() []byte { return enc(s.EncodeItemList, filled[s.ItemList](rng)) },
		opcode.GameServerInventoryUpdate:       func() []byte { return enc(s.EncodeInventoryUpdate, filled[s.InventoryUpdate](rng)) },
		opcode.GameServerSellList:              func() []byte { return enc(s.EncodeSellList, filled[s.SellList](rng)) },
		opcode.GameServerMultiSellList:         func() []byte { return enc(s.EncodeMultiSellList, filled[s.MultiSellList](rng)) },
		opcode.GameServerWarehouseDepositList:  func() []byte { return enc(s.EncodeWarehouseDepositList, filled[s.WarehouseDepositList](rng)) },
		opcode.GameServerWarehouseWithdrawList: func() []byte { return enc(s.EncodeWarehouseWithdrawList, filled[s.WarehouseWithdrawList](rng)) },
		opcode.GameServerRecipeBookItemList:    func() []byte { return enc(s.EncodeRecipeBookItemList, filled[s.RecipeBookItemList](rng)) },
		opcode.GameServerRecipeItemMakeInfo:    func() []byte { return enc(s.EncodeRecipeItemMakeInfo, filled[s.RecipeItemMakeInfo](rng)) },
		opcode.GameServerPrivateStoreManageListSell: func() []byte {
			return enc(s.EncodePrivateStoreManageListSell, filled[s.PrivateStoreManageListSell](rng))
		},
		opcode.GameServerPrivateStoreListSell:      func() []byte { return enc(s.EncodePrivateStoreListSell, filled[s.PrivateStoreListSell](rng)) },
		opcode.GameServerPrivateStoreMsgSell:       func() []byte { return enc(s.EncodePrivateStoreMsgSell, filled[s.PrivateStoreMsgSell](rng)) },
		opcode.GameServerPrivateStoreManageListBuy: func() []byte { return enc(s.EncodePrivateStoreManageListBuy, filled[s.PrivateStoreManageListBuy](rng)) },
		opcode.GameServerPrivateStoreListBuy:       func() []byte { return enc(s.EncodePrivateStoreListBuy, filled[s.PrivateStoreListBuy](rng)) },
		opcode.GameServerPrivateStoreMsgBuy:        func() []byte { return enc(s.EncodePrivateStoreMsgBuy, filled[s.PrivateStoreMsgBuy](rng)) },
		opcode.GameServerRecipeShopManageList:      func() []byte { return enc(s.EncodeRecipeShopManageList, filled[s.RecipeShopManageList](rng)) },
		opcode.GameServerRecipeShopSellList:        func() []byte { return enc(s.EncodeRecipeShopSellList, filled[s.RecipeShopSellList](rng)) },
		opcode.GameServerRecipeShopItemInfo:        func() []byte { return enc(s.EncodeRecipeShopItemInfo, filled[s.RecipeShopItemInfo](rng)) },
		opcode.GameServerRecipeShopMsg:             func() []byte { return enc(s.EncodeRecipeShopMsg, filled[s.RecipeShopMsg](rng)) },
		opcode.GameServerSendTradeRequest:          func() []byte { return enc(s.EncodeSendTradeRequest, filled[s.SendTradeRequest](rng)) },
		opcode.GameServerTradeStart:                func() []byte { return enc(s.EncodeTradeStart, filled[s.TradeStart](rng)) },
		opcode.GameServerTradeOwnAdd:               func() []byte { return enc(s.EncodeTradeOwnAdd, filled[s.TradeOwnAdd](rng)) },
		opcode.GameServerTradeOtherAdd:             func() []byte { return enc(s.EncodeTradeOtherAdd, filled[s.TradeOtherAdd](rng)) },
		opcode.GameServerTradeItemUpdate:           func() []byte { return enc(s.EncodeTradeItemUpdate, filled[s.TradeItemUpdate](rng)) },
		opcode.GameServerSendTradeDone:             func() []byte { return enc(s.EncodeSendTradeDone, filled[s.SendTradeDone](rng)) },
		opcode.GameServerBuyList: func() []byte {
			p := filled[s.BuyList](rng)
			p.Count = uint16(len(p.Items) + rng.Intn(3)) // a sold-out product is counted, not written
			return enc(s.EncodeBuyList, p)
		},
		opcode.GameServerTradePressOwnOk:   func() []byte { var w wire.Writer; s.EncodeTradePressOwnOk(&w); return w.Bytes() },
		opcode.GameServerTradePressOtherOk: func() []byte { var w wire.Writer; s.EncodeTradePressOtherOk(&w); return w.Bytes() },
	}
	ext := map[uint16]func() []byte{
		opcode.GameServerExAutoSoulShot:    func() []byte { return enc(s.EncodeExAutoSoulShot, filled[s.ExAutoSoulShot](rng)) },
		opcode.GameServerExStorageMaxCount: func() []byte { return enc(s.EncodeExStorageMaxCount, filled[s.ExStorageMaxCount](rng)) },
	}
	same := func(raw []byte) {
		t.Helper()
		old, oldErr := oldDecode(raw)
		got, ok, err := DecodeEvent(raw)
		if oldErr != nil || err != nil || !ok {
			t.Fatalf("% x: old err %v, new ok %v err %v", raw, oldErr, ok, err)
		}
		if !reflect.DeepEqual(old, got) {
			t.Fatalf("% x:\nold %#v\nnew %#v", raw, old, got)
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
	for sub, g := range ext {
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
	for sub := range sharedExtDecoders {
		if extEventDecoders[sub] != nil && ext[sub] == nil {
			t.Fatalf("sub-opcode %#04x has no generator", sub)
		}
	}
	paths, err := filepath.Glob("testdata/recorded/*.bin")
	if err != nil {
		t.Fatal(err)
	}
	var recorded []string
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if gen[raw[0]] != nil || raw[0] == opcode.GameServerExtended && ext[uint16(raw[1])|uint16(raw[2])<<8] != nil {
			same(raw)
			recorded = append(recorded, filepath.Base(path))
		}
	}
	t.Logf("%d opcodes, %d sub-opcodes, recorded frames %v", len(gen), len(ext), recorded)
}
