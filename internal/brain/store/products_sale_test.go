package store

import (
	"bytes"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestProductRowsSpareShots (#1777): of a shot the workshop keeps to hunt with,
// the sell store lists the units past that and none under it, and every shot
// customers ask for that has units to list takes a row ahead of the price
// ranking.
func TestProductRowsSpareShots(t *testing.T) {
	const dShot, cShot = int32(1463), int32(1464)
	var (
		dStack = botclient.Item{ObjectID: 9709, TemplateID: dShot, Count: 100}
		cStack = botclient.Item{ObjectID: 9710, TemplateID: cShot, Count: 100}
		sword  = Row{Object: 9701, Count: 1, Price: 50000}
	)
	edit := func(dp *datapack.Datapack) { dp.Prices[dShot], dp.Prices[cShot] = 10, 15 }
	for _, tt := range []struct {
		name  string
		items []botclient.Item
		kept  map[int32]int32
		limit int32
		want  []Row
		work  bool
	}{
		{name: "the units past what it keeps", items: []botclient.Item{dStack}, kept: map[int32]int32{dShot: 60}, want: []Row{{Object: 9709, Count: 40, Price: 10}}, work: true},
		{name: "under what it keeps", items: []botclient.Item{dStack}, kept: map[int32]int32{dShot: 101}},
		{name: "a shot it keeps none of", items: []botclient.Item{dStack}, want: []Row{{Object: 9709, Count: 100, Price: 10}}, work: true},
		{
			name: "every asked shot ahead of the price ranking", items: []botclient.Item{sword1, dStack, cStack}, limit: 2,
			want: []Row{{Object: 9710, Count: 100, Price: 15}, {Object: 9709, Count: 100, Price: 10}}, work: true,
		},
		{
			name: "a kept asked shot takes no row", items: []botclient.Item{sword1, dStack, cStack}, kept: map[int32]int32{cShot: 100}, limit: 2,
			want: []Row{{Object: 9709, Count: 100, Price: 10}, sword}, work: true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newProductsRig(t, edit, tt.items...)
			s.keep.Products[dShot], s.keep.Products[cShot] = true, true
			s.ss.r.ShotBound = func(id int32) (int32, bool) {
				n, ok := tt.kept[id]
				return n, ok
			}
			s.w.Self.StorageLimits.SellStore = tt.limit
			var d, c botclient.DemandPiece
			d.SetItem(dShot)
			d.SetUnits(1)
			c.SetItem(cShot)
			c.SetUnits(1)
			s.cfg.Stores.SetDemand(78, []botclient.DemandPiece{d, c})
			s.snapshot()
			s.ss.board = s.board
			if got := s.ss.ProductWork(); got != tt.work {
				t.Errorf("ProductWork %v, want %v", got, tt.work)
			}
			if got := s.ss.productRows(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("rows %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestProductsListedLog (#1777): an opened products store logs its rows, the
// loot store none.
func TestProductsListedLog(t *testing.T) {
	for _, products := range []bool{false, true} {
		r := newRig(t, 1000, adena(1000), skinLoot)
		var log bytes.Buffer
		r.s.d.Log = slog.New(slog.NewTextHandler(&log, nil))
		r.s.SetProducts(products)
		r.s.Hooks().Packets = func(Kind, bool) Packets {
			return Packets{Title: func() []byte { return botwire.EncodeSetPrivateStoreMsgSell("products") }, List: func() []byte { return botwire.EncodeSetPrivateStoreListSell(false, r.s.storeRows()) }}
		}
		r.s.Hooks().Start = func(now time.Time) (Action, bool) { return r.s.Open(now, Sell) }
		r.opened(at(time.Second), skinCand)
		got := strings.Contains(log.String(), `msg="store: products listed" rows=`)
		if got != products {
			t.Errorf("products %v: log %q", products, log.String())
		}
		if want := r.s.listed; products && (len(want) != 1 || !strings.Contains(log.String(), fmt.Sprintf("rows=%dx%d@%d\n", want[0].item, want[0].row.Count, want[0].row.Price))) {
			t.Errorf("rows %+v: log %q", want, log.String())
		}
	}
}
