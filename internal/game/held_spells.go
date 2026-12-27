package game

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const (
	heldRulingKey     = "srd521_held_ruling"
	heldRulingProfile = "held-v1"

	// What a creature does on its turns, if there is a fight, when it follows a
	// suggestion in the player's own words.
	heldGoes  = "goes"
	heldStays = "stays"

	// What a creature does on its turns, if there is a fight, about a phantasm
	// that it perceives, and what a harmless phantasm does to it.
	phantasmStudies = "studies"
	phantasmFights  = "fights"
	phantasmSafe    = "harmless"
)

// laterSaves says how a creature repeats its saves where nobody's turns are tracked.
const laterSaves = " Outside a fight it repeats the save about every 6 seconds of game time."

func init() {
	cohortRules[srd521.ModifyMemorySpell] = "A creature you can see within 30 feet makes a Wisdom saving throw, with Advantage while you fight it. On a failure you change what it remembers of an event of the last 24 hours that lasted no more than 10 minutes: make it forget the event, let it recall it with perfect clarity, change its details, or give it a memory of an event that never happened. A slot of level 6 reaches back 7 days, level 7 30 days, level 8 365 days and level 9 any time. The storyteller says whether the memory can take root. In a fight it is Charmed and Incapacitated while you concentrate, up to 1 minute, and the memory takes hold when you end your concentration on a later turn; damage to it, or another spell cast on it, ends the spell and changes nothing. Remove Curse or Greater Restoration restores the true memory."
	cohortRules[srd521.PhantasmalForceSpell] = "A creature you can see within 60 feet makes an Intelligence saving throw. On a failure it perceives an object, a creature or some other phenomenon that you describe and that nobody else perceives, no larger than a 10-foot Cube, and takes it for real while you concentrate, up to 1 minute. A dangerous phantasm deals 2d8 Psychic damage to the creature now and as each of your turns starts, while the creature is in it or within 5 feet of it. The creature can take a Study action to examine it: an Intelligence (Investigation) check against your spell save DC that succeeds ends the spell. The storyteller says whether the phantasm is dangerous, whether the creature can get away from it and whether the creature examines it."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.ModifyMemorySpell, srd521.PhantasmalForceSpell)
}

// HeldOne is one creature a held spell has a grip on outside a fight. In a fight
// the encounter keeps it instead.
type HeldOne struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	// Save is its Wisdom saving throw modifier, as it was at the casting.
	Save int `json:"save,omitempty"`
	// Hurt says it has taken damage that the spell has not answered yet.
	Hurt bool `json:"hurt,omitempty"`
	// Heightened gives it Disadvantage on every save against the spell.
	Heightened bool `json:"heightened,omitempty"`
	// Character marks a character in the grip of a ward and Part the effect of the
	// ward that holds it.
	Character bool   `json:"character,omitempty"`
	Part      string `json:"part,omitempty"`
	// Deep says that its saves against a spell in a glyph have failed: it is stone, for
	// example.
	Deep bool `json:"deep,omitempty"`
	// Until is the campaign second that ends the hold, or 0 when the spell's own end
	// does. For a spell whose save the creature repeats it is the second at which one
	// succeeds, which nobody may be told before.
	Until int `json:"until,omitempty"`
}

// Freed reports a creature whose repeated save has ended a held spell on it by now.
func (m StoryMagic) Freed(one HeldOne, now int) bool {
	return m.Ward == nil && one.Until > 0 && now >= one.Until
}

// heldNames names whom the spell holds, or is "".
func (m StoryMagic) heldNames() string {
	names := []string{}
	for _, one := range m.Held {
		names = append(names, one.Name)
	}
	return joinNames(names)
}

// Live reports a spell that still works at now, for a caster who concentrates on
// held.
func (m StoryMagic) Live(held *srd521.Concentration, now int) bool {
	spell := m.Contract()
	if spell.Concentration > 0 && !m.permanent() {
		return held != nil && held.ID == m.Cast.String() && held.Spell == m.Spell && held.ExpiresAt > now
	}
	return spell.Dispelled || spell.Stays || m.permanent() || m.Until > now
}

// HeldMagic is a character whose spells hold creatures, with all their lasting
// spells as they are stored.
type HeldMagic struct {
	Caster        uuid.UUID
	Magic         []StoryMagic
	Concentration *srd521.Concentration
}

// ReadHeldMagic locks the campaign's characters whose spells hold creatures.
func ReadHeldMagic(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) ([]HeldMagic, error) {
	return readMagicWith(ctx, database, campaign, "held", true)
}

// readMagicWith reads the campaign's characters with a lasting spell whose record
// has the field part, and locks them when lock says so.
func readMagicWith(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, part string, lock bool) ([]HeldMagic, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT id,stats->'`+StoryMagicKey+`',COALESCE(stats#>'{srd521,casting,concentration}','null'::jsonb) FROM player_characters WHERE campaign_id=$1 AND jsonb_path_exists(stats->'`+StoryMagicKey+`','$[*].`+part+`') ORDER BY id`+locking, campaign)
	if err != nil {
		return nil, fmt.Errorf("read the lasting spells: %w", err)
	}
	defer rows.Close()
	var out []HeldMagic
	for rows.Next() {
		var h HeldMagic
		var magic, concentration []byte
		if err := rows.Scan(&h.Caster, &magic, &concentration); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(magic, &h.Magic); err != nil {
			return nil, fmt.Errorf("read the character's story spells: %w", err)
		}
		if err := json.Unmarshal(concentration, &h.Concentration); err != nil {
			return nil, fmt.Errorf("read the character's concentration: %w", err)
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// ReadCasterMagic reads one character's lasting spells as they are stored, with
// the place the character is in.
func ReadCasterMagic(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID) (h HeldMagic, location uuid.UUID, place string, err error) {
	h.Caster = caster
	var magic, concentration []byte
	if err := database.QueryRow(ctx, `SELECT COALESCE(p.stats->'`+StoryMagicKey+`','[]'::jsonb),COALESCE(p.stats#>'{srd521,casting,concentration}','null'::jsonb),l.id,l.name FROM player_characters p JOIN locations l ON l.id=p.current_location_id AND l.campaign_id=p.campaign_id WHERE p.id=$1 AND p.campaign_id=$2 FOR UPDATE OF p`, caster, campaign).Scan(&magic, &concentration, &location, &place); err != nil {
		return h, location, place, fmt.Errorf("read the character's story spells: %w", err)
	}
	return h, location, place, errors.Join(json.Unmarshal(magic, &h.Magic), json.Unmarshal(concentration, &h.Concentration))
}

// SaveHeldMagic stores a character's lasting spells. The ones that end when the
// caster goes elsewhere are kept apart and stay as they are.
func SaveHeldMagic(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, h HeldMagic) error {
	return saveMagic(ctx, database, campaign, h.Caster, StoryMagicKey, h.Magic)
}

// EndCast ends the concentration of a character on one cast, if they still
// concentrate on it.
func EndCast(ctx context.Context, database statedb.DBTX, campaign, caster, cast uuid.UUID) error {
	if _, err := database.Exec(ctx, `UPDATE player_characters SET stats=stats#-'{srd521,casting,concentration}',updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2 AND stats#>>'{srd521,casting,concentration,id}'=$3`, campaign, caster, cast.String()); err != nil {
		return fmt.Errorf("end the concentration: %w", err)
	}
	return nil
}

// HurtHeld notes damage to a creature that a spell holds outside a fight.
func HurtHeld(ctx context.Context, database statedb.DBTX, campaign, creature uuid.UUID) error {
	casters, err := ReadHeldMagic(ctx, database, campaign)
	if err != nil {
		return err
	}
	for _, h := range casters {
		hurt := false
		for i := range h.Magic {
			for j := range h.Magic[i].Held {
				if one := &h.Magic[i].Held[j]; one.ID == creature {
					one.Hurt, hurt = true, true
				}
			}
		}
		if !hurt {
			continue
		}
		if err := SaveHeldMagic(ctx, database, campaign, h); err != nil {
			return err
		}
	}
	return nil
}

// RecordCharmOver has the creatures a charm held know from the campaign second
// from, or at once, who charmed them. Only Charm Person and Charm Monster say so.
func RecordCharmOver(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, m StoryMagic, held []HeldOne, from int) error {
	if !srd521.IsCharmSpell(m.Spell) {
		return nil
	}
	raw, err := json.Marshal(srd521.CharmAwareness{CastID: m.Cast.String(), CasterID: caster.String(), Spell: m.Spell, From: from})
	if err != nil {
		return err
	}
	for _, one := range held {
		if _, err := database.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(COALESCE(properties,'{}'::jsonb),'{`+srd521.CharmAwareKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, raw, one.ID, campaign); err != nil {
			return fmt.Errorf("record who charmed the creature: %w", err)
		}
	}
	return nil
}

// heldRuling is what the player says a Suggestion or Modify Memory is to do to
// whom, and whether the storyteller says it can.
type heldRuling struct {
	Profile  string    `json:"profile"`
	Location uuid.UUID `json:"location_id"`
	Spell    string    `json:"spell"`
	Choice   string    `json:"choice"`
	// Slot is the slot level a memory's age was judged for, or 0.
	Slot     int         `json:"slot"`
	Who      []uuid.UUID `json:"who"`
	What     string      `json:"what"`
	Possible bool        `json:"possible"`
	Why      string      `json:"why"`
	// Does is what a creature that follows the suggestion, or perceives the
	// phantasm, does in a fight.
	Does string `json:"does"`
	// Harm is what a dangerous phantasm does to the creature.
	Harm string `json:"harm,omitempty"`
}

// Order is the order a creature follows on its turns in a fight.
func (r *heldRuling) Order() string {
	switch {
	case r != nil && r.Spell == srd521.PhantasmalForceSpell && r.Does == phantasmStudies:
		return srd521.PhantasmStudied
	case r == nil || !srd521.IsSuggestionSpell(r.Spell):
		return ""
	case r.Does == heldGoes:
		return srd521.SuggestLeave
	}
	return srd521.SuggestWait
}

// heldAsked is the choice that the answer about a casting is for. Phantasmal Force
// has none of its own: one cast with Spell Mastery asks the same.
func heldAsked(spell srd521.CohortSpell, choice string) string {
	if spell.ID == srd521.PhantasmalForceSpell {
		return ""
	}
	return choice
}

func heldSlot(spell srd521.CohortSpell, slot int) int {
	if spell.ID != srd521.ModifyMemorySpell {
		return 0
	}
	return max(spell.Level, slot)
}

// readHeldRuling reads the answer about this casting where the caster is, or nil.
func readHeldRuling(stats []byte, location *uuid.UUID, spell srd521.CohortSpell, choice string, slot int) *heldRuling {
	var stored map[string]json.RawMessage
	var r heldRuling
	if location == nil || json.Unmarshal(stats, &stored) != nil ||
		!exactFieldsWith(stored[heldRulingKey], []string{"profile", "location_id", "spell", "choice", "slot", "who", "what", "possible", "why", "does"}, "harm") || json.Unmarshal(stored[heldRulingKey], &r) != nil {
		return nil
	}
	if r.Profile != heldRulingProfile || r.Location != *location || r.Spell != spell.ID || r.Choice != heldAsked(spell, choice) || r.Slot != heldSlot(spell, slot) || r.What == "" || len(r.Who) == 0 ||
		choice == srd521.SuggestWords && !srd521.SuggestionValid(r.What) || r.Possible && srd521.IsSuggestionSpell(spell.ID) && r.Does != heldGoes && r.Does != heldStays {
		return nil
	}
	if phantasm := spell.ID == srd521.PhantasmalForceSpell; r.Harm != "" && !(phantasm && r.Possible && srd521.PhantasmHurts(r.Harm)) || phantasm && r.Possible && r.Does != phantasmStudies && r.Does != phantasmFights {
		return nil
	}
	return &r
}

// heldForm asks what a Suggestion says, what Modify Memory does to a memory, what
// ends an Imprisonment or what a phantasm is, and whether that works on the
// creatures it is for.
func (b *sceneBuilder) heldForm(s SceneSubject, spell srd521.CohortSpell) (*SceneForm, error) {
	found, err := readCohortCreatures(b.ctx, b.db, b.campaign, b.pc, cohortNeeds{rangeFeet: spell.RangeFeet, visible: true}, b.lock)
	if err != nil {
		return nil, err
	}
	who := SceneField{ID: "who", Player: true, Label: "The creature you cast it on", Kind: SceneOne}
	if spell.ID == srd521.MassSuggestionSpell {
		who.Label, who.Kind = fmt.Sprintf("The creatures you cast it on, up to %d", srd521.MassSuggestionTargets), SceneMany
	}
	for _, t := range found {
		who.Options = append(who.Options, SceneOption{ID: t.ID.String(), Label: t.Name})
	}
	if len(who.Options) == 0 {
		return nil, nil
	}
	what := SceneField{ID: "what", Player: true, Label: "What you suggest, in no more than 25 words", Kind: SceneText, Max: storyTextMax}
	possible := SceneField{ID: "possible", about: "what", Label: "Can each creature hear and understand it? Can it do what is suggested, and is it plain that this wouldn't harm it or its allies?", Kind: SceneOne, Options: yesNo()}
	why := SceneField{ID: "why", about: "what", When: &SceneWhen{Field: "possible", Option: no}, Label: "What stands in the way", Kind: SceneText, Max: storyTextMax}
	does := SceneField{ID: "does", about: "what", When: &SceneWhen{Field: "possible", Option: yes}, Label: "What it does on its turns if there is a fight", Kind: SceneOne, Options: []SceneOption{
		{ID: heldGoes, Label: "It goes away to do what was suggested"}, {ID: heldStays, Label: "It stays near and takes no part in the fight"}}}
	form := &SceneForm{Title: "What you suggest", Help: "Describe a course of activity. It must sound achievable and must not obviously deal damage to the creature or its allies. For example: “Fetch the key to the vault and give it to me.”", Fields: []SceneField{who, what, possible, why, does}}
	slot := heldSlot(spell, s.SlotLevel)
	switch spell.ID {
	case srd521.PhantasmalForceSpell:
		form.Title = "What the creature perceives"
		form.Help = "Describe an object, a creature or some other phenomenon, no larger than a 10-foot Cube, and where it is. Only the creature you cast the spell on perceives it, with its sound, its temperature and whatever else belongs to it. A phantasm of something dangerous can hurt it. For example: “A cage of burning bars closes around it.”"
		form.Fields[1].Label = "What it perceives, and where"
		form.Fields[2].Label = "Is this one object, creature or other phenomenon, no larger than a 10-foot Cube, and can it be where the character puts it?"
		harm := SceneField{ID: "harm", about: "what", When: &SceneWhen{Field: "possible", Option: yes}, Label: "If it were real, would it hurt the creature, which is in it or within 5 feet of it?", Kind: SceneOne, Options: []SceneOption{
			{ID: phantasmSafe, Label: "No: it is harmless, or too far away"}, {ID: srd521.PhantasmStands, Label: "Yes, until the creature moves away from it"}, {ID: srd521.PhantasmHunts, Label: "Yes, and the creature can't get away: it follows it, or closes it in"}}}
		form.Fields[4].Label = "What the creature does on its turns if there is a fight"
		form.Fields[4].Options = []SceneOption{
			{ID: phantasmStudies, Label: "It takes a Study action to examine it, until it knows it for an illusion"}, {ID: phantasmFights, Label: "It takes it for real and goes on fighting"}}
		form.Fields = append(form.Fields, harm)
	case srd521.ImprisonmentSpell:
		form.Title = "What ends the Imprisonment"
		form.Help = "Name something that somebody can see happen: an offering at the temple of your god, the rescue of your true love, the defeat of a certain monster. The spell ends when it happens."
		switch s.Choice {
		case srd521.PrisonDemiplane:
			form.Help += " Say too what the demiplane is like: a labyrinth, a cage, a tower."
		case srd521.PrisonGem:
			form.Help += " Say too what gemstone or similar object holds the creature."
		}
		form.Fields[1].Label = "What ends the spell"
		form.Fields[2].Label = "Is the statuette a likeness of that creature? Can somebody see it when what ends the spell happens, and is it likely to happen within the next ten years?"
		form.Fields = form.Fields[:4]
	case srd521.ModifyMemorySpell:
		form.Title, form.Help = "The memory you modify", "The creature must have lived through the event "+srd521.MemorySpan(slot)+", and it lasted no more than 10 minutes. Describe the event and what the creature will remember of it. Its mind fills in the gaps."
		form.Fields[1].Label = "The event, and how it is remembered"
		if s.Choice == srd521.MemoryCreate {
			form.Help = "Describe an event of no more than 10 minutes that the creature will remember " + srd521.MemorySpan(slot) + ", though it never happened. Its mind fills in the gaps."
			form.Fields[1].Label = "The event it will remember"
		}
		form.Fields[2].Label = "Is the event " + srd521.MemorySpan(slot) + " and no longer than 10 minutes? Does the creature understand the character's language, and does the new memory make enough sense to take root?"
		form.Fields = form.Fields[:4]
	}
	read := func(stats []byte) *heldRuling {
		return readHeldRuling(stats, b.pc.CurrentLocationID, spell, s.Choice, slot)
	}
	now := read(b.pc.Stats)
	if now != nil {
		for _, id := range now.Who {
			form.Fields[0].Value = append(form.Fields[0].Value, id.String())
		}
		form.Fields[1].Value, form.Fields[2].Value = []string{now.What}, []string{no}
		if now.Possible {
			form.Fields[2].Value = []string{yes}
		}
		if now.Why != "" {
			form.Fields[3].Value = []string{now.Why}
		}
		if now.Does != "" {
			form.Fields[4].Value = []string{now.Does}
		}
		if spell.ID == srd521.PhantasmalForceSpell && now.Possible {
			form.Fields[5].Value = []string{cmp.Or(now.Harm, phantasmSafe)}
		}
	}
	form.own = func(v SceneAnswers) error {
		if s.Choice == srd521.SuggestWords && v.one("what") != "" && !srd521.SuggestionValid(v.one("what")) {
			return fmt.Errorf("Say it in no more than %d words.", srd521.SuggestionWords)
		}
		return nil
	}
	b.settle(form, heldRulingKey, "", func(stats []byte) bool { return read(stats) == nil }, func(v SceneAnswers) (any, error) {
		if err := form.own(v); err != nil {
			return nil, err
		}
		return heldRuling{Profile: heldRulingProfile, Location: *b.pc.CurrentLocationID, Spell: spell.ID, Choice: heldAsked(spell, s.Choice), Slot: slot, Who: v.ids("who"),
			What: v.one("what"), Possible: v.one("possible") == yes, Why: v.one("why"), Does: v.one("does"), Harm: strings.TrimPrefix(v.one("harm"), phantasmSafe)}, nil
	})
	settled := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		ruling, err := settled(v)
		if err != nil {
			return nil, err
		}
		ruling.Text = "The GM ruled that " + spell.Label + " can do this: “" + v.one("what") + "”."
		ruling.Text += map[string]string{
			srd521.PhantasmStands: " It hurts the creature until the creature moves away from it.",
			srd521.PhantasmHunts:  " It hurts the creature, which can't get away from it.",
		}[v.one("harm")]
		if v.one("possible") == no {
			ruling.Text = "The GM ruled that " + spell.Label + " can't do this: “" + v.one("what") + "”. " + sentence(v.one("why"))
		}
		return ruling, nil
	}
	// A no is an answer, and the player can ask again with something else.
	form.Needed = now == nil || !now.Possible
	return form, nil
}

// prepareHeld checks what a casting of a held spell needs beyond its targets. It
// returns why it can't be cast, or "".
func prepareHeld(pc domain.PlayerCharacter, plan *CohortPlan, slot int, fight bool) string {
	spell, choice := plan.Spell, plan.Choice
	if !fight && srd521.Suggested(choice) {
		return "That suggestion is for a fight. Outside one, suggest something in your own words."
	}
	if !srd521.HeldAsks(spell.ID, choice) {
		return ""
	}
	if plan.Held = readHeldRuling(pc.Stats, pc.CurrentLocationID, spell, choice, slot); plan.Held == nil {
		if spell.ID == srd521.ModifyMemorySpell {
			return "Say whose memory you modify and how, and ask the storyteller whether it can take root."
		}
		if spell.ID == srd521.ImprisonmentSpell {
			return "Say whom you imprison and what ends the spell, and ask the storyteller whether that can happen."
		}
		if spell.ID == srd521.PhantasmalForceSpell {
			return "Say whom you deceive and what it perceives, and ask the storyteller whether that can be."
		}
		return "Say what you suggest and to whom, and ask the storyteller whether it can work."
	}
	if !plan.Held.Possible {
		return "The storyteller says that can't be done: " + sentence(plan.Held.Why)
	}
	return ""
}

// said says what the player decided, for the preview, or is "".
func (r *heldRuling) said() string {
	switch {
	case r == nil:
		return ""
	case r.Spell == srd521.ModifyMemorySpell:
		return "The memory: “" + r.What + "”."
	case r.Spell == srd521.ImprisonmentSpell:
		return "What ends it: “" + r.What + "”."
	case r.Spell == srd521.PhantasmalForceSpell:
		return "What it perceives: “" + r.What + "”." + map[string]string{
			srd521.PhantasmStands: " It deals 2d8 Psychic damage now and as each of your turns starts, until the creature moves away from it.",
			srd521.PhantasmHunts:  " It deals 2d8 Psychic damage now and as each of your turns starts.",
		}[r.Harm]
	}
	return "You suggest: “" + r.What + "”."
}

// boundLines tell the storyteller about the creatures here that the character's
// magic changed: a Geas, a charm that is over, a modified memory and a Befuddlement.
func boundLines(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int) ([]string, error) {
	rows, err := database.Query(ctx, `SELECT n.id,n.name,n.properties FROM npcs n JOIN player_characters p ON p.current_location_id=n.location_id AND p.campaign_id=n.campaign_id WHERE p.id=$1 AND p.campaign_id=$2 AND n.alive AND n.properties ?| $3 ORDER BY n.name,n.id`, actor, campaign, []string{srd521.GeasKey, srd521.CharmAwareKey, srd521.MemoryKey, BefuddlementKey})
	if err != nil {
		return nil, fmt.Errorf("read who the character's magic changed: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id uuid.UUID
		var name string
		var properties []byte
		if err := rows.Scan(&id, &name, &properties); err != nil {
			return nil, err
		}
		if g, ok := srd521.LiveGeas(properties, now); ok && g.CasterID == actor.String() {
			line := "has put a Geas on " + name
			if left := srd521.GeasLeft(g, now); left != "" {
				line += ", which lasts " + left + " more"
			}
			out = append(out, line+": “"+g.Command+"”. "+name+" is Charmed by the character and has to carry it out")
		}
		if aware, ok := srd521.DecodeCharmAwareness(properties, now); ok && aware.CasterID == actor.String() {
			spell, _ := srd521.CohortSpellByID(aware.Spell)
			out = append(out, "once charmed "+name+" with "+spell.Label+". "+name+" knows it and reacts as such a person would")
		}
		for _, m := range srd521.AlteredMemories(properties) {
			if m.CasterID == actor.String() {
				out = append(out, "has modified a memory of "+name+", who "+m.Line())
			}
		}
		if line := befuddledLine(properties, id, actor, name, now); line != "" {
			out = append(out, line)
		}
	}
	return out, rows.Err()
}

// InFight reports a cast that the encounter keeps on a creature.
func InFight(encounter *combat.Encounter, cast uuid.UUID) bool {
	return encounter != nil && encounter.Status == "active" && (slices.ContainsFunc(encounter.Afflictions, func(a combat.Affliction) bool { return a.OfCast(cast.String()) }) ||
		slices.ContainsFunc(encounter.TurnEffects, func(t combat.TurnEffect) bool { return t.ID == cast.String() }))
}

// releaseHeld lets one creature go from a spell that holds several, or that goes on
// without it, when which names only that one. It reports whether it did.
func (m *StoryMagic) releaseHeld(which string) *HeldOne {
	if which == "" || len(m.Held) < 2 && !srd521.HoldsInZone(m.Spell) {
		return nil
	}
	for i, one := range m.Held {
		if strings.EqualFold(one.Name, which) {
			m.Held = slices.Delete(slices.Clone(m.Held), i, i+1)
			return &one
		}
	}
	return nil
}

// prepareStandDown previews ending a fight in which nobody left standing fights.
func prepareStandDown(intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	if intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		p.Available, p.Reason = false, "Choose a supported encounter action."
		return
	}
	if !encounter.AtPeace() {
		p.Available, p.Reason = false, "Somebody still fights you. You can end the fight once everyone left standing is held by a charm or a suggestion of yours, sleeps under your Sleep, or is an object."
		return
	}
	p.Modifier, p.Targets, p.Costs = nil, []ActionTarget{}, []ActionCost{}
	p.Options = []string{"End the fight. It takes no action. Whoever you charmed stays charmed, whoever you put to sleep stays asleep, and whoever you made an object stays one, for as long as the spell lasts."}
}
