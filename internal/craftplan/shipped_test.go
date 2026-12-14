package craftplan

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/datapack/datapacktest"
)

// The parts of the shipped datapack that BOT_DATAPACK_XML names, each loaded
// once for the test binary; a caller skips without it before asking. An Input
// built over them shares their maps: the tests and the planner only read
// them, TestMain failing the binary on a write.
var (
	shippedRecipes = datapacktest.Once("shipped recipes", func() (map[int32]datapack.Recipe, error) {
		return datapack.LoadRecipes(filepath.Join(os.Getenv("BOT_DATAPACK_XML"), "recipes.xml"))
	})
	shippedItems = datapacktest.Once("shipped items", func() (datapack.ItemTables, error) {
		return datapack.LoadItems(filepath.Join(os.Getenv("BOT_DATAPACK_XML"), "items"))
	})
)

func TestMain(m *testing.M) { datapacktest.Main(m) }
