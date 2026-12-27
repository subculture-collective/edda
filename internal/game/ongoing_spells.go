package game

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Every ongoing spell on a character, a creature or an object, with where Edda keeps it.
// Identify names them (identify_creature.go) and Dispel Magic ends them
// (dispel_spells.go).

// placeSpells are cast on the caster by their printed range and change a place instead.
// Dream says itself whom it holds.
var placeSpells = []string{srd521.TinyHutSpell, srd521.ControlWeatherSpell, srd521.DreamSpell}

// spentSpells are over as soon as they are cast: what Edda keeps of one is what it left
// behind, and no ongoing spell.
var spentSpells = []string{srd521.AwakenSpell, srd521.CloneSpell, srd521.PlanarAllySpell, srd521.PowerWordStunSpell, srd521.IceStormSpell}

// SpellKept is where Edda keeps an ongoing spell that is no lasting story spell.
type SpellKept string

const (
	// KeptOnCharacter, KeptOnCreature and KeptOnItem are a record under the Path of the
	// holder's stats or properties.
	KeptOnCharacter SpellKept = "character"
	KeptOnCreature  SpellKept = "creature"
	KeptOnItem      SpellKept = "item"
	// KeptInMind is the Concentration of the caster, and nothing else.
	KeptInMind SpellKept = "concentration"
	// KeptOnTurns is a turn effect of the fight, and KeptOnGround an area of the fight that
	// needs no Concentration.
	KeptOnTurns  SpellKept = "turns"
	KeptOnGround SpellKept = "ground"
)

// OngoingSpell is one ongoing spell, with what Dispel Magic needs to end it. It is
// fingerprinted, never shown.
type OngoingSpell struct {
	Caster uuid.UUID
	Cast   string
	Spell  string
	Level  int
	// Fight says the encounter keeps it as an affliction.
	Fight bool
	// Shape says that it gives the target another shape, and Service that it makes the
	// target serve its caster. A fight changes nothing about either.
	Shape, Service bool
	// Refuses is why this slot can't end it, or "".
	Refuses string
	// Kept is where Edda keeps it, or "" for a lasting story spell. Path is the record of
	// one kept on Holder, its keys joined by commas; List says that the record is a list
	// with an entry for each casting.
	Kept   SpellKept
	Holder uuid.UUID
	Path   string
	List   bool
}

// ongoingLevel is the level a spell was cast at: the slot, or its own level when
// nothing recorded one.
func ongoingLevel(spell string, slot int) int {
	printed, _ := srd521.CohortSpellByID(spell)
	return cmp.Or(slot, printed.Level)
}

// castLevels are the slot levels of castings by the receipts that Edda keeps of them. A
// casting without a slot, or without a receipt, isn't in it.
func castLevels(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, casts []string) (map[string]int, error) {
	ids := []uuid.UUID{}
	for _, cast := range casts {
		if id, err := uuid.Parse(cast); err == nil && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := database.Query(ctx, `SELECT id::text,final_result#>'{AppliedToolCalls,0,Result,receipt,slot_level}' FROM turn_attempts
 WHERE campaign_id=$1 AND id=ANY($2) AND status='completed' AND jsonb_typeof(final_result#>'{AppliedToolCalls,0,Result,receipt,slot_level}')='number'`, campaign, ids)
	if err != nil {
		return nil, fmt.Errorf("read the levels of the spells: %w", err)
	}
	out := map[string]int{}
	var id string
	var level int
	if _, err := pgx.ForEachRow(rows, []any{&id, &level}, func() error {
		if level > 0 && level <= 9 {
			out[id] = level
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("read the levels of the spells: %w", err)
	}
	return out, nil
}

// spellSpan is when a spell that Edda keeps on a character began and when it ends.
type spellSpan struct {
	Cast   string    `json:"cast_id"`
	Caster string    `json:"caster_id"`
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
	Feast     *spellSpan                  `json:"srd521_feast"`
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
	for _, o := range k.ongoing(uuid.Nil, KeptOnCharacter, now) {
		if !slices.Contains(out, o.Spell) {
			out = append(out, o.Spell)
		}
	}
	return out
}

// ongoing are the spells among them that work at campaign second now, kept on holder.
func (k spellsKept) ongoing(holder uuid.UUID, kept SpellKept, now int) []OngoingSpell {
	var out []OngoingSpell
	add := func(live bool, spell, cast, path string, slot int) *OngoingSpell {
		if !live {
			return &OngoingSpell{}
		}
		out = append(out, OngoingSpell{Cast: cast, Spell: spell, Level: slot, Kept: kept, Holder: holder, Path: path})
		return &out[len(out)-1]
	}
	span := func(s *spellSpan, spell, path string) {
		if s.live(now) {
			add(true, spell, s.Cast, path, 0)
		}
	}
	span(k.Aid, srd521.AidSpell, srd521.AidKey)
	span(k.Feast, srd521.HeroesFeastSpell, srd521.FeastKey)
	span(k.DeathWard, srd521.DeathWardSpell, srd521.DeathWardKey)
	span(k.Freedom, srd521.FreedomOfMovementSpell, srd521.FreedomOfMovementKey)
	span(k.Melded, srd521.MeldStoneSpell, srd521.MeldedKey)
	if f := k.Build.Casting.Cohort.Flame; f.Live(now) {
		add(true, srd521.ProduceFlameSpell, f.CastID, "srd521,casting,spell_cohort,flame", 0)
	}
	if g := k.Glib; g != nil && g.Live(now) {
		add(true, srd521.GlibnessSpell, g.CastID.String(), srd521.GlibnessStateKey, 0)
	}
	if d := k.Disguise; d != nil && d.Live(now) {
		add(true, srd521.DisguiseSelfSpell, d.Cast.String(), srd521.DisguiseMarkKey, d.Slot)
	}
	for _, m := range k.Seeming {
		add(m.Live(now), srd521.SeemingSpell, m.Cast.String(), srd521.SeemingMarkKey, m.Slot).List = true
	}
	if r := k.Regrowth; r != nil && now < r.EndsAt {
		add(true, srd521.RegenerateSpell, r.CastID, srd521.RegenerateKey, 0)
	}
	if g := k.Geas; g != nil && g.Live(now) {
		add(true, srd521.GeasSpell, g.CastID, srd521.GeasKey, g.SlotLevel)
	}
	for _, mode := range slices.Sorted(maps.Keys(k.Auras)) {
		a := k.Auras[mode]
		add(a.Live(now), srd521.MagicAuraSpell, a.Cast, MagicAuraKey+","+mode, 0)
	}
	return out
}

// focus is the character's own spell when a Concentration keeps it on nobody else: it is on
// its caster, or at a place. It is "" when it is on somebody.
func (k spellsKept) focus(now int) (held *srd521.Concentration, self bool) {
	held = k.Build.Casting.Concentration
	if held == nil || held.StartedAt > now || now >= held.ExpiresAt || (len(held.RecipientIDs) > 0 || held.RecipientID != "") {
		return nil, false
	}
	spell, _ := srd521.CohortSpellByID(held.Spell)
	return held, spell.RangeFeet == 0 && !slices.Contains(placeSpells, spell.ID) || spell.ID == srd521.ShieldOfFaithSpell
}

// spellsOn names the ongoing spells that affect each character and creature of the
// campaign at campaign second now, outside a fight. Whoever nothing affects isn't in it.
func spellsOn(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, now int) (map[uuid.UUID][]string, error) {
	on, err := ongoingOn(ctx, database, campaign, now)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID][]string{}
	for id, spells := range on {
		for _, o := range spells {
			if label := srd521.ConcentrationLabel(o.Spell); !slices.Contains(out[id], label) {
				out[id] = append(out[id], label)
			}
		}
		slices.Sort(out[id])
	}
	return out, nil
}

// ongoingOn are the ongoing spells that affect each character and creature of the campaign
// at campaign second now, without what a fight keeps. Whoever nothing affects isn't in it.
func ongoingOn(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, now int) (map[uuid.UUID][]OngoingSpell, error) {
	out := map[uuid.UUID][]OngoingSpell{}
	add := func(id uuid.UUID, o OngoingSpell) {
		if id != uuid.Nil && !slices.Contains(out[id], o) {
			out[id] = append(out[id], o)
		}
	}
	casters, err := magicCasters(ctx, database, campaign, false)
	if err != nil {
		return nil, err
	}
	// live are the spells by the casting that made them, for the creatures a spell brought.
	live := map[string]OngoingSpell{}
	aura := false
	for _, c := range casters {
		var kept spellsKept
		if err := json.Unmarshal(c.stats, &kept); err != nil {
			return nil, fmt.Errorf("read the spells on %s: %w", c.id, err)
		}
		for _, o := range kept.ongoing(c.id, KeptOnCharacter, now) {
			add(c.id, o)
		}
		if bond := kept.Build.Casting.Cohort.Bond; bond.live(now) {
			add(bond.Target, OngoingSpell{Caster: c.id, Cast: bond.Cast, Spell: srd521.WardingBondSpell, Kept: KeptOnCharacter, Holder: c.id, Path: "srd521,casting,spell_cohort,warding_bond"})
		}
		if held := kept.Build.Casting.Concentration; held != nil && held.StartedAt <= now && now < held.ExpiresAt {
			one := OngoingSpell{Caster: c.id, Cast: held.ID, Spell: held.Spell, Level: held.CastSlotLevel, Kept: KeptInMind}
			live[held.ID] = one
			aura = aura || held.Spell == srd521.AuraOfLifeSpell
			on := held.RecipientIDs
			if held.RecipientID != "" {
				on = append(slices.Clone(on), held.RecipientID)
			}
			for _, id := range on {
				if id, err := uuid.Parse(id); err == nil {
					add(id, one)
				}
			}
			if _, self := kept.focus(now); self {
				add(c.id, one)
			}
		}
		effects, err := srd521.DecodeRangerEffects(c.stats)
		if err != nil {
			return nil, err
		}
		for _, e := range effects {
			if e.StartedAt <= now && now < e.ExpiresAt {
				add(c.id, OngoingSpell{Cast: e.CastID, Spell: e.Spell, Kept: KeptOnCharacter, Holder: c.id, Path: srd521.RangerEffectsKey, List: true})
			}
		}
		potions, err := srd521.DecodePotionEffects(c.stats)
		if err != nil {
			return nil, err
		}
		for _, e := range potions {
			if e.Stored() && e.StartedAt <= now && now < e.ExpiresAt {
				add(c.id, OngoingSpell{Caster: c.id, Cast: e.ID, Spell: e.Spell, Level: e.Slot, Kept: KeptOnCharacter, Holder: c.id, Path: srd521.PotionsKey, List: true})
			}
		}
		for _, m := range StoryMagicOn(c.stats, c.location, now) {
			if slices.Contains(spentSpells, m.Spell) || srd521.IsAfterEffect(m.Spell) {
				continue
			}
			one := OngoingSpell{Caster: c.id, Cast: m.Cast.String(), Spell: m.Spell, Level: m.Slot}
			live[one.Cast] = one
			for _, id := range m.affects(c.id) {
				add(id, one)
			}
		}
	}
	shapes, err := ReadShifted(ctx, database, campaign)
	if err != nil {
		return nil, err
	}
	for _, s := range shapes {
		if (s.Shape.Spell != "" || s.Shape.Unbound) && (now < s.Shape.Until || s.Shape.Lasting(now)) {
			caster, _ := uuid.Parse(s.Shape.Caster)
			add(s.ID, OngoingSpell{Caster: caster, Cast: s.Shape.Cast, Spell: s.Shape.SpellID(), Level: s.Shape.Level, Shape: true})
		}
	}
	walkers, err := windWalkers(ctx, database, campaign, now)
	if err != nil {
		return nil, err
	}
	for _, w := range walkers {
		caster, _ := uuid.Parse(w.Walk.Caster)
		add(w.ID, OngoingSpell{Caster: caster, Cast: w.Walk.Cast, Spell: srd521.WindWalkSpell, Level: w.Walk.Slot, Shape: true})
	}
	if aura {
		for _, c := range casters {
			in, err := ReadAuraOfLife(ctx, database, campaign, c.id, now, true)
			if err != nil {
				return nil, err
			}
			if in != nil {
				// The aura is around its caster, and Dispel Magic ends it there.
				add(c.id, OngoingSpell{Spell: srd521.AuraOfLifeSpell})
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
		for _, o := range kept.ongoing(id, KeptOnCreature, now) {
			add(id, o)
		}
		if kept.Summon == nil {
			continue
		}
		if o, ok := live[kept.Summon.CastID]; ok {
			add(id, o)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the spells on the creatures: %w", err)
	}
	return out, nil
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
