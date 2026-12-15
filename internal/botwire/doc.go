// Package botwire encodes the packets the bots send and decodes the packets
// they read, on the login and the game connection. The opcodes and the codecs
// are those of the acis_golang server's shared module, the only server code
// the bot may import. The client packets the bot sends, the login and
// handshake replies and every server packet the bot reads are laid out by the
// module's packet packages; this package keeps the events the brain gets
// from them (#1144).
//
// DecodeEvent turns one decrypted game frame into a typed value Event that
// shares no memory with the frame, so it may cross from the reader goroutine
// to the brain. Frames of opcodes no decoder is registered for are dropped
// unparsed. The package knows nothing of the brain: TestBoundary keeps it
// free of botclient.
package botwire
