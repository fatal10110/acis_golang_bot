package botclient

// System messages of a buy store deal and a workshop order the market
// reads (serverpackets/systemmessage.go): a refused buy list
// (network/privatestore.go setBuyStoreList), the deal messages of each
// side (storeDealFrame) and an order's outcome (network/recipe.go
// sendCraftNotices). The order messages carry the other side's name as
// their text (SystemMessage.Text[0]); no market rule reads their item and
// price parameters (SystemMessage.Item and Number). Messages the same flows send and the brain
// already names: msgNotEnoughMP (combat_rules.go), msgSlotsFull,
// msgNotEnoughAdena and msgWeightLimit (warehouse.go),
// msgCantAlterRecipeBook (an order to a crafter whose book is locked),
// msgMissingS2S1ToCreate and msgUpToS1RecipesCanRegister (recipe.go).
const (
	msgIncorrectItemCount             = 347
	msgS1PurchasedS2                  = 378  // name bought the item, to the seller
	msgS1PurchasedS2S3                = 379  // an enchanted item
	msgS1PurchasedS3S2S               = 380  // a stack
	msgPurchasedS2FromS1              = 559  // bought the item from name, to the buyer
	msgPurchasedS2S3FromS1            = 560  // an enchanted item
	msgPurchasedS3S2SFromS1           = 561  // a stack
	msgPurchasePriceHigherThanMoney   = 720  // a buy list the owner's adena cannot pay
	msgNoRecipesRegistered            = 895  // a workshop listing no recipe
	MsgS2CreatedForS1ForS3Adena       = 1145 // the crafter's: made for name
	MsgS1CreatedS2ForS3Adena          = 1146 // the customer's: name made it
	MsgS2S3SCreatedForS1ForS4Adena    = 1147 // the crafter's, several units
	MsgS1CreatedS2S3SForS4Adena       = 1148 // the customer's, several units
	MsgCreationOfS2ForS1AtS3AdenaFail = 1149 // the crafter's: the craft failed
	MsgS1FailedToCreateS2ForS3Adena   = 1150 // the customer's: the craft failed
	msgExceededTheMaximum             = 1369 // a list longer than its store limit
)
