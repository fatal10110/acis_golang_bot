package datapack

import (
	"os"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack/datapacktest"
)

// shippedDatapack is the shipped datapack that BOT_DATAPACK_XML names, loaded
// once for the test binary; a caller skips without it before asking. The
// tests of the shipped data only read it, TestMain failing the binary on a
// write: they check each part as Load fills it, with the loader that reads it
// alone.
var shippedDatapack = datapacktest.Once("shipped datapack", func() (*Datapack, error) {
	start := time.Now()
	dp, err := Load(os.Getenv("BOT_DATAPACK_XML"))
	shippedLoadTime = time.Since(start)
	return dp, err
})

// shippedLoadTime is how long shippedDatapack's load took.
var shippedLoadTime time.Duration

func TestMain(m *testing.M) { datapacktest.Main(m) }
