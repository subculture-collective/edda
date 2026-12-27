package domain

// The storyteller's tools that exist only in SRD 5.2.1 campaigns, where the
// rules engine owns the characters.
const (
	// RequestCheckTool asks the player for one ability check or saving throw.
	RequestCheckTool = "request_check"

	// StageFightTool puts creatures in front of the character, ready for the
	// player to start the fight.
	StageFightTool = "stage_fight"

	// AwardExperienceTool gives Experience Points for a finished quest or for
	// creatures that were overcome without a fight.
	AwardExperienceTool = "award_experience"

	// GiveCoinsTool adds found or paid coins to the character's purse.
	GiveCoinsTool = "give_coins"

	// AskPaymentTool asks the player to pay an exact price on the sheet.
	AskPaymentTool = "ask_payment"

	// OfferGoodsTool sets what the people at the character's location sell and
	// buy. The player trades on the sheet.
	OfferGoodsTool = "offer_goods"

	// GiveItemTool puts an item in the character's inventory.
	GiveItemTool = "give_item"

	// TakeItemTool removes an item the character gave away, used up or dropped.
	TakeItemTool = "take_item"

	// EndMagicTool ends a lasting spell of the character that the story broke.
	EndMagicTool = "end_magic"

	// SpringWardTool sets off a ward that the character cast on a place, and rolls
	// what it does to each creature.
	SpringWardTool = "spring_ward"

	// HarmWallTool damages a section of a wall that the character cast, or has
	// creatures go through the place where one was destroyed.
	HarmWallTool = "harm_wall"

	// PlaceObjectTool puts things in the scene that a spell can hit, or changes them.
	PlaceObjectTool = "place_object"
)

// AskedCheckTool is the history record a story turn leaves when it takes up a
// requested check. It closes the request, rolled or not.
const AskedCheckTool = "asked_check"
