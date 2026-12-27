package game

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// MagicEffect is the Kind of a lasting spell that Dispel Magic can target where
// it works.
const MagicEffect = "magic-effect"

// undispelled are the lasting spells Dispel Magic can't reach here: those whose
// caster or chest is on another plane, the ones that have happened already, and the ones
// that give a creature another shape, which it targets on the creature. Nothing it does
// touches an Antimagic Field. A wall says so itself.
var undispelled = []string{srd521.EtherealnessSpell, srd521.BlinkSpell, srd521.SecretChestSpell, srd521.AwakenSpell, srd521.CloneSpell, srd521.ShapechangeSpell, srd521.AnimalShapesSpell, srd521.TruePolymorphSpell, srd521.WindWalkSpell, srd521.PowerWordStunSpell, srd521.IceStormSpell, srd521.AntimagicFieldSpell}

// magicCaster is a character of the campaign with the spells it has cast.
type magicCaster struct {
	id       uuid.UUID
	name     string
	stats    json.RawMessage
	location *uuid.UUID
}

// magicCasters reads the campaign's characters, and locks them when lock says so.
func magicCasters(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, lock bool) ([]magicCaster, error) {
	query := `SELECT id,name,stats,current_location_id FROM player_characters WHERE campaign_id=$1 ORDER BY id`
	if lock {
		query += ` FOR UPDATE`
	}
	rows, err := database.Query(ctx, query, campaign)
	if err != nil {
		return nil, fmt.Errorf("read the lasting spells: %w", err)
	}
	defer rows.Close()
	casters := []magicCaster{}
	for rows.Next() {
		var c magicCaster
		if err := rows.Scan(&c.id, &c.name, &c.stats, &c.location); err != nil {
			return nil, err
		}
		casters = append(casters, c)
	}
	return casters, rows.Err()
}

// prepareOngoing finds the spells that Dispel Magic can end on the plan's
// targets, and adds the spells that work here, in a fight or outside one: areas, walls and
// other lasting magic, and the objects with a spell on them.
func prepareOngoing(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, slot, now int, lock bool) error {
	plan.Ongoing = map[uuid.UUID][]OngoingSpell{}
	shapes, err := ReadShifted(ctx, database, campaign.ID)
	if err != nil {
		return err
	}
	for _, s := range shapes {
		if caster, err := uuid.Parse(s.Shape.Caster); err == nil && (s.Shape.Spell != "" || s.Shape.Unbound) {
			plan.Ongoing[s.ID] = append(plan.Ongoing[s.ID], OngoingSpell{Caster: caster, Cast: s.Shape.Cast, Spell: s.Shape.SpellID(), Level: ongoingLevel(s.Shape.SpellID(), s.Shape.Level), Shape: true})
		}
	}
	casters, err := magicCasters(ctx, database, campaign.ID, lock)
	if err != nil {
		return err
	}
	walkers, err := windWalkers(ctx, database, campaign.ID, now)
	if err != nil {
		return err
	}
	for _, w := range walkers {
		if caster, err := uuid.Parse(w.Walk.Caster); err == nil {
			plan.Ongoing[w.ID] = append(plan.Ongoing[w.ID], OngoingSpell{Caster: caster, Cast: w.Walk.Cast, Spell: srd521.WindWalkSpell, Level: ongoingLevel(srd521.WindWalkSpell, w.Walk.Slot), Shape: true})
		}
	}
	for _, c := range casters {
		for _, m := range StoryMagicOn(c.stats, c.location, now) {
			// Nothing is left of Planar Ally's magic to dispel.
			if m.Servant != nil && m.Spell != srd521.PlanarAllySpell {
				plan.Ongoing[m.Servant.ID] = append(plan.Ongoing[m.Servant.ID], OngoingSpell{Caster: c.id, Cast: m.Cast.String(), Spell: m.Spell, Level: ongoingLevel(m.Spell, m.Slot), Service: true})
			}
		}
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return err
	}
	fight := encounter != nil && encounter.Status == "active"
	if fight {
		for _, a := range encounter.Afflictions {
			if spell, ok := srd521.CohortSpellByID(a.Spell); !ok || spell.Level == 0 || a.Persistent || srd521.IsAfterEffect(a.Spell) || a.Source == srd521.IceSource || a.Spell == srd521.PrismaticSpraySpell || a.Spell == srd521.PrismaticWallSpell || a.Spell == srd521.PowerWordStunSpell || a.Spell == srd521.DivineWordSpell || srd521.ZoneSpell(a.Spell) {
				continue
			}
			cast, _, _ := strings.Cut(a.CastID, ":")
			on := plan.Ongoing[a.TargetID]
			if !slices.ContainsFunc(on, func(o OngoingSpell) bool { return o.Cast == cast }) {
				plan.Ongoing[a.TargetID] = append(on, OngoingSpell{Caster: a.CasterID, Cast: cast, Spell: a.Spell, Level: ongoingLevel(a.Spell, a.Slot), Fight: true})
			}
		}
		for _, t := range encounter.TurnEffects {
			if turnSpell(t) {
				plan.ongoing(t.TargetID, OngoingSpell{Caster: t.CasterID, Cast: t.ID, Spell: t.Spell, Kept: KeptOnTurns})
			}
		}
	}
	if err := plan.dispelWhere(ctx, database, campaign.ID, pc, casters, encounter, slot, now, lock); err != nil {
		return err
	}
	on, err := ongoingOn(ctx, database, campaign.ID, now)
	if err != nil {
		return err
	}
	for id, spells := range on {
		for _, o := range spells {
			// Webs hold a creature without being on it: only the area can be dispelled.
			if o.Shape || srd521.HoldsInZone(o.Spell) || slices.Contains(undispelled, o.Spell) || o.Spell == srd521.ImprisonmentSpell || o.Spell == srd521.AuraOfLifeSpell && o.Kept == "" {
				continue
			}
			plan.ongoing(id, o)
		}
	}
	return plan.levelOngoing(ctx, database, campaign.ID)
}

// ongoing adds a spell on one creature, unless it is known by another record already.
func (p *CohortPlan) ongoing(on uuid.UUID, o OngoingSpell) {
	if !slices.ContainsFunc(p.Ongoing[on], func(other OngoingSpell) bool { return other.Cast == o.Cast }) &&
		!slices.ContainsFunc(p.DispelLinks[on], func(l DispelLink) bool { return l.Effect.ID == o.Cast }) {
		p.Ongoing[on] = append(p.Ongoing[on], o)
	}
}

// levelOngoing finds the level of each spell whose record doesn't say it: the receipt of
// its casting does.
func (p *CohortPlan) levelOngoing(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) error {
	casts := []string{}
	for _, on := range p.Ongoing {
		for _, o := range on {
			if o.Level == 0 {
				casts = append(casts, o.Cast)
			}
		}
	}
	levels, err := castLevels(ctx, database, campaign, casts)
	if err != nil {
		return err
	}
	for _, on := range p.Ongoing {
		for i, o := range on {
			on[i].Level = ongoingLevel(o.Spell, cmp.Or(o.Level, levels[o.Cast]))
		}
	}
	return nil
}

// turnSpell reports a turn effect that is an ongoing spell, and not what a spell without a
// duration, a potion or a class feature left behind.
func turnSpell(t combat.TurnEffect) bool {
	spell, ok := srd521.CohortSpellByID(t.Spell)
	return ok && !srd521.ZoneSpell(spell.ID) && !srd521.IsAfterEffect(spell.ID) && spell.ID != srd521.StarryWispSpell && t.Choice != combat.HasteFromPotion &&
		!slices.Contains([]string{combat.TurnEffectLethargy, combat.TurnEffectSmiteProtection, combat.TurnEffectSeared, combat.TurnEffectDaze}, t.Kind)
}

// dispelWhere offers the spells that work where the caster is, each as a target of its own.
func (plan *CohortPlan) dispelWhere(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, casters []magicCaster, encounter *combat.Encounter, slot, now int, lock bool) error {
	if pc.CurrentLocationID == nil {
		return nil
	}
	// effect offers one that has no level yet: levelOngoing finds it.
	effect := func(c magicCaster, name string, o OngoingSpell) {
		id, err := uuid.Parse(o.Cast)
		if err != nil || slices.ContainsFunc(plan.Targets, func(t CohortTarget) bool { return t.ID == id }) {
			return
		}
		if c.id != pc.ID {
			name = c.name + "’s " + name
		}
		plan.Targets = append(plan.Targets, CohortTarget{ID: id, Kind: MagicEffect, Name: name})
		plan.Ongoing[id] = []OngoingSpell{o}
	}
	// held reports a casting that has hold of creatures in the fight: it is on them.
	held := func(cast string) bool {
		return slices.ContainsFunc(slices.Collect(maps.Values(plan.Ongoing)), func(on []OngoingSpell) bool {
			return slices.ContainsFunc(on, func(o OngoingSpell) bool { return o.Cast == cast })
		})
	}
	for _, c := range casters {
		with := c.location != nil && *c.location == *pc.CurrentLocationID
		if err := plan.dispelPlaced(ctx, database, campaign, pc, c, with, held, effect, now); err != nil {
			return err
		}
		for _, m := range StoryMagicOn(c.stats, c.location, now) {
			one := OngoingSpell{Caster: c.id, Cast: m.Cast.String(), Spell: m.Spell, Level: ongoingLevel(m.Spell, m.Slot)}
			name := m.label(now)
			switch {
			case slices.Contains(undispelled, m.Spell) || srd521.IsAfterEffect(m.Spell) || srd521.HoldsInZone(m.Spell) || m.Servant != nil || m.Wall != nil && m.lastingWall():
				continue
			case m.Spell == srd521.ImprisonmentSpell:
				// Only the prison or the statuette will do.
				reach, err := prisonReach(ctx, database, campaign, pc, c.id, with, m, lock)
				if err != nil {
					return err
				}
				if reach == "" {
					continue
				}
				name += " (" + reach + ")"
				if slot < 9 {
					one.Refuses = "Only Dispel Magic cast with a level 9 slot ends Imprisonment."
				}
			case m.Ward != nil:
				if c.id != pc.ID {
					name = c.name + "’s " + name
				}
				plan.dispelWard(m, one, name, m.Location == *pc.CurrentLocationID && m.Spell != srd521.ContingencySpell || with && m.Spell == srd521.ContingencySpell, now)
				continue
			case len(m.Held) > 0:
				for _, held := range m.Held {
					plan.ongoing(held.ID, one)
				}
				continue
			case m.Location != *pc.CurrentLocationID && (!with || !slices.Contains(storyFollows, m.Spell)):
				continue
			}
			if c.id != pc.ID {
				name = c.name + "’s " + name
			}
			plan.Targets = append(plan.Targets, CohortTarget{ID: m.Cast, Kind: MagicEffect, Name: name})
			plan.Ongoing[m.Cast] = []OngoingSpell{one}
		}
	}
	if encounter == nil || encounter.Status != "active" {
		return nil
	}
	for _, z := range encounter.Ground {
		if z.Spell == srd521.GuardianOfFaithSpell {
			continue // It is kept on its caster.
		}
		if i := slices.IndexFunc(casters, func(c magicCaster) bool { return c.id == z.CasterID }); i >= 0 {
			effect(casters[i], srd521.ConcentrationLabel(z.Spell), OngoingSpell{Caster: z.CasterID, Cast: z.CastID, Spell: z.Spell, Level: z.Slot, Kept: KeptOnGround})
		}
	}
	return nil
}

// dispelPlaced offers what one character keeps at the caster's place that is no story spell:
// the spell the character concentrates on when it is on nobody, Daylight, a Guardian of
// Faith, and the objects it carries with a spell on them. with says that it is there.
func (plan *CohortPlan) dispelPlaced(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, c magicCaster, with bool, held func(string) bool, effect func(magicCaster, string, OngoingSpell), now int) error {
	var kept spellsKept
	var stored struct {
		Build struct {
			Casting struct {
				Light  *srd521.LightEffect `json:"light"`
				Cohort struct {
					Daylight *srd521.DaylightEffect `json:"daylight"`
				} `json:"spell_cohort"`
			} `json:"casting"`
		} `json:"srd521"`
	}
	if err := json.Unmarshal(c.stats, &kept); err != nil {
		return fmt.Errorf("read the spells of %s: %w", c.id, err)
	}
	if err := json.Unmarshal(c.stats, &stored); err != nil {
		return fmt.Errorf("read the light of %s: %w", c.id, err)
	}
	here := pc.CurrentLocationID.String()
	if day := stored.Build.Casting.Cohort.Daylight; day.Live(now) && day.LocationID == here {
		effect(c, "Daylight ("+srd521.TimeLeft(day.ExpiresAt-now)+" left)", OngoingSpell{Caster: c.id, Cast: day.CastID, Spell: srd521.DaylightSpell, Kept: KeptOnCharacter, Holder: c.id, Path: "srd521,casting,spell_cohort,daylight"})
	}
	if g := ReadGuardian(c.stats); g.Live(here, now) {
		effect(c, "Guardian of Faith ("+srd521.TimeLeft(g.ExpiresAt-now)+" left)", OngoingSpell{Caster: c.id, Cast: g.CastID, Spell: srd521.GuardianOfFaithSpell, Level: g.Slot, Kept: KeptOnCharacter, Holder: c.id, Path: srd521.GuardianKey})
	}
	if !with {
		return nil
	}
	// The player finds out that a Major Image is one first (dispel_depiction.go).
	focus, self := kept.focus(now)
	// An area that holds creatures is a lasting spell only for whom it holds.
	story := focus != nil && !srd521.HoldsInZone(focus.Spell) && slices.ContainsFunc(StoryMagicOn(c.stats, c.location, now), func(m StoryMagic) bool { return m.Cast.String() == focus.ID })
	if focus != nil && !self && !story && focus.Spell != srd521.MajorImageSpell && !slices.Contains(undispelled, focus.Spell) && (srd521.ZoneSpell(focus.Spell) || !held(focus.ID)) {
		effect(c, srd521.ConcentrationLabel(focus.Spell)+" ("+srd521.TimeLeft(focus.ExpiresAt-now)+" left)", OngoingSpell{Caster: c.id, Cast: focus.ID, Spell: focus.Spell, Level: focus.CastSlotLevel, Kept: KeptInMind})
	}
	items, err := enchantedItems(ctx, database, campaign, c, stored.Build.Casting.Light, now)
	if err != nil {
		return err
	}
	for _, item := range items {
		if c.id != pc.ID {
			item.Target.Name = c.name + "’s " + item.Target.Name
		}
		plan.Targets = append(plan.Targets, item.Target)
		plan.Ongoing[item.Target.ID] = item.On
	}
	return nil
}

// enchantedItem is an object that a character carries with the ongoing spells on it.
type enchantedItem struct {
	Target CohortTarget
	On     []OngoingSpell
}

// enchantedItems are the objects that a character carries with ongoing spells on them at
// campaign second now. light is the character's own Light.
func enchantedItems(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, c magicCaster, light *srd521.LightEffect, now int) ([]enchantedItem, error) {
	lit := ""
	if light.Active(now) {
		lit = light.ItemID
	}
	rows, err := database.Query(ctx, `SELECT id,name,properties FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 AND (properties ?| $3 OR id::text=$4) ORDER BY name,id`,
		campaign, c.id, []string{srd521.ContinualFlameKey, magicWeaponKey, srd521.ShillelaghKey, srd521.MagicMouthItemKey}, lit)
	if err != nil {
		return nil, fmt.Errorf("read the spells on the objects: %w", err)
	}
	defer rows.Close()
	var out []enchantedItem
	for rows.Next() {
		one := enchantedItem{Target: CohortTarget{Kind: "item", Holder: c.id}}
		if err := rows.Scan(&one.Target.ID, &one.Target.Name, &one.Target.Raw); err != nil {
			return nil, err
		}
		var kept struct {
			Flame  *srd521.ContinualFlameEffect `json:"srd521_continual_flame"`
			Weapon *MagicWeaponEffect           `json:"srd521_magic_weapon"`
			Staff  *srd521.ShillelaghEffect     `json:"srd521_shillelagh"`
			Mouths []srd521.MagicMouthMark      `json:"srd521_magic_mouth_messages"`
		}
		if err := json.Unmarshal(one.Target.Raw, &kept); err != nil {
			return nil, fmt.Errorf("read the spells on %s: %w", one.Target.ID, err)
		}
		add := func(spell, cast, path string, list bool) {
			one.On = append(one.On, OngoingSpell{Cast: cast, Spell: spell, Kept: KeptOnItem, Holder: one.Target.ID, Path: path, List: list})
		}
		if kept.Flame != nil {
			add(srd521.ContinualFlameSpell, kept.Flame.CastID, srd521.ContinualFlameKey, false)
		}
		if MagicWeaponBonus(one.Target.Raw, now) > 0 {
			add(srd521.MagicWeaponSpell, kept.Weapon.CastID, magicWeaponKey, false)
		}
		if kept.Staff.Live(now) {
			add(srd521.ShillelaghSpell, kept.Staff.CastID, srd521.ShillelaghKey, false)
		}
		for _, m := range kept.Mouths {
			add(srd521.MagicMouthSpell, m.CastID.String(), srd521.MagicMouthItemKey, true)
		}
		if one.Target.ID.String() == lit {
			one.On = append(one.On, OngoingSpell{Caster: c.id, Cast: light.ID, Spell: srd521.LightSpell, Kept: KeptOnCharacter, Holder: c.id, Path: "srd521,casting,light"})
		}
		if len(one.On) == 0 {
			continue
		}
		names := []string{}
		for _, o := range one.On {
			if label := srd521.ConcentrationLabel(o.Spell); !slices.Contains(names, label) {
				names = append(names, label)
			}
		}
		one.Target.Name += " (" + strings.Join(names, ", ") + ")"
		out = append(out, one)
	}
	return out, rows.Err()
}

// magicWeaponKey holds a Magic Weapon in the properties of its weapon.
const magicWeaponKey = "srd521_magic_weapon"

// prisonReach names what of an Imprisonment is in reach here: the chains where
// they hold their creature, or the statuette its caster still has. It is "" when
// neither is.
func prisonReach(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, caster uuid.UUID, with bool, m StoryMagic, lock bool) (string, error) {
	if m.Choice == srd521.PrisonChains && m.Location == *pc.CurrentLocationID {
		return "the chains", nil
	}
	if !with {
		return "", nil
	}
	statuette, err := readCostlyItem(ctx, database, campaign, caster, srd521.StatuetteID, srd521.StatuetteMinGP, lock)
	if err != nil || !statuette.Worth(srd521.StatuetteMinGP) {
		return "", err
	}
	return "the statuette", nil
}

// dispelRefused is why Dispel Magic can't be cast on target, or "".
func (p *CohortPlan) dispelRefused(target uuid.UUID) string {
	if !DispelLinksSupported(p.DispelLinks[target]) {
		return "Dispel Magic can't end every spell on that target yet."
	}
	for _, o := range p.Ongoing[target] {
		if o.Refuses != "" {
			return o.Refuses
		}
	}
	return ""
}

// DispelStoryMagic ends a character's lasting spell, or only its hold on one
// creature while it holds others. It reports whether the spell was still there.
func DispelStoryMagic(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, o OngoingSpell, target uuid.UUID, now int) (bool, error) {
	live, _, _, err := readStoryMagic(ctx, database, campaign, o.Caster, now, true)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(live, func(m StoryMagic) bool { return m.Cast.String() == o.Cast })
	if i < 0 {
		return false, nil
	}
	if live[i].Ward != nil {
		if held := slices.ContainsFunc(live[i].Held, func(one HeldOne) bool { return one.ID == target }); held {
			return true, endWardSome(ctx, database, campaign, o.Caster, live, i, func(m *StoryMagic) ([]HeldOne, bool) { return m.freed(target, ""), false })
		}
		if j := slices.IndexFunc(srd521.GuardsParts, func(part string) bool { return live[i].PartID(part) == target }); j >= 0 {
			return true, endWardSome(ctx, database, campaign, o.Caster, live, i, func(m *StoryMagic) ([]HeldOne, bool) { return m.endWardPart(srd521.GuardsParts[j]) })
		}
	}
	if j := slices.IndexFunc(live[i].Held, func(one HeldOne) bool { return one.ID == target }); j >= 0 && len(live[i].Held) > 1 {
		one := live[i].Held[j]
		live[i].Held = slices.Delete(slices.Clone(live[i].Held), j, j+1)
		if err := RecordCharmOver(ctx, database, campaign, o.Caster, live[i], []HeldOne{one}, 0); err != nil {
			return false, err
		}
		return true, SaveStoryMagic(ctx, database, campaign, o.Caster, live)
	}
	return true, endStoryMagic(ctx, database, campaign, o.Caster, live, i)
}

// EndOngoing ends a spell that has hold of a creature in a fight, and the
// caster's concentration when it holds nobody else. It returns the records.
func EndOngoing(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, encounter *combat.Encounter, o OngoingSpell, target uuid.UUID) ([]combat.Affliction, error) {
	ended := []combat.Affliction{}
	for _, a := range slices.Clone(encounter.Afflictions) {
		if a.TargetID == target && a.OfCast(o.Cast) {
			if gone := encounter.EndAffliction(a.TargetID, a.CastID); gone != nil {
				ended = append(ended, *gone)
			}
		}
	}
	cast, err := uuid.Parse(o.Cast)
	if err != nil || len(ended) == 0 || ended[0].FoeCast || !ended[0].Concentration || slices.ContainsFunc(encounter.Afflictions, func(a combat.Affliction) bool { return a.OfCast(o.Cast) }) {
		return ended, nil
	}
	return ended, EndCast(ctx, database, campaign, o.Caster, cast)
}
