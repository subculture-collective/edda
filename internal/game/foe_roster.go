package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// Roster foes in encounter previews (docs/foe-roster.md).
const (
	mummyGlarePreview = "Dreadful Glare: a visible creature within 60 feet that isn’t immune makes a DC 11 Wisdom save. On failure it is Frightened until the end of the Mummy’s next turn. On success it is immune to that Mummy’s glare for 24 hours."
	// The curse is recorded in play; what it does while it lasts is not.
	rottingFistPreview = "While Rotting Fist’s curse lasts, its target regains no Hit Points, and its Hit Point maximum falls by 3d6 every 24 hours, which no rest restores. Remove Curse and Greater Restoration end it."
)

// foeStartOptions describes a roster foe joining an encounter: its record's
// public numbers, its approach and each attack it plays.
func foeStartOptions(target MartialTarget, m srd521.Monster, water string) []string {
	name := m.Name
	if target.Foe.Size != "" {
		name = target.Foe.Size + " " + name
	}
	speed, other, shifted := srd521.ShiftFormSpeed(target.Foe.Slug, target.Foe.Form)
	if !shifted {
		speed = pace(m, water)
	}
	options := []string{fmt.Sprintf("%s: %s AC %d; initiative %+d; speed %d feet; it picks its attack by distance on its turn.", target.Name, name, m.AC, m.Initiative.Modifier, speed)}
	if shifted {
		options = append(options, fmt.Sprintf("%s is in the form of a %s (%s).", target.Name, target.Foe.Form, other))
	}
	reach, _ := target.Foe.FoeReach()
	if note := beyondRangeNote(target.Name, target.Space, reach, "range", speed); note != "" {
		options = append(options, note)
	}
	for _, id := range target.Foe.Attacks() {
		if _, a, err := target.Foe.FoeAttack(id); err == nil && !slices.Contains(options, a.Text) {
			options = append(options, a.Text)
		}
	}
	if body := target.Foe.Body(); body != nil && len(body.Unplayed()) > 0 {
		options = append(options, "Edda does not play: "+strings.Join(body.Unplayed(), ", ")+".")
	}
	if note := inkRules(m, water); note != "" {
		options = append(options, note)
	}
	if level := target.Foe.MissileLevel(); level > 0 {
		options = append(options, fmt.Sprintf("Spellcasting (Magic Missile, level %d, at will): where none of its attacks reaches you, it casts %d darts at you as its Action if it sees you within %d feet. You may answer the casting with Shield or Counterspell.", level, srd521.StrikeCount(srd521.MagicMissileSpell, level), srd521.MissileRangeFeet))
	}
	options = append(options, foeTraitOptions(target.Foe.Slug)...)
	return options
}

// foeTraitOptions describe what a roster foe does beyond its attacks.
func foeTraitOptions(slug string) []string {
	switch slug {
	case srd521.FoePriestAcolyte:
		return []string{"Divine Aid (1/Day): once it is missing Hit Points, it casts Healing Word on itself as a Bonus Action at the start of its turn. You may answer the casting with Counterspell."}
	case srd521.FoeZombie:
		return []string{"Undead Fortitude: damage that would reduce it to 0 Hit Points makes it roll a Constitution saving throw (DC 5 + the damage) to drop to 1 Hit Point instead, unless the damage is Radiant or from a Critical Hit."}
	case srd521.FoeGhoul:
		return []string{"It claws while you are not Paralyzed, and bites twice (Multiattack) once you are. A Claw that hits forces a Constitution saving throw."}
	case srd521.FoeGhast:
		return []string{"It claws while you are not Paralyzed, and bites once you are. A Claw that hits forces a Constitution saving throw.", "It has Necrotic Resistance and Poison Immunity, and its Stench can poison a creature that starts its turn within 5 feet."}
	case srd521.FoeQuasit:
		return []string{"Magic Resistance: the Quasit has Advantage on saving throws against magic. A Rend hit poisons its target until the start of the Quasit’s next turn, without a saving throw.", "Instead of attacking it may cast Invisibility on itself, use Scare (1/Day; a DC 10 Wisdom saving throw) within 20 feet, or Shape-Shift into a bat, centipede or toad."}
	case srd521.FoeSprite:
		return []string{"The Sprite's printed Fly Speed is 40 feet; this encounter does not run flight paths. An Enchanting Bow hit Charms its target until the start of the Sprite's next turn, without a saving throw.", "Instead of attacking it may cast Invisibility on itself or use Heart Sight (a DC 10 Charisma saving throw) on a creature it sees within 5 feet."}
	case srd521.FoeImp:
		return []string{"Magic Resistance: it has Advantage on saving throws against spells.", "Instead of attacking it may cast Invisibility on itself or Shape-Shift into a rat, raven or spider."}
	case srd521.FoePseudodragon:
		return []string{"Magic Resistance: it has Advantage on saving throws against spells.", "While you are not Poisoned it stings instead of biting: a DC 12 Constitution saving throw."}
	case srd521.FoeCultistFanatic:
		return []string{"Spellcasting (Hold Person, 1/Day): it casts Hold Person on you as its Action at the start of its turn if you see it within 60 feet and are not Paralyzed; you make a Wisdom saving throw against DC 12. You may answer the casting with Counterspell."}
	case srd521.FoeWight:
		return []string{
			"Multiattack: two Necrotic Sword or two Necrotic Bow attacks. Within 5 feet it replaces one Sword attack with Life Drain: on a failed DC 13 Constitution saving throw you take Necrotic damage and your Hit Point maximum decreases by the damage taken. A Humanoid that Life Drain kills rises 24 hours later as a Zombie under the Wight's control, unless it is brought back to life or its body is destroyed.",
			"Sunlight Sensitivity: in sunlight it has Disadvantage on attack rolls and ability checks, its Initiative included. It has Necrotic Resistance and Poison Immunity.",
		}
	case srd521.FoeMummy:
		return []string{"Within 5 feet it uses Multiattack: two Rotting Fist attacks and Dreadful Glare. Beyond that its Action is Dreadful Glare alone.", mummyGlarePreview, rottingFistPreview}
	case srd521.FoeAnimatedArmor:
		return []string{"It is a Construct: its Constitution saving throw against Shatter has Disadvantage. Multiattack: it makes two Slam attacks."}
	}
	return nil
}

// foeTurnPreview previews the focus roster foe's next turn on a copy: it may
// walk, then picks its attack.
func foeTurnPreview(pc domain.PlayerCharacter, encounter *combat.Encounter) ([]string, error) {
	turn := npcTurn(encounter)
	m, err := turn.Foe.Record()
	if err != nil {
		return nil, err
	}
	mummy := turn.Foe.Slug == srd521.FoeMummy
	if mummy && turn.Multi() {
		return []string{"The Mummy takes no action: Edda supports its Dreadful Glare and Multiattack only against one character alone."}, nil
	}
	if turn.FoeHoldPersonNow() {
		return []string{fmt.Sprintf("The %s casts Hold Person on %s as its Action (1/Day). You may answer the casting with Counterspell; otherwise you make a Wisdom saving throw against DC 12 or have the Paralyzed condition. It does not attack this turn.", m.Name, pc.Name)}, nil
	}
	if turn.FoeMissilesNow() {
		return []string{fmt.Sprintf("The %s casts Magic Missile at %s as its Action, from where it stands: %d darts, each of which deals 1d4 + 1 Force damage without an attack roll or a saving throw. You may answer the casting with Shield, which keeps you from all of it, or with Counterspell. It does not attack this turn.", m.Name, pc.Name, srd521.StrikeCount(srd521.MagicMissileSpell, turn.Foe.MissileLevel()))}, nil
	}
	approached, special, err := turn.FoeSpecial()
	if err != nil {
		return nil, err
	}
	if special != "" {
		options := []string{}
		if approached > 0 {
			options = append(options, fmt.Sprintf("The %s first moves %d feet toward %s, ending %d feet away.", m.Name, approached, pc.Name, *turn.Space.DistanceFeet))
		}
		return append(options, foeSpecialPreview(m.Name, pc.Name, special, turn.NPCTactic)), nil
	}
	closed, id, err := turn.FoeTurn()
	if err != nil {
		return nil, err
	}
	closed += approached
	distance := *turn.Space.DistanceFeet
	options := []string{}
	if turn.Active().BefuddlementCast != "" && castingFoe(turn.Foe, turn.NPCTactic) && turn.PlayerSeesFoe() && !turn.Unseen(turn.Active().ID) {
		options = append(options, "Befuddlement prevents this foe's spellcasting; its ordinary actions remain available.")
	}
	if turn.NPCTactic == srd521.FoeTacticScare && turn.Foe.Slug == srd521.FoeQuasit && turn.Active().UseSpent(srd521.FoeTacticScare) {
		options = append(options, "Scare is used: it returns only when this Quasit completes a Long Rest.")
	}
	if closed > 0 {
		options = append(options, fmt.Sprintf("The %s first moves %d feet toward %s, ending %d feet away.", m.Name, closed, pc.Name, distance))
	}
	if id != "" && turn.SunlightSensitive(turn.Active().ID) {
		options = append(options, fmt.Sprintf("The %s is in sunlight: its attack rolls have Disadvantage.", m.Name))
	}
	if mummy && id == "" {
		if turn.MummyGlareTarget() == uuid.Nil {
			return append(options, "Dreadful Glare needs one visible character within 60 feet, and Rotting Fist one within 5 feet. The Mummy takes no action."), nil
		}
		return append(options, "End turn: the Mummy’s Action is Dreadful Glare.", mummyGlarePreview), nil
	}
	if ally := turn.AllyShot(); id == "" && ally != nil {
		return append(options, fmt.Sprintf("End turn: the %s has no attack on you and shoots at %s.", m.Name, ally.Name)), nil
	}
	if id == "" {
		return append(options, fmt.Sprintf("End turn: at %d feet the %s has no attack it makes without a ruling; it does not attack.", distance, m.Name)), nil
	}
	_, a, err := turn.Foe.FoeAttack(id)
	if err != nil {
		return nil, err
	}
	if turn.WaterHinders(turn.Active().ID, a) != "" {
		options = append(options, "Underwater, its attack rolls with that weapon have Disadvantage.")
	}
	if turn.Foe.Slug == srd521.FoeWight && id == srd521.WightSword && distance <= 5 {
		fits, err := srd521.LifeDrainFits(pc.Stats, pc.MaxHP)
		if err != nil {
			return nil, err
		}
		if fits {
			return append(options, fmt.Sprintf("End turn resolves one %s attack and then Life Drain (Multiattack): %s On a failed DC 13 Constitution saving throw against Life Drain you take 1d8 + 2 Necrotic damage and your Hit Point maximum decreases by the damage taken. You die if it reaches 0.", m.Name, a.Text)), nil
		}
	}
	if mummy {
		multiattack := "End turn resolves the Mummy’s Multiattack: two Rotting Fist attacks, then Dreadful Glare. "
		if turn.MummySees() == uuid.Nil {
			multiattack = "End turn resolves the Mummy’s Multiattack: two Rotting Fist attacks. Dreadful Glare has no target the Mummy can see. "
		}
		return append(options, multiattack+a.Text, mummyGlarePreview, rottingFistPreview), nil
	}
	if body := turn.Foe.Body(); body != nil {
		var names, texts []string
		for _, one := range turn.Foe.ActionSequence(id, false) {
			if part, err := body.Part(one); err == nil {
				names = append(names, part.Name)
				if !slices.Contains(texts, part.Text) {
					texts = append(texts, part.Text)
				}
			}
		}
		return append(options, fmt.Sprintf("End turn: the %s attacks with %s. %s", m.Name, strings.Join(names, ", "), strings.Join(texts, " "))), nil
	}
	if n := turn.Foe.AttackCount(id); n > 1 {
		return append(options, fmt.Sprintf("End turn resolves %d %s attacks (Multiattack): %s", n, m.Name, a.Text)), nil
	}
	return append(options, fmt.Sprintf("End turn resolves one %s %s", m.Name, a.Text)), nil
}

// foeSpecialPreview describes a familiar creature's special action
// (docs/familiar-creature-actions.md). The end of the turn resolves it.
func foeSpecialPreview(foe, target, action, tactic string) string {
	switch action {
	case srd521.FoeSting:
		return fmt.Sprintf("End turn: the %s stings %s: a DC 12 Constitution saving throw. A failure deals 2d4 Poison damage and gives the Poisoned condition for 1 hour; a failure by 5 or more also gives Unconscious until damage or a creature within 5 feet wakes %[2]s.", foe, target)
	case srd521.FoeTacticScare:
		return fmt.Sprintf("End turn: the %s uses Scare (1/Day): %s makes a DC 10 Wisdom saving throw or has the Frightened condition, repeating the save at the end of each of its turns for up to 1 minute.", foe, target)
	case srd521.FoeTacticHeartSight:
		return fmt.Sprintf("End turn: the %s uses Heart Sight: %s makes a DC 10 Charisma saving throw or the %[1]s learns its emotions and alignment.", foe, target)
	case srd521.FoeTacticInvisibility:
		return fmt.Sprintf("End turn: the %s casts Invisibility on itself. It does not attack this turn.", foe)
	}
	return fmt.Sprintf("End turn: the %s shape-shifts (%s). Its statistics and Hit Points stay the same, and it does not attack this turn.", foe, srd521.ShapeShiftForm(tactic))
}

// CounterspellSlot is the lowest slot level at which the caster could cast
// Counterspell now, or 0 with the reason it can't.
func CounterspellSlot(stats []byte, sheet *srd521.CharacterSheet, slot int) (int, string) {
	return reactionSpellSlot(stats, sheet, srd521.CounterspellSpell, "", slot)
}

// CounterspellWindowReason refuses Counterspell outside the reaction window a
// foe's spell opens.
const CounterspellWindowReason = "Counterspell is a Reaction to a creature you see casting a spell within 60 feet: cast it from the reaction window while the spell waits."

// applyCounterspell previews the caster's decision on a foe's spell waiting
// for it: cast Counterspell, or Shield against Magic Missile, with a slot or a
// scroll, or decline. Nothing is
// rolled or spent by the preview, and the foe's save modifier is not shown.
func applyCounterspell(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, result *StoredAction, encounter *combat.Encounter, intent ActionIntent, lock bool) error {
	p := result.Preview
	refuse := func(reason string) error { p.Available, p.Reason = false, reason; return nil }
	trigger := encounter.Reaction.Pending
	if intent.Kind != combat.EncounterCounterspell && intent.Kind != combat.EncounterShield && intent.Kind != combat.EncounterAbsorb && intent.Kind != combat.EncounterDecline {
		return refuse("Choose or decline the pending reaction before continuing.")
	}
	if intent.Ability != "" || intent.Skill != "" || intent.EntryID != "" || ((intent.Kind == combat.EncounterDecline || intent.Kind == combat.EncounterAbsorb) && intent.SlotLevel != 0) || encounter.Active().Player || encounter.Active().ID != trigger.TargetID {
		return refuse("This reaction trigger is unavailable.")
	}
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{}
	p.CostStatus = "encounter"
	spell := trigger.FoeSpell
	if spell == nil {
		return refuse("This reaction trigger is unavailable.")
	}
	shields := intent.Kind == combat.EncounterShield
	answer := srd521.CounterspellSpell
	if shields {
		answer = srd521.ShieldSpell
	}
	p.SourceIDs = []string{srd521.SourceID(answer), srd521.SourceID(spell.Spell), "srd-5.2.1:content/combat/reactions"}
	waiting := encounter.Active().Name + " is " + spell.Casting() + ", which is waiting."
	if spell.Spell == srd521.MagicMissileSpell {
		waiting += fmt.Sprintf(" It makes %d darts, each of which deals 1d4 + 1 Force damage to you.", srd521.StrikeCount(srd521.MagicMissileSpell, encounter.Foe.MissileLevel()))
	}
	if intent.Kind == combat.EncounterDecline {
		p.Options = []string{waiting + " Declining spends no Reaction or spell slot; the spell takes effect and the creature's turn goes on."}
		return nil
	}
	if intent.Kind == combat.EncounterAbsorb {
		copy := *encounter
		state := *encounter.Reaction
		copy.Reaction = &state
		id, name := srd521.AbsorbingStone(pc.Stats, spell.Level, result.Clock)
		if id == "" || copy.SpendAbsorb() != nil {
			return refuse("No Ioun Stone orbiting your head can cancel this spell.")
		}
		p.SourceIDs = []string{srd521.EquipmentIdentityForSlug(srd521.IounStoneID), srd521.SourceID(spell.Spell), "srd-5.2.1:content/combat/reactions"}
		p.Costs = []ActionCost{{ResourceID: "reaction", Amount: 1}}
		p.Options = []string{fmt.Sprintf("%s The %s cancels it (Reaction): it has no effect, and what the creature spent on it is wasted. That takes %d of the %d levels of spells the stone can cancel before it loses its magic.", waiting, name, spell.Level, srd521.AbsorbLevels)}
		return nil
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || sheet.Spellcasting == nil && !shields {
		return refuse("Action previews are unavailable for this character build.")
	}
	if reason, err := readReactionSpell(ctx, database, campaign, pc, result, sheet, intent, lock); err != nil || reason != "" {
		p.Available, p.Reason = false, reason
		return err
	}
	copy := *encounter
	state := *encounter.Reaction
	copy.Reaction = &state
	if shields {
		if err := copy.SpendShield(); err != nil {
			return refuse(err.Error())
		}
		casting, costs := result.reactionCasting(sheet)
		p.Costs = costs
		p.Options = append(result.scrollOption(sheet), fmt.Sprintf("%s Shield (%s, Reaction): you take no damage from Magic Missile and have +%d Armor Class until the start of your next turn.", waiting, casting, srd521.ShieldArmorBonus))
		return nil
	}
	if !encounter.Space.SeenWithin(srd521.CounterspellRangeFeet) || encounter.Unseen(encounter.Active().ID) {
		return refuse("You must see the caster within 60 feet.")
	}
	if err := copy.SpendCounterspell(); err != nil {
		return refuse(err.Error())
	}
	wasted := "Action"
	if spell.Spell == srd521.HealingWordSpell {
		wasted = "Bonus Action"
	}
	dc := srd521.SpellSaveDC(sheet.Caster(srd521.CounterspellSpell))
	casting, costs := result.reactionCasting(sheet)
	p.Costs = costs
	p.Options = append(result.scrollOption(sheet), fmt.Sprintf("%s Counterspell (%s, Reaction): it makes a Constitution saving throw against your spell save DC %d. On a failure the spell dissipates with no effect and its %s is wasted; on a success it takes effect. Your Reaction and %s are spent either way.", waiting, casting, dc, wasted, map[bool]string{false: "slot", true: "scroll"}[result.Scroll != nil]))
	return nil
}

// RosterBlock is the pinned stat block of a creature whose
// npcs.properties.srd521_target names a roster foe, a summoned one included, or
// nil for any other creature. A roster ruling whose record no longer matches is an error.
func RosterBlock(target []byte) (*srd521.Monster, error) {
	_, m, err := RosterFoe(target)
	return m, err
}

// RosterFoe is RosterBlock with the foe's slug and revision.
func RosterFoe(target []byte) (*srd521.FoeStatBlock, *srd521.Monster, error) {
	var ruling struct {
		Profile string               `json:"profile"`
		Foe     *srd521.FoeStatBlock `json:"foe"`
	}
	if len(target) == 0 || json.Unmarshal(target, &ruling) != nil || ruling.Profile != srd521.FoeProfile && (ruling.Profile != summonTargetProfile || ruling.Foe == nil) {
		return nil, nil, nil
	}
	if ruling.Foe == nil {
		return nil, nil, fmt.Errorf("the roster foe names no stat block")
	}
	m, err := ruling.Foe.Record()
	if err != nil {
		return nil, nil, err
	}
	return ruling.Foe, &m, nil
}

// withStatBlock lets a roster foe's pinned stat block answer what its spell
// defense ruling states: its Armor Class, saving throws, creature type and
// Exhaustion immunity. The record is authoritative, so it replaces the
// ruling's values. A creature that is not a roster foe keeps its ruling.
func withStatBlock(d *SpellDefense, target []byte) error {
	block, err := RosterBlock(target)
	if err != nil || block == nil {
		return err
	}
	fillStatBlock(d, *block)
	return nil
}

// fillStatBlock states what a stat block states about a creature's defense.
func fillStatBlock(d *SpellDefense, block srd521.Monster) {
	kind := srd521.CreatureTypeOf(block.Type)
	humanoid, beast, construct := kind == "humanoid", kind == "beast", kind == "construct"
	strength, charisma := block.Abilities["str"].Save, block.Abilities["cha"].Save
	intelligence := block.Abilities["int"].Save
	d.Intelligence = &intelligence
	d.ArmorClass, d.Constitution, d.Wisdom = block.AC, block.Abilities["con"].Save, block.Abilities["wis"].Save
	d.Strength, d.Charisma = &strength, &charisma
	d.Humanoid, d.Beast, d.Construct = &humanoid, &beast, &construct
	d.Plant = kind == "plant"
	d.ExhaustionImmune = slices.Contains(block.ConditionImmunities, "exhaustion")
	d.MagicResistance, d.Type = srd521.MagicResistant(block), kind
}
