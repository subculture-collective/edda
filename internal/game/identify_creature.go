package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// placeSpells are cast on the caster by their printed range and change a place instead.
// Dream says itself whom it holds.
var placeSpells = []string{srd521.TinyHutSpell, srd521.ControlWeatherSpell, srd521.DreamSpell}

// spentSpells are over as soon as they are cast: what Edda keeps of one is what it left
// behind, and no ongoing spell.
var spentSpells = []string{srd521.AwakenSpell, srd521.CloneSpell, srd521.PlanarAllySpell, srd521.PowerWordStunSpell, srd521.IceStormSpell}

// spellSpan is when a spell that Edda keeps on a character began and when it ends.
type spellSpan struct {
	Target uuid.UUID `json:"target_id"`
	From   int       `json:"started_at"`
	Until  int       `json:"expires_at"`
}

func (s *spellSpan) live(now int) bool { return s != nil && s.From <= now && now < s.Until }

// spellsKept are the spells in a character's stats, or in a creature's properties, that
// have a record of their own.
type spellsKept struct {
	Build struct {
		Casting struct {
			Concentration *srd521.Concentration `json:"concentration"`
			Cohort        struct {
				Bond  *spellSpan          `json:"warding_bond"`
				Flame *srd521.FlameEffect `json:"flame"`
			} `json:"spell_cohort"`
		} `json:"casting"`
	} `json:"srd521"`
	Aid       *spellSpan                  `json:"srd521_aid"`
	DeathWard *spellSpan                  `json:"srd521_death_ward"`
	Freedom   *spellSpan                  `json:"srd521_freedom_of_movement"`
	Melded    *spellSpan                  `json:"srd521_melded"`
	Glib      *srd521.GlibnessState       `json:"srd521_glibness"`
	Disguise  *srd521.DisguiseMark        `json:"srd521_disguise_mark"`
	Seeming   []srd521.SeemingMark        `json:"srd521_seeming_marks"`
	Regrowth  *srd521.RegenerateRecord    `json:"srd521_regenerate"`
	Auras     map[string]srd521.MagicAura `json:"srd521_magic_aura"`
	Geas      *srd521.GeasEffect          `json:"srd521_geas"`
	Summon    *srd521.Summon              `json:"srd521_summon"`
}

// names are the spells among them that work at campaign second now.
func (k spellsKept) names(now int) []string {
	var out []string
	for _, one := range []struct {
		spell string
		live  bool
	}{
		{srd521.AidSpell, k.Aid.live(now)},
		{srd521.DeathWardSpell, k.DeathWard.live(now)},
		{srd521.FreedomOfMovementSpell, k.Freedom.live(now)},
		{srd521.MeldStoneSpell, k.Melded.live(now)},
		{srd521.ProduceFlameSpell, k.Build.Casting.Cohort.Flame.Live(now)},
		{srd521.GlibnessSpell, k.Glib != nil && k.Glib.Live(now)},
		{srd521.DisguiseSelfSpell, k.Disguise != nil && k.Disguise.Live(now)},
		{srd521.SeemingSpell, slices.ContainsFunc(k.Seeming, func(m srd521.SeemingMark) bool { return m.Live(now) })},
		{srd521.RegenerateSpell, k.Regrowth != nil && now < k.Regrowth.EndsAt},
		{srd521.GeasSpell, k.Geas != nil && k.Geas.Live(now)},
	} {
		if one.live {
			out = append(out, one.spell)
		}
	}
	for _, a := range k.Auras {
		if a.Live(now) {
			out = append(out, srd521.MagicAuraSpell)
		}
	}
	return out
}

// spellsOn names the ongoing spells that affect each character and creature of the
// campaign at campaign second now, outside a fight. Whoever nothing affects isn't in it.
func spellsOn(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, now int) (map[uuid.UUID][]string, error) {
	out := map[uuid.UUID][]string{}
	add := func(id uuid.UUID, spell string) {
		if label := srd521.ConcentrationLabel(spell); id != uuid.Nil && !slices.Contains(out[id], label) {
			out[id] = append(out[id], label)
		}
	}
	casters, err := magicCasters(ctx, database, campaign, false)
	if err != nil {
		return nil, err
	}
	// live are the spells by the casting that made them, for the creatures a spell brought.
	live := map[string]string{}
	aura := false
	for _, c := range casters {
		var kept spellsKept
		if err := json.Unmarshal(c.stats, &kept); err != nil {
			return nil, fmt.Errorf("read the spells on %s: %w", c.id, err)
		}
		for _, spell := range kept.names(now) {
			add(c.id, spell)
		}
		if kept.Build.Casting.Cohort.Bond.live(now) {
			add(kept.Build.Casting.Cohort.Bond.Target, srd521.WardingBondSpell)
		}
		if held := kept.Build.Casting.Concentration; held != nil && held.StartedAt <= now && now < held.ExpiresAt {
			live[held.ID] = held.Spell
			aura = aura || held.Spell == srd521.AuraOfLifeSpell
			on := held.RecipientIDs
			if held.RecipientID != "" {
				on = append(slices.Clone(on), held.RecipientID)
			}
			for _, id := range on {
				if id, err := uuid.Parse(id); err == nil {
					add(id, held.Spell)
				}
			}
			spell, _ := srd521.CohortSpellByID(held.Spell)
			if len(on) == 0 && (spell.RangeFeet == 0 && !slices.Contains(placeSpells, spell.ID) || spell.ID == srd521.ShieldOfFaithSpell) {
				add(c.id, held.Spell)
			}
		}
		effects, err := srd521.DecodeRangerEffects(c.stats)
		if err != nil {
			return nil, err
		}
		for _, e := range effects {
			if e.StartedAt <= now && now < e.ExpiresAt {
				add(c.id, e.Spell)
			}
		}
		for _, m := range StoryMagicOn(c.stats, c.location, now) {
			if slices.Contains(spentSpells, m.Spell) || srd521.IsAfterEffect(m.Spell) {
				continue
			}
			live[m.Cast.String()] = m.Spell
			for _, id := range m.affects(c.id) {
				add(id, m.Spell)
			}
		}
	}
	shapes, err := ReadShifted(ctx, database, campaign)
	if err != nil {
		return nil, err
	}
	for _, s := range shapes {
		if s.Shape.Spell != "" && (now < s.Shape.Until || s.Shape.Lasting(now)) {
			add(s.ID, s.Shape.Spell)
		}
	}
	walkers, err := windWalkers(ctx, database, campaign, now)
	if err != nil {
		return nil, err
	}
	for _, w := range walkers {
		add(w.ID, srd521.WindWalkSpell)
	}
	if aura {
		for _, c := range casters {
			in, err := ReadAuraOfLife(ctx, database, campaign, c.id, now, true)
			if err != nil {
				return nil, err
			}
			if in != nil {
				add(c.id, srd521.AuraOfLifeSpell)
			}
		}
	}
	rows, err := database.Query(ctx, `SELECT id,properties FROM npcs WHERE campaign_id=$1 AND alive AND properties ?| $2 ORDER BY id`, campaign,
		[]string{srd521.RegenerateKey, srd521.GeasKey, MagicAuraKey, srd521.SummonKey})
	if err != nil {
		return nil, fmt.Errorf("read the spells on the creatures: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var properties []byte
		var kept spellsKept
		if err := rows.Scan(&id, &properties); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(properties, &kept); err != nil {
			return nil, fmt.Errorf("read the spells on %s: %w", id, err)
		}
		for _, spell := range kept.names(now) {
			add(id, spell)
		}
		if kept.Summon != nil && live[kept.Summon.CastID] != "" {
			add(id, live[kept.Summon.CastID])
		}
	}
	for _, on := range out {
		slices.Sort(on)
	}
	return out, rows.Err()
}

// affects are the characters and creatures that a story spell of caster's works on.
func (m StoryMagic) affects(caster uuid.UUID) []uuid.UUID {
	var out []uuid.UUID
	for _, one := range m.Held {
		out = append(out, one.ID)
	}
	for _, one := range slices.Concat(m.Ethereal, m.Wind) {
		if one.Caster {
			out = append(out, caster)
		} else {
			out = append(out, one.ID)
		}
	}
	switch {
	case m.Lift != nil && m.Lift.Self:
		out = append(out, caster)
	case m.Lift != nil:
		out = append(out, m.Lift.On)
	case m.Servant != nil:
		out = append(out, m.Servant.ID)
	case m.Dream != nil:
		out = append(out, m.Dream.Dreamer, m.Dream.Messenger)
	case len(out) == 0 && m.Contract().RangeFeet == 0 && !slices.Contains(placeSpells, m.Spell):
		out = append(out, caster)
	}
	return out
}

// identifiable are the creatures that Identify can be cast on: the caster and whoever is
// willing beside it. Nondetection keeps a creature from being the target of a Divination
// spell, and under Mind Blank no spell gathers information about it.
func identifiable(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, now int, lock bool) ([]CohortTarget, error) {
	needs := cohortNeeds{rangeFeet: 5, willing: true}
	characters, err := readCohortCharacters(ctx, database, campaign, pc, needs, lock)
	if err != nil {
		return nil, err
	}
	characters = append([]CohortTarget{{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}}, living(characters)...)
	out := slices.DeleteFunc(characters, func(t CohortTarget) bool {
		effects, err := srd521.DecodeRangerEffects(t.Raw)
		return err != nil || slices.ContainsFunc(effects, func(e srd521.RangerEffect) bool {
			return (e.Spell == srd521.NondetectionSpell || e.Spell == srd521.MindBlankSpell) && e.StartedAt <= now && now < e.ExpiresAt
		})
	})
	creatures, err := readCohortCreatures(ctx, database, campaign, pc, needs, lock)
	if err != nil || len(creatures) == 0 {
		return out, err
	}
	ids := make([]uuid.UUID, len(creatures))
	for i, t := range creatures {
		ids[i] = t.ID
	}
	rows, err := database.Query(ctx, `SELECT id FROM npcs WHERE campaign_id=$1 AND id=ANY($2) AND properties ? 'srd521_object'`, campaign.ID, ids)
	if err != nil {
		return nil, fmt.Errorf("read the objects here: %w", err)
	}
	objects, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("read the objects here: %w", err)
	}
	return append(out, slices.DeleteFunc(creatures, func(t CohortTarget) bool { return slices.Contains(objects, t.ID) })...), nil
}

// creatureFinding is what Identify learns of a creature: only the ongoing spells on it.
func creatureFinding(t CohortTarget, on map[uuid.UUID][]string) IdentifyFinding {
	return IdentifyFinding{Item: t.ID, Info: srd521.IdentifiedObject{Name: t.Name, Creature: true, Properties: []string{}, Ongoing: append([]string{}, on[t.ID]...)}}
}

// Identified is what a finished Identify learns of its target at campaign second now, or
// nil when there is nothing to learn it from any more.
func (p *CohortPlan) Identified(ctx context.Context, database statedb.DBTX, campaign, caster, target uuid.UUID, now int) (*srd521.IdentifiedObject, error) {
	i := slices.IndexFunc(p.Targets, func(t CohortTarget) bool { return t.ID == target })
	if i < 0 {
		return nil, nil
	}
	if p.Targets[i].Kind != "item" {
		on, err := spellsOn(ctx, database, campaign, now)
		if err != nil {
			return nil, err
		}
		found := creatureFinding(p.Targets[i], on)
		return &found.Info, nil
	}
	found, err := ReadIdentifyFinding(ctx, database, campaign, caster, target, now, true)
	if err != nil || found == nil {
		return nil, err
	}
	return &found.Info, nil
}
