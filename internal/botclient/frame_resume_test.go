package botclient

import (
	"bytes"
	"errors"
	"io"
	"os"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/cipher"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// cutConn is a connection whose reads return chunks in turn; a nil chunk is a
// read that passes its deadline. Writes are discarded (stubConn).
type cutConn struct {
	stubConn
	chunks [][]byte
}

func (c *cutConn) Read(p []byte) (int, error) {
	if len(c.chunks) == 0 {
		return 0, io.EOF
	}
	if c.chunks[0] == nil {
		c.chunks = c.chunks[1:]
		return 0, os.ErrDeadlineExceeded
	}
	n := copy(p, c.chunks[0])
	if c.chunks[0] = c.chunks[0][n:]; len(c.chunks[0]) == 0 {
		c.chunks = c.chunks[1:]
	}
	return n, nil
}

// TestGameReadResumesAfterDeadline holds what the session relies on to read on
// after a refused logout or a passed wait: a frame a read deadline cut in two
// comes out whole on the next read, deciphered, and the frame after it too.
// The shared module's FrameReader does that only when built resumable.
func TestGameReadResumesAfterDeadline(t *testing.T) {
	first := []byte{0x64, 1, 2, 3, 4, 5, 6, 7, 8, 9}
	second := []byte{0x26, 10, 11, 12}
	tests := []struct {
		name string
		at   int // bytes of the first frame read before the deadline
	}{
		{"nothing read", 0},
		{"inside the header", 1},
		{"after the header", wire.FrameHeaderSize},
		{"inside the payload", 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server, err := cipher.NewCipher(append(append([]byte(nil), testDynamicKey...), cipher.StaticKey[:]...))
			if err != nil {
				t.Fatal(err)
			}
			server.Encrypt(nil)
			frame := func(payload []byte) []byte {
				var b bytes.Buffer
				if err := wire.WriteFrame(&b, payload); err != nil {
					t.Fatal(err)
				}
				return b.Bytes()
			}
			encrypted := func(payload []byte) []byte {
				p := bytes.Clone(payload)
				server.Encrypt(p)
				return frame(p)
			}
			cut, next := encrypted(first), encrypted(second)
			conn := &cutConn{chunks: [][]byte{frame(versionCheck(testDynamicKey, true))}}
			if tt.at > 0 {
				conn.chunks = append(conn.chunks, cut[:tt.at])
			}
			conn.chunks = append(conn.chunks, nil, cut[tt.at:], next)

			g, err := newGameConn(t.Context(), conn, 746, time.Second)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := g.Read(time.Time{}); !errors.Is(err, os.ErrDeadlineExceeded) {
				t.Fatalf("cut read: err = %v, want the deadline", err)
			}
			for _, want := range [][]byte{first, second} {
				got, err := g.Read(time.Time{})
				if err != nil {
					t.Fatalf("read on: %v", err)
				}
				if !bytes.Equal(got, want) {
					t.Fatalf("read on = %x, want %x", got, want)
				}
			}
		})
	}
}
