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
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	// WardDaysKey counts for how many days in a row a caster has warded an area.
	WardDaysKey = "srd521_ward_days"

	wardSpringKey     = "srd521_ward_spring"
	wardSpringProfile = "ward-spring-v1"
	// wardTextMax is the longest text about a ward: where it is, what sets it off
	// and whom it spares.
	wardTextMax = 400
	wardNewArea = "new"
)

// WardRecord is what a live ward keeps besides what every lasting spell does.
type WardRecord struct {
	// Stored is the spell in a spell glyph or a Contingency, StoredChoice its option and
	// StoredSlot the slot it was cast at. StoredWords are what the caster of a glyph said
	// for the spell, and StoredModifier was their spellcasting ability modifier.
	Stored         string `json:"stored,omitempty"`
	StoredChoice   string `json:"stored_choice,omitempty"`
	StoredSlot     int    `json:"stored_slot,omitempty"`
	StoredWords    string `json:"stored_words,omitempty"`
	StoredModifier int    `json:"stored_modifier,omitempty"`
	// Statuette is the component that a Contingency's caster has to keep on them. It is
	// not set for one cast from a scroll, which needs none.
	Statuette uuid.UUID `json:"statuette_id,omitzero"`
	// Secures are the ways Private Sanctum secures its area.
	Secures []string `json:"secures,omitempty"`
	// Area names the area of a ward that can be renewed, and Days on how many days
	// in a row it was.
	Area uuid.UUID `json:"area_id,omitzero"`
	Days int       `json:"days,omitempty"`
	// Sprung is the second something set a glyph or a symbol off, or 0.
	Sprung int `json:"sprung,omitempty"`
	// Gone are the effects of Guards and Wards that something has ended.
	Gone []string `json:"gone,omitempty"`
	// Safe are the creatures that Antipathy/Sympathy can't affect again yet.
	Safe []WardSafe `json:"safe,omitempty"`
	// Saw names the creatures that saw through a projected image.
	Saw []string `json:"saw,omitempty"`
	// Ground is what the caster of a Forbiddance or a Hallow decided about it.
	Ground *srd521.HolyGround `json:"ground,omitempty"`
}

// WardSafe is a creature that a ward can't affect before campaign second Until.
type WardSafe struct {
	ID    uuid.UUID `json:"id"`
	Until int       `json:"until"`
}

// Strike is what the ward, or part of it, does to a creature that sets it off now.
func (m StoryMagic) Strike(part string) (srd521.WardStrike, bool) {
	if m.Ward == nil || slices.Contains(m.Ward.Gone, part) {
		return srd521.WardStrike{}, false
	}
	return m.Contract().Strike(m.Choice, m.Slot, m.Ward.heldSpell(), part)
}

// StrikeOf is what holds one creature that the ward has in its grip: the strike that
// caught it, or what that one becomes once its saves have failed.
func (m StoryMagic) StrikeOf(one HeldOne) (srd521.WardStrike, bool) {
	strike, ok := m.Strike(one.Part)
	if ok && one.Deep && strike.Then != nil {
		return *strike.Then, true
	}
	return strike, ok && !one.Deep
}

// Springs are the effects of the ward that a creature can set off now.
func (m StoryMagic) Springs(now int) []string {
	if m.Ward == nil || !m.Waits(now) {
		return nil
	}
	return slices.DeleteFunc(m.Contract().Sets(m.Choice), func(part string) bool { return slices.Contains(m.Ward.Gone, part) })
}

// FightSprings are the effects of the ward that the player sets off in a fight.
func (m StoryMagic) FightSprings(now int) []string {
	return slices.DeleteFunc(m.Springs(now), func(part string) bool {
		strike, _ := m.Strike(part)
		return strike.Told
	})
}

// Waits reports a ward that a creature can still set off: nothing has yet, or it
// goes on working.
func (m StoryMagic) Waits(now int) bool {
	return m.Ward.Sprung == 0 || now < m.Ward.Sprung+m.Contract().WardWorksOn(m.Ward.Stored)
}

// permanent reports a renewed ward that lasts until something dispels it, and a
// Wall of Stone that stands for good.
func (m StoryMagic) permanent() bool {
	return m.Contract().Permanent(m.Slot) || m.Wall != nil && m.Wall.Stays || m.Until == 0 && m.renewed().Permanent()
}

// renewed counts the days in a row on which its caster has renewed the spell.
func (m StoryMagic) renewed() srd521.WardDays {
	days := srd521.WardDays{Spell: m.Spell}
	switch {
	case m.Ward != nil:
		days.Days = m.Ward.Days
	case m.Told != nil:
		days.Days = m.Told.Days
	}
	return days
}

// HoldsUntil is the campaign second at which a hold that strike takes now ends, or
// 0 when it lasts as long as a ward that ends only when something dispels it.
func (m StoryMagic) HoldsUntil(strike srd521.WardStrike, now int) int {
	switch {
	case strike.Seconds == 0:
		return m.Until
	case m.Until == 0:
		return now + strike.Seconds
	}
	return min(m.Until, now+strike.Seconds)
}

// settledWard drops what is over of a ward at now. It reports whether anything of
// it is left.
func (m *StoryMagic) settledWard(now int) bool {
	m.Held = slices.DeleteFunc(slices.Clone(m.Held), func(one HeldOne) bool { return one.Until > 0 && now >= one.Until })
	return len(m.Held) > 0 || m.Waits(now)
}

// Over reports a ward of which nothing is left at now.
func (m StoryMagic) Over(now int) bool { return !m.settledWard(now) }

// Spring records what setting off the ward at now did: whom it holds now, who is
// safe from it for a while, and who is free of it.
func (m *StoryMagic) Spring(now int, held []HeldOne, safe []WardSafe, free func(HeldOne) bool) {
	ward := *m.Ward
	if ward.Sprung == 0 && m.Contract().Dispelled {
		ward.Sprung = now
	}
	ward.Safe = append(slices.DeleteFunc(slices.Clone(ward.Safe), func(s WardSafe) bool { return now >= s.Until }), safe...)
	m.Ward = &ward
	m.Held = append(slices.DeleteFunc(slices.Clone(m.Held), free), held...)
}

// wardNotes say for the player where a ward stands.
func (m StoryMagic) wardNotes(now int) []string {
	if m.Ward == nil {
		return nil
	}
	notes := []string{}
	if m.permanent() {
		notes = append(notes, "until dispelled")
	}
	if m.Ward.Stored != "" {
		notes = append(notes, "holds "+m.Ward.heldSpell().Name())
	}
	if note := m.groundNote(); note != "" {
		notes = append(notes, note)
	}
	if m.Ward.Sprung > 0 {
		note := "went off"
		if left := m.Ward.Sprung + m.Contract().WardWorksOn(m.Ward.Stored) - now; left > 0 {
			note = "went off, and works for " + srd521.TimeLeft(left) + " more"
		}
		notes = append(notes, note)
	}
	if len(m.Ward.Gone) > 0 {
		notes = append(notes, "without the "+joinNames(m.Ward.Gone))
	}
	return notes
}

// wardLine tells the storyteller how to play a ward, or is "".
func (m StoryMagic) wardLine(now int) string {
	if m.Ward == nil {
		return ""
	}
	parts, directed := m.Springs(now), m.directedLine()
	spent, out := m.Ward.Sprung > 0 && len(parts) == 0, ""
	if m.Ward.Stored != "" {
		holds := "holds"
		if spent {
			holds = "held"
		}
		out += fmt.Sprintf(" It %s %s, cast with a level %d slot.", holds, m.Ward.heldSpell().Name(), m.Ward.StoredSlot)
	}
	if spent {
		out += " It has gone off, and nothing sets it off again."
	}
	out += m.secured()
	if len(m.Ward.Gone) > 0 {
		out += " Of its effects, something has ended the " + joinNames(m.Ward.Gone) + "."
	}
	if m.Ward.Days > 1 && !m.permanent() {
		out += fmt.Sprintf(" The character has renewed it for %d days in a row.", m.Ward.Days)
	}
	if m.permanent() {
		out += " It lasts until something dispels it."
	}
	for _, one := range m.Held {
		strike, ok := m.StrikeOf(one)
		if !ok {
			continue
		}
		out += " " + one.Name + " is " + strike.Grip() + " by it"
		if one.Until > now {
			out += " for " + srd521.TimeLeft(one.Until-now) + " more"
		}
		out += ". " + strike.Does
		out = strings.TrimSuffix(out, " ")
	}
	switch {
	case m.Spell == srd521.ContingencySpell && m.Ward.heldSpell().OnlyInFights():
		out += " That spell works only in a fight. When what sets it off happens in one, the player says so on their turn."
	case m.Spell == srd521.ContingencySpell:
		out += " The moment that happens, and whether or not the player wants it, call " + domain.SpringWardTool + " with character true and no creatures. Edda puts the spell into effect."
	case directed != "":
		out += directed
	case m.ground() != nil:
		out += m.groundLine()
	case len(parts) == 0:
	case m.Ward.Sprung > 0:
		out += fmt.Sprintf(" Something has set it off, and it works for %s more. Call %s for each creature that comes into it or ends its turn there.", srd521.TimeLeft(m.Ward.Sprung+m.Contract().WardWorksOn(m.Ward.Stored)-now), domain.SpringWardTool)
	default:
		out += " Call " + domain.SpringWardTool + " when a creature sets it off, and say then what Edda rolls."
	}
	if m.DC > 0 && m.Contract().Dispelled && m.ground() == nil && !spent {
		out += fmt.Sprintf(" The DC to notice it is %d.", m.DC)
	}
	return out
}

// secured says how a Private Sanctum secures its area, each way with a space
// before it.
func (m StoryMagic) secured() string {
	out := ""
	for _, p := range srd521.SanctumProperties() {
		if slices.Contains(m.Ward.Secures, p.ID) {
			out += " " + p.Label + "."
		}
	}
	return out
}

// freed lets a creature go from a ward. It returns what the ward did to it.
func (m *StoryMagic) freed(id uuid.UUID, part string) []HeldOne {
	gone := []HeldOne{}
	m.Held = slices.DeleteFunc(slices.Clone(m.Held), func(one HeldOne) bool {
		if one.ID != id || part != "" && one.Part != part {
			return false
		}
		gone = append(gone, one)
		return true
	})
	return gone
}

// EndWardHolds takes away the conditions that a ward gave the characters in held.
// What a ward does to other creatures is only in its record.
func EndWardHolds(ctx context.Context, database statedb.DBTX, campaign, cast uuid.UUID, held []HeldOne) error {
	for _, one := range held {
		if !one.Character {
			continue
		}
		if err := endInstance(ctx, database, campaign, one.ID, srd521.WardInstanceID(cast, one.Part)); err != nil {
			return err
		}
	}
	return nil
}

// EndHolds takes away the conditions that a lasting spell gave the characters in held.
func EndHolds(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, m StoryMagic, held []HeldOne) error {
	if m.Ward != nil {
		return EndWardHolds(ctx, database, campaign, m.Cast, held)
	}
	instance, ok := srd521.HeldInstance(m.Spell, m.Choice, m.Cast.String(), "")
	for _, one := range held {
		if !ok || !one.Character {
			continue
		}
		if err := endInstance(ctx, database, campaign, one.ID, instance.ID); err != nil {
			return err
		}
	}
	return nil
}

// EndLooseHolds frees the characters outside a fight whom the area of a Web, an Entangle
// or a Black Tentacles still holds although nobody concentrates on that casting any more.
func EndLooseHolds(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) error {
	if _, err := database.Exec(ctx, `UPDATE player_characters p SET stats=jsonb_set(p.stats,'{srd521_conditions,instances}',(
		SELECT COALESCE(jsonb_agg(i.value ORDER BY i.n),'[]'::jsonb) FROM jsonb_array_elements(p.stats#>'{srd521_conditions,instances}') WITH ORDINALITY i(value,n)
		WHERE NOT i.value->>'source'=ANY($2) OR EXISTS(SELECT 1 FROM player_characters c WHERE c.campaign_id=$1 AND c.stats#>>'{srd521,casting,concentration,id}'=split_part(i.value->>'id',':',2)))),updated_at=clock_timestamp()
		WHERE p.campaign_id=$1 AND EXISTS(SELECT 1 FROM jsonb_path_query(p.stats,'$.srd521_conditions.instances[*]') i WHERE i->>'source'=ANY($2)
		AND NOT EXISTS(SELECT 1 FROM player_characters c WHERE c.campaign_id=$1 AND c.stats#>>'{srd521,casting,concentration,id}'=split_part(i->>'id',':',2)))`, campaign, srd521.ZoneHoldSources()); err != nil {
		return fmt.Errorf("free the characters an area held: %w", err)
	}
	return nil
}

// endInstance takes one condition away from a character.
func endInstance(ctx context.Context, database statedb.DBTX, campaign, character uuid.UUID, instance string) error {
	if _, err := database.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions,instances}',(SELECT COALESCE(jsonb_agg(i.value ORDER BY i.n),'[]'::jsonb) FROM jsonb_array_elements(stats#>'{srd521_conditions,instances}') WITH ORDINALITY i(value,n) WHERE i.value->>'id'<>$3)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND jsonb_typeof(stats#>'{srd521_conditions,instances}')='array'`, character, campaign, instance); err != nil {
		return fmt.Errorf("end the condition: %w", err)
	}
	return nil
}

// endWardPart ends one effect of Guards and Wards. It reports whether that was the
// last.
func (m *StoryMagic) endWardPart(part string) (held []HeldOne, over bool) {
	ward := *m.Ward
	ward.Gone = append(slices.Clone(ward.Gone), part)
	m.Ward = &ward
	m.Held = slices.DeleteFunc(slices.Clone(m.Held), func(one HeldOne) bool {
		if one.Part == part {
			held = append(held, one)
		}
		return one.Part == part
	})
	return held, len(ward.Gone) >= len(srd521.GuardsParts)
}

// wardPartLeft reports an effect of Guards and Wards that still works.
func (m StoryMagic) wardPartLeft(part string) bool {
	return m.Spell == srd521.GuardsWardsSpell && m.Ward != nil && slices.Contains(srd521.GuardsParts, part) && !slices.Contains(m.Ward.Gone, part)
}

// wardRuling is what a casting of a ward decides besides the player's words.
type wardRuling struct {
	Stored       string    `json:"stored"`
	StoredChoice string    `json:"stored_choice,omitempty"`
	StoredSlot   int       `json:"stored_slot"`
	StoredWords  string    `json:"stored_words,omitempty"`
	Secures      []string  `json:"secures"`
	Area         uuid.UUID `json:"area_id"`
	// Beside is whom a Faithful Hound stands beside, in a fight.
	Beside uuid.UUID `json:"beside_id,omitzero"`
	// Ground is what the caster of a Forbiddance or a Hallow decides about it.
	Ground *srd521.HolyGround `json:"ground,omitempty"`
}

func (w wardRuling) valid(spell srd521.StorySpell, choice string, slot int) bool {
	if spell.ID == srd521.ContingencySpell {
		return w.heldSpell().Valid()
	}
	stores := spell.ID == srd521.GlyphSpell && choice == srd521.StoredGlyph
	if stores && !w.heldSpell().GlyphHolds(slot) {
		return false
	}
	if spell.Ground != (w.Ground != nil) || spell.Ground && w.Ground.Problem(spell.ID, choice) != "" {
		return false
	}
	return stores == (w.Stored != "") && (spell.ID == srd521.PrivateSanctumSpell) == (len(w.Secures) > 0)
}

// WardDaysOn are the areas whose count a casting at now still adds to.
func WardDaysOn(stats []byte, now int) []srd521.WardDays {
	var stored struct {
		Days []srd521.WardDays `json:"srd521_ward_days"`
	}
	_ = json.Unmarshal(stats, &stored)
	return slices.DeleteFunc(stored.Days, func(d srd521.WardDays) bool { return !d.Renews(now) })
}

// wardFields are the questions of a ward's casting beyond the player's words. The
// player answers them.
func (b *sceneBuilder) wardFields(spell srd521.StorySpell, choice string, slot int, now *storyRuling) ([]SceneField, error) {
	fields := []SceneField{}
	switch {
	case spell.ID == srd521.GlyphSpell && choice == srd521.StoredGlyph:
		stored := SceneField{ID: "spell", Player: true, Label: "The prepared spell you store, with the slot you cast it at. It takes that slot besides the glyph's own", Kind: SceneOne}
		sheet, err := srd521.Project(b.pc.Stats, b.pc.Level, b.pc.HP, b.pc.MaxHP, b.pc.Experience)
		if err != nil {
			return nil, err
		}
		words, asks := SceneField{ID: "words", Player: true, Optional: true, Kind: SceneText, Max: wardTextMax}, []string{}
		for _, held := range storable(sheet, slot) {
			stored.Options = append(stored.Options, SceneOption{ID: held.Key(), Label: fmt.Sprintf("%s, with a level %d slot", held.Name(), held.Slot)})
			if spell, _ := srd521.CohortSpellByID(held.ID); srd521.StoredAsks(held.ID) && !slices.Contains(asks, spell.Label) {
				asks = append(asks, spell.Label)
			}
		}
		if now != nil {
			stored.Value = []string{now.Ward.heldSpell().Key()}
			if now.Ward.StoredWords != "" {
				words.Value = []string{now.Ward.StoredWords}
			}
		}
		fields = append(fields, stored)
		if len(asks) > 0 {
			words.Label = "What you say for " + strings.Join(asks, ", ") + ": the message, the command, the suggestion, the phantasm or the kinds of creature. Leave it empty for another spell"
			fields = append(fields, words)
		}
	case spell.ID == srd521.ContingencySpell:
		held, err := b.holdField(now)
		if err != nil {
			return nil, err
		}
		fields = append(fields, held)
	case spell.ID == srd521.PrivateSanctumSpell:
		secures := SceneField{ID: "secures", Player: true, Label: "How the area is secured. Choose as many as you like, and at least one", Kind: SceneMany}
		for _, p := range srd521.SanctumProperties() {
			secures.Options = append(secures.Options, SceneOption{ID: p.ID, Label: p.Label})
		}
		if now != nil {
			secures.Value = slices.Clone(now.Ward.Secures)
		}
		fields = append(fields, secures)
	case spell.ID == srd521.FaithfulHoundSpell && b.fighting():
		fields = append(fields, b.houndField(now))
	case spell.Ground:
		fields = append(fields, groundFields(spell, choice, now)...)
	}
	if !spell.Renews {
		return fields, nil
	}
	area := uuid.Nil
	if now != nil {
		area = now.Ward.Area
	}
	return append(fields, b.renews(spell.ID, "area", "Which area you ward", area)...), nil
}

// renews asks whether the spell renews an earlier casting: on the same area, or on the
// same target. now is the answer so far. There is no question without an earlier casting.
func (b *sceneBuilder) renews(spell, on, label string, now uuid.UUID) []SceneField {
	f := SceneField{ID: "area", Player: true, Label: label, Kind: SceneOne, Value: []string{wardNewArea}, Options: []SceneOption{{ID: wardNewArea, Label: "A new " + on}}}
	for _, d := range WardDaysOn(b.pc.Stats, b.now) {
		if d.Spell == spell && (d.Location == *b.pc.CurrentLocationID || spell == srd521.MagicAuraSpell) {
			f.Options = append(f.Options, SceneOption{ID: d.Area.String(), Label: "The same " + on + " as before", Detail: fmt.Sprintf("%d of %d days in a row: %s", d.Days, d.Needs(), d.What)})
		}
	}
	if len(f.Options) == 1 {
		return nil
	}
	if now != uuid.Nil {
		f.Value = []string{now.String()}
	}
	return []SceneField{f}
}

// storable are the ways to store the caster's prepared spells in a glyph of slot, each at
// its own level and at the glyph's where the caster has slots.
func storable(sheet *srd521.CharacterSheet, slot int) []srd521.HeldSpell {
	if sheet.Spellcasting == nil {
		return nil
	}
	out := []srd521.HeldSpell{}
	for _, s := range sheet.Spellcasting.Spells {
		spell, ok := srd521.CohortSpellByID(s.ID)
		if !ok || !s.Prepared || spell.Level == 0 || spell.Level > slot || !srd521.GlyphStores(s.ID) {
			continue
		}
		choices := srd521.StoredChoices(s.ID)
		if len(choices) == 0 {
			choices = []srd521.SpellChoice{{}}
		}
		for _, level := range slices.Compact([]int{spell.Level, slot}) {
			if srd521.CastSlotsLeft(sheet, level) < 1 {
				continue
			}
			for _, c := range choices {
				out = append(out, srd521.HeldSpell{ID: s.ID, Choice: c.ID, Slot: level})
			}
		}
	}
	return out
}

// wardAnswers reads the player's answers to wardFields.
func wardAnswers(spell srd521.StorySpell, v SceneAnswers) wardRuling {
	ward := wardRuling{Secures: append([]string{}, v["secures"]...)}
	if spell.Ground {
		ward.Ground = groundAnswers(v)
	}
	if held, ok := srd521.HeldSpellNamed(v.one("spell")); ok {
		ward.Stored, ward.StoredChoice, ward.StoredSlot = held.ID, held.Choice, held.Slot
		if spell.ID == srd521.GlyphSpell && srd521.StoredAsks(held.ID) {
			ward.StoredWords = v.one("words")
		}
	}
	// A new area parses as no ID.
	ward.Area, _ = uuid.Parse(v.one("area"))
	ward.Beside, _ = uuid.Parse(v.one("beside"))
	return ward
}

// checkStored checks the player's answer about the spell that a glyph stores.
func checkStored(v SceneAnswers) error {
	held, ok := srd521.HeldSpellNamed(v.one("spell"))
	if !ok || !srd521.StoredAsks(held.ID) || v.one("words") != "" {
		return nil
	}
	return errors.New("Say what the stored " + held.Name() + " says or shows.")
}

// prepareSpellGlyph checks the spell that a glyph stores, which the caster casts along with
// it. It returns why it can't be cast, or "".
func prepareSpellGlyph(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, sheet *srd521.CharacterSheet, slot int, lock bool) (string, error) {
	if plan.Story.Ruling == nil {
		if len(storable(sheet, max(plan.Spell.Level, slot))) == 0 {
			return "A glyph can hold only a spell that you have prepared, with a slot of its own, and that affects a creature or an area. You have none now.", nil
		}
		return "", nil
	}
	held := plan.Story.Ruling.Ward.heldSpell()
	spell, _ := srd521.CohortSpellByID(held.ID)
	if !slices.ContainsFunc(sheet.Spellcasting.Spells, func(s srd521.Spell) bool { return s.ID == held.ID && s.Prepared }) {
		return spell.Label + " is not prepared, so the glyph can't hold it.", nil
	}
	need := 1
	if plan.Item == nil && slot == held.Slot {
		need++
	}
	if srd521.CastSlotsLeft(sheet, held.Slot) < need {
		return fmt.Sprintf("Storing %s takes a level %d slot besides the glyph's own.", spell.Label, held.Slot), nil
	}
	return prepareHeldComponents(ctx, database, campaign, pc, plan, sheet, held, lock)
}

// wardRules say what a casting of a ward decides, for the preview.
func (p *StoryPlan) wardRules() string {
	if p.Ruling == nil || !p.Spell.Ward {
		return ""
	}
	out := ""
	if p.Ruling.Ward.Stored != "" {
		into := "You store %s in it"
		if p.Spell.ID == srd521.ContingencySpell {
			into = "It holds %s, which will take effect on you"
		}
		out += " " + fmt.Sprintf(into+", with a level %d slot.", p.Ruling.Ward.heldSpell().Name(), p.Ruling.Ward.StoredSlot)
	}
	for _, property := range srd521.SanctumProperties() {
		if slices.Contains(p.Ruling.Ward.Secures, property.ID) {
			out += " " + property.Label + "."
		}
	}
	out += groundSays(p.Spell.ID, p.Ruling.Choice, p.Ruling.Ward.Ground)
	if p.Spell.Renews {
		out += fmt.Sprintf(" Cast on the same area every day for %d days, it lasts until dispelled.", srd521.WardDays{Spell: p.Spell.ID}.Needs())
	}
	if p.Spell.ID == srd521.ForbiddanceSpell {
		out += " The casting that does that uses up the ruby dust."
	}
	return out
}

// WardSpring is what sets off a ward in a fight, and whom it takes in.
type WardSpring struct {
	Cast uuid.UUID
	Part string
	What string
	Who  []uuid.UUID
}

// springRuling is the storyteller's answer about a ward that something sets off in
// a fight. It holds for the turn it was given on.
type springRuling struct {
	Profile   string      `json:"profile"`
	Location  uuid.UUID   `json:"location_id"`
	Encounter uuid.UUID   `json:"encounter_id"`
	Round     int         `json:"round"`
	Turn      int         `json:"turn"`
	Cast      uuid.UUID   `json:"cast_id"`
	Part      string      `json:"part"`
	What      string      `json:"what"`
	Possible  bool        `json:"possible"`
	Why       string      `json:"why"`
	Who       []uuid.UUID `json:"who"`
}

// springable are the caster's wards of spell that something can set off where the
// caster is.
func springable(live []StoryMagic, spell string, location *uuid.UUID, now int) []StoryMagic {
	return slices.DeleteFunc(slices.Clone(live), func(m StoryMagic) bool {
		return m.Spell != spell || location == nil || !m.wardedAt(location) || len(m.FightSprings(now)) == 0
	})
}

// readSpring reads the answer about a ward of spell in this turn of the fight, or
// nil.
func readSpring(stats []byte, location *uuid.UUID, encounter *combat.Encounter, wards []StoryMagic, now int) *springRuling {
	var stored map[string]json.RawMessage
	var r springRuling
	if location == nil || encounter == nil || encounter.Status != "active" || json.Unmarshal(stats, &stored) != nil ||
		!exactFields(stored[wardSpringKey], "profile", "location_id", "encounter_id", "round", "turn", "cast_id", "part", "what", "possible", "why", "who") || json.Unmarshal(stored[wardSpringKey], &r) != nil {
		return nil
	}
	i := slices.IndexFunc(wards, func(m StoryMagic) bool { return m.Cast == r.Cast })
	if r.Profile != wardSpringProfile || r.Location != *location || r.Encounter != encounter.ID || r.Round != encounter.Round || r.Turn != encounter.Turn || r.What == "" ||
		i < 0 || !slices.Contains(wards[i].FightSprings(now), r.Part) || r.Possible && len(r.Who) == 0 {
		return nil
	}
	if strike, ok := wards[i].Strike(r.Part); !ok || strike.One && len(r.Who) > 1 {
		return nil
	}
	return &r
}

// spring asks what sets off a ward in a fight, and whom it takes in.
func (b *sceneBuilder) spring(s SceneSubject) (*SceneForm, error) {
	wards := springable(StoryMagicOn(b.pc.Stats, b.pc.CurrentLocationID, b.now), s.Spell, b.pc.CurrentLocationID, b.now)
	if !b.fighting() || len(wards) == 0 {
		return nil, nil
	}
	spell, _ := srd521.StorySpellByID(s.Spell)
	read := func(stats []byte) *springRuling {
		return readSpring(stats, b.pc.CurrentLocationID, b.enc, wards, b.now)
	}
	now := read(b.pc.Stats)
	ward := SceneField{ID: "ward", Player: true, Label: "Which " + spell.Label + " goes off", Kind: SceneOne}
	parts, words := []string{}, springWordsFor(spell)
	form := &SceneForm{Title: words.title}
	for _, m := range wards {
		ward.Options = append(ward.Options, SceneOption{ID: m.Cast.String(), Label: m.label(b.now)})
		form.Help = strings.TrimSpace(form.Help + " You said: “" + m.What + "”.")
		for _, part := range m.FightSprings(b.now) {
			if !slices.Contains(parts, part) {
				parts = append(parts, part)
			}
		}
	}
	form.Help += " " + storyEffect(spell, wards[0].Choice, wards[0].Slot, "your character")
	part := SceneField{ID: "part", Player: true, Label: "Which of its effects", Kind: SceneOne}
	for _, p := range parts {
		part.Options = append(part.Options, SceneOption{ID: p, Label: wardPartNames[p]})
	}
	what := SceneField{ID: "what", Player: true, Label: words.what, Kind: SceneText, Max: storyTextMax}
	possible := SceneField{ID: "possible", about: "what", Label: words.possible, Kind: SceneOne, Options: yesNo()}
	why := SceneField{ID: "why", about: "what", When: &SceneWhen{Field: "possible", Option: no}, Label: "Why it doesn't", Kind: SceneText, Max: storyTextMax}
	who := SceneField{ID: "who", about: "what", When: &SceneWhen{Field: "possible", Option: yes}, Label: "Which creatures it takes in. An effect on one creature takes in the one that set it off", Kind: SceneMany}
	for _, a := range b.enc.Actors {
		if a.HP > 0 || a.Player {
			label := a.Name
			if a.Player {
				label += " (you)"
			}
			who.Options = append(who.Options, SceneOption{ID: a.ID.String(), Label: label})
		}
	}
	if now != nil {
		ward.Value, part.Value, what.Value, possible.Value, who.Value = []string{now.Cast.String()}, []string{now.Part}, []string{now.What}, []string{yesOr(now.Possible)}, idStrings(now.Who)
		if now.Why != "" {
			why.Value = []string{now.Why}
		}
	}
	if len(wards) > 1 {
		form.Fields = append(form.Fields, ward)
	}
	if len(parts) > 1 {
		form.Fields = append(form.Fields, part)
	}
	form.Fields = append(form.Fields, what, possible, why)
	onCaster := spell.ID == srd521.ContingencySpell
	if !onCaster {
		form.Fields = append(form.Fields, who)
	}
	chosen := func(v SceneAnswers) (StoryMagic, string) {
		m, p := wards[0], parts[0]
		if ids := v.ids("ward"); len(ids) > 0 {
			m = wards[slices.IndexFunc(wards, func(w StoryMagic) bool { return w.Cast == ids[0] })]
		}
		if v.one("part") != "" {
			p = v.one("part")
		}
		return m, p
	}
	form.own = func(v SceneAnswers) error {
		if m, p := chosen(v); !slices.Contains(m.FightSprings(b.now), p) {
			return errors.New("That ward has no such effect any more.")
		}
		return nil
	}
	b.settle(form, wardSpringKey, "", func(stats []byte) bool { return read(stats) == nil }, func(v SceneAnswers) (any, error) {
		if err := form.own(v); err != nil {
			return nil, err
		}
		m, p := chosen(v)
		r := springRuling{Profile: wardSpringProfile, Location: *b.pc.CurrentLocationID, Encounter: b.enc.ID, Round: b.enc.Round, Turn: b.enc.Turn, Cast: m.Cast, Part: p,
			What: v.one("what"), Possible: v.one("possible") == yes, Why: v.one("why"), Who: v.ids("who")}
		if onCaster {
			r.Who = []uuid.UUID{b.pc.ID}
		}
		strike, _ := m.Strike(p)
		switch {
		case r.Possible && len(r.Who) == 0:
			return nil, errors.New("Say which creatures it takes in.")
		case r.Possible && strike.One && len(r.Who) > 1:
			return nil, errors.New("It takes in only the one creature that set it off.")
		}
		return r, nil
	})
	settled := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		ruling, err := settled(v)
		if err != nil {
			return nil, err
		}
		ruling.Text = "The GM ruled that this sets off " + spell.Label + ": “" + v.one("what") + "”."
		if !onCaster {
			ruling.Text += " It takes in " + namesOf(who.Options, v.ids("who")) + "."
		}
		if v.one("possible") == no {
			ruling.Text = "The GM ruled that this doesn't set off " + spell.Label + ": “" + v.one("what") + "”. " + sentence(v.one("why"))
		}
		return ruling, nil
	}
	form.Needed = now == nil || !now.Possible
	return form, nil
}

func namesOf(options []SceneOption, ids []uuid.UUID) string {
	names := []string{}
	for _, id := range ids {
		names = append(names, labelOf(options, id))
	}
	return joinNames(names)
}

// prepareSpring prepares setting off a ward in a fight. It returns why that can't
// be done, or "".
func prepareSpring(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, now int) (string, error) {
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	label := plan.Spell.Label
	if encounter == nil || encounter.Status != "active" {
		return "Outside a fight the storyteller says when something sets off your " + label + ".", nil
	}
	wards := springable(plan.Story.Live, plan.Spell.ID, pc.CurrentLocationID, now)
	if len(wards) == 0 {
		return "No " + label + " of yours is here for anything to set off.", nil
	}
	r := readSpring(pc.Stats, pc.CurrentLocationID, encounter, wards, now)
	switch {
	case r == nil:
		return springWordsFor(plan.Story.Spell).ask, nil
	case !r.Possible:
		return "The storyteller says that it doesn't go off: " + sentence(r.Why), nil
	}
	plan.Story.Spring = &WardSpring{Cast: r.Cast, Part: r.Part, What: r.What, Who: r.Who}
	plan.Targets = slices.DeleteFunc(plan.Targets, func(t CohortTarget) bool { return t.ID != r.Cast })
	if plan.Spell.ID == srd521.ContingencySpell {
		held, err := PrepareHeld(ctx, database, campaign, pc, wards[slices.IndexFunc(wards, func(m StoryMagic) bool { return m.Cast == r.Cast })], false)
		if err != nil {
			return "", err
		}
		return held.Blocked, nil
	}
	return "", nil
}

// springRules say what setting off a ward in a fight does, for the preview.
func (p *StoryPlan) springRules() string {
	if p.Spring == nil {
		return "Something sets off your " + p.Spell.Label + ". It takes no action."
	}
	i := slices.IndexFunc(p.Live, func(m StoryMagic) bool { return m.Cast == p.Spring.Cast })
	strike, ok := p.Live[i].Strike(p.Spring.Part)
	if !ok {
		return ""
	}
	if p.Spell.ID == srd521.ContingencySpell {
		held := p.Live[i].Ward.heldSpell()
		return fmt.Sprintf("“%s”. %s, which you cast with a level %d slot, takes effect on you, and Contingency ends. It takes no action.", p.Spring.What, held.Name(), held.Slot)
	}
	out := "“" + p.Spring.What + "”. That " + springWordsFor(p.Spell).sets + " " + strike.Name + "."
	switch {
	case strike.Attack:
		out += " It makes a spell attack against the creature that set it off."
	case strike.Ability != "":
		out += " Each creature it takes in makes a " + capitalized(strike.Ability) + " saving throw."
	}
	return out + " It takes no action."
}

// SecuredAgainst reports a live Private Sanctum at a place, whoever cast it, that
// secures it in one of ways, which are IDs of srd521.SanctumProperties.
func SecuredAgainst(ctx context.Context, database statedb.DBTX, campaign, location uuid.UUID, now int, lock bool, ways ...string) (bool, error) {
	sanctums, err := liveSanctums(ctx, database, campaign, now, lock, ways...)
	return slices.ContainsFunc(sanctums, func(m StoryMagic) bool { return m.Location == location }), err
}

// liveSanctums are the Private Sanctums of the campaign that secure their area in
// one of ways.
func liveSanctums(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, now int, lock bool, ways ...string) ([]StoryMagic, error) {
	return liveWards(ctx, database, campaign, now, lock, func(m StoryMagic) bool {
		return m.Spell == srd521.PrivateSanctumSpell && slices.ContainsFunc(m.Ward.Secures, func(way string) bool { return slices.Contains(ways, way) })
	})
}

// PartID names one effect of a live Guards and Wards as the target of Dispel
// Magic.
func (m StoryMagic) PartID(part string) uuid.UUID { return uuid.NewSHA1(m.Cast, []byte(part)) }

// dispelWard offers what of a ward Dispel Magic can end here: its hold on a
// creature, and the ward itself while it works. Each effect of Guards and Wards is
// a target of its own. name is what the ward is called to the player.
func (p *CohortPlan) dispelWard(m StoryMagic, one OngoingSpell, name string, here bool, now int) {
	// What holds a creature has the level of the spell that the glyph stored.
	grip := one
	grip.Level = cmp.Or(m.Ward.StoredSlot, one.Level)
	for _, held := range m.Held {
		on := p.Ongoing[held.ID]
		if i := slices.IndexFunc(on, func(o OngoingSpell) bool { return o.Cast == one.Cast }); i >= 0 {
			on[i].Level = grip.Level // The fight has the hold already.
		} else {
			p.Ongoing[held.ID] = append(on, grip)
		}
	}
	add := func(id uuid.UUID, name string) {
		p.Targets = append(p.Targets, CohortTarget{ID: id, Kind: MagicEffect, Name: name})
		p.Ongoing[id] = []OngoingSpell{one}
	}
	switch {
	case !here || !m.Waits(now):
	case m.Spell != srd521.GuardsWardsSpell:
		add(m.Cast, name)
	default:
		for _, part := range srd521.GuardsParts {
			if m.wardPartLeft(part) {
				add(m.PartID(part), name+": "+strings.ToLower(wardPartNames[part]))
			}
		}
	}
}

// wardPartNames name the effects of Guards and Wards.
var wardPartNames = map[string]string{srd521.WardCorridors: "The corridors", srd521.WardDoors: "The doors", srd521.WardStairs: "The stairs", srd521.WardOther: "The last effect"}

// endWardSome ends the part of the ward at i that take names: its hold on some
// creatures, or one effect of Guards and Wards. The ward itself ends when nothing
// is left of it.
func endWardSome(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, live []StoryMagic, i int, take func(*StoryMagic) (gone []HeldOne, over bool)) error {
	gone, over := take(&live[i])
	if err := EndWardHolds(ctx, database, campaign, live[i].Cast, gone); err != nil {
		return err
	}
	if over {
		return endStoryMagic(ctx, database, campaign, caster, live, i)
	}
	return SaveStoryMagic(ctx, database, campaign, caster, live)
}

// wardNamed is the effect of Guards and Wards that which names, or "".
func (m StoryMagic) wardNamed(which string) string {
	for _, part := range srd521.GuardsParts {
		if strings.EqualFold(strings.TrimSpace(which), part) && m.wardPartLeft(part) {
			return part
		}
	}
	return ""
}

// SetWard gives a ward that is cast now what its casting decided. A casting on an
// area that the caster has warded before takes the place of the earlier one, and
// adds to the days in a row, which it keeps with the character. It returns the
// caster's other live spells.
func SetWard(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, plan *StoryPlan, cast *StoryMagic, now int) ([]StoryMagic, error) {
	ruling := plan.Ruling.Ward
	cast.Ward = &WardRecord{Stored: ruling.Stored, StoredChoice: ruling.StoredChoice, StoredSlot: ruling.StoredSlot, StoredWords: ruling.StoredWords, Secures: ruling.Secures, Ground: ruling.Ground}
	if plan.Spell.ID == srd521.GlyphSpell && ruling.Stored != "" {
		sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
		if err != nil {
			return nil, err
		}
		cast.Ward.StoredModifier = sheet.Spellcasting.Modifier.Value
	}
	if !plan.Spell.Renews {
		return plan.Live, nil
	}
	area, err := RenewStory(ctx, database, campaign, pc, ruling.Area, cast, now)
	if err != nil {
		return nil, err
	}
	cast.Ward.Area, cast.Ward.Days = area.Area, area.Days
	live := []StoryMagic{}
	for _, m := range plan.Live {
		if m.Ward == nil || m.Spell != cast.Spell || m.Ward.Area != area.Area {
			live = append(live, m)
			continue
		}
		if err := EndWardHolds(ctx, database, campaign, m.Cast, m.Held); err != nil {
			return nil, err
		}
	}
	return live, nil
}

// RenewStory counts the days in a row on which a character has cast a spell on the same
// area or target. again is the earlier one that this casting is on, or none. On the last
// day the casting lasts until dispelled.
func RenewStory(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, again uuid.UUID, cast *StoryMagic, now int) (srd521.WardDays, error) {
	days := WardDaysOn(pc.Stats, now)
	area := srd521.WardDays{Area: cast.Cast, Spell: cast.Spell, Location: cast.Location}
	if i := slices.IndexFunc(days, func(d srd521.WardDays) bool { return d.Area == again && d.Spell == cast.Spell }); i >= 0 {
		area = days[i]
		days = slices.Delete(days, i, i+1)
	}
	area = area.Renewed(now)
	area.What = cast.What
	raw, err := json.Marshal(append(days, area))
	if err != nil {
		return area, err
	}
	if _, err := database.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaign, WardDaysKey, raw); err != nil {
		return area, fmt.Errorf("count the days of the ward: %w", err)
	}
	if area.Permanent() {
		cast.Until = 0
	}
	return area, nil
}

// CastNotes say what a casting of the ward decided, after its rules text.
func (m StoryMagic) CastNotes() string {
	out := ""
	if m.Ward.Stored != "" {
		out += fmt.Sprintf(" It holds %s, cast with a level %d slot.", m.Ward.heldSpell().Name(), m.Ward.StoredSlot)
	}
	out += m.secured() + groundSays(m.Spell, m.Choice, m.ground())
	switch {
	case m.permanent():
		out += fmt.Sprintf(" You have cast it here for %d days in a row, so it lasts until dispelled.", m.Ward.Days)
	case m.Ward.Days > 1:
		out += fmt.Sprintf(" That is day %d in a row of %d.", m.Ward.Days, srd521.WardDays{Spell: m.Spell}.Needs())
	}
	return out
}

// WardCreature is a creature that sets off a ward outside a fight. Block is the
// stat block of one that is no character.
type WardCreature struct {
	ID    uuid.UUID
	Name  string
	Block *srd521.Monster
}

// ReadyWard is a ward that the storyteller sets off, with the creatures in it, or how
// many vehicles the wave of Control Water strikes.
type ReadyWard struct {
	Magic     StoryMagic
	Part      string
	Now       int
	Creatures []WardCreature
	Vehicles  int
}

// ReadyWard finds the ward and the creatures that plan names. The rules that set
// off a ward in a fight are the sheet's.
func (s *StoryService) ReadyWard(ctx context.Context, campaign, actor uuid.UUID, plan tools.WardSpring) (*ReadyWard, error) {
	pc, err := s.storyCharacter(ctx, campaign, actor)
	if err != nil {
		return nil, err
	}
	encounter, err := ReadEncounter(ctx, s.db, campaign)
	if err != nil {
		return nil, fmt.Errorf("read encounter: %w", err)
	}
	if encounter != nil && encounter.Status == "active" {
		return nil, errors.New("a fight is under way, and the player sets off their wards on the character sheet")
	}
	now, err := ReadSpellClock(ctx, s.db, campaign)
	if err != nil {
		return nil, err
	}
	live, _, _, err := readStoryMagic(ctx, s.db, campaign, actor, now, true)
	if err != nil {
		return nil, err
	}
	wards := slices.DeleteFunc(live, func(m StoryMagic) bool { return len(m.Springs(now)) == 0 })
	if len(wards) == 0 {
		return nil, errors.New("the character has no ward or Contingency that something can set off")
	}
	i, err := storyMagicNamed(wards, plan.Spell, plan.Which, "spring_ward can set off")
	if err != nil {
		return nil, err
	}
	ready := &ReadyWard{Magic: wards[i], Now: now}
	parts, label := ready.Magic.Springs(now), ready.Magic.Contract().Label
	named := slices.DeleteFunc(slices.Clone(parts), func(part string) bool { return part == "" })
	switch {
	case slices.Contains(parts, plan.Effect):
		ready.Part = plan.Effect
	case plan.Effect == "" && len(parts) == 1:
		ready.Part = parts[0]
	case len(named) == 0:
		return nil, fmt.Errorf("%s has no separate effects; leave effect out", label)
	case len(named) < len(parts):
		return nil, fmt.Errorf("leave effect out for %s, or make it %s", label, strings.Join(named, ", "))
	default:
		return nil, fmt.Errorf("say in effect which part of %s goes off: %s", label, strings.Join(parts, ", "))
	}
	strike, _ := ready.Magic.Strike(ready.Part)
	switch {
	case strike.Vehicles && (plan.Vehicles == 0 || len(plan.Creatures) > 0 || plan.Character):
		return nil, fmt.Errorf("%s strikes vehicles; say in vehicles how many are in its path, and leave the creatures out", strike.Name)
	case strike.Vehicles:
		ready.Vehicles = plan.Vehicles
		return ready, nil
	case plan.Vehicles > 0:
		return nil, fmt.Errorf("%s does nothing to vehicles; name the creatures", label)
	case strike.Check != "" && plan.Character:
		return nil, fmt.Errorf("the player rolls that check: call %s with DC %d", domain.RequestCheckTool, ready.Magic.DC)
	}
	if ready.Magic.Spell == srd521.ContingencySpell {
		if len(plan.Creatures) > 0 {
			return nil, errors.New("Contingency works only on the character; leave the creatures out")
		}
		ready.Creatures = []WardCreature{{ID: pc.ID, Name: pc.Name}}
		return ready, nil
	}
	// Antipathy/Sympathy can be on a creature that has gone elsewhere, and an image is
	// wherever the character sent it.
	places := []uuid.UUID{ready.Magic.Location}
	switch {
	case ready.Magic.Spell == srd521.AntipathySympathySpell && pc.CurrentLocationID != nil:
		places = append(places, *pc.CurrentLocationID)
	case ready.Magic.Spell == srd521.ProjectImageSpell:
		places = nil
	}
	for _, c := range plan.Creatures {
		creature, err := s.wardCreature(ctx, campaign, places, c)
		if err != nil {
			return nil, err
		}
		ready.Creatures = append(ready.Creatures, creature)
	}
	if plan.Character {
		if pc.CurrentLocationID == nil || !slices.Contains(places, *pc.CurrentLocationID) {
			return nil, fmt.Errorf("the character isn't at %s, where the ward is", ready.Magic.Place)
		}
		ready.Creatures = append(ready.Creatures, WardCreature{ID: pc.ID, Name: pc.Name})
	}
	if strike.One && len(ready.Creatures) > 1 {
		return nil, fmt.Errorf("%s affects only one creature at a time; name the one that set it off", strike.Name)
	}
	return ready, nil
}

// wardCreature reads a creature that a ward takes in, in one of places or anywhere
// when there are none. The owner's own rulings on what it is come before the
// storyteller's stat block.
func (s *StoryService) wardCreature(ctx context.Context, campaign uuid.UUID, places []uuid.UUID, c tools.WardedCreature) (WardCreature, error) {
	out := WardCreature{ID: c.NPCID}
	var alive bool
	var target []byte
	if err := s.db.QueryRow(ctx, `SELECT name,alive AND COALESCE(hp,1)>0,properties->'srd521_target' FROM npcs WHERE id=$1 AND campaign_id=$2 AND ($3::uuid[] IS NULL OR location_id=ANY($3)) FOR UPDATE`, c.NPCID, campaign, places).Scan(&out.Name, &alive, &target); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, fmt.Errorf("no creature with the npc_id %s is there", c.NPCID)
		}
		return out, fmt.Errorf("read the creature: %w", err)
	}
	if !alive {
		return out, fmt.Errorf("%s is dead", out.Name)
	}
	var err error
	if out.Block, err = creatureBlock(ctx, s.db, campaign, c.NPCID, target); err != nil {
		return out, err
	}
	if out.Block == nil {
		_, block, err := statBlockNamed(c.StatBlock)
		if err != nil {
			return out, fmt.Errorf("%s needs a stat_block from the SRD, such as Commoner, Guard or Wolf: %w", out.Name, err)
		}
		out.Block = &block.monster
	}
	return out, nil
}
