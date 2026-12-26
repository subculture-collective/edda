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
	// messengerMilesMost is the longest way that a form takes for an Animal Messenger.
	messengerMilesMost = 10000
	seemingFeet        = 30
)

// toldRuling is what the answer about a told spell settles besides.
type toldRuling struct {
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
	// Hat is the Hat of Disguise that a disguise comes from.
	Hat uuid.UUID `json:"hat_id,omitzero"`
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
	return m.Contract().Illusion && location != nil && (m.Location == *location || slices.Contains(storyFollows, m.Spell))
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
	if m.permanent() {
		out = append(out, "until dispelled")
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
	if who := namesOfTold(m.Told.Who); who != "" {
		out += " It changes how " + who + " look."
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
	if m.Contract().Illusion && m.DC > 0 {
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
func (t *toldRuling) valid(spell srd521.StorySpell, choice string, possible bool) bool {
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
func (t *toldRuling) stands(spell srd521.StorySpell, choice string, enc *combat.Encounter) bool {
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
		_, examines := FoeCheckModifier(b.enc, foe.ID, "investigation", "int")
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
	form := &SceneForm{Title: "What you do with " + spell.Label, Help: storyEffect(spell, choice, slot, "your character"), told: true}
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
	switch {
	case later:
	case spell.ID == srd521.SeemingSpell:
		unwilling := SceneField{ID: "unwilling", Within: "who", Label: "Which of them don't want it", Kind: SceneMany, Options: form.Fields[0].Options, Optional: true}
		ask(unwilling)
	case spell.ID == srd521.SendingSpell:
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
	if spell.Tells != "" {
		ask(SceneField{ID: "tells", Label: spell.Tells, Kind: SceneText, Max: wardTextMax})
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
		if spell.Looks(choice) {
			return live[len(live)-1].What
		}
		return cmp.Or(spell.Says(choice), v.one("what"))
	}
	b.settle(form, storyRulingKey, "", func(stats []byte) bool { return read(stats) == nil }, func(v SceneAnswers) (any, error) {
		if form.own != nil {
			if err := form.own(v); err != nil {
				return nil, err
			}
		}
		if spell.ID == srd521.SendingSpell && v.one("tells") != "" && !ValidSending(v.one("tells")) {
			return nil, fmt.Errorf("The answer can have up to %d words, on one line.", srd521.MessageWords)
		}
		miles, _ := strconv.Atoi(v.one("miles"))
		r := storyRuling{Profile: storyRulingProfile, Location: *b.pc.CurrentLocationID, Spell: spell.ID, Choice: choice, Slot: storySlot(spell, s.SlotLevel),
			What: said(v), Possible: check == "" || v.one("possible") == yes, Why: v.one("why"), Tells: v.one("tells"),
			Told: &toldRuling{Message: v.one("message"), Elsewhere: v.one("elsewhere") == yes, Beast: v.one("beast"), Miles: miles, Who: v.ids("who"), Unwilling: v.ids("unwilling")}}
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

// needsSight are the told spells that work on something their caster has to see.
var needsSight = []string{srd521.KnockSpell, srd521.AnimalMessengerSpell, srd521.MagicMouthSpell, srd521.SeemingSpell}

// ToldPlan is what a prepared told spell reads besides.
type ToldPlan struct {
	// Who are the creatures that Seeming changes, and Unwilling those who save against it.
	Who       []CohortTarget
	Unwilling []uuid.UUID
	// Notices are what enemies make of an illusion.
	Notices []combat.Notice
}

// SaysNo reports a casting that fails because of the storyteller's answer.
func (p *StoryPlan) SaysNo() bool { return p.Ruling != nil && !p.Ruling.Possible }

// toldPlays reports a casting or later use of an older spell that the storyteller plays,
// because no ruling by hand made it ready. blocked is what that ruling still lacks.
func toldPlays(plan *CohortPlan, pc domain.PlayerCharacter, now int, blocked string) bool {
	spell, choice := plan.Spell.ID, plan.Choice
	if _, ok := srd521.ToldSpell(spell, choice); !ok || plan.Story != nil || srd521.StoryUse(choice) {
		return false
	}
	if srd521.ToldUse(spell, choice) {
		return slices.ContainsFunc(StoryMagicOn(pc.Stats, pc.CurrentLocationID, now), func(m StoryMagic) bool { return m.Spell == spell && m.Told != nil })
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
func (t *toldRuling) way(lasts int) string {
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
