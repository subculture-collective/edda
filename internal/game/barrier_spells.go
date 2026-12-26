package game

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// circleReachFeet is how far a creature inside a Magic Circle can be from its caster:
// its middle is within 10 feet of the caster, and it reaches 10 feet from there.
const circleReachFeet = 2 * srd521.BarrierFeet

// BarrierRecord is what a barrier keeps besides the spell.
type BarrierRecord struct {
	// Kinds are the types of creatures that a Magic Circle stops.
	Kinds []string `json:"kinds,omitempty"`
	// Inside are the creatures inside it.
	Inside []WallOne `json:"inside"`
	// Quells name what an Antimagic Field suppressed on its caster as it went up.
	Quells []string `json:"quells,omitempty"`
}

// Has reports a creature inside the barrier.
func (r *BarrierRecord) Has(id uuid.UUID) bool {
	return slices.ContainsFunc(r.Inside, func(one WallOne) bool { return one.ID == id })
}

// names name who is inside, or are "".
func (r *BarrierRecord) names() string { return (&WallRecord{Shut: r.Inside}).shutNames() }

// kinds name the types of creatures that a Magic Circle stops.
func (r *BarrierRecord) kinds() string { return kindNames(r.Kinds) }

// creatureKinds names the creatures of a type.
func creatureKinds(kind string) string {
	if kind == "undead" || kind == "fey" {
		return capitalized(kind)
	}
	if stem, ok := strings.CutSuffix(kind, "y"); ok {
		return capitalized(stem) + "ies"
	}
	return capitalized(kind) + "s"
}

// Pass moves a creature to the other side of the barrier.
func (m *StoryMagic) Pass(one WallOne) {
	record := *m.Barrier
	if record.Has(one.ID) {
		record.Inside = slices.DeleteFunc(slices.Clone(record.Inside), func(w WallOne) bool { return w.ID == one.ID })
	} else {
		record.Inside = append(slices.Clone(record.Inside), one)
	}
	m.Barrier = &record
}

// Stops reports a barrier that a creature of a type can't pass. leaves says that the
// creature is inside it.
func (m StoryMagic) Stops(creatureType string, leaves bool) bool {
	return m.Barrier != nil && srd521.BarrierStops(m.Spell, m.Barrier.Kinds, creatureType) && (m.Spell == srd521.AntilifeShellSpell || leaves == (m.Choice == srd521.CircleKeepsIn))
}

// Barriers are the barriers of live around the caster's location, for a fight there.
// The caller says whom they stop.
func Barriers(live []StoryMagic, location *uuid.UUID) []combat.Barrier {
	var out []combat.Barrier
	for _, m := range live {
		if m.Barrier == nil || location == nil || m.Location != *location && !srd521.BarrierFollows(m.Spell) {
			continue
		}
		b := combat.Barrier{CastID: m.Cast, Spell: m.Spell, Label: m.Contract().Label, Slot: m.Slot, Keeps: m.Choice == srd521.CircleKeepsIn}
		for _, one := range m.Barrier.Inside {
			b.Inside = append(b.Inside, one.ID)
		}
		out = append(out, b)
	}
	return out
}

// barrierNotes say for the player whom a Magic Circle stops and who is inside.
func (m StoryMagic) barrierNotes() []string {
	if m.Barrier == nil || m.Spell != srd521.MagicCircleSpell {
		return nil
	}
	notes := []string{"keeps " + m.Barrier.kinds() + " out"}
	if m.Choice == srd521.CircleKeepsIn {
		notes[0] = "keeps " + m.Barrier.kinds() + " in"
	}
	if names := m.Barrier.names(); names != "" {
		notes = append(notes, "inside: "+names)
	}
	return notes
}

// barrierLine tells the storyteller how to play a barrier, or is "".
func (m StoryMagic) barrierLine() string {
	switch {
	case m.Barrier == nil:
		return ""
	case m.Spell == srd521.AntilifeShellSpell:
		return fmt.Sprintf(" Call %s when that happens.", domain.EndMagicTool)
	case m.Spell == srd521.AntimagicFieldSpell:
		out := " The server refuses the caster's own magic and magic items. Play the field for everybody else within 10 feet of them."
		if len(m.Barrier.Quells) > 0 {
			out += " Suppressed on the caster: " + joinNames(m.Barrier.Quells) + "."
		}
		return out
	case m.Spell != srd521.MagicCircleSpell:
		return ""
	}
	out := " It works on " + m.Barrier.kinds() + "."
	if names := m.Barrier.names(); names != "" {
		out += " Inside it: " + names + "."
	}
	return out + fmt.Sprintf(" Call %s when one of those creatures tries to pass it by teleportation or travel between planes, and when anybody else goes in or out.", domain.HarmWallTool)
}

// barrierRuling is what the player decides of a Magic Circle.
type barrierRuling struct {
	Kinds []string    `json:"kinds"`
	Who   []uuid.UUID `json:"who"`
	Pose  string      `json:"pose"`
}

// stands reports an answer about creatures that are still where they were.
func (r *barrierRuling) stands(location *uuid.UUID, enc *combat.Encounter) bool {
	return r != nil && r.Pose == ScenePose(location, enc) && len(r.Kinds) > 0 && !slices.ContainsFunc(r.Kinds, func(kind string) bool { return !slices.Contains(srd521.CircleTypes(), kind) })
}

// barrierCreatures are the creatures that can be inside a barrier as it is cast.
func barrierCreatures(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, enc *combat.Encounter, spell srd521.StorySpell, lock bool) ([]WallOne, error) {
	spell.RangeFeet = srd521.BarrierFeet
	if spell.ID == srd521.MagicCircleSpell {
		spell.RangeFeet = circleReachFeet
	}
	return wallCreatures(ctx, database, campaign, pc, enc, spell, lock)
}

// barrierFields are the questions of a Magic Circle beyond where it is.
func (b *sceneBuilder) barrierFields(spell srd521.StorySpell, choice string, now *storyRuling) ([]SceneField, error) {
	creatures, err := barrierCreatures(b.ctx, b.db, b.campaign, b.pc, b.enc, spell, b.lock)
	if err != nil {
		return nil, err
	}
	kinds := SceneField{ID: "kinds", Player: true, Label: "The types of creatures it keeps out", Kind: SceneMany}
	if choice == srd521.CircleKeepsIn {
		kinds.Label = "The types of creatures it keeps in"
	}
	for _, kind := range srd521.CircleTypes() {
		kinds.Options = append(kinds.Options, SceneOption{ID: kind, Label: creatureKinds(kind)})
	}
	who := SceneField{ID: "who", Player: true, Label: "Who is inside it", Kind: SceneMany, Optional: true, Value: []string{b.pc.ID.String()}}
	for _, c := range creatures {
		label := c.Name
		if c.ID == b.pc.ID {
			label += " (you)"
		}
		who.Options = append(who.Options, SceneOption{ID: c.ID.String(), Label: label})
	}
	if now != nil {
		kinds.Value, who.Value = now.Barrier.Kinds, idStrings(now.Barrier.Who)
	}
	return []SceneField{kinds, who}, nil
}

// barrierAnswers reads the player's answers to barrierFields.
func (b *sceneBuilder) barrierAnswers(v SceneAnswers) *barrierRuling {
	return &barrierRuling{Kinds: append([]string{}, v["kinds"]...), Who: append([]uuid.UUID{}, v.ids("who")...), Pose: ScenePose(b.pc.CurrentLocationID, b.enc)}
}

// prepareBarrier says who is inside a barrier as it is cast. It returns why it can't
// be, or "".
func prepareBarrier(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, lock bool) (string, error) {
	enc, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	record := &BarrierRecord{}
	creatures, err := barrierCreatures(ctx, database, campaign, pc, enc, plan.Story.Spell, lock)
	if err != nil {
		return "", err
	}
	if plan.Spell.ID == srd521.AntimagicFieldSpell {
		now, err := ReadSpellClock(ctx, database, campaign.ID)
		if err != nil {
			return "", err
		}
		if blocked, err := antimagicBlocked(ctx, database, campaign.ID, pc, now); blocked != "" || err != nil {
			return blocked, err
		}
		if record.Quells, err = quelledBy(pc, enc, now); err != nil {
			return "", err
		}
	}
	if plan.Spell.ID != srd521.MagicCircleSpell {
		// Outside a fight nobody else stands near enough to matter.
		for _, c := range creatures {
			if c.Caster || enc != nil && enc.Status == "active" && enc.Living(c.ID) {
				record.Inside = append(record.Inside, c)
			}
		}
		plan.Story.Barrier = record
		return "", nil
	}
	ruling := plan.Story.Ruling.Barrier
	if !ruling.stands(pc.CurrentLocationID, enc) {
		return "The creatures are no longer where they were. Say again who is inside the circle, and ask the storyteller whether it can be done.", nil
	}
	record.Kinds = ruling.Kinds
	for _, id := range ruling.Who {
		i := slices.IndexFunc(creatures, func(c WallOne) bool { return c.ID == id })
		if i < 0 {
			return "Somebody you named is no longer near the circle. Say again who is inside it, and ask the storyteller whether it can be done.", nil
		}
		record.Inside = append(record.Inside, creatures[i])
	}
	plan.Story.Barrier = record
	return "", nil
}

// barrierRules say whom a casting of a barrier stops and who is inside, for the
// preview.
func (p *StoryPlan) barrierRules() string {
	if p.Barrier == nil {
		return ""
	}
	out := ""
	if len(p.Barrier.Kinds) > 0 {
		out = " It works on " + p.Barrier.kinds() + "."
	}
	if len(p.Barrier.Inside) > 1 || len(p.Barrier.Kinds) > 0 && len(p.Barrier.Inside) > 0 {
		out += " Inside it: " + p.Barrier.names() + "."
	}
	if len(p.Barrier.Quells) > 0 {
		out += " While it lasts, these do nothing for you: " + joinNames(p.Barrier.Quells) + "."
	}
	return out
}

// globeLimits leaves out of a casting whom a Globe of Invulnerability that the caster
// is not inside of keeps it from.
func globeLimits(result *StoredAction, encounter *combat.Encounter, pc domain.PlayerCharacter, slot int) {
	p, plan := result.Preview, result.Cohort
	level := max(plan.Spell.Level, slot, plan.RepeatSlot)
	if srd521.StoryUse(plan.Choice) || !p.Available {
		return
	}
	var kept []string
	stops := func(t CohortTarget) bool {
		globed := encounter.Globed(pc.ID, t.ID, level)
		if globed {
			kept = append(kept, t.Name)
		}
		return globed
	}
	if plan.Area != nil {
		area := *plan.Area
		area.Creatures = slices.DeleteFunc(slices.Clone(area.Creatures), stops)
		plan.Area = &area
		if len(kept) > 0 {
			p.Options = append(p.Options, "The Globe of Invulnerability keeps the area out. It doesn't affect "+joinNames(kept)+".")
		}
	}
	kept = nil
	plan.Targets = slices.DeleteFunc(plan.Targets, stops)
	p.Targets = slices.DeleteFunc(p.Targets, func(t ActionTarget) bool { return encounter.Globed(pc.ID, t.ID, level) })
	if len(kept) > 0 && len(plan.Targets) == 0 {
		p.Available, p.Reason = false, "The Globe of Invulnerability keeps this spell from "+joinNames(kept)+"."
	}
}

// SaveBarrier stores who is inside a character's barrier now.
func SaveBarrier(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, barrier StoryMagic) error {
	h, _, _, err := ReadCasterMagic(ctx, database, campaign, caster)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(h.Magic, func(m StoryMagic) bool { return m.Cast == barrier.Cast })
	if i < 0 {
		return nil
	}
	h.Magic[i].Barrier = barrier.Barrier
	return SaveHeldMagic(ctx, database, campaign, h)
}

// leaveBarriers takes creatures that went elsewhere out of the barriers of h. It
// reports a change.
func leaveBarriers(h *HeldMagic, gone []uuid.UUID) bool {
	changed := false
	for i := range h.Magic {
		m := &h.Magic[i]
		if m.Barrier == nil || srd521.BarrierFollows(m.Spell) {
			continue
		}
		for _, one := range slices.Clone(m.Barrier.Inside) {
			if slices.Contains(gone, one.ID) {
				m.Pass(one)
				changed = true
			}
		}
	}
	return changed
}
