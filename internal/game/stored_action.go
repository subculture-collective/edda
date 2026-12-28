package game

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// MartialTarget is a server-only, explicitly ordinary fixture target.
type MartialTarget struct {
	BanditAdmission *BanditAdmissionJoin `json:"-"`

	Horse  *combat.HorseFacts `json:",omitempty"`
	ID     uuid.UUID
	Name   string
	HP     int
	Space  combat.Space
	Tactic string
	Bandit *srd521.BanditProfile
	Beast  *srd521.BeastProfile
	// Foe is a roster stat block (docs/foe-roster.md).
	Foe *srd521.FoeStatBlock `json:",omitempty"`
	// SpentUses names the roster foe's per-day actions it has used and not
	// yet recovered.
	SpentUses []string `json:",omitempty"`
	// Group is the declared encounter group: starting an encounter with one
	// member brings in every legal member of its group.
	Group string `json:",omitempty"`
	// Ally marks a friendly NPC declared on the player's side ("side":
	// "ally"). It is never a target; it joins its group's encounter.
	Ally bool `json:",omitempty"`
	// Summon is the creature's bond to the caster's spell, for a creature the
	// player summoned and still controls. It joins the player's encounters as
	// an ally, whatever their group (summons.go).
	Summon *srd521.Summon `json:",omitempty"`
	// KnockOut is the creature's knock-out and its Short Rest (knock_out.go).
	KnockOut *srd521.KnockOutRecord `json:",omitempty"`
	// Shape is the Beast a live Polymorph makes of the creature as it joins a fight.
	Shape *combat.ShapeFacts `json:",omitempty"`
	// WisdomRevision fingerprints a Wisdom saving throw ruling, so a changed
	// one needs a new preview. The ruling itself stays server-only.
	WisdomRevision string `json:",omitempty"`

	// PhysicalRevision does the same for the Strength and Dexterity ruling.
	PhysicalRevision string `json:",omitempty"`

	targetFacts, wisdomRuling, physicalRuling, summoned []byte
	// actorSize is the player character's own size, or "" when none is recorded.
	actorSize string
}

// StoredAction adds persisted equipment and legal fixture targets to preparation.
// Only its Preview is public. Targets deliberately exclude arbitrary NPC stats.
type StoredAction struct {
	// Ruled is a plain check or save with what the storyteller said about it.
	Ruled *srd521.Check `json:"-"`
	// apart are the creatures that the Ethereal Plane's border keeps from the
	// actor.
	apart map[uuid.UUID]bool
	Burst *BurstPlan `json:"-"`
	// Breath is who stands in the area of a Dragonborn's Breath Weapon.
	Breath     *CohortArea     `json:"-"`
	HealersKit *HealersKitPlan `json:"-"`
	Gear       *GearPlan       `json:"-"`
	// Warning is the Weapon of Warning within reach as a fight starts.
	Warning          *MagicAtHand          `json:"-"`
	TerrainDiscovery *TerrainDiscoveryPlan `json:"-"`
	MajorObservation *MajorObservationPlan `json:"-"`
	IllusionStudy    *IllusionStudyPlan    `json:"-"`
	SwimHour         *PreparedSwimHour     `json:"-"`
	MovementRuling   *MovementRuling       `json:"-"`
	Passage          *combat.Passage       `json:"-"`
	// LongJump is an ordinary Long Jump; farthestJump is how far the character gets now.
	LongJump *LongJump `json:"-"`
	// Sleight is a lock, a trap or a pocket worked on in a fight.
	Sleight              *Sleight `json:"-"`
	farthestJump         int
	SceneWeather         *ScenePrecipitation `json:"-"`
	OilMembership        *OilSquareRuling
	SeemingObservation   *SeemingObservationPlan  `json:"-"`
	SeemingDismiss       *SeemingDismissPlan      `json:"-"`
	Gaze                 *GazePlan                `json:"-"`
	DisguiseObservation  *DisguiseObservationPlan `json:"-"`
	ProgrammedDiscovery  *ProgrammedDiscoveryPlan `json:"-"`
	AmmoStore            *AmmoStorePlan
	AmmoRecovery         *AmmoRecoveryPlan
	MissileClock         *MissileClock
	ResourcefulRecipient uuid.UUID                  `json:"-"`
	CampaignBackground   *srd521.CampaignBackground `json:"-"`
	AlignmentApproved    bool                       `json:"-"`
	Tactical             *TacticalWindow
	// Heroic is the open Heroic Inspiration window a use or decline resolves.
	Heroic        *srd521.HeroicWindow
	HeroicWarrior *srd521.HeroicWarriorWindow
	// Gathering is where a class feature acts outside a fight, and Company who is within its
	// reach there (gathering.go).
	Gathering *combat.Encounter `json:"-"`
	Company   []CohortTarget    `json:"-"`
	// DivineSense is what the storyteller said that a Paladin's Divine Sense finds.
	DivineSense *DivineSenseRuling `json:"-"`
	// Palm is the creature under a Quivering Palm that is in no fight here.
	Palm *PalmCreature `json:"-"`
	// FailedSave is the failed declared saving throw a choice settles.
	FailedSave     *srd521.FailedSave
	HealingTargets []HealingTarget
	// Inspiration is the recipients a Bardic Inspiration die may go to.
	Inspiration []InspirationTarget
	// Species is what a species action does.
	Species   *SpeciesPlan `json:"-"`
	Equipment *srd521.EquipmentReceipt
	Build     *srd521.Build
	Clock     int
	Preview   *ActionPreview
	Targets   []MartialTarget
	// Allies are the legal allies an encounter start brings in with their
	// group.
	Allies        []MartialTarget `json:",omitempty"`
	Quantity      int
	Potion        srd521.HealingPotion `json:"-"`
	Encounter     *combat.Encounter
	Sight         *combat.Sight
	Magic         []srd521.DetectMagicSubject
	Concentration *srd521.Concentration
	LightObjects  []LightObject
	// Scroll is the Spell Scroll Light or Bless is cast from. A cohort spell
	// keeps its own on its plan.
	Scroll    *ItemCast
	JumpCasts map[uuid.UUID][]uuid.UUID `json:"-"`
	// EndsPotionMist says leaving Gaseous Form ends a potion's, with a Bonus Action.
	EndsPotionMist bool
	// WindWalk is who changes form with a WindWalkTurn.
	WindWalk  *WindWalkPlan `json:"-"`
	Light     *srd521.LightEffect
	LightItem string
	// LightFocus is a held focus that supplies this one Light.
	LightFocus    bool
	Door          *KnownDoor
	Fall          *DeclaredFall
	SaveDamage    *DeclaredSaveDamage
	Travel        []TravelOption
	TravelParty   *TravelParty        `json:"-"`
	TravelMounts  []MountBinding      `json:"-"`
	TravelMembers []TravelPartyMember `json:"-"`
	// Cohort is the server-only part of a spell cohort cast.
	Cohort        *CohortPlan
	SeekingTarget *CohortTarget `json:"-"`
	// MagicWeapon is the attacking weapon's bonus from a live Magic Weapon
	// spell, or its own when MagicItem names the family of the magic item it is.
	MagicWeapon int
	MagicItem   string
	// WeaponItem is the named magic weapon the attack is made with, whose magic
	// works for this character (srd521.ActiveWeaponItem), or nil.
	WeaponItem *srd521.WeaponItemReceipt
	// SacredWeapon is the live Sacred Weapon bonus to its attack rolls.
	SacredWeapon int
	// Shillelagh says the attacking Club or Quarterstaff carries the
	// attacker's live Shillelagh; PoisonersKit that the attacker has a
	// Poisoner's Kit on its person.
	Shillelagh bool
	// MartialArts says a Monk's Martial Arts changes this Monk weapon's attack.
	MartialArts  bool
	PoisonersKit bool
	// PactWeapon says the attacking weapon is the Warlock's bonded Pact of
	// the Blade weapon.
	PactWeapon bool
	// Weapon is the attacking weapon's SRD id: the Fighter's longsword or the
	// isolated Rogue's dagger.
	Weapon string
	// Drawn says the attack draws its weapon, which no hand held before.
	// Spare is how many of the weapon's stack are not thrown away.
	Drawn bool
	Spare int
	// Hands is the previewed change of what the character holds.
	Hands *HandsPlan
	// Worn is the plan of putting on or taking off a ring, cloak or other
	// worn magic item.
	Worn *WornPlan
	// Check the Lance after refreshing the encounter's public members.
	lance        *lanceGrip
	MountedLance bool
	// Ammo is the stack of ammunition the attack spends one piece of, if the
	// weapon needs any.
	Ammo *AmmoPlan
	// Counterspell is the eligible reactor: of a Cure Wounds self cast it will
	// suspend, or of the pending attempt a decision closes.
	Counterspell *CounterspellReactor
	// HolySymbol reports the owned priced Material component of a Bless cast.
	HolySymbol bool
	OilDouse   *OilDousePlan `json:"-"`
	// SelfName names the caster when it is one of its own spell's recipients.
	SelfName string
	Economy  *EconomyPlan
	Load     *LoadPlan
	Backpack *BackpackPlan
	Work     *CraftWorkPlan
	// CreationChoice is the previewed starting equipment or subclass.
	CreationChoice *srd521.CreationChoiceReceipt
	// FeatChoice is the previewed feat selection saved on confirmation.
	FeatChoice *srd521.SelectedFeat
	// Item is the item an item action uses or attunes to.
	Item *ItemPlan

	// encounterMembers are the encounter's currently legal creatures.
	encounterMembers []MartialTarget
}

// PrepareStoredAction is shared by API preparation and transactional confirmation.
// The narrow fixture is a one-handed longsword against a colocated, previously
// encountered unarmored target explicitly assigned to this actor at five feet.
func prepareStoredActionBase(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock, zeroHP bool, initiative ...bool) (*StoredAction, error) {
	if intent.FastHands && (intent.Kind != srd521.SpellCast || intent.ItemID == uuid.Nil || intent.Into != uuid.Nil) {
		return &StoredAction{Preview: &ActionPreview{Intent: intent, Targets: []ActionTarget{}, Reason: srd521.FastHandsNeedsAction}}, nil
	}
	if intent.Kind == srd521.TacticalMind {
		return prepareTacticalMind(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == srd521.HeroicWarrior {
		return prepareHeroicWarrior(ctx, database, campaign, pc, intent)
	}
	if intent.Kind == srd521.HeroicInspiration {
		return prepareHeroicInspiration(ctx, database, campaign, pc, intent)
	}
	if IsLightIntent(intent) {
		return prepareLight(ctx, database, campaign, pc, intent, lock)
	}
	if srd521.IsEquipment(intent.Kind) {
		return prepareEquipment(ctx, database, campaign, pc, intent, lock)
	}
	if srd521.IsCreationChoice(intent.Kind) {
		return prepareCreationChoice(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == srd521.AdvanceLevel {
		return prepareAdvancement(ctx, campaign, pc, intent)
	}
	if intent.Kind == srd521.LongRest {
		return prepareResourceful(ctx, database, campaign, pc, intent, lock)
	}
	if srd521.IsLifecycle(intent.Kind) || intent.Kind == srd521.HunterChoice || srd521.IsWeaponMasteryChoice(intent.Kind) {
		return prepareLifecycle(ctx, campaign, pc, intent)
	}
	if intent.Kind == srd521.DetectMagicStudy {
		return prepareDetectMagic(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Into != uuid.Nil {
		return prepareStoring(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == srd521.SpellCast {
		if srd521.IsClassBlessEntry(intent.EntryID) || intent.EntryID == srd521.BlessSpell && intent.ItemID != uuid.Nil {
			return prepareBless(ctx, database, campaign, pc, intent, lock)
		}
		cast := intent
		var prey string
		cast.EntryID, prey = srd521.SplitSuperiorPrey(intent.EntryID)
		stored, err := prepareStoredSpell(ctx, database, campaign, pc, cast, lock)
		if err != nil || stored == nil || stored.Preview == nil {
			return stored, err
		}
		if stored.Preview.Available {
			encounter, err := ReadEncounter(ctx, database, campaign.ID)
			if err != nil {
				return nil, err
			}
			clock, err := ReadSpellClock(ctx, database, campaign.ID)
			if err != nil {
				return nil, err
			}
			offerSpellPrey(stored.Preview, pc, encounter, clock, cast.EntryID, prey)
		}
		stored.Preview.Intent.EntryID = intent.EntryID
		return stored, nil
	}
	if intent.Kind == srd521.ItemUse && strings.Contains(intent.EntryID, ":lamp-") {
		return prepareLamp(ctx, database, campaign, pc, intent, lock)
	}
	if srd521.IsItemActivation(intent.Kind) {
		return prepareItemActivation(ctx, database, campaign, pc, intent, lock)
	}
	if intent.Kind == srd521.ConsumableUse {
		return prepareConsumable(ctx, database, campaign, pc, intent, lock)
	}
	baseIntent := intent
	if intent.Kind == srd521.MartialAttack {
		baseIntent = ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "strength"}
	}
	preview, err := prepareCharacterAction(ctx, campaign, pc, baseIntent, zeroHP)
	if err != nil {
		return nil, err
	}
	result := &StoredAction{Preview: preview}
	if intent.Kind != srd521.MartialAttack {
		return result, nil
	}
	preview.Intent = intent
	if !preview.Available {
		return result, nil
	}
	preview.Available = false
	preview.Reason = "Choose a weapon you own and a creature the GM has ruled on."
	if intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		return result, nil
	}
	entry, options, ok := srd521.ParseWeaponEntry(intent.EntryID)
	if !ok {
		return result, nil
	}
	itemID, err := uuid.Parse(entry)
	if err != nil {
		return result, nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	var properties []byte
	var updated time.Time
	var stack int
	var equipped bool
	rows, err := database.Query(ctx, `SELECT properties,updated_at,quantity,equipped FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND item_type='weapon' AND quantity>0`+locking, db.ToPgUUID(itemID), db.ToPgUUID(campaign.ID), db.ToPgUUID(pc.ID))
	if err != nil {
		return nil, err
	}
	found := rows.Next()
	if found {
		err = rows.Scan(&properties, &updated, &stack, &equipped)
	}
	rows.Close()
	if err != nil {
		return nil, err
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if !found {
		return result, nil
	}
	table, known := srd521.HandWeapon(properties)
	if !known {
		return result, nil
	}
	// +two-hands and +throw change the weapon this attack rolls.
	weapon := srd521.AttackWeapon(table, options)
	result.Weapon = table.ID
	result.Drawn = !equipped
	result.Spare = stack - ThrownAway(properties)
	result.Targets, err = readMartialTargets(ctx, database, campaign, pc, lock, initiative...)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal([]any{preview.ExpectedRevision, itemID, properties, updated, result.Targets})
	if err != nil {
		return nil, err
	}
	preview.ExpectedRevision = fmt.Sprintf("martial-v1:%x", sha256.Sum256(encoded))
	if options.Finesse != "" {
		data, err := json.Marshal([]string{preview.ExpectedRevision, intent.EntryID})
		if err != nil {
			return nil, err
		}
		preview.ExpectedRevision = fmt.Sprintf("dagger-finesse-v1:%x", sha256.Sum256(data))
	}
	if len(result.Targets) == 0 {
		return result, nil
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil, err
	}
	now, err := ReadSpellClock(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if options.TrueStrike != "" {
		if !equipped {
			preview.Reason = "True Strike must use the equipped weapon in its own attack."
			return result, nil
		}
		reason, err := readTrueStrikeScroll(ctx, database, campaign, pc, result, sheet, intent.ItemID, lock)
		if err != nil {
			return nil, err
		}
		if reason == "" {
			reason = trueStrikeReason(pc.Stats, sheet, pc.Level, weapon, properties, result.Scroll, now)
		}
		if reason != "" {
			preview.Reason = reason
			return result, nil
		}
		if result.Scroll != nil {
			data, err := json.Marshal([]any{preview.ExpectedRevision, result.Scroll})
			if err != nil {
				return nil, err
			}
			preview.ExpectedRevision = fmt.Sprintf("scroll-v1:%x", sha256.Sum256(data))
		}
	} else if srd521.WeaponAttackerClass(sheet) == "" {
		preview.Reason = "Edda doesn't know this character's weapon training, so it can't roll weapon attacks."
		return result, nil
	}
	if reason := srd521.WeaponPlayableReason(weapon); reason != "" {
		preview.Reason = reason
		return result, nil
	}
	if weapon.ID == srd521.Torch && !torchBurns(properties, now) {
		preview.Reason = "The Torch isn't burning, so it is no weapon."
		return result, nil
	}
	if reason := srd521.WeaponChoiceReason(table, options); reason != "" {
		preview.Reason = reason
		return result, nil
	}
	// A thrown weapon is out of the hand until the fight ends; the rest of a
	// stack is still there.
	if result.Spare < 1 {
		preview.Reason = fmt.Sprintf("Every %s you carry is thrown: you can pick it up when the fight ends.", weapon.Name)
		return result, nil
	}
	if result.Ammo, preview.Reason, err = ReadAmmunition(ctx, database, campaign.ID, pc.ID, weapon, options.Shot, lock); err != nil {
		return nil, err
	} else if preview.Reason != "" {
		return result, nil
	}
	if result.Ammo != nil {
		data, err := json.Marshal([]any{preview.ExpectedRevision, result.Ammo})
		if err != nil {
			return nil, err
		}
		preview.ExpectedRevision = fmt.Sprintf("martial-ammo-v1:%x", sha256.Sum256(data))
	}
	held, err := ReadHeldObjects(ctx, database, campaign.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	if result.Drawn {
		reason, err := drawReason(ctx, database, campaign.ID, pc.ID, itemID, weapon, options, held, preview, lock)
		if err != nil {
			return nil, err
		}
		if reason != "" {
			preview.Reason = reason
			return result, nil
		}
		// From here on the weapon is in a hand.
		if !options.Throw {
			held.Drop = append(slices.Clone(held.Drop), HeldItem{ID: itemID, Name: weapon.Name})
		}
	}
	// The ammunition property loads a one-handed weapon as part of the
	// attack, but still requires an actual other free hand (SRD p.90).
	if result.Ammo != nil && !weapon.TwoHanded() {
		encounter, err := ReadEncounter(ctx, database, campaign.ID)
		if err != nil {
			return nil, err
		}
		var grappling []string
		if encounter != nil && encounter.Status == "active" {
			grappling = GrapplingHands(encounter, pc.ID)
		}
		if _, err := FreeHand(held, grappling); err != nil {
			preview.Reason = "Loading this one-handed ammunition weapon needs another known free hand."
			return result, nil
		}
		data, err := json.Marshal([]any{preview.ExpectedRevision, held, grappling})
		if err != nil {
			return nil, err
		}
		preview.ExpectedRevision = fmt.Sprintf("ammo-load-hand-v1:%x", sha256.Sum256(data))
	}
	others, shield := 0, held.BuildShield
	for _, h := range held.Drop {
		switch {
		case h.Shield:
			shield = true
		case h.ID != itemID:
			others++
		}
	}
	if weapon.TwoHandedException == "unless-mounted" {
		result.lance = &lanceGrip{weapon: weapon, sheet: sheet, others: others, shield: shield}
	} else if reason := srd521.WeaponHandsReason(weapon, others, shield); reason != "" {
		preview.Reason = reason
		return result, nil
	}
	// A Monk that wields only Monk weapons attacks with Martial Arts.
	martialNote := ""
	if srd521.IsMonkFixture(sheet) {
		martialNote = srd521.MartialArtsReason(sheet, weapon, held.notMonkWeapon() == nil)
		if result.MartialArts = martialNote == ""; result.MartialArts {
			weapon = srd521.MonkAttack(sheet, weapon)
			martialNote = fmt.Sprintf("Martial Arts: this Monk weapon rolls your Martial Arts die (1d%d) when it is larger than the weapon's own, and uses the higher of Strength and Dexterity.", srd521.MartialArtsDie(sheet.MonkLevel))
		}
		data, err := json.Marshal([]any{preview.ExpectedRevision, result.MartialArts})
		if err != nil {
			return nil, err
		}
		preview.ExpectedRevision = fmt.Sprintf("martial-arts-v1:%x", sha256.Sum256(data))
	}
	pact := srd521.ReadPactMark(properties)
	if pact.Bonded && srd521.DecodePactAway(properties).Lapsed(now) {
		// More than 5 feet away for a minute ends the bond: a conjured weapon is gone.
		if !pact.Magic {
			preview.Reason = "Your pact weapon is gone: it was more than 5 feet away from you for 1 minute, which ends the bond."
			return result, nil
		}
		pact.Bonded = false
	}
	var modifier srd521.Value
	if options.TrueStrike != "" {
		modifier, err = srd521.TrueStrikeModifier(sheet, weapon, pact.Bonded)
	} else {
		modifier, err = srd521.WeaponModifier(sheet, weapon)
	}
	if err != nil {
		preview.Reason = err.Error()
		return result, nil
	}
	magic, _ := srd521.ReadMagicItem(properties)
	quelled := srd521.Quelled(pc.Stats)
	if _, active := srd521.ActiveWeaponItem(properties); active && !quelled {
		result.WeaponItem = srd521.NewWeaponItem(magic, itemID.String())
	}
	if options.Speed {
		if reason := srd521.SpeedAttackReason(result.WeaponItem); reason != "" {
			preview.Reason = reason
			return result, nil
		}
	}
	if quelled {
		// Neither a magic weapon nor a spell on it does anything in an Antimagic Field.
	} else if result.MagicWeapon = srd521.WeaponBonus(properties); result.MagicWeapon > 0 {
		result.MagicItem = magic.Family
		if magic.Base == "" {
			// A staff's bonus is a magic weapon's.
			result.MagicItem = srd521.MagicWeaponFamily
		}
	} else {
		result.MagicWeapon = MagicWeaponBonus(properties, now)
	}
	if result.MagicWeapon > 0 {
		bonus := srd521.MagicWeaponTerm(result.MagicWeapon, result.MagicItem)
		modifier.Derivation = append(modifier.Derivation, bonus)
		modifier.Value += bonus.Value
	}
	if result.Ammo != nil && quelled {
		result.Ammo.Magic = nil
	}
	if bonus := result.Ammo.Shot().Term(); bonus.Value > 0 {
		modifier.Derivation = append(modifier.Derivation, bonus)
		modifier.Value += bonus.Value
	}
	// A live Sacred Weapon adds the Charisma modifier, at least +1, to this
	// weapon's attack rolls, and to its attack modifier here.
	if effect := srd521.DecodeSacredWeapon(properties); effect.Live(pc.ID.String(), now) && srd521.SacredWeaponImbuable(table.ID) {
		result.SacredWeapon = srd521.SacredWeaponAttackBonus(sheet)
		bonus := srd521.SacredWeaponTerm(result.SacredWeapon)
		modifier.Derivation = append(modifier.Derivation, bonus)
		modifier.Value += bonus.Value
	}
	if options.Sacred && result.SacredWeapon == 0 {
		preview.Reason = "Radiant damage needs a live Sacred Weapon on this weapon."
		return result, nil
	}
	mastery, ordinaryMastery, err := srd521.WeaponMasteryForStrike(sheet, pc.Stats, table.ID, options.TacticalMaster)
	if err != nil {
		preview.Reason = err.Error()
		return result, nil
	}
	// A live Shillelagh on this weapon changes the attack and its damage.
	result.Shillelagh = ShillelaghLive(properties, table.ID, pc.ID, now) && !weapon.Ranged() && !quelled
	var abilityNote string
	if result.Shillelagh {
		if ability := srd521.ShillelaghAbility(sheet); ability != "" {
			changed, err := srd521.ShillelaghModifier(sheet, weapon, ability)
			if err != nil {
				preview.Reason = err.Error()
				return result, nil
			}
			modifier = changed
			if result.MagicWeapon > 0 {
				bonus := srd521.MagicWeaponTerm(result.MagicWeapon, result.MagicItem)
				modifier.Derivation = append(modifier.Derivation, bonus)
				modifier.Value += bonus.Value
			}
			abilityNote = fmt.Sprintf(" It uses your %s modifier, not Strength, for the attack and damage rolls.", strings.ToLower(srd521.AbilityLabel(ability)))
		}
	}
	// The bonded pact weapon: proficiency, and Charisma when it is higher.
	if result.PactWeapon = pact.Bonded && !result.Shillelagh && srd521.PactWeaponBonded(sheet, weapon.ID); result.PactWeapon {
		if modifier, err = srd521.PactWeaponModifier(sheet, weapon); err != nil {
			preview.Reason = err.Error()
			return result, nil
		}
		if result.MagicWeapon > 0 {
			bonus := srd521.MagicWeaponTerm(result.MagicWeapon, result.MagicItem)
			modifier.Derivation = append(modifier.Derivation, bonus)
			modifier.Value += bonus.Value
		}
	}
	if slices.Contains(options.Cunning, srd521.CunningPoison) {
		if result.PoisonersKit, err = HasItem(ctx, database, campaign.ID, pc.ID, srd521.PoisonersKitID); err != nil {
			return nil, err
		}
	}
	if reason := weaponOptionsReason(sheet, weapon, mastery, options, result.PoisonersKit, result.Shillelagh, result.PactWeapon); reason != "" {
		preview.Reason = reason
		return result, nil
	}
	if reason := srd521.WeaponStrikeReason(sheet, weapon, options, srd521.AttackAbility(sheet, weapon, srd521.IncomingAttack{PactWeapon: result.PactWeapon, SpellAbility: result.attackSpell(sheet, intent.EntryID)})); reason != "" {
		preview.Reason = reason
		return result, nil
	}
	minorSlot := srd521.MinorElementalsSlot(sheet.Concentration, now)
	if options.Elemental != "" && minorSlot == 0 {
		preview.Reason = "Conjure Minor Elementals' extra damage needs the spell live: cast it and keep concentrating on it."
		return result, nil
	}
	preview.Modifier = &modifier
	preview.Available = true
	preview.Reason = ""
	preview.Choices = result.Ammo.shotChoices(intent.Kind, intent.EntryID)
	preview.Options = []string{weaponOption(sheet, weapon)}
	if martialNote != "" {
		preview.Options = append(preview.Options, martialNote)
	}
	if bow := sheet.BowItem(weapon); bow.Value > 0 {
		preview.Options = append(preview.Options, fmt.Sprintf("%s: +%d to the damage roll.", bow.Label, bow.Value))
	}
	if result.Drawn {
		note := fmt.Sprintf("You draw the %s as part of this attack and hold it afterwards.", weapon.Name)
		if options.Throw {
			note = fmt.Sprintf("You draw the %s as part of this throw.", weapon.Name)
		}
		preview.Options = append(preview.Options, note)
	}
	preview.Costs = []ActionCost{{ResourceID: "attack-action", Amount: 1}}
	switch {
	case options.TrueStrike != "":
		preview.Costs = []ActionCost{{ResourceID: "magic-action", Amount: 1}}
		if result.Scroll != nil {
			preview.Costs = append(preview.Costs, ActionCost{ResourceID: "item:" + result.Scroll.ID.String(), Amount: 1})
			preview.Options = append(preview.Options, result.scrollOption(sheet)...)
		}
	case options.Nick:
		preview.Costs = nil
		preview.Options = append(preview.Options, "Nick: the Light property's extra attack, made as part of the Attack action you took this turn, without the Bonus Action. It needs a different Light weapon from the one that attack used, once per turn, and its damage adds no positive ability modifier.")
	case options.Light:
		preview.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
		preview.Options = append(preview.Options, "Light: one extra attack with your Bonus Action, after attacking with a different Light weapon as part of the Attack action this turn, once per turn. Its damage adds no positive ability modifier.")
	case options.Speed:
		preview.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
		preview.Options = append(preview.Options, "Scimitar of Speed: one attack with your Bonus Action, with its full damage.")
	}
	if options.Extra() {
		preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/weapons/properties/light")
	}
	preview.CostStatus = "fixture-only"
	preview.SourceIDs = []string{"srd-5.2.1:content/d20-tests/attack-rolls", weapon.SourceID, "srd-5.2.1:content/damage/critical-hits"}
	if bow := sheet.BowItem(weapon); bow.Value > 0 {
		preview.SourceIDs = append(preview.SourceIDs, bow.SourceID)
	}
	if result.MartialArts {
		preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/monk/martial-arts")
	}
	if options.TrueStrike != "" {
		preview.SourceIDs = append(preview.SourceIDs, srd521.SourceID(srd521.TrueStrikeSpell))
		if result.Scroll != nil {
			preview.SourceIDs = append(preview.SourceIDs, result.Scroll.Casting.Source)
		}
		if n := srd521.TrueStrikeRadiantDice(result.TrueStrikeLevel(pc.Level)); n > 0 {
			preview.Options = append(preview.Options, fmt.Sprintf("On a hit: +%dd6 Radiant damage regardless of the weapon damage type (twice those dice on a critical hit).", n))
		}

		preview.Options = append(preview.Options, "True Strike: one Magic action; the equipped weapon uses "+srd521.AbilityLabel(sheet.Spellcasting.Ability)+" for its attack and damage. Somatic gestures, no voice, slot, or extra Attack action.")
	}
	if note, source := srd521.ChampionCriticalPreview(sheet); note != "" {
		preview.Options = append(preview.Options, note)
		preview.SourceIDs = append(preview.SourceIDs, source)
	}
	if heavy := srd521.HeavyDisadvantage(sheet, weapon); heavy != "" {
		preview.Options = append(preview.Options, "Disadvantage: "+heavy+".")
		preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/weapons/properties/heavy")
	}
	armored := srd521.IncomingAttack{PactWeapon: result.PactWeapon, SpellAbility: result.attackSpell(sheet, intent.EntryID)}
	if sources := sheet.HinderWeaponAttack(&armored, weapon); len(sources) > 0 {
		preview.Options = append(preview.Options, "Disadvantage: "+strings.Join(armored.Disadvantage, "; ")+".")
		preview.SourceIDs = append(preview.SourceIDs, sources...)
	}
	if srd521.HasFeature(sheet, srd521.FeatureSneakAttack) && (weapon.Has("finesse") || weapon.Ranged()) {
		preview.Options = append(preview.Options, fmt.Sprintf("Sneak Attack: once per turn in an encounter, a hit with Advantage (and no Disadvantage) deals an extra %dd6 %s damage, doubled on a Critical Hit. So does a hit without Disadvantage while an ally of yours that is not Incapacitated is ruled within 5 feet of the target.", srd521.SneakAttackDice(srd521.RogueLevel(sheet)), weapon.Damage.Type))
		preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/rogue/sneak-attack")
	}
	if len(options.Cunning) > 0 {
		preview.Options = append(preview.Options, cunningPreview(sheet, options.Cunning))
		preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/rogue/cunning-strike")
		if len(options.Cunning) > 1 {
			preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/rogue/improved-cunning-strike")
		}
		for _, effect := range options.Cunning {
			if effect == srd521.CunningDaze || effect == srd521.CunningKnockOut || effect == srd521.CunningObscure {
				preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/rogue/devious-strikes")
				break
			}
		}
	}
	if result.Shillelagh {
		dice, sides := srd521.ShillelaghDie(pc.Level)
		damage := weapon.Damage.Type
		if options.Force {
			damage = "force"
		}
		preview.Options = append(preview.Options, fmt.Sprintf("Shillelagh: this weapon deals %dd%d %s damage in place of its own die.%s", dice, sides, damage, abilityNote))
		preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/spells/shillelagh")
	}
	if minorSlot > 0 {
		note := elementalsNote(sheet, now, options.Elemental)
		if options.Elemental == "" {
			note += " For another type add +elemental-acid, +elemental-cold, +elemental-fire or +elemental-lightning to this attack."
		}
		preview.Options = append(preview.Options, note)
		preview.SourceIDs = append(preview.SourceIDs, srd521.MinorElementalsSource)
	}
	if options.Divine != "" {
		preview.Options = append(preview.Options, fmt.Sprintf("Divine Strike: once on your turn in an encounter, a hit deals an extra %dd8 %s damage, doubled on a Critical Hit.", srd521.DivineStrikeDice(srd521.ClericLevel(sheet)), options.Divine))
		preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/cleric/blessed-strikes")
	}
	if options.Primal != "" {
		preview.Options = append(preview.Options, fmt.Sprintf("Primal Strike: once on your turn in an encounter, a hit deals an extra %dd8 %s damage, doubled on a Critical Hit.", srd521.PrimalStrikeDice(srd521.DruidLevel(sheet)), options.Primal))
		preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/druid/elemental-fury")
	}
	if srd521.HasHunterFeature(sheet, srd521.FeatureColossusSlayer) {
		preview.Options = append(preview.Options, "Colossus Slayer: once per turn, a hit on a creature that is missing Hit Points deals an extra 1d8 damage of the weapon's type, doubled on a Critical Hit.")
		preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:character/choice/ranger/hunter/hunters-prey")
	}
	if options.SuperiorPrey != "" {
		preview.Options = append(preview.Options, fmt.Sprintf("Superior Hunter's Prey: once per turn, when this attack damages the creature your Hunter's Mark is on, the chosen different creature within 30 feet of it takes %s Force damage. No attack roll and no extra cost.", map[int]string{6: "1d6", 10: "1d10"}[srd521.HuntersMarkDieOf(sheet)]))
		preview.SourceIDs = append(preview.SourceIDs, srd521.SuperiorHuntersPreySource)
	}
	if options.Horde != "" {
		preview.Options = append(preview.Options, "Horde Breaker: once on each of your turns, this attack is followed by another with the same weapon against the chosen different creature within 5 feet of the first target and within the weapon's range, one you have not attacked this turn. It costs no extra action and needs no hit.")
		preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:character/choice/ranger/hunter/hunters-prey")
	}
	if ability := srd521.OverwhelmingAbility(sheet); ability != "" {
		preview.Options = append(preview.Options, fmt.Sprintf("Overwhelming Strike: if the d20 of the attack roll is a 20, the target takes extra %s damage equal to your %s score (%d), not its modifier.", weapon.Damage.Type, ability, sheet.Abilities[ability].Score))
		preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/feats/boon-of-irresistible-offense")
	}
	if options.KnockOut {
		preview.Options = append(preview.Options, srd521.KnockOutPreview())
		preview.SourceIDs = append(preview.SourceIDs, srd521.KnockOutSources()...)
	}
	if options.Hurl {
		preview.Options = append(preview.Options, srd521.HurlPreview(sheet, options.HurlSlot))
		preview.SourceIDs = append(preview.SourceIDs, srd521.HurlThroughHellSource)
	}
	if srd521.IgnoresPhysicalResistance(sheet) {
		preview.Options = append(preview.Options, "Overcome Defenses: your Bludgeoning, Piercing and Slashing damage ignores Resistance.")
	}
	if options.TacticalMaster != "" {
		entry, err := json.Marshal([]string{preview.ExpectedRevision, intent.EntryID, ordinaryMastery, mastery})
		if err != nil {
			return nil, err
		}
		preview.ExpectedRevision = fmt.Sprintf("tactical-master-v1:%x", sha256.Sum256(entry))
		preview.Options = append(preview.Options, fmt.Sprintf("Tactical Master: replace %s with %s for this attack only.", ordinaryMastery, mastery))
		preview.SourceIDs = append(preview.SourceIDs, srd521.TacticalMasterSource)
	}
	if mastery != "" && !options.NoMastery {
		preview.Options = append(preview.Options, srd521.MasteryPreview(mastery))
		preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/fighter/weapon-mastery", srd521.MasterySource(mastery))
	}
	if result.PactWeapon {
		preview.Options = append(preview.Options, "Pact weapon: you are proficient with it, and its attack and damage rolls use your Charisma modifier when that is higher. Add +pact-necrotic, +pact-psychic or +pact-radiant to make this attack deal that damage type instead.")
		if options.Lifedrinker {
			preview.Options = append(preview.Options, fmt.Sprintf("Lifedrinker: once on your turn in an encounter, a hit deals an extra 1d6 %s damage, doubled on a Critical Hit.%s", srd521.LifedrinkerType(sheet), map[bool]string{true: " It also spends one Hit Die: you regain its roll plus your Constitution modifier, at least 1.", false: ""}[options.LifedrinkerHeal]))
			preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/warlock/invocations/lifedrinker")
		}
		if options.EldritchSmite {
			slot := srd521.PactSlotLevel(srd521.WarlockLevel(sheet))
			preview.Options = append(preview.Options, fmt.Sprintf("Eldritch Smite: once on your turn in an encounter, a hit expends one Pact Magic slot (level %d) to deal an extra %dd8 Force damage, doubled on a Critical Hit. A miss expends nothing.%s", slot, srd521.EldritchSmiteDice(slot), map[bool]string{true: " The target, if Huge or smaller, also has the Prone condition.", false: ""}[options.SmiteProne]))
			preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/warlock/invocations/eldritch-smite")
		}
		if options.Pact != "" {
			preview.Options = append(preview.Options, "Pact weapon damage: this attack deals "+options.Pact+" damage in place of the weapon's own type.")
		}
		preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/warlock/invocations/pact-of-the-blade")
	}
	preview.Options = append(preview.Options, weaponGearNotes(weapon, result.Ammo)...)
	if result.SacredWeapon > 0 {
		note := fmt.Sprintf("Sacred Weapon: +%d to this weapon's attack rolls (your Charisma modifier, at least +1); %s. Add +%s to deal Radiant damage instead of the weapon's normal type on a hit.", result.SacredWeapon, srd521.SacredWeaponLightText(), srd521.SacredRadiantOption)
		if options.Sacred {
			note = fmt.Sprintf("Sacred Weapon: +%d to this attack roll; a hit deals Radiant damage instead of the weapon's normal type.", result.SacredWeapon)
		}
		preview.Options = append(preview.Options, note)
		preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:character/feature/paladin/oath-of-devotion/sacred-weapon")
	}
	if srd521.IsWeaponItem(magic.Family) {
		note := magic.Name + ": " + magic.Gives() + "."
		if result.WeaponItem == nil && !magic.Attuned {
			note = magic.Name + ": you aren't attuned to it, so its magic does nothing for you."
		}
		preview.Options = append(preview.Options, note)
		preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/items/"+magic.Family)
	} else if result.MagicItem != "" {
		preview.Options = append(preview.Options, fmt.Sprintf("+%d weapon: +%d to its attack and damage rolls.", result.MagicWeapon, result.MagicWeapon))
		preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/items/"+result.MagicItem)
	} else if result.MagicWeapon > 0 {
		preview.Options = append(preview.Options, fmt.Sprintf("Magic Weapon: +%d to this weapon's attack and damage rolls.", result.MagicWeapon))
		preview.SourceIDs = append(preview.SourceIDs, "srd-5.2.1:content/spells/magic-weapon")
	}
	return result, nil
}

// fixtureSpace preserves the original explicitly ordinary five-foot contract.
// The spatial profile requires explicit facts; it never infers them from prose.
func fixtureSpace(data []byte) combat.Space {
	var props struct {
		Profile string `json:"profile"`
		combat.Space
	}
	if json.Unmarshal(data, &props) != nil {
		return combat.Space{}
	}
	space := props.Space
	if props.Profile == "unarmored-fixture-v1" {
		distance, sight := 5, true
		// Only the exact original fixture gets compatibility defaults.
		if space.DistanceFeet != nil && *space.DistanceFeet == 5 && space.LineOfSight == nil && space.Cover == "" {
			space.DistanceFeet, space.LineOfSight, space.Cover = &distance, &sight, "none"
		}
	}
	space.Revision = fmt.Sprintf("%x", sha256.Sum256(data))
	return space
}

func readMartialTargets(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, lock bool, initiative ...bool) ([]MartialTarget, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	result := []MartialTarget{}
	now, err := ReadSpellClock(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	// A caster knows its own summons, even one it made of a creature no turn named.
	targets, err := database.Query(ctx, `SELECT n.id,n.name,n.hp,n.properties->'srd521_target',n.properties->'srd521_wisdom_save',n.properties->'srd521_physical_saves',n.properties->'`+srd521.SummonKey+`',n.properties->'`+srd521.ScareKey+`',n.properties->'`+srd521.CreatureLongRestKey+`',n.properties->'`+srd521.KnockOutKey+`',n.properties->'`+srd521.InkKey+`',n.properties->'`+srd521.DivineAidKey+`' FROM npcs n WHERE n.campaign_id=$1 AND n.alive AND n.hp>0 AND n.location_id=$2 AND n.properties->'srd521_target'->>'profile' IN ('unarmored-fixture-v1','ordinary-spatial-fixture-v1','bandit-v1','wolf-v1','brown-bear-v1','`+srd521.FoeProfile+`','`+summonTargetProfile+`') AND n.properties->'srd521_target'->>'actor_id'=$3::text AND COALESCE(n.properties->'srd521_target'->>'hidden','false')='false' AND (n.properties->'srd521_target'->>'profile'='`+summonTargetProfile+`' OR EXISTS(SELECT 1 FROM session_logs l WHERE l.campaign_id=n.campaign_id AND n.id=ANY(l.npcs_involved))) ORDER BY n.id`+locking, db.ToPgUUID(campaign.ID), pc.CurrentLocationID, pc.ID.String())
	if err != nil {
		return nil, err
	}
	defer targets.Close()
	for targets.Next() {
		var target MartialTarget
		var facts, wisdom, physical, summoned, scare, rest, knockOut, ink, aid []byte
		if err := targets.Scan(&target.ID, &target.Name, &target.HP, &facts, &wisdom, &physical, &summoned, &scare, &rest, &knockOut, &ink, &aid); err != nil {
			return nil, err
		}
		if target.KnockOut, err = srd521.DecodeKnockOut(knockOut); err != nil {
			continue
		}
		target.SpentUses = spentUses(map[string]json.RawMessage{srd521.ScareKey: scare, srd521.InkKey: ink, srd521.DivineAidKey: aid, srd521.CreatureLongRestKey: rest}, now)
		// A summon is checked against the clock once the rows are read.
		target.summoned = summoned
		target.Space = fixtureSpace(facts)
		target.targetFacts, target.wisdomRuling = facts, wisdom
		if len(wisdom) > 0 {
			target.WisdomRevision = fmt.Sprintf("%x", sha256.Sum256(wisdom))
		}
		target.physicalRuling = physical
		if len(physical) > 0 {
			target.PhysicalRevision = fmt.Sprintf("%x", sha256.Sum256(physical))
		}
		var profile struct {
			Profile string                `json:"profile"`
			Horse   json.RawMessage       `json:"riding_horse"`
			Bandit  *srd521.BanditProfile `json:"bandit"`
			Beast   *srd521.BeastProfile  `json:"beast"`
			Foe     *srd521.FoeStatBlock  `json:"foe"`
		}
		if err := json.Unmarshal(facts, &profile); err != nil {
			continue
		}
		if profile.Profile == "bandit-v1" {
			if profile.Bandit == nil {
				continue
			}
			if _, _, err := profile.Bandit.Record(); err != nil {
				continue
			}
			target.Bandit = profile.Bandit
		}
		if profile.Profile == "wolf-v1" || profile.Profile == "brown-bear-v1" {
			// Target size and ally facts stay unresolved here so the preview
			// asks for clarification; the pinned record and action cannot.
			if profile.Beast == nil || profile.Beast.Profile() != profile.Profile {
				continue
			}
			if _, err := profile.Beast.Pinned(); err != nil {
				continue
			}
			target.Beast = profile.Beast
		}
		if profile.Profile == srd521.FoeProfile {
			if profile.Foe == nil {
				continue
			}
			if _, err := profile.Foe.Record(); err != nil {
				continue
			}
			target.Foe = profile.Foe
		}
		var tactic struct {
			Tactic string `json:"tactic"`
			Group  string `json:"encounter_group"`
			Side   string `json:"side"`
		}
		if err := json.Unmarshal(facts, &tactic); err == nil && (tactic.Tactic == "withdraw" || target.Foe != nil && srd521.FoeTacticPlays(target.Foe.Slug, tactic.Tactic)) {
			target.Tactic = tactic.Tactic
		}
		target.Group, target.Ally = tactic.Group, tactic.Side == "ally"
		if len(profile.Horse) > 0 {
			var horse combat.HorseFacts
			decoder := json.NewDecoder(bytes.NewReader(profile.Horse))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&horse) != nil {
				continue
			}
			if !target.Ally || target.Group == "" || profile.Profile != "ordinary-spatial-fixture-v1" || len(summoned) > 0 || target.HP > horse.Form.HP {
				continue
			}
			if _, err := horse.Record(); err != nil {
				continue
			}
			target.Horse = &horse
		}
		result = append(result, target)
	}
	if err := targets.Err(); err != nil {
		return nil, err
	}
	targets.Close()
	bandit, err := readAdmittedBandit(ctx, database, campaign, pc, lock, len(initiative) == 1 && initiative[0])
	if err != nil {
		return nil, err
	}
	for _, t := range bandit {
		if !slices.ContainsFunc(result, func(existing MartialTarget) bool { return existing.ID == t.ID }) {
			result = append(result, t)
		}
	}
	if result, err = keepControlledSummons(ctx, database, campaign, pc, result); err != nil {
		return nil, err
	}
	if err := trainTargets(ctx, database, campaign.ID, result); err != nil {
		return nil, err
	}
	if err := applyDoors(ctx, database, campaign, pc, result, lock); err != nil {
		return nil, err
	}
	for i := range result {
		result[i].actorSize = srd521.CharacterSize(pc.Stats)
	}
	return result, nil
}
