package botwire

import (
	"bytes"
	"errors"
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// Recipe ids of the workshop tests (data/xml/recipes.xml ids, plain
// numbers on the wire).
const (
	recipeA int32 = 1
	recipeB int32 = 7
)

func TestDecodeWorkshop(t *testing.T) {
	tests := []struct {
		name string
		raw  []byte
		want Event
	}{
		{
			"manage list, dwarven page",
			packet(opcode.GameServerRecipeShopManageList, selfID, int32(5000), int32(0),
				int32(2), recipeA, int32(1), recipeB, int32(2),
				int32(1), recipeB, int32(0), int32(300)),
			RecipeShopManageList{
				OwnerID: selfID, Adena: 5000, Dwarven: true,
				Book:    []WorkshopRecipe{{recipeA, 1}, {recipeB, 2}},
				Offered: []WorkshopOffer{{recipeB, 300}},
			},
		},
		{
			"manage list, common page, nothing offered",
			packet(opcode.GameServerRecipeShopManageList, selfID, int32(0), int32(1), int32(1), recipeA, int32(1), int32(0)),
			RecipeShopManageList{OwnerID: selfID, Book: []WorkshopRecipe{{recipeA, 1}}, Offered: []WorkshopOffer{}},
		},
		{
			"sell list",
			packet(opcode.GameServerRecipeShopSellList, gmID, int32(180), int32(240), int32(900),
				int32(2), recipeA, int32(0), int32(100), recipeB, int32(0), int32(300)),
			RecipeShopSellList{CrafterID: gmID, MP: 180, MaxMP: 240, CustomerAdena: 900, Offered: []WorkshopOffer{{recipeA, 100}, {recipeB, 300}}},
		},
		{
			"item info",
			packet(opcode.GameServerRecipeShopItemInfo, gmID, recipeB, int32(180), int32(240), int32(-1)),
			RecipeShopItemInfo{CrafterID: gmID, RecipeID: recipeB, MP: 180, MaxMP: 240},
		},
		{"msg", packet(opcode.GameServerRecipeShopMsg, gmID, "Arrows made"), RecipeShopMsg{OwnerID: gmID, Title: "Arrows made"}},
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

// TestDecodeWorkshopFixture: a RecipeShopItemInfo frame laid out byte by
// byte as FrameRecipeShopItemInfo writes it decodes whole.
func TestDecodeWorkshopFixture(t *testing.T) {
	raw := []byte{
		0xda,
		0x01, 0x00, 0x00, 0x30, // crafter id
		0x07, 0x00, 0x00, 0x00, // recipe id
		0xb4, 0x00, 0x00, 0x00, // MP 180
		0xf0, 0x00, 0x00, 0x00, // max MP 240
		0xff, 0xff, 0xff, 0xff, // -1
	}
	want := RecipeShopItemInfo{CrafterID: gmID, RecipeID: recipeB, MP: 180, MaxMP: 240}
	ev, ok, err := DecodeEvent(raw)
	if err != nil || !ok || !reflect.DeepEqual(ev, want) {
		t.Fatalf("DecodeEvent = %+v, %v, %v; want %+v", ev, ok, err, want)
	}
}

func TestWorkshopEncoders(t *testing.T) {
	tests := []struct {
		name      string
		got, want []byte
	}{
		{"RequestActionUse dwarven", EncodeRequestActionUse(ActionDwarvenManufacture), []byte{0x45, 37, 0, 0, 0, 0, 0, 0, 0, 0}},
		{"RequestActionUse common", EncodeRequestActionUse(ActionCommonManufacture), []byte{0x45, 51, 0, 0, 0, 0, 0, 0, 0, 0}},
		{"RequestRecipeShopMessageSet", EncodeRequestRecipeShopMessageSet("ab"), []byte{0xb1, 'a', 0, 'b', 0, 0, 0}},
		{
			"RequestRecipeShopListSet", EncodeRequestRecipeShopListSet([]WorkshopOffer{{recipeA, 100}, {recipeB, 300}}),
			[]byte{0xb2, 2, 0, 0, 0, 1, 0, 0, 0, 100, 0, 0, 0, 7, 0, 0, 0, 0x2c, 1, 0, 0},
		},
		{"RequestRecipeShopListSet empty", EncodeRequestRecipeShopListSet(nil), []byte{0xb2, 0, 0, 0, 0}},
		{"RequestRecipeShopManageQuit", EncodeRequestRecipeShopManageQuit(), []byte{0xb3}},
		{"RequestRecipeShopMakeInfo", EncodeRequestRecipeShopMakeInfo(gmID, recipeB), []byte{0xb5, 1, 0, 0, 0x30, 7, 0, 0, 0}},
		{"RequestRecipeShopMakeItem", EncodeRequestRecipeShopMakeItem(gmID, recipeB), []byte{0xb6, 1, 0, 0, 0x30, 7, 0, 0, 0, 0, 0, 0, 0}},
	}
	for _, tt := range tests {
		if !bytes.Equal(tt.got, tt.want) {
			t.Errorf("%s = % x, want % x", tt.name, tt.got, tt.want)
		}
	}
}
