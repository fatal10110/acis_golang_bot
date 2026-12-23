package partybuffer

import "github.com/fatal10110/acis_golang_bot/internal/botclient"

// What the party's gather reads of the buffers' reach (docs/new-brain/party-spots.md):
// the distance a buffer's member is held within, and which mate is a living
// buffer. Names and wrappers, so the two cannot drift.

// BuffReachRange is how far from the bot a party member takes its Party buffs
// (partyBuffReach).
const BuffReachRange = partyBuffReach

// BufferMate reports whether party mate m is a living buffer (bufferMate).
func BufferMate(m *botclient.PartyMate) bool { return bufferMate(m) }
