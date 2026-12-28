package botwire

import (
	"reflect"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang/shared/opcode"
)

// TestDecodeClientPacket checks each client-packet decoder round trips its
// encoder, and refuses its frame cut short or with a byte left over.
func TestDecodeClientPacket(t *testing.T) {
	to, origin := Point{X: 1, Y: -2, Z: 3}, Point{X: -4, Y: 5, Z: -6}
	buy := []BuyRow{{Item: 1463, Count: 100}, {Item: 57, Count: 1}}
	sell := []SellRow{{Object: 0x10000400, Item: 1463, Count: 5}}
	tests := []struct {
		name  string
		frame []byte
		want  ClientPacket
	}{
		{"MoveBackwardToLocation", EncodeMoveBackwardToLocation(to, origin), ClientMoveBackwardToLocation{To: to, Origin: origin, Movement: MoveByMouse}},
		{"Action", EncodeAction(7, origin), ClientAction{ObjectID: 7, Origin: origin}},
		{"AttackRequest", EncodeAttackRequest(7, origin), ClientAttackRequest{ObjectID: 7, Origin: origin}},
		{"RequestMagicSkillUse", EncodeRequestMagicSkillUse(1011, false), ClientRequestMagicSkillUse{SkillID: 1011}},
		{"RequestMagicSkillUse forced", EncodeRequestMagicSkillUse(1177, true), ClientRequestMagicSkillUse{SkillID: 1177, Ctrl: true}},
		{"RequestActionUse", EncodeRequestActionUse(ActionWalkRun), ClientRequestActionUse{ID: ActionWalkRun}},
		{"RequestSocialAction", EncodeRequestSocialAction(6), ClientRequestSocialAction{ID: 6}},
		{"Say2", EncodeSay2("hi", ChatShout), ClientSay2{Text: "hi", Channel: ChatShout}},
		{"Say2 tell", EncodeSay2Tell("bot7", "привет"), ClientSay2{Text: "привет", Channel: ChatTell, Target: "bot7"}},
		{"ValidatePosition", EncodeValidatePosition(to, 1234), ClientValidatePosition{Pos: to, Heading: 1234}},
		{"Appearing", EncodeAppearing(), ClientAppearing{}},
		{"RequestRestartPoint", EncodeRequestRestartPoint(RestartVillage), ClientRequestRestartPoint{Kind: RestartVillage}},
		{"Logout", EncodeLogout(), ClientLogout{}},
		{"UseItem", EncodeUseItem(0x30000001), ClientUseItem{ObjectID: 0x30000001}},
		{"RequestAutoSoulShot on", EncodeRequestAutoSoulShot(1835, true), ClientRequestAutoSoulShot{TemplateID: 1835, Enable: true}},
		{"RequestAutoSoulShot off", EncodeRequestAutoSoulShot(1835, false), ClientRequestAutoSoulShot{TemplateID: 1835}},
		{"RequestItemList", EncodeRequestItemList(), ClientRequestItemList{}},
		{"RequestDropItem", EncodeRequestDropItem(9, 2, to), ClientRequestDropItem{ObjectID: 9, Count: 2, Pos: to}},
		{"RequestTargetCancel", EncodeRequestTargetCancel(), ClientRequestTargetCancel{}},
		{"RequestBypassToServer", EncodeRequestBypassToServer("npc_1_SkillList"), ClientRequestBypassToServer{Command: "npc_1_SkillList"}},
		{"DlgAnswer", EncodeDlgAnswer(1510, true, 3), ClientDlgAnswer{MessageID: 1510, Accept: true, RequesterID: 3}},
		{"RequestJoinParty", EncodeRequestJoinParty("bot7", 1), ClientRequestJoinParty{Target: "bot7", Loot: 1}},
		{"RequestAnswerJoinParty", EncodeRequestAnswerJoinParty(true), ClientRequestAnswerJoinParty{Accept: true}},
		{"RequestAnswerJoinParty no", EncodeRequestAnswerJoinParty(false), ClientRequestAnswerJoinParty{}},
		{"AnswerJoinPartyRoom", EncodeAnswerJoinPartyRoom(true), ClientAnswerJoinPartyRoom{Accept: true}},
		{"AnswerJoinPartyRoom no", EncodeAnswerJoinPartyRoom(false), ClientAnswerJoinPartyRoom{}},
		{"AnswerTradeRequest", EncodeAnswerTradeRequest(true), ClientAnswerTradeRequest{Accept: true}},
		{"AnswerTradeRequest no", EncodeAnswerTradeRequest(false), ClientAnswerTradeRequest{}},
		{"AddTradeItem", EncodeAddTradeItem(7, 3), ClientAddTradeItem{ObjectID: 7, Count: 3}},
		{"TradeDone", EncodeTradeDone(true), ClientTradeDone{Confirm: true}},
		{"TradeRequest", EncodeTradeRequest(7), ClientTradeRequest{ObjectID: 7}},
		{"RequestUserCommand", EncodeRequestUserCommand(52), ClientRequestUserCommand{ID: 52}},
		{"RequestWithdrawParty", EncodeRequestWithdrawParty(), ClientRequestWithdrawParty{}},
		{"RequestAnswerJoinPledge", EncodeRequestAnswerJoinPledge(true), ClientRequestAnswerJoinPledge{Accept: true}},
		{"RequestAcquireSkillInfo", EncodeSkillRequest(opcode.GameClientRequestAcquireSkillInfo, 1011, 2, 0), ClientSkillRequest{Op: opcode.GameClientRequestAcquireSkillInfo, ID: 1011, Level: 2}},
		{"RequestAcquireSkill", EncodeSkillRequest(opcode.GameClientRequestAcquireSkill, 1011, 2, 0), ClientSkillRequest{Op: opcode.GameClientRequestAcquireSkill, ID: 1011, Level: 2}},
		{"RequestBuyItem", EncodeRequestBuyItem(30001, buy), ClientRequestBuyItem{ListID: 30001, Rows: buy}},
		{"RequestSellItem", EncodeRequestSellItem(30001, sell), ClientRequestSellItem{ListID: 30001, Rows: sell}},
		{"MultiSellChoose", EncodeMultiSellChoose(300, 2, 4), ClientMultiSellChoose{ListID: 300, EntryID: 2, Amount: 4}},
		{"RequestSiegeAttackerList", EncodeRequestSiegeAttackerList(5), ClientRequestSiegeAttackerList{CastleID: 5}},
		{"RequestSiegeDefenderList", EncodeRequestSiegeDefenderList(5), ClientRequestSiegeDefenderList{CastleID: 5}},
		{"RequestRecipeItemMakeSelf", EncodeRequestRecipeItemMakeSelf(9001), ClientRequestRecipeItemMakeSelf{RecipeID: 9001}},
		{"RequestRecipeBookDestroy", EncodeRequestRecipeBookDestroy(35), ClientRequestRecipeBookDestroy{RecipeID: 35}},
	}
	for _, tt := range tests {
		got, err := DecodeClientPacket(tt.frame)
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: decoded %#v, %v, want %#v", tt.name, got, err, tt.want)
		}
		if got, err := DecodeClientPacket(tt.frame[:len(tt.frame)-1]); err == nil {
			t.Errorf("%s cut short: decoded %#v, want an error", tt.name, got)
		}
		if got, err := DecodeClientPacket(append(slices.Clone(tt.frame), 0)); err == nil {
			t.Errorf("%s with a byte left over: decoded %#v, want an error", tt.name, got)
		}
	}
}

func TestDecodeClientPacketRefused(t *testing.T) {
	for name, frame := range map[string][]byte{
		"empty":                        nil,
		"an opcode with no decoder":    {0xfe},
		"an extended packet not read":  {opcode.GameClientExtended, 0x7f, 0x00},
		"a row count past the frame":   {opcode.GameClientRequestBuyItem, 1, 0, 0, 0, 0xff, 0xff, 0xff, 0x7f},
		"a negative row count":         {opcode.GameClientRequestSellItem, 1, 0, 0, 0, 0xff, 0xff, 0xff, 0xff},
		"a bypass with no terminator":  {opcode.GameClientRequestBypassToServer, 'a', 0},
		"a tell with no recipient":     {opcode.GameClientSay2, 0, 0, 2, 0, 0, 0},
		"an extended packet cut short": {opcode.GameClientExtended},
		"a move with no movement":      EncodeMoveBackwardToLocation(Point{}, Point{})[:25],
		"a flag past 1":                {opcode.GameClientUseItem, 1, 0, 0, 0, 2, 0, 0, 0},
		"a buy of no rows":             {opcode.GameClientRequestBuyItem, 1, 0, 0, 0, 0, 0, 0, 0},
	} {
		if got, err := DecodeClientPacket(frame); err == nil {
			t.Errorf("%s: decoded %#v, want an error", name, got)
		}
	}
}
