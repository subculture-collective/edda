package srd521

import (
	"cmp"
	"slices"
	"strings"
)

// Told spells (SRD 5.2.1 PDF pp. 107–175; adapted, see Attribution) are older spells
// whose effect a campaign's owner can rule on by hand. When no such ruling is there, the
// player says what they want, the storyteller answers, and Edda pays the cost and keeps
// the time, as for a story spell (story_spells.go).

// FoesNotice is the later use in a fight that asks what the enemies make of an illusion.
const FoesNotice = "foes-notice"

// MessageWords is the longest message that Animal Messenger, Magic Mouth and Sending carry.
const MessageWords = 25

// What an illusion has an enemy do on its next turn in a fight.
const (
	// NoticeIgnores has it act as it would without the illusion.
	NoticeIgnores = "ignores"
	// NoticeHeeds has it take the illusion for real and spend its turn on it.
	NoticeHeeds = "heeds"
	// NoticeStudies has it take a Study action to examine the illusion.
	NoticeStudies = "studies"
	// NoticeTouches has it go for the illusion, which nothing solid is behind.
	NoticeTouches = "touches"
)

// toldUse is a later use of a told spell. It shares its ID with the older form.
type toldUse struct {
	ID, Label   string
	Asks, Check string
	// Tells is what the storyteller answers, when it isn't what the spell's casting tells.
	Tells string
	// Quiet says that the use asks the storyteller nothing.
	Quiet bool
	// Takes is what a use of an item's own power takes (IsPowerUse): ActionMagic,
	// ActionUtilize, EndsWithBonus, or "" for no action.
	Takes string
	// Ends says that the use ends the power, and Does what it does then.
	Ends bool
	Does string
}

// toldSpell is a told spell without what its contract for casting already says.
type toldSpell struct {
	StorySpell
	Uses []toldUse
	// Casts are the choices of a casting that ask something other than the spell itself.
	Casts map[string]toldUse
}

const (
	studiedDisguise = " It doesn't hold up to touch. A creature that takes a Study action can find out with an Intelligence (Investigation) check against the caster's spell save DC."
	studiedImage    = " Anything passes through it, so touching it shows what it is. A creature that takes a Study action can find out with an Intelligence (Investigation) check against the caster's spell save DC."
	readsMind       = "The creature whose mind you read"
	canReadMind     = "Is it within 30 feet, and does the caster see it, or did they sense it there with this spell?"
	mindTells       = "What is most on its mind right now, or nothing if it knows no language and isn't telepathic"
	sameLimbs       = "at most 1 foot taller or shorter, and with the same arrangement of limbs"
)

var toldSpells = map[string]toldSpell{
	DancingLightsSpell: {StorySpell: StorySpell{Effect: "Up to four lights as large as a torch hover in the air. Each sheds Dim Light in a 10-foot radius and stays within 20 feet of another one. A light that is more than 120 feet from the caster goes out."},
		Uses: []toldUse{{ID: DancingLightsMove, Label: "Move the lights up to 60 feet (Bonus Action)", Quiet: true}}},
	MageHandSpell: {StorySpell: StorySpell{Seconds: 60, Once: true, Asks: "What the hand does", Check: "Is it within 30 feet of the caster, and no more than handling an object, opening an unlocked door or container, taking something out of an open container or putting it in, or pouring out a vial? The hand can't attack, use a magic item or carry more than 10 pounds.",
		Effect: "A spectral hand floats at a point within 30 feet of the caster. It can handle an object, open an unlocked door or container, take something out of an open container or put it in, or pour out a vial. It can't attack, use magic items or carry more than 10 pounds. It vanishes when it is more than 30 feet from the caster."},
		Uses: []toldUse{{ID: MageHandControl, Label: "Use the hand again (Magic action)", Asks: "What the hand does now"}}},
	MessageSpell: {StorySpell: StorySpell{Asks: "Whom you whisper to, and what you say", Check: "Is that creature within 120 feet, and can the message reach it? It goes through something solid only if the caster knows the creature and knows that it is behind it. Magical silence, 1 foot of stone, metal or wood, or a thin sheet of lead stops it.",
		Tells:  "What it whispers back, or that it doesn't answer",
		Effect: "The caster points at a creature and whispers. Only that creature hears it, and it can answer in a whisper that only the caster hears."}},
	MinorIllusionSpell: {StorySpell: StorySpell{Seconds: MinorIllusionSeconds, Once: true, Illusion: true, Asks: "The sound or the object, and where it is", Check: "Is it within 30 feet, and is it one sound, from a whisper to a scream, or the image of one object that fits in a 5-foot Cube?",
		Effect: "An illusion of a sound or of an object appears."}},
	MendingSpell: {StorySpell: StorySpell{Asks: "The object you touch, and what is broken or torn", Check: "Is it within the caster's reach, and is the break or tear at most 1 foot long, wide and deep?",
		Effect: "One break or tear in an object is mended, and nothing shows that it was ever there. A magic item is whole again, but magic that it lost doesn't come back."}},
	DisguiseSelfSpell: {StorySpell: StorySpell{Seconds: storyHour, Once: true, Illusion: true, Asks: "What you look like, with your clothes and gear", Check: "Is it " + sameLimbs + " as the caster? It can look heavier or lighter.",
		Effect: "The caster and everything they wear and carry look different." + studiedDisguise}},
	IllusoryScriptSpell: {StorySpell: StorySpell{Seconds: 10 * storyDay, Asks: "What you write and on what, who can read it, and what everybody else sees", Check: "Is it within the caster's reach and something to write on? Everybody else sees a script that nobody can read, or another text in a language the caster knows.",
		Effect: "The caster and the creatures named at the casting read what the caster wrote. Everybody else sees an unreadable script, or the other text that the caster chose. A creature with Truesight reads the hidden text. If the spell is dispelled, both texts are gone."}},
	SilentImageSpell: {StorySpell: StorySpell{Illusion: true, Asks: "What the image shows, and where it is", Check: "Is it within 60 feet, and does it fit in a 15-foot Cube? It is only something to see: no sound, no smell, no light.",
		Effect: "An image of an object, a creature or another thing to see appears, no larger than a 15-foot Cube. It makes no sound and has no smell." + studiedImage + " Whoever finds out sees through it."},
		Uses: []toldUse{{ID: SilentImageMove, Label: "Move or change your image (Magic action)", Asks: "Where the image goes, and how it changes", Check: "Is it within 60 feet of the caster, and is the change a natural one, such as a creature that walks?"}}},
	KnockSpell: {StorySpell: StorySpell{Asks: "The object you open", Check: "Can the caster see it within 60 feet, and does something hold it shut, such as a lock, a bar or Arcane Lock?",
		Tells:  "What opens, and what still holds it shut if there was more than one lock",
		Effect: "One lock, bar or other thing that holds an object shut lets go. An Arcane Lock on it is suppressed for 10 minutes. A loud knock comes from the object, and it can be heard 300 feet away."}},
	LocateObjectSpell: {StorySpell: StorySpell{Asks: "The object you look for", Check: "Has the caster seen that object within 30 feet at least once?",
		Tells:  "In what direction it is and where it moves, or that the spell finds nothing",
		Effect: "The caster senses in what direction the object is while it is within 1,000 feet, and where it goes if it moves. Any lead in the way hides it."},
		Uses: []toldUse{{ID: CohortSense, Label: "Sense again (no action)"}}},
	LocateCreatureSpell: {StorySpell: StorySpell{Asks: "The creature you look for", Check: "Has the caster seen that creature, or one of its kind, within 30 feet at least once?",
		Tells:  "In what direction it is and where it moves, or that the spell finds nothing",
		Effect: "The caster senses in what direction the creature is while it is within 1,000 feet, and where it goes if it moves. The spell doesn't find a creature that has another form now, and any lead in the way hides it."},
		Uses: []toldUse{{ID: CohortSense, Label: "Sense again (no action)"}}},
	MagicMouthSpell: {StorySpell: StorySpell{Dispelled: true, Message: true, Asks: "The object, what sets the mouth off, and whether it speaks once or every time", Check: "Can the caster see that object within 30 feet, is nobody else wearing or carrying it, and is what sets the mouth off something to see or hear within 30 feet of the object?",
		Effect: "A mouth appears on the object when what the caster named happens, and says the message in the caster's voice. The spell ends then, or the mouth speaks every time, as the caster chose."}},
	AnimalMessengerSpell: {StorySpell: StorySpell{Seconds: storyDay, Message: true, Asks: "The Tiny Beast, the place it goes to, and whom it looks for there", Check: "Can the caster see that Tiny Beast within 30 feet, and has the caster been at that place?",
		Effect: "A Tiny Beast travels to the place, 25 miles in 24 hours or 50 miles if it flies. There it gives the message in the caster's voice to the creature that the caster described. If the spell ends before it arrives, the message is lost and the Beast goes back to where the caster cast the spell."}},
	ClairvoyanceSpell: {StorySpell: StorySpell{Asks: "The place that you look at or listen in on", Check: "Is that place within 1 mile, and does the caster know it, or is it obvious where it is, such as behind a door or around a corner?",
		Tells:  "What the caster sees or hears there",
		Effect: "An Invisible sensor hangs in that place. It can't be moved or harmed. The caster sees or hears through it as if they were there. A creature that can see it sees a glowing orb as large as a fist."},
		Uses: []toldUse{{ID: ClairvoyanceSwitch, Label: "Switch between seeing and hearing (Bonus Action)"}}},
	MajorImageSpell: {StorySpell: StorySpell{Illusion: true, Asks: "What the image shows, sounds and smells like, and where it is", Check: "Is it within 120 feet, and does it fit in a 20-foot Cube? It can't hurt anyone or give a condition.",
		Effect: "An image of an object, a creature or another thing appears, no larger than a 20-foot Cube, with the sounds, smells and temperature that belong to it. It can't deal damage or give a condition." + studiedImage + " Whoever finds out sees through it, and the rest of it is faint to them."},
		Uses: []toldUse{{ID: MajorImageMove, Label: "Move or change your image (Magic action)", Asks: "Where the image goes, and how it changes", Check: "Is it within 120 feet of the caster, and is the change a natural one, such as a creature that walks and talks?"}}},
	SendingSpell: {StorySpell: StorySpell{Message: true, Asks: "The creature that you send it to", Check: "Has the caster met that creature, or did somebody who has met it describe it? It can also have blocked the caster's Sending for 8 hours after an earlier one.",
		Tells:  "What it answers, in up to 25 words, or that it doesn't",
		Effect: "The creature hears the message in its mind and understands it. It knows who sends it if it knows the caster, and can answer at once. Then it can block the caster's Sending for 8 hours."}},
	ArcaneEyeSpell: {StorySpell: StorySpell{Asks: "Where the eye appears", Check: "Is that place within 30 feet of the caster?",
		Tells:  "What the eye sees",
		Effect: "An Invisible eye that nothing can harm hovers in the air. The caster sees what it sees, in every direction, with Darkvision to 30 feet. It moves up to 30 feet as a Bonus Action. Solid things stop it, but it passes through an opening 1 inch wide."},
		Uses: []toldUse{{ID: ArcaneEyeMove, Label: "Move your eye up to 30 feet (Bonus Action)", Asks: "Where the eye goes", Check: "Is the way there at most 30 feet long, with an opening at least 1 inch wide wherever something solid is in between?"}}},
	HallucinatoryTerrainSpell: {StorySpell: StorySpell{Seconds: storyDay, Illusion: true, Asks: "The terrain, and what you make it look like", Check: "Is it natural terrain within 300 feet that fits in a 150-foot Cube, and does it look like another kind of natural terrain? Buildings, gear and creatures there stay as they look.",
		Effect: "Natural terrain that fits in a 150-foot Cube looks, sounds and smells like another kind of natural terrain. It feels as it did before, so a creature that goes in is likely to notice. A creature that takes a Study action can find out with an Intelligence (Investigation) check against the caster's spell save DC. It then sees the illusion as a vague image over the real terrain."}},
	CommuneNatureSpell: {StorySpell: StorySpell{Asks: "What you want to know", Check: "Is the caster outdoors, or in a cave or another natural place underground? The spell does nothing where buildings have taken the place of nature.",
		Tells:  "What the caster learns of each: within 3 miles outdoors, or 300 feet underground",
		Effect: "The caster learns three things about the land around them, 3 miles in every direction outdoors or 300 feet underground."}},
	LegendLoreSpell: {StorySpell: StorySpell{Asks: "The famous person, place or object, and what you know of it already", Check: "Is it famous?",
		Tells:  "A short summary of the lore about it: the more the caster knows already, the more exact. It is true, but can be a riddle or a poem",
		Fails:  "Sad notes on a trombone sound: it isn't famous. The spell fails",
		Effect: "The caster learns the most important lore about a famous person, place or object."}},
	ProgrammedIllusionSpell: {StorySpell: StorySpell{Dispelled: true, Illusion: true, Asks: "What the illusion shows and does, where, and what sets it off", Check: "Is it within 120 feet, does it fit in a 30-foot Cube, and does it take at most 5 minutes? What sets it off has to be something to see or hear within 30 feet of it.",
		Effect: "Nobody can see the illusion until what the caster named happens. Then it plays what the caster described, for up to 5 minutes, with sound. After that it can't be set off for 10 minutes." + studiedImage + " Whoever finds out sees through it, and its sounds are hollow to them."}},
	ContactOtherPlaneSpell: {StorySpell: StorySpell{Asks: "Whom you contact on another plane, and up to five questions",
		Tells:  "One word for each question, such as yes, no, maybe, never, irrelevant or unclear, or a short phrase where one word would mislead",
		Effect: "The caster's mind reaches a demigod, the spirit of a long-dead sage or somebody else on another plane who knows a lot, and gets answers to up to five questions. That takes a DC 15 Intelligence saving throw. On a failed save the caster gets no answer, takes 6d6 Psychic damage and has the Incapacitated condition until they finish a Long Rest or Greater Restoration ends it."},
		Casts: map[string]toldUse{ContactPatronChoice: {Asks: "Up to five questions for your patron"}}},
	ScryingSpell: {StorySpell: StorySpell{Asks: "The creature you want to see", Check: "Is that creature on the caster's plane, with nothing that hides it from Divination spells?",
		Tells:  "What the caster sees and hears around that creature",
		Fails:  "No sensor appears, and the caster sees nothing",
		Effect: "An Invisible sensor that nothing can touch appears within 10 feet of the creature and moves with it. The caster sees and hears through it as if they were there. A creature that can see it sees a glowing orb as large as a fist. The creature makes a Wisdom saving throw first, which depends on how well the caster knows it and what they have of it. If it succeeds, there is no sensor, and the caster can't use this spell on it again for 24 hours."},
		Uses:  []toldUse{{ID: ScryingObserve, Label: "Look and listen again (no action)"}},
		Casts: map[string]toldUse{ScryingLocationChoice: {Asks: "The place you want to see", Check: "Has the caster seen that place, and is it on their plane, with nothing that keeps Divination spells out?", Tells: "What the caster sees and hears there"}}},
	MisleadSpell: {StorySpell: StorySpell{Illusion: true, Effect: "The caster has the Invisible condition until right after they make an attack roll, deal damage or cast a spell. A double of the caster appears where they stand. Nothing can touch or harm it, and it lasts as long as the spell."},
		Uses: []toldUse{
			{ID: MisleadMove, Label: "Move your double up to twice your Speed and have it act (Magic action)", Asks: "Where your double goes, and what it does and says", Check: "Is the way there at most twice as long as the caster's Speed?"},
			{ID: MisleadSense, Label: "See and hear through your double (no action)", Tells: "What the caster sees and hears where the double is"}}},
	MagicAuraSpell: {StorySpell: StorySpell{Seconds: MagicAuraSeconds, Asks: "The object you touch", Check: "Is it within the caster's reach, and is nobody wearing or carrying it?",
		Effect: "Spells and other magic that detect magical auras are deceived about an object. Cast on the same one every day for 30 days, the illusion lasts until dispelled."}},
	DetectThoughtsSpell: {StorySpell: StorySpell{Tells: "How many creatures with thoughts are within 30 feet: they know a language or are telepathic. 1 foot of stone, dirt or wood, 1 inch of metal or a thin sheet of lead hides them. Don't say what they think",
		Effect: "The caster senses whether creatures with thoughts are within 30 feet. A creature has some if it knows a language or is telepathic. 1 foot of stone, dirt or wood, 1 inch of metal or a thin sheet of lead stops the spell."},
		Uses: []toldUse{
			{ID: CohortSense, Label: "Sense the thoughts around you again (Magic action)"},
			{ID: CohortReadThoughtsAgain, Label: "Read a mind (Magic action)", Asks: readsMind, Check: canReadMind, Tells: mindTells},
			{ID: CohortProbeThoughts, Label: "Probe deeper into the mind you just read (Magic action)", Tells: "Its reasoning, its emotions, and something that looms large in its mind, such as a worry, a love or a hate"}},
		Casts: map[string]toldUse{CohortReadThoughts: {Asks: readsMind, Check: canReadMind, Tells: mindTells}}},
	DetectMagicID: {StorySpell: StorySpell{Effect: "The caster senses the magical effects within 30 feet, as often as they want, without an action. With a Magic action they see the faint aura around a creature or an object that they can see there and that bears magic, and learn the school of magic of an effect that a spell made. 1 foot of stone, dirt or wood, 1 inch of metal or a thin sheet of lead stops the spell."},
		Uses: []toldUse{
			{ID: CohortSense, Label: "Sense the magic around you (no action)", Tells: "Which magic is within 30 feet, without its school, or that there is none"},
			{ID: CohortStudyAura, Label: "See the aura of one creature or object (Magic action)", Asks: "The creature or the object that you look at", Check: "Can the caster see it, and is it within 30 feet?", Tells: "What its aura shows: the school of magic if a spell made it, or that it bears no magic"}}},
	DetectEvilGoodSpell: {StorySpell: StorySpell{Tells: "Which Aberrations, Celestials, Elementals, Fey, Fiends and Undead are within 30 feet and where, and whether Hallow is active there, or that there is nothing of the kind",
		Effect: "The caster senses where Aberrations, Celestials, Elementals, Fey, Fiends and Undead are within 30 feet, and whether Hallow is active there. 1 foot of stone, dirt or wood, 1 inch of metal or a thin sheet of lead stops the spell."},
		Uses: []toldUse{{ID: CohortSense, Label: "Sense again (no action)"}}},
	DetectPoisonSpell: {StorySpell: StorySpell{Tells: "Which poisons, poisonous or venomous creatures and magical contagions are within 30 feet, of which kind and where, or that there is nothing of the kind",
		Effect: "The caster senses where poisons, poisonous or venomous creatures and magical contagions are within 30 feet, and of which kind each is. 1 foot of stone, dirt or wood, 1 inch of metal or a thin sheet of lead stops the spell."},
		Uses: []toldUse{{ID: CohortSense, Label: "Sense again (no action)"}}},
	FindTrapsSpell: {StorySpell: StorySpell{Tells: "Whether there is a trap within 120 feet in the caster's line of sight, and what kind of danger each one is, but not where it is",
		Effect: "The caster senses whether there is a trap within 120 feet in their line of sight, and what kind of danger it is, but not where it is. A trap is something made to harm, such as a pit, an Alarm or a Glyph of Warding. A weak floor or a hidden sinkhole isn't one."}},
	SeemingSpell: {StorySpell: StorySpell{Seconds: 8 * storyHour, Illusion: true, Asks: "What each of them looks like, with their clothes and gear", Check: "Is every new look " + sameLimbs + " as the creature that has it? It can look heavier or lighter.",
		Effect: "The creatures that the caster chose within 30 feet look different, with everything they wear and carry." + studiedDisguise}},
}

// IsToldSpell reports an older spell that the storyteller can play.
func IsToldSpell(id string) bool { _, ok := toldSpells[id]; return ok }

// CastChoice is what a casting with choice does. A free casting and a Ritual do the same
// as one with a slot, but Contact Patron reaches only the patron.
func CastChoice(choice string) string {
	if FreeCast(choice) && choice != ContactPatronChoice || choice == CohortRitual {
		return ""
	}
	return strings.TrimPrefix(choice, CohortRitualPrefix)
}

// told is the contract of a told spell, for whatever a caster has of it.
func told(id string) (StorySpell, bool) {
	t, ok := toldSpells[id]
	if !ok {
		return StorySpell{}, false
	}
	if t.CohortSpell, ok = CohortSpellByID(id); !ok {
		return StorySpell{}, false
	}
	t.Told = true
	return t.StorySpell, true
}

// ToldSpell is the contract with which the storyteller plays a casting of an older
// spell with choice, or a later use of it.
func ToldSpell(id, choice string) (StorySpell, bool) {
	spell, ok := told(id)
	if !ok || ToldUse(id, choice) || StoryUse(choice) {
		return spell, ok
	}
	if choice = CastChoice(choice); choice == "" {
		return spell, !spell.ChoiceRequired() && id != MagicAuraSpell
	}
	if id == CommuneNatureSpell {
		_, ok := NatureChoice(choice)
		return spell, ok
	}
	if choice == ContactPatronChoice {
		return spell, id == ContactOtherPlaneSpell
	}
	return spell, slices.ContainsFunc(spell.Choices(), func(c SpellChoice) bool { return c.ID == choice && !c.Slotless })
}

// ToldUse reports a later use of a told spell that its older form has as well.
func ToldUse(id, choice string) bool { return toldUseOf(id, choice) != nil }

// LaterUse reports a later use of a live spell that casts nothing.
func LaterUse(id, choice string) bool { return StoryUse(choice) || ToldUse(id, choice) }

func toldUseOf(id, choice string) *toldUse {
	uses := toldSpells[id].Uses
	if i := slices.IndexFunc(uses, func(u toldUse) bool { return u.ID == choice }); i >= 0 {
		return &uses[i]
	}
	return nil
}

// toldAsks reports a casting or later use of a told spell that needs an answer first.
func (s StorySpell) toldAsks(choice string) bool {
	if use := toldUseOf(s.ID, choice); use != nil {
		return !use.Quiet
	}
	return (s.toldLabel(choice) != "" || s.TellsFor(choice) != "") && !StoryUse(choice) && choice != MageHandManifest
}

// SensesAround reports a casting or later use that tells what is around its caster.
func SensesAround(id, choice string) bool {
	return slices.Contains([]string{DetectMagicID, DetectThoughtsSpell, DetectEvilGoodSpell, DetectPoisonSpell, FindTrapsSpell}, id) && (choice == CohortSense || CastChoice(choice) == "")
}

// TellsFor is what the storyteller answers about a casting with choice or a later use, or
// "".
func (s StorySpell) TellsFor(choice string) string {
	if !s.Told {
		return s.Tells
	}
	if use := toldUseOf(s.ID, choice); use != nil {
		return cmp.Or(use.Tells, s.Tells)
	}
	if cast, ok := toldSpells[s.ID].Casts[CastChoice(choice)]; ok {
		return cmp.Or(cast.Tells, s.Tells)
	}
	return s.Tells
}

// Says is what a casting or later use is about when the player has nothing to add to
// their choice, or "". A later use that only looks again returns "".
func (s StorySpell) Says(choice string) string {
	if !s.Told {
		return ""
	}
	choice = CastChoice(choice)
	if kind, ok := strings.CutPrefix(choice, "nearest-"); ok {
		return "the nearest " + strings.ReplaceAll(kind, "-", " ")
	}
	if s.ID != CommuneNatureSpell {
		return ""
	}
	var out []string
	for _, c := range strings.Split(choice, ",") {
		out = append(out, cmp.Or(natureFacts[c], c))
	}
	return strings.Join(out[:len(out)-1], ", ") + " and " + out[len(out)-1]
}

// natureFacts are what Commune with Nature can tell.
var natureFacts = map[string]string{
	"settlements": "settlements",
	"portals":     "portals to other planes",
	"creature":    "a powerful Celestial, Elemental, Fey, Fiend or Undead",
	"plant":       "the most common plant",
	"mineral":     "the most common mineral",
	"beast":       "the most common Beast",
	"water":       "bodies of water",
}

// Looks reports a casting or later use that only asks the storyteller what there is to
// notice now.
func (s StorySpell) Looks(choice string) bool {
	if use := toldUseOf(s.ID, choice); use != nil {
		return use.Asks == "" && !use.Quiet
	}
	return s.Told && !StoryUse(choice) && s.toldLabel(choice) == "" && s.TellsFor(choice) != ""
}

// toldLabel is the question a told spell puts to the player for choice, and toldCheck the
// one that decides.
func (s StorySpell) toldLabel(choice string) string {
	if use := toldUseOf(s.ID, choice); use != nil {
		return use.Asks
	}
	if cast, ok := toldSpells[s.ID].Casts[CastChoice(choice)]; ok {
		return cast.Asks
	}
	if _, ok := MagicMaskChoice(choice); ok && s.ID == MagicAuraSpell {
		return "The creature you touch, or yourself"
	}
	if s.ID == MinorIllusionSpell {
		if CastChoice(choice) == MinorIllusionSound {
			return "The sound, and where it comes from"
		}
		return "The object, and where its image is"
	}
	return s.Asks
}

func (s StorySpell) toldCheck(choice string) string {
	if use := toldUseOf(s.ID, choice); use != nil {
		if use.Check == "" && use.Asks != "" {
			return s.Check
		}
		return use.Check
	}
	if cast, ok := toldSpells[s.ID].Casts[CastChoice(choice)]; ok {
		return cast.Check
	}
	kind, masks := MagicMaskChoice(choice)
	switch {
	case s.ID == MagicAuraSpell && masks:
		return "Is it willing and within the caster's reach, and is it something other than " + creatureKind(kind) + "?"
	case s.ID == MinorIllusionSpell && CastChoice(choice) == MinorIllusionSound:
		return "Does it come from a point within 30 feet, and is it no louder than a scream?"
	case s.ID == MinorIllusionSpell:
		return "Is it within 30 feet, and is it one object that fits in a 5-foot Cube? The image makes no sound, gives no light and has no smell."
	case s.ID == LocateObjectSpell && strings.HasPrefix(choice, "nearest-"):
		return "" // Any object of the kind will do.
	}
	return s.Check
}

// toldEffect is what a told spell does with choice.
func (s StorySpell) toldEffect(choice string) string {
	if s.ID == MagicAuraSpell {
		if out := auraEffect(choice); out != "" {
			return out + " Cast on the same target every day for 30 days, the illusion lasts until dispelled."
		}
	}
	switch CastChoice(choice) {
	case ContactPatronChoice:
		return "The caster's mind reaches their patron on another plane, which answers up to five questions. The saving throw succeeds by itself."
	case ScryingLocationChoice:
		if s.ID == ScryingSpell {
			return "An Invisible sensor that nothing can touch appears at a place that the caster has seen, and stays there. The caster sees and hears through it as if they were there. A creature that can see it sees a glowing orb as large as a fist."
		}
	case CohortReadThoughts:
		return "The caster learns what is most on a creature's mind right now. They learn nothing if it knows no language and isn't telepathic. On their next turn they can probe deeper."
	case "form":
		if s.ID == DancingLightsSpell {
			return "Four lights join into one glowing shape of Medium size that looks vaguely like a person. It sheds Dim Light in a 10-foot radius. It goes out when it is more than 120 feet from the caster."
		}
	case MinorIllusionSound:
		return "A sound comes from a point within 30 feet. It is as loud as the caster wants, from a whisper to a scream, and goes on or comes back at times that the caster chooses. A creature that takes a Study action can find out with an Intelligence (Investigation) check against the caster's spell save DC. The sound is faint to it then."
	case MinorIllusionImage:
		return "The image of an object appears, no larger than a 5-foot Cube. It makes no sound, gives no light and has no smell." + studiedImage + " The image is faint to it then."
	case ClairvoyanceSeeing:
		return strings.Replace(s.Effect, "sees or hears", "sees", 1)
	case ClairvoyanceHearing:
		return strings.Replace(s.Effect, "sees or hears", "hears", 1)
	}
	return s.Effect
}

// auraEffect is what Arcanist's Magic Aura does with choice.
func auraEffect(choice string) string {
	if kind, ok := MagicMaskChoice(choice); ok {
		return "Spells and other magical effects treat the creature as " + creatureKind(kind) + "."
	}
	seems, ok := strings.CutPrefix(choice, "appear-")
	switch {
	case !ok || !ValidFalseAura(choice):
		return ""
	case slices.Contains(auraSchools, seems):
		seems = "to have an aura of the school of " + titleWord(seems)
	}
	return "To spells and magical effects that detect magical auras, such as Detect Magic, the object seems " + seems + "."
}

// creatureKind names a creature type with its article.
func creatureKind(kind string) string {
	switch kind {
	case "fey", "undead":
		return titleWord(kind)
	case "aberration", "elemental", "ooze":
		return "an " + titleWord(kind)
	}
	return "a " + titleWord(kind)
}

// Permanent reports a casting at slot that lasts until something dispels it, though the
// spell usually needs Concentration.
func (s StorySpell) Permanent(slot int) bool { return s.ID == MajorImageSpell && slot >= 4 }

// Solid reports an illusion that looks as if a creature could touch it, and that gives
// itself away when one does. A sound isn't, and what is under a disguise is real.
func (s StorySpell) Solid(choice string) bool {
	return s.Sees(choice) && !Disguises(s.ID)
}

// Disguises reports a spell that makes creatures look like others.
func Disguises(id string) bool { return id == DisguiseSelfSpell || id == SeemingSpell }

// Sees reports an illusion that only sight takes for real, so that Truesight sees through
// it.
func (s StorySpell) Sees(choice string) bool {
	return s.Illusion && (s.ID != MinorIllusionSpell || CastChoice(choice) != MinorIllusionSound)
}

// TinyBeast is a Beast that Animal Messenger can send.
type TinyBeast struct {
	Slug, Name string
	// Save is its modifier for the Charisma saving throw, and Refuses says that it needs
	// none, because its Challenge Rating isn't 0.
	Save    int
	Refuses bool
	Flies   bool
}

// TinyBeasts are the Tiny Beasts with a stat block, by name.
func TinyBeasts() ([]TinyBeast, error) {
	blocks, err := StatBlocks()
	if err != nil {
		return nil, err
	}
	var out []TinyBeast
	for _, b := range blocks {
		m := b.Monster
		if m.Type != "beast" || !slices.Contains(m.Sizes, "tiny") {
			continue
		}
		out = append(out, TinyBeast{Slug: b.Slug, Name: m.Name, Save: m.Abilities["cha"].Save, Refuses: m.CR != "0", Flies: m.Speeds["fly"] > 0})
	}
	return out, nil
}

// TinyBeastNamed is the Tiny Beast with this stat block, or nil.
func TinyBeastNamed(slug string) *TinyBeast {
	beasts, err := TinyBeasts()
	if err != nil {
		return nil
	}
	if i := slices.IndexFunc(beasts, func(b TinyBeast) bool { return b.Slug == slug }); i >= 0 {
		return &beasts[i]
	}
	return nil
}

// Travels is how many seconds the Beast needs for a way of that many miles.
func (b TinyBeast) Travels(miles int) int { return Messenger{Miles: miles, Flies: b.Flies}.ArrivesAt() }

// UseLabel names a later use of a told spell, or "".
func (s StorySpell) UseLabel(choice string) string {
	if use := toldUseOf(s.ID, choice); use != nil {
		return use.Label
	}
	return ""
}
