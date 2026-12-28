package game

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// Told spells are older spells that the campaign's owner can rule on by hand. Without such
// a ruling the storyteller plays them (srd521.ToldSpell), as a story spell with a few
// questions of its own.

const (
	noticeRulingKey     = "srd521_notice_ruling"
	noticeRulingProfile = "illusion-notice-v1"
	// ScryingResistedKey lists the creatures that resisted a character's Scrying.
	ScryingResistedKey = "srd521_scrying_resisted"
	// messengerMilesMost is the longest way that a form takes for an Animal Messenger.
	messengerMilesMost = 10000
	seemingFeet        = 30
)

// ToldRuling is what the answer about a told spell settles besides.
type ToldRuling struct {
	// Message is what an Animal Messenger, a Magic Mouth or a Sending says, and Elsewhere
	// says that a Sending goes to another plane.
	Message   string `json:"message,omitempty"`
	Elsewhere bool   `json:"elsewhere,omitempty"`
	// Beast is the stat block of an Animal Messenger, and Miles how long its way is.
	Beast string `json:"beast,omitempty"`
	Miles int    `json:"miles,omitempty"`
	// Who are the creatures that Seeming changes, and Unwilling those who don't want it.
	Who       []uuid.UUID `json:"who,omitempty"`
	Unwilling []uuid.UUID `json:"unwilling,omitempty"`
	// Encounter is the fight that Foes is about: what each enemy makes of the illusion.
	Encounter uuid.UUID   `json:"encounter_id,omitzero"`
	Foes      []foeNotice `json:"foes,omitempty"`
	// Save is what the creature that a spell is about adds to its saving throw, or the number
	// that an item's own check must reach. Eased says that the creature has Advantage. Resists
	// says that it tries to break a probe of its mind off, and Arcana what it adds to that
	// check.
	Save    int  `json:"save,omitempty"`
	Eased   bool `json:"eased,omitempty"`
	Resists bool `json:"resists,omitempty"`
	Arcana  int  `json:"arcana,omitempty"`
	// Area is the target that a Magic Aura was on before, or none.
	Area uuid.UUID `json:"area_id,omitzero"`
}

// foeNotice is what one enemy makes of an illusion.
type foeNotice struct {
	ID   uuid.UUID `json:"creature_id"`
	Does string    `json:"does"`
}

func (n foeNotice) valid() bool {
	return n.ID != uuid.Nil && slices.Contains([]string{srd521.NoticeIgnores, srd521.NoticeHeeds, srd521.NoticeStudies, srd521.NoticeTouches}, n.Does)
}

// ToldOne is a creature that a told spell concerns.
type ToldOne struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// ToldRecord is what a live told spell keeps besides.
type ToldRecord struct {
	Message string `json:"message,omitempty"`
	// Beast names an Animal Messenger, and Arrives is the second it gets there, or 0 when
	// the spell ends before.
	Beast   string `json:"beast,omitempty"`
	Arrives int    `json:"arrives,omitempty"`
	// Who are the creatures that Seeming changed, and Known those that know an illusion for
	// what it is.
	Who   []ToldOne `json:"who,omitempty"`
	Known []ToldOne `json:"known,omitempty"`
	// Hat is the Hat of Disguise or the wand that the effect ends with when it is put away.
	Hat uuid.UUID `json:"hat_id,omitzero"`
	// Item is the item whose own power this is, for as long as its user has it.
	Item uuid.UUID `json:"item_id,omitzero"`
	// Note is what a Crystal Ball adds to the Scrying that it cast, or what the table of an
	// item gave.
	Note string `json:"note,omitempty"`
	// Area is the target of a Magic Aura, and Days on how many days in a row it was cast
	// on it.
	Area uuid.UUID `json:"area_id,omitzero"`
	Days int       `json:"days,omitempty"`
	// Read is when the caster read the mind that Detect Thoughts is on, and Probed says
	// that they went deeper, which its creature knows.
	Read   *ToldRead `json:"read,omitempty"`
	Probed bool      `json:"probed,omitempty"`
	// Gone is how many of the lightning spheres have discharged.
	Gone int `json:"gone,omitempty"`
	// Beside is the creature that a floating whip lashed at last.
	Beside uuid.UUID `json:"beside_id,omitzero"`
}

// ToldRead is the round of a fight on which a mind was read, or nothing outside one.
type ToldRead struct {
	Encounter uuid.UUID `json:"encounter_id,omitzero"`
	Round     int       `json:"round,omitempty"`
}

// ReadNow is a mind read at this moment.
func ReadNow(enc *combat.Encounter) *ToldRead {
	if fightID(enc) == uuid.Nil {
		return &ToldRead{}
	}
	return &ToldRead{Encounter: enc.ID, Round: enc.Round}
}

// probes reports a mind that the caster can probe deeper now: in a fight, one that they
// read on their last turn.
func (m StoryMagic) probes(enc *combat.Encounter) bool {
	return m.Told != nil && m.Told.Read != nil && (fightID(enc) == uuid.Nil || m.Told.Read.Encounter == enc.ID && m.Told.Read.Round == enc.Round-1)
}

func namesOfTold(ones []ToldOne) string {
	names := make([]string, len(ones))
	for i, one := range ones {
		names[i] = one.Name
	}
	return joinNames(names)
}

// Knows reports a creature that knows this illusion for what it is.
func (m StoryMagic) Knows(id uuid.UUID) bool {
	return m.Told != nil && slices.ContainsFunc(m.Told.Known, func(o ToldOne) bool { return o.ID == id })
}

// illusionAt reports an illusion that creatures at a location can take for real.
func (m StoryMagic) illusionAt(location *uuid.UUID) bool {
	return m.Contract().Illusion && location != nil && (m.Location == *location || m.follows())
}

// toldNotes are what the sheet says of a told spell besides.
func (m StoryMagic) toldNotes(now int) []string {
	if m.Told == nil {
		return nil
	}
	var out []string
	switch m.Choice {
	case srd521.ClairvoyanceSeeing:
		out = append(out, "you see through it")
	case srd521.ClairvoyanceHearing:
		out = append(out, "you hear through it")
	}
	switch {
	case m.permanent():
		out = append(out, "until dispelled")
	case m.Told.Days > 1:
		out = append(out, fmt.Sprintf("day %d of %d in a row", m.Told.Days, m.renewed().Needs()))
	}
	if left := m.spheresLeft(); left > 0 {
		out = append(out, srd521.CountOf("sphere", left)+" left")
	}
	if who := namesOfTold(m.Told.Who); who != "" {
		out = append(out, who)
	}
	if m.Told.Beast != "" {
		out = append(out, m.Told.journey(now))
	}
	return out
}

// journey says how far an Animal Messenger is.
func (t ToldRecord) journey(now int) string {
	switch {
	case t.Arrives == 0:
		return "the " + t.Beast + " won't get there before the spell ends"
	case t.Arrives > now:
		return "the " + t.Beast + " gets there in " + srd521.TimeLeft(t.Arrives-now)
	}
	return "the " + t.Beast + " has given your message"
}

// toldLine tells the storyteller more of a told spell.
func (m StoryMagic) toldLine(now int) string {
	if m.Told == nil {
		return ""
	}
	out := ""
	if m.Told.Note != "" {
		out += " " + strings.Replace(strings.Replace(m.Told.Note, "You have", "The caster has", 1), "You can", "The caster can", 1)
	}
	if who := namesOfTold(m.Told.Who); who != "" {
		out += " It changes how " + who + " look."
	}
	if left := m.spheresLeft(); left > 0 {
		out += " It has " + srd521.CountOf("sphere", left) + " left."
	}
	if m.Told.Message != "" {
		out += " The message is: “" + m.Told.Message + "”."
	}
	if m.Told.Beast != "" {
		switch {
		case m.Told.Arrives == 0:
			out += " The spell ends before the " + m.Told.Beast + " arrives, so nobody gets the message."
		case m.Told.Arrives > now:
			out += " The " + m.Told.Beast + " arrives in " + srd521.TimeLeft(m.Told.Arrives-now) + "."
		default:
			out += " The " + m.Told.Beast + " has arrived and has given the message."
		}
	}
	if m.Told.Probed {
		out += " That creature knows that somebody is in its mind."
	}
	if m.Contract().Illusion && m.DC > 0 && m.Spell != srd521.MisleadSpell {
		out += fmt.Sprintf(" The spell save DC is %d.", m.DC)
	}
	if known := namesOfTold(m.Told.Known); known != "" {
		out += " Knowing it for an illusion: " + known + "."
	}
	return out
}

// noticeable reports a casting or later use that shows enemies something new to take for
// real. A Programmed Illusion waits unseen.
func noticeable(spell srd521.StorySpell, choice string) bool {
	return spell.Illusion && spell.ID != srd521.ProgrammedIllusionSpell && !spell.Looks(choice)
}

// fightID is the fight that is on, or none.
func fightID(enc *combat.Encounter) uuid.UUID {
	if enc == nil || enc.Status != "active" {
		return uuid.Nil
	}
	return enc.ID
}

// valid checks the answer about a told spell against the spell.
func (t *ToldRuling) valid(spell srd521.StorySpell, choice string, possible bool) bool {
	if t == nil || slices.ContainsFunc(t.Foes, func(n foeNotice) bool { return !n.valid() }) {
		return false
	}
	if !possible || srd521.ToldUse(spell.ID, choice) {
		return true
	}
	switch {
	case spell.Message && !ValidSending(t.Message):
		return false
	case spell.ID == srd521.AnimalMessengerSpell:
		return srd521.TinyBeastNamed(t.Beast) != nil && t.Miles >= 0
	case spell.ID == srd521.SeemingSpell:
		return len(t.Who) > 0 && !slices.ContainsFunc(t.Unwilling, func(id uuid.UUID) bool { return !slices.Contains(t.Who, id) })
	}
	return true
}

// stands reports an answer that still holds in the fight that is on, if there is one.
func (t *ToldRuling) stands(spell srd521.StorySpell, choice string, enc *combat.Encounter) bool {
	return !noticeable(spell, choice) || t.Encounter == fightID(enc)
}

// noticeField asks what one enemy makes of an illusion.
func noticeField(foe combat.EncounterActor, spell srd521.StorySpell, choice string, heeded, examines bool) SceneField {
	f := SceneField{ID: "notice:" + foe.ID.String(), Label: "What " + foe.Name + " makes of it", Kind: SceneOne, Options: []SceneOption{{ID: srd521.NoticeIgnores, Label: "Nothing: it fights on as before"}}}
	if !heeded {
		label := "Takes it for real and spends its next turn on it"
		if srd521.Disguises(spell.ID) {
			label = "Takes somebody for another creature, and spends its next turn on something other than the fight"
		}
		f.Options = append(f.Options, SceneOption{ID: srd521.NoticeHeeds, Label: label})
	}
	if examines {
		f.Options = append(f.Options, SceneOption{ID: srd521.NoticeStudies, Label: "Doubts it and takes a Study action on its next turn to examine it"})
	}
	if spell.Solid(choice) {
		f.Options = append(f.Options, SceneOption{ID: srd521.NoticeTouches, Label: "Goes at it or touches it on its next turn, and so finds out"})
	}
	return f
}

// noticeFields ask what the enemies in the fight make of an illusion. earlier are the
// live castings that it is about, if any: an enemy that knows them all isn't asked about.
func (b *sceneBuilder) noticeFields(spell srd521.StorySpell, choice string, earlier []StoryMagic, moves bool) []SceneField {
	if !b.fighting() {
		return nil
	}
	every := func(knows func(StoryMagic) bool) bool {
		return len(earlier) > 0 && !slices.ContainsFunc(earlier, func(m StoryMagic) bool { return !knows(m) })
	}
	var out []SceneField
	for _, foe := range fooledBy(b.enc, spell, choice) {
		if every(func(m StoryMagic) bool { return m.Knows(foe.ID) }) {
			continue
		}
		heeded := !moves && every(func(m StoryMagic) bool { return b.enc.Noticed(m.Cast, foe.ID) })
		_, examines := FoeCheck(b.enc, foe.ID, "investigation", "int")
		// No check shows a double of the caster for what it is, only a touch.
		examines = examines && spell.ID != srd521.MisleadSpell
		out = append(out, noticeField(foe, spell, choice, heeded, examines))
	}
	return out
}

// fooledBy are the enemies in a fight that an illusion can take in.
func fooledBy(enc *combat.Encounter, spell srd521.StorySpell, choice string) []combat.EncounterActor {
	if fightID(enc) == uuid.Nil {
		return nil
	}
	return slices.DeleteFunc(enc.Foes(), func(foe combat.EncounterActor) bool {
		return !enc.Living(foe.ID) || spell.Sees(choice) && trueSight(enc, foe.ID)
	})
}

// fooled are the enemies in a fight that a live illusion can still take in.
func (m StoryMagic) fooled(enc *combat.Encounter) []combat.EncounterActor {
	return slices.DeleteFunc(fooledBy(enc, m.Contract(), m.Choice), func(foe combat.EncounterActor) bool { return m.Knows(foe.ID) })
}

// trueSight reports an enemy whose stat block has Truesight.
func trueSight(enc *combat.Encounter, foe uuid.UUID) bool {
	block := enc.RosterOf(foe)
	if block == nil {
		return false
	}
	record, err := block.Record()
	return err == nil && record.Senses.Special["truesight"] > 0
}

func noticeAnswers(fields []SceneField, v SceneAnswers) []foeNotice {
	var out []foeNotice
	for _, f := range fields {
		id, asks := strings.CutPrefix(f.ID, "notice:")
		if foe, err := uuid.Parse(id); asks && err == nil && v.one(f.ID) != "" {
			out = append(out, foeNotice{ID: foe, Does: v.one(f.ID)})
		}
	}
	return out
}

// messageTooLong refuses a message that no spell carries.
var messageTooLong = fmt.Sprintf("The message can have up to %d words, on one line.", srd521.MessageWords)

// told is the form of a told spell, or nil for a casting or use that asks nothing.
func (b *sceneBuilder) told(s SceneSubject) (*SceneForm, error) {
	choice := srd521.CastChoice(s.Choice)
	spell, ok := srd521.ToldSpell(s.Spell, choice)
	if !ok || srd521.StoryUse(choice) || !spell.StoryAsks(choice) {
		return nil, nil
	}
	later := srd521.ToldUse(spell.ID, choice)
	live := slices.DeleteFunc(StoryMagicOn(b.pc.Stats, b.pc.CurrentLocationID, b.now), func(m StoryMagic) bool { return m.Spell != spell.ID || m.Told == nil })
	if choice == srd521.CohortProbeThoughts {
		live = slices.DeleteFunc(live, func(m StoryMagic) bool { return !m.probes(b.enc) })
	}
	if later && len(live) == 0 {
		return nil, nil
	}
	if spell.ID == srd521.SeemingSpell {
		if form, err := b.companyFirst(); form != nil || err != nil {
			return form, err
		}
	}
	slot := max(spell.Level, s.SlotLevel)
	read := func(stats []byte) *storyRuling {
		r := readStoryRuling(stats, b.pc.CurrentLocationID, spell, s.Choice, s.SlotLevel)
		if r == nil || !r.Told.stands(spell, choice, b.enc) {
			return nil
		}
		return r
	}
	now := read(b.pc.Stats)
	form := &SceneForm{Title: "What you do with " + spell.Label, Help: storyEffect(spell, choice, slot, "your character") + b.toldHelp(spell.ID, choice, live), told: true}
	if later {
		form.Title = "Your " + spell.Label
	}
	add := func(f SceneField) { form.Fields = append(form.Fields, f) }

	if spell.ID == srd521.SeemingSpell {
		_, options, _, err := b.creatures(seemingFeet)
		if err != nil {
			return nil, err
		}
		who := SceneField{ID: "who", Player: true, Label: "Who looks different", Kind: SceneMany, Options: options}
		if now != nil {
			who.Value = idStrings(now.Told.Who)
		}
		add(who)
	}
	about := ""
	if spell.Says(choice) == "" && !spell.Looks(choice) {
		about = "what"
		what := SceneField{ID: "what", Player: true, Label: spell.AsksFor(choice), Kind: SceneText, Max: wardTextMax}
		switch {
		case now != nil:
			what.Value = []string{now.What}
		case later && spell.Illusion:
			what.Value = b.saidOf(spell.ID)
		}
		add(what)
		form.own = func(v SceneAnswers) error {
			_, err := srd521.PowerScroll(spell.ID, v.one("what"))
			return err
		}
	}
	if spell.ID == srd521.MagicAuraSpell {
		area := uuid.Nil
		if now != nil {
			area = now.Told.Area
		}
		form.Fields = append(form.Fields, b.renews(spell.ID, "target", "Which target that is", area)...)
	}
	if spell.Message && !later {
		message := SceneField{ID: "message", Player: true, Label: fmt.Sprintf("The message, up to %d words", srd521.MessageWords), Kind: SceneText, Max: storyTextMax}
		if now != nil && now.Told.Message != "" {
			message.Value = []string{now.Told.Message}
		}
		add(message)
		form.own = func(v SceneAnswers) error {
			if !ValidSending(v.one("message")) {
				return errors.New(messageTooLong)
			}
			return nil
		}
	}
	check := spell.CheckFor(choice, slot)
	var whenPossible *SceneWhen
	if check != "" {
		whenPossible = &SceneWhen{Field: "possible", Option: yes}
		possible := SceneField{ID: "possible", about: about, Label: check, Kind: SceneOne, Options: yesNo()}
		why := SceneField{ID: "why", about: about, When: &SceneWhen{Field: "possible", Option: no}, Label: "What stands in the way", Kind: SceneText, Max: storyTextMax}
		if now != nil && spell.Fails == "" {
			possible.Value = []string{no}
			if now.Possible {
				possible.Value = []string{yes}
			}
			if now.Why != "" {
				why.Value = []string{now.Why}
			}
		}
		if add(possible); spell.Fails == "" {
			add(why)
		}
	}
	ask := func(f SceneField) {
		f.about, f.When = about, whenPossible
		add(f)
	}
	modifier := func(id, label string) SceneField {
		return SceneField{ID: id, Label: label, Kind: SceneNumber, Min: -5, Max: 20}
	}
	switch {
	case choice == srd521.CohortProbeThoughts:
		ask(modifier("save", "What that creature adds to a Wisdom saving throw"))
		ask(SceneField{ID: "resists", Label: "If it fails, does it use an action to try to throw your character out of its mind?", Kind: SceneOne, Options: yesNo()})
		resists := modifier("arcana", "What it adds to an Intelligence (Arcana) check")
		resists.When = &SceneWhen{Field: "resists", Option: yes}
		form.Fields = append(form.Fields, resists)
	case later:
	case spell.ID == srd521.ScryingSpell && choice == "":
		ask(SceneField{ID: "known", Label: "How well your character knows that creature", Kind: SceneOne, Options: []SceneOption{
			{ID: "secondhand", Label: "Has only heard of it"}, {ID: "firsthand", Label: "Has met it"}, {ID: "extensive", Label: "Knows it well"}}})
		ask(SceneField{ID: "tie", Label: "What your character has of it", Kind: SceneOne, Options: []SceneOption{
			{ID: "none", Label: "Nothing"}, {ID: "likeness", Label: "A picture or another likeness"}, {ID: "possession", Label: "Something that it owned, or a garment of it"}, {ID: "body-part", Label: "A part of its body, a lock of hair, a piece of nail or the like"}}})
		ask(modifier("save", "What it adds to a Wisdom saving throw by itself"))
	case spell.ID == srd521.SeemingSpell:
		unwilling := SceneField{ID: "unwilling", Within: "who", Label: "Which of them don't want it", Kind: SceneMany, Options: form.Fields[0].Options, Optional: true}
		ask(unwilling)
	case spell.Breaks != "":
		ask(SceneField{ID: "save", Label: spell.Breaks, Kind: SceneNumber, Min: 1, Max: 40})
	case spell.Saves != "":
		ask(modifier("save", "What that creature adds to a "+srd521.AbilityLabel(spell.Saves)+" saving throw"))
		if spell.Eased != "" {
			ask(SceneField{ID: "eased", Label: spell.Eased + " Then it has Advantage.", Kind: SceneOne, Options: yesNo()})
		}
	case spell.ID == srd521.SendingSpell, spell.ID == srd521.StoneSending:
		ask(SceneField{ID: "elsewhere", Label: "Is that creature on another plane?", Kind: SceneOne, Options: yesNo()})
	case spell.ID == srd521.AnimalMessengerSpell:
		beasts, err := srd521.TinyBeasts()
		if err != nil {
			return nil, err
		}
		beast := SceneField{ID: "beast", Label: "Which Beast it is", Kind: SceneOne}
		for _, one := range beasts {
			beast.Options = append(beast.Options, SceneOption{ID: one.Slug, Label: one.Name})
		}
		ask(beast)
		ask(SceneField{ID: "miles", Label: "How many miles its way is", Kind: SceneNumber, Max: messengerMilesMost})
	}
	if tells := spell.TellsFor(choice); tells != "" {
		ask(SceneField{ID: "tells", Label: tells, Kind: SceneText, Max: wardTextMax})
	}
	if noticeable(spell, choice) {
		earlier := []StoryMagic{}
		if later {
			earlier = live
		}
		for _, f := range b.noticeFields(spell, choice, earlier, true) {
			ask(f)
		}
	}
	said := func(v SceneAnswers) string {
		if later && spell.Looks(choice) {
			return cmp.Or(live[len(live)-1].What, spell.Label)
		}
		return cmp.Or(spell.Says(choice), v.one("what"))
	}
	b.settle(form, StoryRulingKey, "", func(stats []byte) bool { return read(stats) == nil }, func(v SceneAnswers) (any, error) {
		if form.own != nil {
			if err := form.own(v); err != nil {
				return nil, err
			}
		}
		if (spell.ID == srd521.SendingSpell || spell.ID == srd521.StoneSending) && v.one("tells") != "" && !ValidSending(v.one("tells")) {
			return nil, fmt.Errorf("The answer can have up to %d words, on one line.", srd521.MessageWords)
		}
		miles, _ := strconv.Atoi(v.one("miles"))
		r := storyRuling{Profile: storyRulingProfile, Location: *b.pc.CurrentLocationID, Spell: spell.ID, Choice: choice, Slot: storySlot(spell, s.SlotLevel),
			What: said(v), Possible: check == "" || v.one("possible") == yes, Why: v.one("why"), Tells: v.one("tells"),
			Told: &ToldRuling{Message: v.one("message"), Elsewhere: v.one("elsewhere") == yes, Beast: v.one("beast"), Miles: miles, Who: v.ids("who"), Unwilling: v.ids("unwilling"),
				Save: v.number("save"), Eased: v.one("eased") == yes, Resists: v.one("resists") == yes, Arcana: v.number("arcana")}}
		if modifier, ok := srd521.ScryingModifier(v.one("known"), v.one("tie")); ok {
			r.Told.Save += modifier
		}
		if area, err := uuid.Parse(v.one("area")); err == nil {
			r.Told.Area = area
		}
		if noticeable(spell, choice) {
			r.Told.Encounter, r.Told.Foes = fightID(b.enc), noticeAnswers(form.Fields, v)
		}
		return r, nil
	})
	settled := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		ruling, err := settled(v)
		if err != nil {
			return nil, err
		}
		switch {
		case spell.Looks(choice):
			ruling.Text = "The GM ruled on what your " + spell.Label + " shows."
		case spell.Fails != "" || check == "":
			// The player finds out by casting it.
			ruling.Text = "The GM ruled on your " + spell.Label + ": “" + said(v) + "”."
		case v.one("possible") == no:
			ruling.Text = "The GM ruled that " + spell.Label + " can't do this: “" + said(v) + "”. " + sentence(v.one("why"))
		default:
			ruling.Text = "The GM ruled that " + spell.Label + " can do this: “" + said(v) + "”."
		}
		return ruling, nil
	}
	form.Needed = now == nil || !now.Possible && spell.Fails == ""
	return form, nil
}

// toldHelp is what the form of a told spell says besides what the spell does. live are the
// castings that a later use is about.
func (b *sceneBuilder) toldHelp(spell, choice string, live []StoryMagic) string {
	switch {
	case spell == srd521.ScryingSpell && choice == "":
		out := " Say how your character knows the creature, and what they have of it."
		if names := resistedNames(b.pc.Stats, b.now); names != "" {
			out += " Within the last 24 hours these resisted the spell: " + names + "."
		}
		return out
	case choice == srd521.MisleadMove:
		if feet, ok := b.walks(); ok {
			return fmt.Sprintf(" Twice your character's Speed is %d feet.", 2*feet)
		}
	case choice == srd521.CohortProbeThoughts:
		return " Your character probes the mind of “" + live[len(live)-1].What + "”. That creature makes a Wisdom saving throw. If it succeeds, the spell ends. It knows either way that somebody is in its mind."
	}
	return ""
}

// walks is the player's Speed.
func (b *sceneBuilder) walks() (int, bool) {
	if b.fighting() {
		if active := b.enc.Active(); active.ID == b.pc.ID {
			feet, err := b.enc.CurrentWalkingSpeed()
			return feet, err == nil
		}
	}
	sheet, err := srd521.Project(b.pc.Stats, b.pc.Level, b.pc.HP, b.pc.MaxHP, b.pc.Experience)
	if err != nil || sheet.Speed == nil {
		return 0, false
	}
	return sheet.WalkingSpeed(), true
}

// resisted is a creature that resisted a character's Scrying, as the player named it, and
// the second until which the spell can't be used on it.
type resisted struct {
	What  string `json:"what"`
	Until int    `json:"until"`
}

func readResisted(stats []byte, now int) []resisted {
	var stored struct {
		Resisted []resisted `json:"srd521_scrying_resisted"`
	}
	_ = json.Unmarshal(stats, &stored)
	return slices.DeleteFunc(stored.Resisted, func(r resisted) bool { return r.Until <= now })
}

func resistedNames(stats []byte, now int) string {
	var out []string
	for _, r := range readResisted(stats, now) {
		out = append(out, "“"+r.What+"”")
	}
	return joinNames(out)
}

// ResistScrying records that a creature resisted a character's Scrying at now.
func ResistScrying(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, what string, now int) error {
	raw, err := json.Marshal(append(readResisted(pc.Stats, now), resisted{What: what, Until: now + srd521.ScryingCooldownSeconds}))
	if err != nil {
		return err
	}
	_, err = database.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaign, ScryingResistedKey, raw)
	return err
}

// needsSight are the told spells that work on something their caster has to see.
var needsSight = []string{srd521.KnockSpell, srd521.AnimalMessengerSpell, srd521.MagicMouthSpell, srd521.SeemingSpell}

// ToldPlan is what a prepared told spell reads besides.
type ToldPlan struct {
	// Who are the creatures that Seeming changes, and Unwilling those who save against it.
	Who       []CohortTarget
	Unwilling []uuid.UUID
	// Notices are what enemies make of an illusion.
	Notices []combat.Notice
	// Over says, once it is confirmed, that the spell came to nothing or has ended, so its
	// caster no longer concentrates on it.
	Over bool
}

// SaysNo reports a casting that fails because of the storyteller's answer.
func (p *StoryPlan) SaysNo() bool { return p.Ruling != nil && !p.Ruling.Possible }

// toldPlays reports a casting or later use of an older spell that the storyteller plays,
// because no ruling by hand made it ready. blocked is what that ruling still lacks, and
// sensed says that it names something for a caster who senses what is around them.
func toldPlays(plan *CohortPlan, pc domain.PlayerCharacter, now int, blocked string, sensed bool) bool {
	spell, choice := plan.Spell.ID, plan.Choice
	if _, ok := srd521.ToldSpell(spell, choice); !ok || plan.Story != nil || srd521.StoryUse(choice) {
		return false
	}
	if srd521.IsToldItem(spell) && !srd521.ToldUse(spell, choice) {
		return true
	}
	if srd521.ToldUse(spell, choice) {
		return slices.ContainsFunc(StoryMagicOn(pc.Stats, pc.CurrentLocationID, now), func(m StoryMagic) bool { return m.Spell == spell && m.Told != nil })
	}
	// The storyteller plays a potion's spell: the owner's rulings are for one that its caster
	// concentrates on.
	if srd521.SensesAround(spell, choice) && !sensed || plan.Item != nil && plan.Item.Casting.Free {
		return true
	}
	nearest := strings.HasPrefix(choice, "nearest-")
	return blocked != "" || len(plan.Targets) == 0 || nearest && len(plan.Objects) == 0
}

// prepareTold prepares a casting of a told spell, or a later use of a live one. It returns
// why that can't be done, or "".
func prepareTold(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget, slot, now int, lock bool) (string, error) {
	story, choice := plan.Story, srd521.CastChoice(plan.Choice)
	spell := story.Spell
	conditions, err := casterConditions(ctx, database, campaign, pc)
	if err != nil {
		return "", err
	}
	story.Told, plan.MaxTargets = &ToldPlan{}, 1
	if unmet := spell.Unmet(func(id string) bool {
		return slices.ContainsFunc(story.Live, func(m StoryMagic) bool { return m.Spell == id })
	}); unmet != "" {
		return unmet, nil
	}
	if srd521.ToldUse(spell.ID, choice) {
		if conditions.IsIncapacitated() {
			return "You can't do that while Incapacitated.", nil
		}
		plan.Targets = nil
		for _, m := range story.Live {
			if m.Spell == spell.ID && m.Told != nil {
				plan.Targets = append(plan.Targets, CohortTarget{ID: m.Cast, Kind: "effect", Name: m.label(now)})
			}
		}
		if len(plan.Targets) == 0 {
			return "No " + spell.Label + " of yours is there for that.", nil
		}
		if choice == srd521.CohortProbeThoughts {
			enc, err := ReadEncounter(ctx, database, campaign.ID)
			if err != nil {
				return "", err
			}
			if !slices.ContainsFunc(story.Live, func(m StoryMagic) bool { return m.Spell == spell.ID && m.probes(enc) }) {
				return "Read a mind first. In a fight you can probe deeper on your next turn after that.", nil
			}
		}
	} else {
		plan.Targets = []CohortTarget{self}
		if conditions.Has(srd521.ConditionBlinded) && slices.Contains(needsSight, spell.ID) {
			return spell.Label + " works on something you can see, and you are Blinded.", nil
		}
		if blocked, err := prepareStoryMaterials(ctx, database, campaign, pc, plan, lock); blocked != "" || err != nil {
			return blocked, err
		}
	}
	if !spell.StoryAsks(choice) {
		return "", nil
	}
	if spell.ID == srd521.SeemingSpell {
		// Its form asks whom it changes.
		looksForCreatures(ctx)
	}
	enc, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	if story.Ruling = readStoryRuling(pc.Stats, pc.CurrentLocationID, spell, plan.Choice, slot); story.Ruling != nil && !story.Ruling.Told.stands(spell, choice, enc) {
		story.Ruling = nil
	}
	if r := story.Ruling; r != nil && spell.ID == srd521.ScryingSpell && choice == "" {
		for _, one := range readResisted(pc.Stats, now) {
			if strings.EqualFold(one.What, r.What) {
				return "“" + one.What + "” resisted your Scrying. You can't use the spell on it for " + srd521.TimeLeft(one.Until-now) + " more.", nil
			}
		}
	}
	switch {
	case story.Ruling == nil && spell.Looks(choice):
		return "Ask the storyteller what your " + spell.Label + " shows you now.", nil
	case story.Ruling == nil && spell.Says(choice) != "":
		return "Ask the storyteller what your " + spell.Label + " finds.", nil
	case story.Ruling == nil:
		return "Say what you want to do with " + spell.Label + ", and ask the storyteller whether it can be done.", nil
	case !story.Ruling.Possible && spell.Fails == "":
		return "The storyteller says that can't be done: " + sentence(story.Ruling.Why), nil
	}
	if plan.Scribed, err = srd521.PowerScroll(spell.ID, story.Ruling.What); err != nil {
		return err.Error(), nil
	}
	if spell.ID == srd521.SeemingSpell {
		if blocked, err := prepareSeemingTold(ctx, database, campaign, pc, story, lock); blocked != "" || err != nil {
			return blocked, err
		}
	}
	for _, n := range story.Ruling.Told.Foes {
		story.Told.Notices = append(story.Told.Notices, combat.Notice{Spell: spell.ID, Foe: n.ID, Does: n.Does})
	}
	return "", nil
}

// prepareSeemingTold finds the creatures that a Seeming changes.
func prepareSeemingTold(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, story *StoryPlan, lock bool) (string, error) {
	found, err := areaCreatures(ctx, database, campaign, pc, lock)
	if err != nil {
		return "", err
	}
	ruling := story.Ruling.Told
	for _, id := range ruling.Who {
		i := slices.IndexFunc(found, func(t CohortTarget) bool { return t.ID == id })
		if i < 0 || found[i].Distance > seemingFeet {
			return "Somebody you chose is no longer within 30 feet. Choose again who looks different.", nil
		}
		t := found[i]
		if slices.Contains(ruling.Unwilling, id) && t.Kind == "creature" && (t.Defense == nil || t.Defense.Charisma == nil) {
			return "Edda has no Charisma saving throw for " + t.Name + ".", nil
		}
		story.Told.Who = append(story.Told.Who, t)
	}
	story.Told.Unwilling = ruling.Unwilling
	return "", nil
}

// toldRules say what a casting or later use of a told spell does, for its preview.
func (p *StoryPlan) toldRules(choice string, slot int, metamagic *CohortMetamagic) string {
	spell, r := p.Spell, p.Ruling
	choice = srd521.CastChoice(choice)
	said := ""
	if r != nil && (r.Possible || spell.Fails != "") {
		if spell.Says(choice) == "" && !spell.Looks(choice) {
			said = " You said: “" + r.What + "”."
		}
		if r.Told.Message != "" {
			said += " Your message: “" + r.Told.Message + "”."
		}
	}
	if use := spell.UseLabel(choice); use != "" {
		return use + "." + said
	}
	slot = max(spell.Level, slot)
	out := spell.EffectFor(choice, slot)
	span := spell.Span(choice, slot, metamagic != nil && metamagic.Plan.ExtendsSpell(spell.ID))
	switch {
	case spell.Permanent(slot):
		out += " Cast at this level, it lasts until dispelled, without Concentration."
	case spell.Dispelled:
		out += " It lasts until dispelled."
	case spell.Concentration > 0:
		out += " It lasts up to " + srd521.TimeLeft(span) + " while you concentrate."
	case span > 0:
		out += " It lasts " + srd521.TimeLeft(span) + "."
	}
	if r != nil && r.Possible && spell.ID == srd521.AnimalMessengerSpell {
		out += r.Told.way(span)
	}
	if p.Told != nil && len(p.Told.Who) > 0 {
		willing, saves := []string{}, []string{}
		for _, t := range p.Told.Who {
			if slices.Contains(p.Told.Unwilling, t.ID) {
				saves = append(saves, t.Name)
			} else {
				willing = append(willing, t.Name)
			}
		}
		if len(willing) > 0 {
			out += " It changes how " + joinNames(willing) + " look."
		}
		if len(saves) > 0 {
			out += " Unwilling, and unaffected on a successful Charisma saving throw: " + joinNames(saves) + "."
		}
	}
	return out + said
}

// way says how long an Animal Messenger is on its way.
func (t *ToldRuling) way(lasts int) string {
	beast := srd521.TinyBeastNamed(t.Beast)
	if beast == nil {
		return ""
	}
	needs := beast.Travels(t.Miles)
	out := fmt.Sprintf(" The way is %d miles long, and a %s needs %s for it.", t.Miles, beast.Name, srd521.TimeLeft(needs))
	if needs > lasts {
		out += " The spell ends before that. It lasts 48 hours more for each spell slot level above 2."
	}
	return out
}

// noticeRuling is the storyteller's answer about what the enemies make of an illusion. It
// holds for the turn it was given on.
type noticeRuling struct {
	Profile   string      `json:"profile"`
	Location  uuid.UUID   `json:"location_id"`
	Spell     string      `json:"spell"`
	Encounter uuid.UUID   `json:"encounter_id"`
	Round     int         `json:"round"`
	Turn      int         `json:"turn"`
	Cast      uuid.UUID   `json:"cast_id"`
	Foes      []foeNotice `json:"foes"`
}

// readNotice reads what the storyteller said of an illusion on this turn of the fight, or
// nil.
func readNotice(stats []byte, location *uuid.UUID, spell string, enc *combat.Encounter) *noticeRuling {
	var stored map[string]json.RawMessage
	var r noticeRuling
	if location == nil || fightID(enc) == uuid.Nil || json.Unmarshal(stats, &stored) != nil ||
		!exactFields(stored[noticeRulingKey], "profile", "location_id", "spell", "encounter_id", "round", "turn", "cast_id", "foes") || json.Unmarshal(stored[noticeRulingKey], &r) != nil {
		return nil
	}
	if r.Profile != noticeRulingProfile || r.Location != *location || r.Spell != spell || r.Encounter != enc.ID || r.Round != enc.Round || r.Turn != enc.Turn ||
		len(r.Foes) == 0 || slices.ContainsFunc(r.Foes, func(n foeNotice) bool { return !n.valid() }) {
		return nil
	}
	return &r
}

// notice asks what the enemies in a fight make of an illusion that is there already.
func (b *sceneBuilder) notice(s SceneSubject) *SceneForm {
	spell, _ := srd521.LastingSpellByID(s.Spell)
	live := slices.DeleteFunc(StoryMagicOn(b.pc.Stats, b.pc.CurrentLocationID, b.now), func(m StoryMagic) bool {
		return m.Spell != s.Spell || !m.illusionAt(b.pc.CurrentLocationID)
	})
	if !b.fighting() || len(live) == 0 {
		return nil
	}
	form := &SceneForm{Title: "Your " + spell.Label + " in this fight", told: true}
	if len(live) > 1 {
		which := SceneField{ID: "cast", Player: true, Label: "Which one", Kind: SceneOne}
		for _, m := range live {
			which.Options = append(which.Options, SceneOption{ID: m.Cast.String(), Label: m.What})
		}
		form.Fields = append(form.Fields, which)
	}
	for _, m := range live {
		form.Help += "You said: “" + m.What + "”. "
	}
	form.Help += storyEffect(spell, live[0].Choice, live[0].Slot, "your character")
	foes := b.noticeFields(spell, live[0].Choice, live, false)
	if len(foes) == 0 {
		return nil
	}
	form.Fields = append(form.Fields, foes...)
	b.settle(form, noticeRulingKey, "The GM ruled on what your enemies make of your "+spell.Label+".", func(stats []byte) bool {
		return readNotice(stats, b.pc.CurrentLocationID, spell.ID, b.enc) == nil
	}, func(v SceneAnswers) (any, error) {
		cast := live[0].Cast
		if id, err := uuid.Parse(v.one("cast")); err == nil {
			cast = id
		}
		return noticeRuling{Profile: noticeRulingProfile, Location: *b.pc.CurrentLocationID, Spell: spell.ID, Encounter: b.enc.ID, Round: b.enc.Round, Turn: b.enc.Turn, Cast: cast, Foes: noticeAnswers(form.Fields, v)}, nil
	})
	return form
}

// prepareNotice prepares having the enemies in a fight act on an illusion. It returns why
// that can't be done, or "".
func prepareNotice(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan) (string, error) {
	label, story := plan.Spell.Label, plan.Story
	enc, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	if fightID(enc) == uuid.Nil {
		return "Outside a fight the storyteller says who takes your " + label + " for real.", nil
	}
	ruling := readNotice(pc.Stats, pc.CurrentLocationID, plan.Spell.ID, enc)
	plan.Targets = slices.DeleteFunc(plan.Targets, func(t CohortTarget) bool {
		return !slices.ContainsFunc(story.Live, func(m StoryMagic) bool {
			return m.Cast == t.ID && m.illusionAt(pc.CurrentLocationID) && len(m.fooled(enc)) > 0 && (ruling == nil || m.Cast == ruling.Cast)
		})
	})
	switch {
	case len(plan.Targets) == 0 && ruling == nil:
		return "No " + label + " of yours is here that an enemy could still take for real.", nil
	case len(plan.Targets) == 0 || ruling == nil:
		return "Ask the storyteller what your enemies make of your " + label + ".", nil
	}
	story.Told = &ToldPlan{}
	for _, n := range ruling.Foes {
		story.Told.Notices = append(story.Told.Notices, combat.Notice{Cast: ruling.Cast, Spell: plan.Spell.ID, Foe: n.ID, Does: n.Does})
	}
	return "", nil
}

// TellsLabel stands before what the storyteller answered about a spell.
func (m StoryMagic) TellsLabel() string {
	if spell := m.Contract(); !spell.Told {
		return spell.Tells
	}
	return "The answer"
}

// KnowIllusion records a creature that has found out about a live illusion.
func KnowIllusion(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int, cast uuid.UUID, one ToldOne) error {
	live, _, _, err := readStoryMagic(ctx, database, campaign, actor, now, true)
	if err != nil {
		return err
	}
	for i := range live {
		if m := &live[i]; m.Cast == cast && m.Told != nil && !m.Knows(one.ID) {
			m.Told.Known = append(m.Told.Known, one)
			return SaveStoryMagic(ctx, database, campaign, actor, live)
		}
	}
	return nil
}

// LiveIllusion is the live illusion with this cast, among a character's spells whose
// stored stats these are, or nil.
func LiveIllusion(stats []byte, location *uuid.UUID, now int, cast uuid.UUID) *StoryMagic {
	for _, m := range StoryMagicOn(stats, location, now) {
		if m.Cast == cast && m.Told != nil && m.illusionAt(location) {
			return &m
		}
	}
	return nil
}
