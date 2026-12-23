package botclient

// What the new brain's partyrooms package takes from kept code that stays
// unexported here (docs/new-brain/partyrooms.md): the window filters of a room
// list and a room join, the refusal of a join, and the two waits of the room
// rules. Names, no logic of their own.

// The window filters a list request and a room join name (partymatch NearMe,
// LevelsMine): the rooms whose leader stands in the asker's world region and whose
// level range holds the asker's level.
const (
	RoomsNearMe     = roomsNearMe
	RoomsLevelsMine = roomsLevelsMine
)

// MsgCantEnterPartyRoom refuses a room join: no such room, a full one, or a level
// out of its range.
const MsgCantEnterPartyRoom = msgCantEnterPartyRoom

// RoomListAnswer is how long the bot waits for the PartyMatchList its request
// asks, and RoomInviteLast how long after a room invitation came a bot that
// accepts it still waits for a list turn.
const (
	RoomListAnswer = roomListAnswer
	RoomInviteLast = roomInviteLast
)
