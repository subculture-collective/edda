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
)

// AskedCheckTool is the history record a story turn leaves when it takes up a
// requested check. It closes the request, rolled or not.
const AskedCheckTool = "asked_check"
