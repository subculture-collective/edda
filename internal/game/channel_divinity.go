package game

import (
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// ChannelCreatureType is a creature's type in the encounter, from its pinned
// stat block (a summoned creature's own, a familiar's chosen type replacing
// Beast), or "" when it is unknown or there is no fight. The player is its own
// creature: "".
func ChannelCreatureType(encounter *combat.Encounter, id uuid.UUID) string {
	if encounter == nil {
		return ""
	}
	facts, ok := encounter.FactsOf(id)
	if !ok {
		return ""
	}
	if s := facts.Summon; s != nil {
		record, err := s.Record()
		switch {
		case err != nil:
			return ""
		case s.Type != "":
			return s.Type
		}
		return srd521.CreatureTypeOf(record.Type)
	}
	return MartialTarget{Bandit: facts.Bandit, Beast: facts.Beast, Foe: facts.Foe}.CreatureType()
}

// ChannelReach reports why a creature is out of reach of a Channel Divinity
// effect, or "": its ruled space must be complete and within feet. With sight
// it must also be in line of sight, not behind Total Cover and not Heavily
// Obscured. A creature whose space isn't ruled is never reached.
func ChannelReach(encounter *combat.Encounter, id uuid.UUID, feet int, sight bool) (distance int, reason string) {
	space := encounter.SpaceOf(id)
	switch {
	case space == nil || space.Validate() != nil:
		return -1, "Its distance, line of sight and cover are not ruled."
	case sight && (!*space.LineOfSight || space.Cover == "total" || encounter.Unseen(id)):
		return *space.DistanceFeet, "You can't see it."
	case *space.DistanceFeet > feet:
		return *space.DistanceFeet, fmt.Sprintf("It is beyond %d feet.", feet)
	}
	return *space.DistanceFeet, ""
}

// channelOffer is one creature a Channel Divinity effect may choose.
func channelOffer(encounter *combat.Encounter, id uuid.UUID, label string, feet int, sight bool) ActionTarget {
	distance, reason := ChannelReach(encounter, id, feet, sight)
	t := ActionTarget{ID: id, Label: label, UnavailableReason: reason}
	if distance >= 0 {
		t.DistanceFeet = &distance
	}
	return t
}

// offeredTargets counts the targets an action may name.
func offeredTargets(p *ActionPreview) (n int) {
	for _, t := range p.Targets {
		if t.UnavailableReason == "" {
			n++
		}
	}
	return n
}

// channelSightFeet is the reach of an effect and whether it needs sight.
func channelSightFeet(entry string) (feet int, sight bool) {
	switch srd521.ChannelEntryBase(entry) {
	case srd521.ChannelAbjureFoes:
		return srd521.AbjureFoesFeet, true
	case srd521.ChannelDivineSpark:
		return srd521.DivineSparkFeet, true
	case srd521.ChannelTurnUndead:
		return srd521.TurnUndeadFeet, false
	}
	return srd521.PreserveFeet, false
}

// prepareChannelDivinity previews one Channel Divinity effect of the isolated
// Cleric or Paladin: a Magic action, or a Bonus Action for Divine Sense, and
// one use of the class's pool. It rolls and writes nothing. Each creature the
// effect may choose is offered with its own reason when it is out of reach; a
// creature's Hit Points are never listed.
func prepareChannelDivinity(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Channel Divinity needs a Cleric or Paladin.")
		return
	}
	entry := intent.EntryID
	base := srd521.ChannelEntryBase(entry)
	if reason := srd521.ChannelUnavailableReason(sheet, entry); reason != "" {
		unavailable(reason)
		return
	}
	if encounter == nil || encounter.Status != "active" || !encounter.Active().Player {
		unavailable("Channel Divinity needs your active encounter turn.")
		return
	}
	bonus := srd521.ChannelBonusAction(entry)
	switch {
	case bonus && !encounter.Budget.BonusAction:
		unavailable("Your Bonus Action is already spent this turn.")
		return
	case !bonus && !encounter.Budget.Action:
		unavailable("Your action is already spent this turn.")
		return
	}
	uses, maximum := resourceOf(sheet, srd521.FeatureChannelDivinity)
	cost := "magic-action"
	timing := "Magic action"
	if bonus {
		cost, timing = "bonus-action", "Bonus Action"
	}
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{{ResourceID: cost, Amount: 1}, {ResourceID: srd521.FeatureChannelDivinity, Amount: 1}}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:character/feature/" + srd521.ChannelEntryClass(entry) + "/channel-divinity"}
	pool := fmt.Sprintf("Spend your %s and 1 of %d Channel Divinity uses (%d of %d remain).", timing, uses, uses-1, maximum)
	level := srd521.PaladinLevel(sheet)
	if srd521.ChannelEntryClass(entry) == "cleric" {
		level = srd521.ClericLevel(sheet)
	}
	offer := func(ids ...uuid.UUID) {
		feet, sight := channelSightFeet(entry)
		for _, id := range ids {
			p.Targets = append(p.Targets, channelOffer(encounter, id, encounterActorName(encounter, id), feet, sight))
		}
	}
	choosable := func() bool { return offeredTargets(p) > 0 }
	switch base {
	case srd521.ChannelDivineSense:
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:character/feature/paladin/divine-sense")
		p.Options = []string{pool + " Learn the location and type of each Celestial, Fiend and Undead within 60 feet that is not behind Total Cover.", srd521.DivineSenseNote}
	case srd521.ChannelAbjureFoes:
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:character/feature/paladin/abjure-foes")
		for _, a := range encounter.Foes() {
			if a.HP > 0 {
				offer(a.ID)
			}
		}
		count := srd521.ChannelTargetCount(sheet.Abilities["charisma"].Modifier.Value)
		p.MaxTargets = min(count, offeredTargets(p))
		if !choosable() {
			unavailable("No foe is in reach: Abjure Foes needs a visible foe ruled within 60 feet.")
			return
		}
		p.Options = []string{fmt.Sprintf("%s Choose up to %d visible creatures within 60 feet: each makes a Wisdom saving throw or has the Frightened condition for 1 minute or until it takes damage. While so Frightened it can do only one of moving, taking an action or taking a Bonus Action on its turns.", pool, count)}
	case srd521.ChannelDivineSpark:
		mode, ok := srd521.SparkMode(entry)
		if !ok {
			unavailable("Choose divine-spark:heal, divine-spark:necrotic or divine-spark:radiant.")
			return
		}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:character/feature/cleric/divine-spark")
		dice, wisdom := srd521.DivineSparkDice(level), sheet.Abilities["wisdom"].Modifier.Value
		if mode == srd521.SparkHeal {
			for _, a := range encounter.Actors {
				if a.Ally && a.HP > 0 {
					offer(a.ID)
				}
			}
			p.Options = []string{fmt.Sprintf("%s Point your Holy Symbol at another creature you can see within 30 feet: roll %dd8 %+d and it regains that many Hit Points.", pool, dice, wisdom)}
		} else {
			for _, a := range encounter.Foes() {
				if a.HP > 0 {
					offer(a.ID)
				}
			}
			p.Options = []string{fmt.Sprintf("%s Point your Holy Symbol at another creature you can see within 30 feet: it makes a Constitution saving throw. Roll %dd8 %+d; on a failure it takes that much %s damage, on a success half.", pool, dice, wisdom, mode)}
		}
		if !choosable() {
			unavailable("No creature is in reach: Divine Spark needs another visible creature ruled within 30 feet.")
			return
		}
	case srd521.ChannelTurnUndead:
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:character/feature/cleric/turn-undead")
		for _, a := range encounter.Actors {
			if !a.Player && a.HP > 0 {
				offer(a.ID)
			}
		}
		if !choosable() {
			unavailable("No creature is ruled within 30 feet.")
			return
		}
		p.MaxTargets = offeredTargets(p)
		p.Options = []string{pool + " Choose the Undead within 30 feet: each makes a Wisdom saving throw or has the Frightened and Incapacitated conditions for 1 minute, and tries to move as far from you as it can on its turns. The effect ends early on a target that takes any damage, when you are Incapacitated or die, and after 1 minute. A chosen creature that is not Undead is not affected."}
		if srd521.TurnUndeadSear(entry) {
			p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:character/feature/cleric/sear-undead")
			p.Options = append(p.Options, fmt.Sprintf("Sear Undead: roll %dd8 Radiant once (your Wisdom modifier, at least 1); each Undead that fails the save takes that damage. The damage does not end Turn Undead.", srd521.SearUndeadDice(sheet.Abilities["wisdom"].Modifier.Value)))
		}
	case srd521.ChannelPreserve:
		if !prepareChannelPreserve(pc, sheet, entry, encounter, level, pool, p) {
			return
		}
	default:
		unavailable("Choose a Channel Divinity effect.")
		return
	}
	p.Available, p.Reason = true, ""
}

// prepareChannelPreserve lists the Bloodied creatures Preserve Life may heal
// and checks the allocation the entry names. It reports false, with the
// preview made unavailable, when no allocation can be made.
func prepareChannelPreserve(pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, entry string, encounter *combat.Encounter, level int, pool string, p *ActionPreview) bool {
	unavailable := func(reason string) bool { p.Available, p.Reason = false, reason; return false }
	total := srd521.PreserveLifePool(level)
	// The Cleric itself, then each living ally, offered only while Bloodied.
	type points struct{ hp, maxHP int }
	held := map[uuid.UUID]points{}
	for _, a := range encounter.Actors {
		self := a.Player && a.ID == pc.ID
		if !self && !(a.Ally && a.HP > 0) {
			continue
		}
		hp, maxHP := a.HP, a.MaxHP
		if self {
			hp, maxHP = sheet.HP.Value, sheet.MaxHP.Value
		}
		if !srd521.BloodiedAtOrBelowHalf(hp, maxHP) {
			continue
		}
		label := encounterActorName(encounter, a.ID)
		if self {
			label = "Yourself"
		}
		held[a.ID] = points{hp, maxHP}
		offered := channelOffer(encounter, a.ID, label, srd521.PreserveFeet, false)
		if self {
			zero := 0
			offered.UnavailableReason, offered.DistanceFeet = "", &zero
		}
		p.Targets = append(p.Targets, offered)
	}
	if len(p.Targets) == 0 {
		return unavailable("No creature is Bloodied within 30 feet.")
	}
	p.SharePool = total
	p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:character/feature/cleric/life-domain/preserve-life")
	p.Options = []string{fmt.Sprintf("%s Divide up to %d Hit Points (5 per Cleric level) among Bloodied creatures within 30 feet, yourself included. No creature can regain more than half its maximum Hit Points this way.", pool, total)}
	allocations, err := srd521.ParsePreserveEntry(entry)
	if entry == srd521.ChannelPreserve {
		return unavailable("Choose how to share the Hit Points among the Bloodied creatures offered.")
	}
	if err != nil {
		return unavailable(err.Error())
	}
	if !srd521.ChannelPreserveWithin(level, allocations) {
		return unavailable(fmt.Sprintf("The shares must total between 1 and %d Hit Points.", total))
	}
	for _, a := range allocations {
		id, err := uuid.Parse(a.ID)
		i := slices.IndexFunc(p.Targets, func(t ActionTarget) bool { return err == nil && t.ID == id })
		switch {
		case i < 0:
			return unavailable("A share names a creature that is not offered.")
		case p.Targets[i].UnavailableReason != "":
			return unavailable("A share names a creature that is out of reach.")
		}
		if _, err := srd521.PreserveHealing(held[id].hp, held[id].maxHP, a.Amount); err != nil {
			return unavailable(err.Error())
		}
	}
	return true
}

// ChannelSelection is the creatures a confirmed Channel Divinity names: the
// request's single target or list, validated against the prepared offers. A
// creature is chosen once and must have been offered without a reason.
func ChannelSelection(prepared *StoredAction, single uuid.UUID, several []uuid.UUID) ([]uuid.UUID, bool) {
	ids := several
	if single != uuid.Nil {
		ids = append([]uuid.UUID{single}, several...)
	}
	for i, id := range ids {
		if slices.Contains(ids[:i], id) {
			return nil, false
		}
		k := slices.IndexFunc(prepared.Preview.Targets, func(t ActionTarget) bool { return t.ID == id })
		if k < 0 || prepared.Preview.Targets[k].UnavailableReason != "" {
			return nil, false
		}
	}
	return ids, true
}

// ChannelNames joins creature names for a narrative.
func ChannelNames(names []string) string {
	if len(names) == 0 {
		return "no creature"
	}
	return strings.Join(names, ", ")
}
