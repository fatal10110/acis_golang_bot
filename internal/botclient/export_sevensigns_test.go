package botclient

// The Dusk Priestess's other pages (sevensigns_test.go,
// sevensigns_priest_test.go), for the specs of the sign-up's answers and the
// priest stop (spec_sevensigns_test.go): recorded pages the server sends,
// which no spec can build, and the seal-stone item ids the stop trades.

var (
	SignsNonePage       = signsNone
	SignsMemberPage     = signs33DuskMember
	SignsDeniedPage     = signs33DuskNo
	SignsFirstClassPage = signs33DuskFirstclass
	SignsRecruitPage    = duskPriest6
	// The validation greetings: 2a and 2c of a member of Dusk, the winner
	// (2a with the hunting-grounds link), 2b Dusk lost, 3 a member of Dawn, 4
	// not a member.
	SignsValidation2a = duskPriest2a
	SignsValidation2b = duskPriest2b
	SignsValidation2c = duskPriest2c
	SignsValidation3  = duskPriest3
	SignsValidation4  = duskPriest4
	// The stone exchange's page and its answer.
	SignsExchangePage = signs16Dusk
	SignsExchangedAck = signs18Dusk
)

// The items of the priest stop.
const (
	SignsRedStone     = itemRedSealStone
	SignsAncientAdena = itemAncientAdena
	SignsCPPotion     = itemCPPotion
	SignsGreaterCP    = itemGreaterCPPotion
)

// SetSignsPriestAt spawns the Seven Signs priestess SignsPriestNPC on m at x
// on the x axis.
func SetSignsPriestAt(m *TravelMap, x int32) { m.spawns = map[int32][]Point{SignsPriestNPC: {{X: x}}} }
