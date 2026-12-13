package botwire

import (
	"bytes"
	"errors"
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang/shared/wire"
)

var (
	// threadCand is a candidate of a buy store manage window: 40 threads
	// the owner holds, Type2 5 (other).
	threadCand = BuyStoreItem{TemplateID: thread, Count: 40, ReferencePrice: 3, Type2: 5}
	// swordWant is a listed row: one +3 stone sword wanted at 900.
	swordWant = BuyStoreItem{TemplateID: stoneSword, Enchant: 3, Count: 1, ReferencePrice: 1000, BodySlot: 128, Price: 900}
	// threadOffer is an offered row: the seller's 25 threads (object 210)
	// fill a row buying 30 at 4.
	threadOffer = BuyStoreItem{ObjectID: 210, TemplateID: thread, Count: 25, ReferencePrice: 3, Type2: 5, Price: 4, Wanted: 30}
	// swordUnfilled is an offered row the seller holds nothing for.
	swordUnfilled = BuyStoreItem{TemplateID: stoneSword, Enchant: 3, ReferencePrice: 1000, BodySlot: 128, Price: 900, Wanted: 1}
)

// buyRowFields is a buy store row as the server writes it
// (writeStoreBuyRow): item id, enchant, count, reference price, a zero,
// body slot, type2.
func buyRowFields(it BuyStoreItem) []any {
	return []any{it.TemplateID, it.Enchant, it.Count, it.ReferencePrice, uint16(0), it.BodySlot, it.Type2}
}

// buyManageList is a PrivateStoreManageListBuy frame
// (FramePrivateStoreManageListBuy).
func buyManageList(owner, adena int32, cands, listed []BuyStoreItem) []byte {
	f := []any{owner, adena, int32(len(cands))}
	for _, c := range cands {
		f = append(f, buyRowFields(c)...)
	}
	f = append(f, int32(len(listed)))
	for _, l := range listed {
		f = append(f, buyRowFields(l)...)
		f = append(f, l.Price, l.ReferencePrice)
	}
	return packet(opcode.GameServerPrivateStoreManageListBuy, f...)
}

// buyListFrame is a PrivateStoreListBuy frame (FramePrivateStoreListBuy).
func buyListFrame(owner, sellerAdena int32, offers ...BuyStoreItem) []byte {
	f := []any{owner, sellerAdena, int32(len(offers))}
	for _, o := range offers {
		f = append(f, o.ObjectID)
		f = append(f, buyRowFields(o)...)
		f = append(f, o.Price, o.Wanted)
	}
	return packet(opcode.GameServerPrivateStoreListBuy, f...)
}

func TestDecodeBuyStore(t *testing.T) {
	tests := []struct {
		name string
		raw  []byte
		want Event
	}{
		{
			"manage list", buyManageList(selfID, 5000, []BuyStoreItem{threadCand}, []BuyStoreItem{swordWant}),
			PrivateStoreManageListBuy{OwnerID: selfID, Adena: 5000, Candidates: []BuyStoreItem{threadCand}, Listed: []BuyStoreItem{swordWant}},
		},
		{
			"manage list empty", buyManageList(selfID, 0, nil, nil),
			PrivateStoreManageListBuy{OwnerID: selfID, Candidates: []BuyStoreItem{}, Listed: []BuyStoreItem{}},
		},
		{
			"list", buyListFrame(gmID, 70, threadOffer, swordUnfilled),
			PrivateStoreListBuy{OwnerID: gmID, SellerAdena: 70, Items: []BuyStoreItem{threadOffer, swordUnfilled}},
		},
		{"msg", packet(opcode.GameServerPrivateStoreMsgBuy, gmID, "Buying thread"), PrivateStoreMsgBuy{OwnerID: gmID, Title: "Buying thread"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ev, ok, err := DecodeEvent(tt.raw)
			if err != nil || !ok {
				t.Fatalf("DecodeEvent = %v, %v", ok, err)
			}
			if !reflect.DeepEqual(ev, tt.want) {
				t.Errorf("got %+v\nwant %+v", ev, tt.want)
			}
			if _, _, err := DecodeEvent(append(bytes.Clone(tt.raw), 0)); !errors.Is(err, ErrTrailingBytes) {
				t.Errorf("trailing byte: %v, want ErrTrailingBytes", err)
			}
			if _, _, err := DecodeEvent(tt.raw[:len(tt.raw)-1]); !errors.Is(err, wire.ErrShortPacket) {
				t.Errorf("short by a byte: %v, want ErrShortPacket", err)
			}
		})
	}
}

// TestDecodeBuyStoreFixture: a manage list frame laid out byte by byte as
// FramePrivateStoreManageListBuy writes it, one candidate and one listed
// row, decodes whole.
func TestDecodeBuyStoreFixture(t *testing.T) {
	raw := []byte{
		0xb7,
		0x01, 0x00, 0x00, 0x10, // owner id
		0x88, 0x13, 0x00, 0x00, // adena 5000
		0x01, 0x00, 0x00, 0x00, // one candidate
		0x4c, 0x07, 0x00, 0x00, 0x00, 0x00, 0x28, 0x00, 0x00, 0x00, 0x03, 0x00, 0x00, 0x00, // thread, +0, 40, ref 3
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x05, 0x00, // zero, slot 0, type2 5
		0x01, 0x00, 0x00, 0x00, // one listed
		0x42, 0x09, 0x00, 0x00, 0x03, 0x00, 0x01, 0x00, 0x00, 0x00, 0xe8, 0x03, 0x00, 0x00, // stone sword, +3, 1, ref 1000
		0x00, 0x00, 0x80, 0x00, 0x00, 0x00, 0x00, 0x00, // zero, slot 128, type2 0
		0x84, 0x03, 0x00, 0x00, 0xe8, 0x03, 0x00, 0x00, // price 900, ref 1000
	}
	want := PrivateStoreManageListBuy{OwnerID: selfID, Adena: 5000, Candidates: []BuyStoreItem{threadCand}, Listed: []BuyStoreItem{swordWant}}
	ev, ok, err := DecodeEvent(raw)
	if err != nil || !ok || !reflect.DeepEqual(ev, want) {
		t.Fatalf("DecodeEvent = %+v, %v, %v; want %+v", ev, ok, err, want)
	}
}

func TestBuyStoreEncoders(t *testing.T) {
	tests := []struct {
		name      string
		got, want []byte
	}{
		{"RequestPrivateStoreManageBuy", EncodeRequestPrivateStoreManageBuy(), []byte{0x90}},
		{"RequestPrivateStoreQuitBuy", EncodeRequestPrivateStoreQuitBuy(), []byte{0x93}},
		{"SetPrivateStoreMsgBuy", EncodeSetPrivateStoreMsgBuy("ab"), []byte{0x94, 'a', 0, 'b', 0, 0, 0}},
		{
			"SetPrivateStoreListBuy", EncodeSetPrivateStoreListBuy([]BuyListRow{{TemplateID: thread, Count: 30, Price: 4}, {stoneSword, 3, 1, 900}}),
			[]byte{
				0x91, 2, 0, 0, 0,
				0x4c, 0x07, 0, 0, 0, 0, 0, 0, 30, 0, 0, 0, 4, 0, 0, 0,
				0x42, 0x09, 0, 0, 3, 0, 0, 0, 1, 0, 0, 0, 0x84, 0x03, 0, 0,
			},
		},
		{
			"RequestPrivateStoreSell", EncodeRequestPrivateStoreSell(gmID, []SaleRow{{Object: 210, TemplateID: thread, Count: 25, Price: 4}}),
			[]byte{
				0x96, 1, 0, 0, 0x30, 1, 0, 0, 0,
				210, 0, 0, 0, 0x4c, 0x07, 0, 0, 0, 0, 0, 0, 25, 0, 0, 0, 4, 0, 0, 0,
			},
		},
	}
	for _, tt := range tests {
		if !bytes.Equal(tt.got, tt.want) {
			t.Errorf("%s = % x, want % x", tt.name, tt.got, tt.want)
		}
	}
}
