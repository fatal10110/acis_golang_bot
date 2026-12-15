package botwire

import (
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
)

// DoorInfo reports a door entering sight: its world object id, its doors.xml
// id and whether it is closed. The server sends it, then a DoorStatusUpdate,
// when a door enters a character's sight (network/visibility.go).
type DoorInfo struct {
	ObjectID int32
	DoorID   int32
	Closed   bool
}

// DoorStatusUpdate reports a door's state: sent with DoorInfo and broadcast
// to every character that sees the door when it opens or closes.
type DoorStatusUpdate struct {
	ObjectID int32
	DoorID   int32
	Closed   bool
}

func (DoorInfo) IsEvent() {}

func (DoorStatusUpdate) IsEvent() {}

func doorInfoEvent(p gameserver.DoorInfo) Event {
	return DoorInfo{ObjectID: p.ObjectID, DoorID: p.DoorID, Closed: p.Closed}
}

func doorStatusUpdateEvent(p gameserver.DoorStatusUpdate) Event {
	return DoorStatusUpdate{ObjectID: p.ObjectID, DoorID: p.DoorID, Closed: p.Closed}
}
