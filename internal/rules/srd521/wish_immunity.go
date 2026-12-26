package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Spell Immunity (Wish, SRD 5.2.1 PDF p. 175; adapted, see Attribution): up to ten
// creatures that the caster sees are immune to one spell, or to another magical effect,
// for 8 hours. The rules apply it to the spells of immunitySpells. The storyteller plays
// it for anything else.
const (
	// WishImmunity is the use of Wish, whose spell the player names in a scene form.
	WishImmunity        = "immunity"
	WishImmunitySeconds = 8 * 3600
	// SpellImmunitiesKey holds a creature's SpellImmunity records: in a character's stats,
	// and in the properties of anybody else.
	SpellImmunitiesKey = "srd521_spell_immunities"
)

// immunitySpells are the spells that harm or hinder a creature and whose every effect on
// an immune one the rules leave out.
var immunitySpells = []string{
	AcidArrowSpell, AcidSplashSpell, AnimalFriendshipSpell, BaneSpell, BanishmentSpell, BefuddlementSpell, BlackTentaclesSpell, BlightSpell,
	BlindnessDeafnessSpell, BurningHandsSpell, CallLightningSpell, ChainLightningSpell, CharmMonsterSpell, CharmPersonSpell, ChillTouchSpell,
	ChromaticOrbSpell, CircleOfDeathSpell, CloudkillSpell, ColorSpraySpell, CommandSpell, ConeOfColdSpell, ConfusionSpell, ContagionSpell,
	DelayedBlastSpell, DisintegrateSpell, DissonantWhispersSpell, DivineWordSpell, DominateBeastSpell, DominateMonsterSpell, DominatePersonSpell,
	EldritchBlastSpell, EntangleSpell, FaerieFireSpell, FearSpell, FingerOfDeathSpell, FireBoltSpell, FireStormSpell, FireballSpell,
	FlameStrikeSpell, FlamingSphereSpell, FleshToStoneSpell, FreezingSphereSpell, GreaseSpell, GuidingBoltSpell, GustOfWindSpell, HarmSpell,
	HideousLaughterSpell, HoldMonsterSpell, HoldPersonSpell, HypnoticPatternSpell, IceKnifeSpell, IceStormSpell, IncendiaryCloudSpell,
	InflictWoundsSpell, InsectPlagueSpell, IrresistibleDanceSpell, LightningBoltSpell, MagicMissileSpell, MassSuggestionSpell, MazeSpell,
	MeteorSwarmSpell, MindSpikeSpell, MoonbeamSpell, PhantasmalKillerSpell, PoisonSpraySpell, PowerWordKillSpell, PowerWordStunSpell,
	PrismaticSpraySpell, RayOfEnfeeblementSpell, RayOfFrostSpell, RayOfSicknessSpell, SacredFlameSpell, ScorchingRaySpell, ShatterSpell,
	ShockingGraspSpell, SleepSpell, SleetStormSpell, SlowSpell, SorcerousBurstSpell, SpikeGrowthSpell, SpiritGuardiansSpell, StarryWispSpell,
	StinkingCloudSpell, StormOfVengeanceSpell, SuggestionSpell, SunbeamSpell, SunburstSpell, ThunderwaveSpell, TsunamiSpell, ViciousMockerySpell,
	VitriolicSphereSpell, WebSpell, WeirdSpell,
}

// ImmunitySpells are the spells that a Wish can make creatures immune to by the rules, by
// name.
func ImmunitySpells() []SpellChoice {
	out := make([]SpellChoice, len(immunitySpells))
	for i, id := range immunitySpells {
		out[i] = SpellChoice{ID: id, Label: ConcentrationLabel(id)}
	}
	slices.SortFunc(out, func(a, b SpellChoice) int { return strings.Compare(a.Label, b.Label) })
	return out
}

// WishedImmunity is what a Wish makes creatures immune to: one of ImmunitySpells, or
// another magical effect in the player's words, which the storyteller plays.
type WishedImmunity struct {
	Spell  string `json:"spell,omitempty"`
	Effect string `json:"effect,omitempty"`
}

// Valid reports exactly one of the two.
func (w WishedImmunity) Valid() bool {
	if w.Spell != "" {
		return w.Effect == "" && slices.Contains(immunitySpells, w.Spell)
	}
	return strings.TrimSpace(w.Effect) != "" && len(w.Effect) <= 400
}

// Text names it.
func (w WishedImmunity) Text() string {
	if w.Spell != "" {
		return ConcentrationLabel(w.Spell)
	}
	return "“" + w.Effect + "”"
}

// SpellImmunity is a creature's immunity to a spell from one Wish.
type SpellImmunity struct {
	WishedImmunity
	CastID    string `json:"cast_id"`
	CasterID  string `json:"caster_id"`
	StartedAt int    `json:"started_at"`
	ExpiresAt int    `json:"expires_at"`
}

// DecodeSpellImmunities reads the immunities that a creature has at campaign second now
// from its stats or properties.
func DecodeSpellImmunities(raw []byte, now int) ([]SpellImmunity, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var envelope struct {
		All []SpellImmunity `json:"srd521_spell_immunities"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, err
	}
	for _, i := range envelope.All {
		if i.CastID == "" || i.ExpiresAt != i.StartedAt+WishImmunitySeconds || !i.Valid() {
			return nil, fmt.Errorf("invalid spell immunity")
		}
	}
	return slices.DeleteFunc(envelope.All, func(i SpellImmunity) bool { return now < i.StartedAt || now >= i.ExpiresAt }), nil
}

// shut puts the immunities on the wards of a creature.
func (w *Wards) shut(immunities []SpellImmunity) {
	for _, i := range immunities {
		if i.Spell == "" {
			w.ShutOther = strings.TrimPrefix(w.ShutOther+"; "+i.Text(), "; ")
		} else if !w.Shuts(i.Spell) {
			w.Shut += i.Spell + ","
		}
	}
}

// Shuts reports a spell that the creature is immune to.
func (w Wards) Shuts(spell string) bool {
	return spell != "" && slices.Contains(strings.Split(w.Shut, ","), spell)
}

// ShutWards are the wards of a creature that has nothing but these immunities.
func ShutWards(immunities []SpellImmunity) Wards {
	var w Wards
	w.shut(immunities)
	return w
}

// Immunities names what the creature is immune to, or "".
func (w Wards) Immunities() string {
	var out []string
	for _, id := range strings.Split(strings.TrimSuffix(w.Shut, ","), ",") {
		if id != "" {
			out = append(out, ConcentrationLabel(id))
		}
	}
	if w.ShutOther != "" {
		out = append(out, w.ShutOther)
	}
	return strings.Join(out, "; ")
}

// shutsCondition reports a condition of a spell that the creature is immune to. Whoever fell
// Prone in one is simply on the ground.
func (w Wards) shutsCondition(i ConditionInstance) bool {
	spell, ok := strings.CutPrefix(i.Source, SourceID(""))
	return ok && i.Condition != ConditionProne && w.Shuts(spell)
}

// CanShut reports a spell that creatures can be immune to by the rules.
func CanShut(spell string) bool { return slices.Contains(immunitySpells, spell) }

// AimsEach reports a spell whose rays, darts, leaps or knife are aimed one by one: one at
// a creature that is immune is spent like any other.
func AimsEach(spell string) bool {
	return spell == MagicMissileSpell || spell == ScorchingRaySpell || spell == EldritchBlastSpell || spell == ChromaticOrbSpell || spell == IceKnifeSpell
}

// ShutOut is what the caster learns of a creature that the spell can't affect.
func ShutOut(spell string) string {
	return "is immune to " + ConcentrationLabel(spell) + ": nothing happens to it"
}
