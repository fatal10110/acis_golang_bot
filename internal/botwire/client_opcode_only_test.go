package botwire

import (
	"bytes"
	"testing"
)

// TestOpcodeOnlyClientPackets checks the client packets of no field. The
// shared module has no struct for those the server reads no payload of, so
// the bot writes their opcode itself.
func TestOpcodeOnlyClientPackets(t *testing.T) {
	tests := []struct {
		name      string
		got, want []byte
	}{
		{"EnterWorld", EncodeEnterWorld(), []byte{0x03}},
		{"Logout", EncodeLogout(), []byte{0x09}},
		{"RequestItemList", EncodeRequestItemList(), []byte{0x0f}},
		{"RequestWithdrawParty", EncodeRequestWithdrawParty(), []byte{0x2b}},
		{"RequestPrivateStoreManageSell", EncodeRequestPrivateStoreManageSell(), []byte{0x73}},
		{"RequestPrivateStoreQuitSell", EncodeRequestPrivateStoreQuitSell(), []byte{0x76}},
		{"RequestPrivateStoreManageBuy", EncodeRequestPrivateStoreManageBuy(), []byte{0x90}},
		{"RequestPrivateStoreQuitBuy", EncodeRequestPrivateStoreQuitBuy(), []byte{0x93}},
		{"RequestRecipeShopManageQuit", EncodeRequestRecipeShopManageQuit(), []byte{0xb3}},
		{"RequestExitPartyMatchingWaitingRoom", EncodeRequestExitPartyMatchingWaitingRoom(), []byte{0xd0, 0x17, 0x00}},
	}
	for _, tt := range tests {
		if !bytes.Equal(tt.got, tt.want) {
			t.Errorf("%s = % x, want % x", tt.name, tt.got, tt.want)
		}
	}
}
