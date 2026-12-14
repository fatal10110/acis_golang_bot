package datapack

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestLoadBuyListsSample(t *testing.T) {
	got, err := LoadBuyLists(filepath.Join("testdata", "xml", "buyLists.xml"), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []BuyList{
		{ID: 14, NPCID: 30004, Products: []Product{{1835, 8, -1}, {2509, 17, -1}, {1060, 103, -1}}},
		// count is the limited stock; price defaults to 0, as on the server.
		{ID: 29, NPCID: 30094, Products: []Product{{1048, 110, -1}, {5900, 11000, 1}, {1, 0, -1}}},
		{ID: 900, NPCID: 0, Products: []Product{{57, 1, -1}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadBuyLists = %+v, want %+v", got, want)
	}
	dp, err := Load(filepath.Join("testdata", "xml"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(dp.BuyLists, want) {
		t.Fatalf("Load BuyLists = %+v, want %+v", dp.BuyLists, want)
	}
}

// TestLoadBuyListsViews checks the order of the views, which the server's
// table does not keep, and the narrowing to int32.
func TestLoadBuyListsViews(t *testing.T) {
	load := func(t *testing.T, body string) ([]BuyList, error) {
		t.Helper()
		return LoadBuyLists(filepath.Join(writeXMLFile(t, "buyLists.xml", body), "buyLists.xml"), nil)
	}
	got, err := load(t, `<list><buyList id="30" npcId="1"/><buyList id="4" npcId="1"/><buyList id="11" npcId="1"/></list>`)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int32
	for _, l := range got {
		ids = append(ids, l.ID)
	}
	if want := []int32{4, 11, 30}; !slices.Equal(ids, want) {
		t.Errorf("ids = %v, want %v", ids, want)
	}
	_, err = load(t, `<list><buyList id="1" npcId="2"><product id="3" price="2147483648"/></buyList></list>`)
	if want := "price 2147483648 is past int32"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("LoadBuyLists error = %v, want it to contain %q", err, want)
	}
}
