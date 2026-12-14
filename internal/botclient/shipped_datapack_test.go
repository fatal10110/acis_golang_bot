package botclient

import (
	"os"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/datapack/datapacktest"
)

// shippedDatapack is the shipped datapack that BOT_DATAPACK_XML names, loaded
// once for the test binary; a caller skips without it before asking. Tests and
// the code they drive only read it, and a TravelMap over it shares its maps:
// TestMain fails the binary on a write. A test that has to write loads its
// own with datapack.Load.
var shippedDatapack = datapacktest.Once("shipped datapack", func() (*datapack.Datapack, error) {
	return datapack.Load(os.Getenv("BOT_DATAPACK_XML"))
})

func TestMain(m *testing.M) { datapacktest.Main(m) }
