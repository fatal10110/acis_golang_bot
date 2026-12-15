package botwire

import (
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// EtcStatusUpdate is a character's miscellaneous status: its force charges,
// weight band (0-4), grade penalty (1 while a worn piece is above its
// Expertise grade) and death penalty level (0-15), among flags the bot
// does not use. It carries no
// object id: the server sends the bot's own at entry and at every change,
// and broadcasts another player's to everyone that sees it when its Charm
// of Courage starts or ends (event.EtcStatusBroadcast,
// network/live_player_events.go). World.applyDeathPenalty sorts them out;
// the bot takes its weight band and grade penalty from self-only frames
// instead (weightpenalty.go).
type EtcStatusUpdate struct {
	Charges, WeightPenalty, GradePenalty, DeathPenalty int32
}

func (EtcStatusUpdate) IsEvent() {}

func etcStatusUpdateEvent(p gameserver.EtcStatusUpdate) Event {
	return EtcStatusUpdate{
		Charges: p.Charges, WeightPenalty: p.WeightPenalty,
		GradePenalty: wire.BoolInt32(p.GradePenalty), DeathPenalty: p.DeathPenaltyLevel,
	}
}
