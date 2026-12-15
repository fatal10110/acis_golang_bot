// Package botwire encodes the packets the bots send and decodes the packets
// they read, on the login and the game connection. The opcodes and the codecs
// are those of the acis_golang server's shared module, the only server code
// the bot may import. The login, handshake, ServerClose, LeaveWorld and
// ActionFailed layouts are the module's packet packages'; the others are
// still redeclared here from the server's (#1144).
//
// DecodeEvent turns one decrypted game frame into a typed value Event that
// shares no memory with the frame, so it may cross from the reader goroutine
// to the brain. Frames of opcodes no decoder is registered for are dropped
// unparsed. The package knows nothing of the brain: TestBoundary keeps it
// free of botclient.
package botwire
