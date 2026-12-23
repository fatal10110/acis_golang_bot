package botclient

import "testing"

// TestPartyRoomsSurface holds the exported names to the unexported ones they stand
// for.
func TestPartyRoomsSurface(t *testing.T) {
	if RoomsNearMe != roomsNearMe || RoomsLevelsMine != roomsLevelsMine || MsgCantEnterPartyRoom != msgCantEnterPartyRoom ||
		RoomListAnswer != roomListAnswer || RoomInviteLast != roomInviteLast {
		t.Error("an exported name differs from the one it stands for")
	}
}
