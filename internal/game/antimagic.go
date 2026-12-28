package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// An Antimagic Field works on its caster everywhere: the server sets aside what spells
// and items do for them (srd521.Quell) and refuses their magic here. In a fight it works on
// whoever is within 10 feet too (combat/antimagic.go). The storyteller plays the rest.

// quelledTarget is why another character's magic doesn't reach the caster of a field.
const quelledTarget = "That creature is inside an Antimagic Field: no magic reaches it."

// magicKinds are the actions besides casting that are magic: a creature inside an
// Antimagic Field can't take them.
var magicKinds = []string{
	combat.EncounterShield, combat.EncounterCounterspell, srd521.CounterspellReact, combat.EncounterHellishRebuke,
	combat.EncounterChannelDivinity, combat.EncounterChannelBonus, combat.EncounterCloudsJaunt, combat.EncounterBlinkSteps,
	combat.EncounterBreathWeapon, combat.EncounterDraconicFlight, srd521.ConsumableUse,
}

// usesMagic reports an action that an Antimagic Field makes impossible for whoever is
// inside it: a spell, a Magic action, or the use of a magic item.
func (s *StoredAction) usesMagic(intent ActionIntent) bool {
	if intent.Kind == srd521.SpellCast || slices.Contains(magicKinds, intent.Kind) || s.casts(intent) ||
		IsLightIntent(intent) && intent.Kind != srd521.DismissLight ||
		slices.ContainsFunc(s.Preview.Costs, func(c ActionCost) bool { return c.ResourceID == "magic-action" }) {
		return true
	}
	if s.Item == nil || intent.Kind != srd521.ItemUse {
		return false
	}
	_, magic := srd521.ReadMagicItem(s.Item.Properties)
	return magic || s.Item.Goodberry != nil || s.Item.HeldSummons != nil
}

// antimagicGate says why an Antimagic Field stops an action, or "": the actor is inside
// its own, or it casts at characters that are inside theirs.
func antimagicGate(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction) (string, error) {
	if !result.usesMagic(intent) {
		return "", nil
	}
	if srd521.Quelled(pc.Stats) {
		return srd521.InsideAntimagic, nil
	}
	rows, err := database.Query(ctx, `SELECT id FROM player_characters WHERE campaign_id=$1 AND id<>$2 AND stats ? '`+srd521.QuelledKey+`'`, campaign, pc.ID)
	if err != nil {
		return "", fmt.Errorf("read who is in an Antimagic Field: %w", err)
	}
	defer rows.Close()
	inside := map[uuid.UUID]bool{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return "", err
		}
		inside[id] = true
	}
	if err := rows.Err(); err != nil || len(inside) == 0 {
		return "", err
	}
	if result.Cohort != nil && result.Cohort.Area != nil {
		area := *result.Cohort.Area
		area.Creatures = slices.DeleteFunc(slices.Clone(area.Creatures), func(t CohortTarget) bool { return inside[t.ID] })
		result.Cohort.Area = &area
	}
	if result.without(inside) {
		return quelledTarget, nil
	}
	return "", nil
}

// outsideAntimagic is SQL that lets nothing through for the character with ID param, a
// query's parameter, while it is inside its own Antimagic Field: the spells of others do
// nothing for it there.
func outsideAntimagic(param string) string {
	return ` AND NOT EXISTS (SELECT 1 FROM player_characters q WHERE q.id::text=` + param + `::text AND q.stats ? '` + srd521.QuelledKey + `')`
}

// quelledBy names what an Antimagic Field suppresses on its caster at campaign second now,
// in the fight enc when there is one.
func quelledBy(pc domain.PlayerCharacter, enc *combat.Encounter, now int) ([]string, error) {
	var kept spellsKept
	var stored struct {
		Build struct {
			Casting struct {
				Light *srd521.LightEffect `json:"light"`
			} `json:"casting"`
		} `json:"srd521"`
		Feast *spellSpan        `json:"srd521_feast"`
		Worn  []json.RawMessage `json:"srd521_worn"`
	}
	if err := json.Unmarshal(pc.Stats, &kept); err != nil {
		return nil, fmt.Errorf("read the spells on the caster: %w", err)
	}
	if err := json.Unmarshal(pc.Stats, &stored); err != nil {
		return nil, fmt.Errorf("read the spells on the caster: %w", err)
	}
	var out []string
	add := func(name string) {
		if name != "" && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	for _, spell := range kept.names(now) {
		add(srd521.ConcentrationLabel(spell))
	}
	if stored.Feast.live(now) {
		add(srd521.ConcentrationLabel(srd521.HeroesFeastSpell))
	}
	if light := stored.Build.Casting.Light; light != nil && now < light.ExpiresAt {
		add("Light")
	}
	effects, err := srd521.DecodeRangerEffects(pc.Stats)
	if err != nil {
		return nil, err
	}
	for _, e := range effects {
		if e.StartedAt <= now && now < e.ExpiresAt {
			add(srd521.ConcentrationLabel(e.Spell))
		}
	}
	for _, m := range StoryMagicOn(pc.Stats, pc.CurrentLocationID, now) {
		if m.Spell == srd521.ContingencySpell || m.Spell == srd521.BlinkSpell {
			add(m.Contract().Label)
		}
	}
	potions, err := srd521.DecodePotionEffects(pc.Stats)
	if err != nil {
		return nil, err
	}
	for _, e := range potions {
		if now < e.ExpiresAt && !e.Plain() {
			add(e.Name())
		}
	}
	for _, name := range enc.Suppressible() {
		add(name)
	}
	for _, raw := range stored.Worn {
		if item, ok := srd521.ReadMagicItem(raw); ok && item.Playable() {
			add(item.Name)
		}
	}
	slices.Sort(out)
	return out, nil
}

// antimagicBlocked is why the caster can't make an Antimagic Field where they are, or "".
func antimagicBlocked(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, now int) (string, error) {
	if srd521.DecodeMelded(pc.Stats, now) != nil {
		return "Leave the stone first: the field would end Meld into Stone around you.", nil
	}
	if jarOn(pc.Stats) != nil {
		return "Go back to your own body first: Edda can't suppress a Magic Jar that has your soul.", nil
	}
	if srd521.AstralOf(pc.Stats) != nil {
		return "Go back to your own body first: Edda can't suppress an Astral Projection.", nil
	}
	ethereal, err := etherealCreatures(ctx, database, campaign)
	if err != nil || !ethereal[pc.ID] {
		return "", err
	}
	return "Come back from the Ethereal Plane first: the field would suppress what keeps you there.", nil
}
