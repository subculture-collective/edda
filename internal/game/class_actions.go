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

// HeldWeapon is a weapon in the character's hands.
type HeldWeapon struct {
	ID   uuid.UUID
	Name string
}

// ReadSacredWeapons lists the held Melee weapons that Sacred Weapon can imbue.
func ReadSacredWeapons(ctx context.Context, database statedb.DBTX, campaign, pc uuid.UUID) ([]HeldWeapon, error) {
	weapons, err := readHeldWeapons(ctx, database, campaign, pc)
	if err != nil {
		return nil, err
	}
	var held []HeldWeapon
	for _, item := range weapons {
		if weapon, ok := srd521.HandWeapon(item.Properties); ok && srd521.SacredWeaponImbuable(weapon.ID) {
			held = append(held, item.HeldWeapon)
		}
	}
	return held, nil
}

// ApplyClassActions lists on a sheet the actions the character's class features
// give.
func ApplyClassActions(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, now int) error {
	var held []HeldWeapon
	var imbued *ImbuedWeapon
	if srd521.HasFeature(sheet, srd521.FeatureSacredWeapon) {
		var err error
		if held, err = ReadSacredWeapons(ctx, database, campaign, pc.ID); err != nil {
			return err
		}
		if imbued, err = ReadImbuedWeapon(ctx, database, campaign, pc.ID, now); err != nil {
			return err
		}
	}
	sheet.ClassActions = ClassActions(sheet, held, len(srd521.FormWearables(pc.Stats)) > 0)
	if imbued != nil {
		sheet.ClassActions = append(sheet.ClassActions, srd521.ClassAction{Kind: combat.EncounterChannelDivinity, EntryID: srd521.SacredWeaponEnd,
			Label: "End the Sacred Weapon on your " + imbued.Name + ", " + srd521.TimeLeft(imbued.Effect.ExpiresAt-now) + " left (no action)"})
	}
	book, err := bookActions(ctx, database, campaign, pc.Stats, sheet)
	sheet.ClassActions = append(sheet.ClassActions, book...)
	if err != nil {
		return err
	}
	sheet.GearActions, err = GearActions(ctx, database, campaign, pc, sheet)
	return err
}

// Whether a confirmation names one of a preview's targets.
const (
	TargetRequired = "required"
	TargetOptional = "optional"
)

// targetChoice says whether the confirmation of an available action names one
// of the offered targets, or several of them when the preview has MaxTargets.
// "" is an action with no target. A saving throw names the character itself, and
// a Reaction's attack the creature that provoked it.
func targetChoice(prepared *StoredAction) string {
	p := prepared.Preview
	if !p.Available || len(p.Targets) == 0 {
		return ""
	}
	switch p.Intent.Kind {
	case srd521.SpellCast:
		if IsSpiritGuardiansCast(p.Intent) && !prepared.IsCohortCast() {
			return TargetOptional
		}
		return TargetRequired
	case srd521.FirstAid, srd521.ConsumableUse, srd521.MartialAttack, srd521.TravelHour, srd521.AllyAid, srd521.TradeSell,
		srd521.BardicInspirationGive, DismissJump, srd521.OilDouse, srd521.GearUse,
		combat.EncounterStart, combat.EncounterLayOnHands, combat.EncounterUnarmed, combat.EncounterFamiliarAttack, combat.EncounterGiantBoon,
		combat.EncounterPresence, combat.EncounterEndPalm, combat.EncounterHelp, combat.EncounterGaze:
		return TargetRequired
	case srd521.WarlockBookAction:
		if p.Intent.EntryID == srd521.BookWrite {
			return TargetRequired
		}
	case srd521.ItemUse:
		if p.MaxTargets > 0 || prepared.Item.NamesTarget() {
			return TargetRequired
		}
	case combat.EncounterWildShape:
		if SpendKind(p.Intent) == combat.EncounterWildShapeAttack {
			return TargetRequired
		}
	case combat.EncounterChannelDivinity:
		if p.SharePool == 0 {
			return TargetRequired
		}
	case combat.EncounterLandsAid:
		if p.Intent.EntryID != "" {
			return TargetOptional
		}
		return TargetRequired
	case combat.EncounterDash, combat.EncounterApproach, combat.EncounterRetreat, combat.EncounterOrderFamiliar:
		return TargetOptional
	}
	return ""
}

// aimedMove offers the foes a move may go toward or away from when there are
// several. Without one it is measured from the foe the character faces.
func aimedMove(encounter *combat.Encounter, p *ActionPreview) {
	var foes []ActionTarget
	facing := ""
	for _, a := range encounter.Foes() {
		if !encounter.Living(a.ID) {
			continue
		}
		foe := ActionTarget{ID: a.ID, Label: encounterActorName(encounter, a.ID)}
		if feet := encounter.DistanceTo(a.ID); feet >= 0 {
			foe.DistanceFeet = &feet
		}
		if a.ID == encounter.Facing() {
			facing = foe.Label
		}
		foes = append(foes, foe)
	}
	if len(foes) < 2 || facing == "" {
		return
	}
	p.Targets = foes
	p.Options = append(p.Options, "The step is measured from "+facing+" unless you name another foe.")
}

// ClassActions are the actions the character's class features and Epic Boons
// give, for a client's menu: the kind and entry to preview, and what each does.
// A preview says whether one can be taken now. held are the weapons in the
// character's hands that Sacred Weapon can imbue. Spells, rests, attacks and the
// weapons of Pact of the Blade have controls of their own.
func ClassActions(sheet *srd521.CharacterSheet, held []HeldWeapon, wears bool) []srd521.ClassAction {
	if !srd521.IsClassFeatureFixture(sheet) && !srd521.IsFeatSelectionFixture(sheet) {
		return nil
	}
	var out []srd521.ClassAction
	add := func(kind, entry, label string) {
		out = append(out, srd521.ClassAction{Kind: kind, EntryID: entry, Label: label})
	}
	slot := func(kind string, level int, label string) {
		out = append(out, srd521.ClassAction{Kind: kind, SlotLevel: level, Label: label})
	}
	has := func(id string) bool { return srd521.HasFeature(sheet, id) }
	active := func(id string) bool {
		return slices.ContainsFunc(sheet.Capabilities, func(c srd521.Capability) bool { return c.ID == id })
	}
	left := func(id string) int { n, _ := resourceOf(sheet, id); return n }
	// The levels at which the character has a spell slot left, of its own or,
	// for a Sorcerer or a Druid, a created one.
	slots := func(created bool) (levels []int) {
		for level := 1; level <= 9; level++ {
			if left(fmt.Sprintf("spell-slot-%d", level)) > 0 || (created || len(sheet.Classes) > 0) && srd521.CastSlotsLeft(sheet, level) > 0 {
				levels = append(levels, level)
			}
		}
		return levels
	}

	// Barbarian.
	if has(srd521.FeatureRage) {
		add(combat.EncounterRage, "", "Rage: enter or extend (Bonus Action)")
	}
	if has(srd521.FeatureInstinctivePounce) {
		for _, feet := range []int{5, 10, 15} {
			add(combat.EncounterRage, fmt.Sprintf("pounce-%d", feet), fmt.Sprintf("Rage with Instinctive Pounce: move %d feet toward the foe", feet))
		}
	}
	if has(srd521.FeaturePersistentRage) {
		add(combat.EncounterStart, srd521.PersistentRageEntry, "Start ordinary encounter, regaining Rage uses (Persistent Rage)")
	}
	if has(srd521.FeatureIntimidatingPresence) {
		add(combat.EncounterPresence, "", "Intimidating Presence: chosen creatures within 30 feet save or are Frightened (Bonus Action)")
		add(combat.EncounterPresence, srd521.PresenceRestoreEntry, "Restore Intimidating Presence by expending a Rage use (no action)")
	}

	// Bard.
	if has(srd521.FeatureBardicInspiration) {
		add(srd521.BardicInspirationGive, "", "Bardic Inspiration: give a die to another creature (Bonus Action)")
	}
	if has(srd521.FeatureFontOfInspiration) {
		for _, level := range slots(false) {
			slot(srd521.FontOfInspirationUse, level, fmt.Sprintf("Font of Inspiration: expend a level %d slot, regain a use (no action)", level))
		}
	}

	// Cleric and Paladin.
	if has(srd521.FeatureLayOnHands) {
		restoring := ""
		if has(srd521.FeatureRestoringTouch) {
			restoring = ", and end conditions"
		}
		for _, touch := range [][2]string{{srd521.LayOnHandsHealMax, "heal yourself as much as the pool allows"}, {"heal-5", "heal 5 Hit Points or another amount, yourself or a companion you touch" + restoring}, {"poison", "remove Poisoned from yourself or a companion you touch (5 points, no healing)"}, {srd521.LayOnHandsHealMax + "+poison", "remove Poisoned, then heal with the rest"}} {
			add(combat.EncounterLayOnHands, touch[0], "Lay On Hands: "+touch[1]+" (Bonus Action)")
		}
	}
	if has(srd521.FeatureChannelDivinity) {
		channel := func(entry, label string) { add(combat.EncounterChannelDivinity, entry, "Channel Divinity: "+label) }
		if srd521.ClericLevel(sheet) > 0 {
			channel(srd521.ChannelDivineSpark+":"+srd521.SparkHeal, "Divine Spark, heal a creature you see within 30 feet (Magic action)")
			channel(srd521.ChannelDivineSpark+":"+srd521.SparkNecrotic, "Divine Spark, Necrotic damage to a creature you see within 30 feet (Magic action)")
			channel(srd521.ChannelDivineSpark+":"+srd521.SparkRadiant, "Divine Spark, Radiant damage to a creature you see within 30 feet (Magic action)")
			channel(srd521.ChannelTurnUndead, "Turn Undead within 30 feet (Magic action)")
			if srd521.ClericLevel(sheet) >= srd521.SearUndeadLevel {
				channel(srd521.ChannelTurnUndead+":"+srd521.SearUndeadOption, "Turn Undead within 30 feet and sear them (Magic action)")
			}
			if has(srd521.ChannelPreserve) {
				channel(srd521.ChannelPreserve, "Preserve Life, share healing among Bloodied creatures within 30 feet (Magic action)")
			}
		}
		if level := srd521.PaladinLevel(sheet); level > 0 {
			channel(srd521.ChannelDivineSense, "Divine Sense, find Celestials, Fiends and Undead within 60 feet for 10 minutes (Bonus Action)")
			if srd521.SensesDivinely(sheet) {
				channel(srd521.DivineSenseLook, "Divine Sense, look again while it lasts (no action)")
			}
			for _, weapon := range held {
				channel(srd521.ChannelSacredWeapon+":"+weapon.ID.String(), "Sacred Weapon, imbue your "+weapon.Name+" as you take the Attack action")
			}
			if level >= srd521.AbjureFoesLevel {
				channel(srd521.ChannelAbjureFoes, "Abjure Foes, visible creatures within 60 feet save or are Frightened (Magic action)")
			}
		}
	}
	if has(srd521.FeatureHolyNimbus) {
		add(combat.EncounterHolyNimbus, "", "Holy Nimbus: imbue your aura with holy power for 10 minutes (Bonus Action)")
		if active("holy-nimbus-active") {
			add(combat.EncounterHolyNimbus, srd521.HolyNimbusDismissEntry, "End your Holy Nimbus (no action)")
		}
		if left(srd521.FeatureHolyNimbus) < 1 && srd521.CastSlotsLeft(sheet, srd521.HolyNimbusSlotLevel) > 0 {
			add(combat.EncounterHolyNimbus, srd521.HolyNimbusRestoreEntry, fmt.Sprintf("Restore Holy Nimbus by expending a level %d spell slot (no action)", srd521.HolyNimbusSlotLevel))
		}
	}

	// Druid.
	for _, c := range sheet.Capabilities {
		if form, ok := strings.CutPrefix(c.ID, "wild-shape-form:"); ok && c.Playable {
			add(combat.EncounterWildShape, form, c.Label+": take the form, equipment merges (Bonus Action)")
			add(combat.EncounterWildShape, form+":"+srd521.EquipmentFall, c.Label+": take the form, equipment falls (Bonus Action)")
			if wears {
				add(combat.EncounterWildShape, form+":"+srd521.EquipmentWear, c.Label+": take the form, keep on the magic items it can wear (Bonus Action)")
			}
		}
	}
	if active("wild-shape-active") {
		add(combat.EncounterWildShape, srd521.WildShapeEndEntry, "Leave Wild Shape (Bonus Action)")
	}
	if has(srd521.FeatureWildResurgence) {
		for _, level := range slots(true) {
			slot(srd521.WildResurgenceUse, level, fmt.Sprintf("Wild Resurgence: expend a level %d slot, regain a Wild Shape use (none left; no action)", level))
		}
		add(srd521.WildResurgenceSlot, "", "Wild Resurgence: expend a Wild Shape use for a level 1 slot (once per Long Rest; no action)")
	}
	if has(srd521.FeatureNatureMagician) {
		for uses := 1; uses <= 4; uses++ {
			plural := "uses"
			if uses == 1 {
				plural = "use"
			}
			slot(srd521.NatureMagicianUse, 2*uses, fmt.Sprintf("Nature Magician: convert %d Wild Shape %s into a level %d slot (once per Long Rest; no action)", uses, plural, 2*uses))
		}
	}
	if has(srd521.FeatureLandsAid) {
		add(combat.EncounterLandsAid, "", "Land's Aid: chosen creatures within 60 feet save or take Necrotic damage, and one regains Hit Points (Magic action; 1 Wild Shape use)")
	}
	if has(srd521.FeatureNaturesSanctuary) {
		add(combat.EncounterSanctuary, "", "Nature's Sanctuary: raise the 15-foot Cube at the ruled point (Magic action; 1 Wild Shape use)")
		add(combat.EncounterSanctuaryMove, "", "Move your Nature's Sanctuary to the newly ruled point (Bonus Action)")
	}

	// Fighter.
	if has(srd521.FeatureSecondWind) {
		add(combat.EncounterSecondWind, "", "Second Wind: regain 1d10 + Fighter level HP (Bonus Action)")
	}
	if has(srd521.FeatureTacticalShift) {
		for _, way := range []string{srd521.TacticalShiftToward, srd521.TacticalShiftAway} {
			for _, feet := range []int{5, 10, 15} {
				add(combat.EncounterSecondWind, srd521.TacticalShiftEntry(way, feet), fmt.Sprintf("Second Wind with Tactical Shift: move %d feet %s the foe", feet, way))
			}
		}
	}
	if has(srd521.ActionSurge) {
		add(srd521.ActionSurge, "", "Action Surge (one extra Action except Magic, once per turn)")
	}

	// Monk.
	if has(srd521.FeatureUncannyMetabolism) && left(srd521.FeatureUncannyMetabolism) > 0 {
		add(combat.EncounterStart, srd521.UncannyMetabolismEntry, "Start ordinary encounter and use Uncanny Metabolism (regain Focus Points and heal)")
	}
	if has(srd521.FeatureMonksFocus) {
		add(combat.EncounterDash, srd521.StepOfTheWindEntry, "Step of the Wind: Dash (Bonus Action)")
		add(combat.EncounterDash, srd521.StepOfTheWindFocusEntry, "Step of the Wind: Disengage and Dash (Bonus Action; 1 Focus Point)")
		add(combat.EncounterDisengage, srd521.PatientDefenseEntry, "Patient Defense: Disengage (Bonus Action)")
		add(combat.EncounterDisengage, srd521.PatientDefenseFocusEntry, "Patient Defense: Disengage and Dodge (Bonus Action; 1 Focus Point)")
	}
	if has(srd521.FeatureWholenessOfBody) {
		add(combat.EncounterWholeness, "", "Wholeness of Body (Bonus Action; heal yourself)")
	}
	if has(srd521.FeatureSuperiorDefense) {
		add(combat.EncounterSuperior, "", "Superior Defense (start of your turn; 3 Focus Points)")
	}
	if has(srd521.FeatureQuiveringPalm) && sheet.QuiveringPalm != nil {
		add(combat.EncounterEndPalm, "", "End Quivering Palm harmlessly (no action)")
		add(combat.EncounterEndPalm, srd521.PalmDetonateEntry, "Detonate Quivering Palm (action; 10d12 Force, Constitution save for half)")
		add(combat.EncounterEndPalm, srd521.PalmDetonateAttackEntry, "Detonate Quivering Palm (forgo one attack of the Attack action)")
	}

	// Ranger.
	if has(srd521.FeatureTireless) {
		add(srd521.TirelessKind, "", "Tireless: gain 1d8 + Wisdom Temporary Hit Points (Magic action)")
	}
	if has(srd521.FeatureNaturesVeil) {
		add(combat.EncounterNaturesVeil, "", "Nature's Veil: Invisible until the end of your next turn (Bonus Action)")
	}

	// Rogue.
	if has(srd521.FeatureCunningAction) {
		add(combat.EncounterDash, combat.CunningActionEntry, "Cunning Action: Dash (Bonus Action)")
		add(combat.EncounterDisengage, combat.CunningActionEntry, "Cunning Action: Disengage (Bonus Action)")
		add(combat.EncounterHide, combat.CunningActionEntry, "Cunning Action: Hide (Bonus Action)")
	}
	if srd521.FastHands(sheet) {
		for _, task := range srd521.SleightTasks() {
			with := ""
			if task.Tools {
				with = " with Thieves' Tools"
			}
			add(combat.EncounterSleight, task.Entry(true), "Fast Hands: "+strings.ToLower(task.Label[:1])+task.Label[1:]+with+" (Bonus Action)")
		}
	}
	if has(srd521.FeatureSteadyAim) {
		add(combat.EncounterSteadyAim, "", "Steady Aim: Advantage on your next attack roll this turn; Speed 0 (Bonus Action, before moving)")
	}

	// Sorcerer.
	if has(srd521.FeatureInnateSorcery) {
		add(combat.EncounterInnateSorcery, "", "Innate Sorcery: activate for 1 minute (Bonus Action)")
	}
	if has(srd521.FeatureFontOfMagic) {
		for _, level := range slots(true) {
			slot(srd521.FlexibleToPoints, level, fmt.Sprintf("Flexible Casting: expend a level %d slot for Sorcery Points (no action)", level))
		}
		for level := 1; level <= 5; level++ {
			slot(srd521.FlexibleToSlot, level, fmt.Sprintf("Flexible Casting: create a level %d slot from Sorcery Points (Bonus Action)", level))
		}
	}
	if has(srd521.FeatureDragonWings) {
		add(combat.EncounterDragonWings, "", "Dragon Wings: manifest for 1 hour, 60-foot Fly Speed (Bonus Action)")
		if active("dragon-wings-active") {
			add(combat.EncounterDragonWings, srd521.DragonWingsDismissEntry, "Dismiss Dragon Wings (no action)")
		}
		if left(srd521.FeatureDragonWings) < 1 && left("sorcery-points") >= 3 {
			add(combat.EncounterDragonWings, srd521.DragonWingsRestoreEntry, "Restore the Dragon Wings use for 3 Sorcery Points (no action)")
		}
	}

	// Warlock.
	if has(srd521.FeatureMagicalCunning) {
		slots := "up to half your"
		if has(srd521.FeatureEldritchMaster) {
			slots = "all your expended"
		}
		add(srd521.FeatureMagicalCunning, "", "Magical Cunning: a 1-minute rite regains "+slots+" Pact Magic slots (once per Long Rest)")
	}

	if has(srd521.FeatureGazeTwoMinds) {
		add(combat.EncounterGaze, combat.GazeLink, "Gaze of Two Minds: touch a companion and perceive through its senses until the end of your next turn (Bonus Action)")
		add(combat.EncounterGaze, combat.GazeKeep, "Gaze of Two Minds: keep your link until the end of your next turn (Bonus Action)")
	}

	// Epic Boons.
	if srd521.HasFeat(sheet, srd521.FeatBoonOfTheNightSpirit) {
		add(combat.EncounterNightSpirit, "", "Merge with Shadows: Invisible in Dim Light or Darkness (Bonus Action)")
	}
	if srd521.HasFeat(sheet, srd521.FeatBoonOfDimensionalTravel) {
		add(combat.EncounterBlinkSteps, "", "Blink Steps: teleport up to 30 feet right after an Attack or Magic action (no action)")
	}
	return out
}
