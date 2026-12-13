package botwire

import (
	"bytes"
	"encoding/hex"
	"testing"

	"github.com/fatal10110/acis_golang/shared/cipher"
	"github.com/fatal10110/acis_golang/shared/crypt"
	logincrypt "github.com/fatal10110/acis_golang/shared/login/crypt"
)

// The crypt the bot plays with is the server's shared module, which CI does not
// test from here. These are fixed vectors the reference Java produced
// (shared/crypt/testdata and shared/cipher/testdata in the server repository),
// so that a pin of the module that changes a byte fails this repository.

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestGameCipherVectors plays two connections' operations in order: the first
// Encrypt arms the cipher and leaves its bytes clear, and each later one rolls
// that direction's key.
func TestGameCipherVectors(t *testing.T) {
	type op struct{ dir, in, out string }
	for name, ops := range map[string][]op{
		"encrypt": {
			{"enc", "00000000000000000000000000000000", "00000000000000000000000000000000"},
			{"enc", "48656c6c6f2c20776f726c6421212121", "582c522d566f59394e25532c112d122c"},
			{"enc", "7365636f6e64207061636b657420626f647921", "6317661a601127400973027c1429552551390a"},
			{"enc", "33726421", "23403604"},
			{"enc", "29", "39"},
			{"enc", "234f", "336d"},
		},
		"both directions": {
			{"dec", "fbefe74f478cdedc", "fbefe74f478cdedc"},
			{"enc", "6b58ac27c95b1ab43d675364e191cb48", "6b58ac27c95b1ab43d675364e191cb48"},
			{"dec", "1b", "0b"},
			{"enc", "c6", "d6"},
			{"dec", "7f38", "6f56"},
			{"enc", "efee", "ff00"},
			{"dec", "a5e7f3", "b55306"},
			{"enc", "9a6602", "8afded"},
			{"dec", "48150195", "584c0687"},
			{"enc", "150f53a8", "051b5ae1"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			c, err := cipher.NewCipher(unhex(t, "101112131415161718191a1b1c1d1e1f"))
			if err != nil {
				t.Fatal(err)
			}
			for i, o := range ops {
				buf := unhex(t, o.in)
				switch o.dir {
				case "enc":
					c.Encrypt(buf)
				case "dec":
					c.Decrypt(buf)
				default:
					t.Fatalf("op %d: direction %q", i, o.dir)
				}
				if want := unhex(t, o.out); !bytes.Equal(buf, want) {
					t.Fatalf("op %d %s: got %x, want %x", i, o.dir, buf, want)
				}
			}
		})
	}
}

// TestLoginInitVector decrypts the reference's first login packet, the static
// Blowfish key and the rolling XOR pass over an 11-byte payload.
func TestLoginInitVector(t *testing.T) {
	buf := unhex(t, "2b616d63095728b3715e30881ce77aed12795fb6b681c889")
	if err := logincrypt.DecryptFirst(buf); err != nil {
		t.Fatal(err)
	}
	if want := unhex(t, "0112233445566778899aab"); !bytes.Equal(buf[:len(want)], want) {
		t.Fatalf("DecryptFirst = %x, want payload %x", buf[:len(want)], want)
	}
}

func TestLoginBlowfishVector(t *testing.T) {
	c, err := crypt.NewBlowfishCipher(unhex(t, "6b60cb5b82ce90b1c26732cb164e0eff"))
	if err != nil {
		t.Fatal(err)
	}
	plain, want := unhex(t, "00112233445566778899aabbccddeeff0011223344556677"), unhex(t, "a72503e23e3b4482fd003f5549880b71a72503e23e3b4482")
	got := make([]byte, len(want))
	for off := 0; off < len(plain); off += crypt.BlockSize {
		c.Encrypt(got[off:off+crypt.BlockSize], plain[off:off+crypt.BlockSize])
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("Encrypt = %x, want %x", got, want)
	}
}

func TestLoginChecksumVector(t *testing.T) {
	buf := unhex(t, "0112233445566778")
	crypt.AppendChecksum(buf)
	if want := unhex(t, "0112233401122334"); !bytes.Equal(buf, want) {
		t.Fatalf("AppendChecksum = %x, want %x", buf, want)
	}
	if !crypt.VerifyChecksum(buf) {
		t.Fatalf("VerifyChecksum(%x) = false", buf)
	}
}

// TestUnscrambleModulusVector undoes the reference's scrambling of an RSA
// modulus, as Init carries it.
func TestUnscrambleModulusVector(t *testing.T) {
	const (
		plain = "59170fbb183477a35a94c9bf390b770209d32a595d4a987d41f4b3e592471abe" +
			"05194bb55dcab3910016175aa147e1f3e98ee81edf7fae40bfe793d9fced52b2" +
			"02e34d15e5c4caaf166fc2edcea4fb1b65e240a4e944b31d0705e6c8b71cf8bd" +
			"fc97c696693058b22edd1479f1953297e1c82141a6a46d99364cf461b317c99f"
		scrambled = "a6185670fdf0bd0c4cfb0b52f72bbbce6b316afdb40e2b6046f1552d255be203" +
			"f98e8d2334faeb232ecb032350d2d3640846c95f79dbc3d989ab67b84ffa9b2d" +
			"a4fb1b65183477a35a94c9bf3972acc1d0d32a595d4a987d41f4b3e592471abe" +
			"05194bb55dcab3910016175aa147e1f3e98ee81edf7fae40bfe793d9fced52b2"
	)
	pub, err := crypt.UnscrambleModulus(unhex(t, scrambled))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := pub.N.Bytes(), unhex(t, plain); !bytes.Equal(got, want) {
		t.Fatalf("UnscrambleModulus = %x, want %x", got, want)
	}
}
