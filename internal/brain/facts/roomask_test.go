package facts

import "testing"

func TestRoomAskAsked(t *testing.T) {
	var none *RoomAsk
	if got := none.Asked(); got != "" {
		t.Errorf("nil RoomAsk asks %q", got)
	}
	if got := (&RoomAsk{}).Asked(); got != "" {
		t.Errorf("zero RoomAsk asks %q", got)
	}
	if got := (&RoomAsk{Leader: "L"}).Asked(); got != "L" {
		t.Errorf("Asked = %q, want L", got)
	}
}
