package botclient

// The exports the new brain's kernel needs from the session and the decode
// accounting (docs/new-brain.md section 6, #1332, #1360): a constructor for a
// type whose fields the session fills, the parts of an opcode key and of a
// burst skip, and the setter of the burst skips a session hands the brain.
// (A Mail is built by CommandMail and InspectMail, which exist.)

// NewConnLost is the ConnLost the session's reader queues when its connection
// ended with err.
func NewConnLost(err error) ConnLost { return ConnLost{err: err} }

// NewDecodeSkipped is the DecodeSkipped the session's reader queues for raw, a
// frame that failed to decode with err: its opcode and length, not its payload.
func NewDecodeSkipped(raw []byte, err error) DecodeSkipped {
	return DecodeSkipped{key: frameKey(raw), length: len(raw), err: err}
}

// Op returns the opcode byte of an opcodeKey.
func (k opcodeKey) Op() byte { return k.op }

// Sub returns the sub-opcode of an opcodeKey: 0 unless the frame is extended.
func (k opcodeKey) Sub() uint16 { return k.sub }

// Count returns how many frames of the opcode the burst skipped.
func (s burstSkip) Count() uint64 { return s.count }

// Length returns the length of the first skipped frame of the opcode.
func (s burstSkip) Length() int { return s.length }

// Err returns why the first skipped frame of the opcode failed to decode.
func (s burstSkip) Err() error { return s.err }

// SetBurstSkips sets the burstSkips of a BrainConfig: the EnterWorld burst
// frames NewWorld skipped, which a session's Bot hands its brain
// (Bot.sessionBrain).
func (b *BrainConfig) SetBurstSkips(val BurstSkips) { b.burstSkips = val }
