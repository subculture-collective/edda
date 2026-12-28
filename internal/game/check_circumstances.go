package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// JudgeCheck refuses what the storyteller says about a check when the
// character's records say otherwise, so that the storyteller can correct it
// before the player sees the check.
func (s *StoryService) JudgeCheck(ctx context.Context, campaign, actor uuid.UUID, check srd521.Check, said srd521.Circumstances) error {
	c, pc, err := ReadActionSnapshot(ctx, s.db, campaign, actor, uuid.Nil, false)
	if err != nil {
		return fmt.Errorf("read the character: %w", err)
	}
	if c.RulesVersion != domain.RulesVersionSRD521 {
		return errors.New("only an SRD 5.2.1 campaign plays the circumstances of a check")
	}
	now, err := ReadSpellClock(ctx, s.db, campaign)
	if err != nil {
		return err
	}
	_, missed, err := ruleCheck(ctx, s.db, campaign, pc, now, check, said)
	if err == nil && len(missed) > 0 {
		err = errors.New(missed[0])
	}
	return err
}

// ruleCheck applies the circumstances of a check to a character's records. missed
// says which of them do nothing for the character now.
func ruleCheck(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, now int, check srd521.Check, said srd521.Circumstances) (ruled srd521.Check, missed []string, err error) {
	var gear *srd521.CheckGear
	if said.Gear != "" {
		found, reason, err := wornPerfume(ctx, database, campaign, pc, now, said.Gear)
		if err == nil && found.Identity == "" {
			found, reason, err = checkGear(ctx, database, campaign, pc, now, said.Gear)
		}
		if err != nil {
			return check, nil, err
		}
		if reason == "" && found.IsPerfume() && !found.Applied {
			reason = "the character isn't wearing its Perfume; the player applies it on the sheet first, and it lasts an hour"
		}
		if reason == "" {
			reason = found.Refusal(check)
		}
		if reason == "" {
			gear = &found
		} else {
			missed = append(missed, reason)
		}
	}
	weather := srd521.WeatherDamage(said.Against) != ""
	sheet := armoredSheet(pc)
	if weather {
		if by := srd521.WeatherImmunity(sheet, pc.Stats, said.Against, now); by != "" {
			missed = append(missed, fmt.Sprintf("the character succeeds against %s without a roll (%s), so there is nothing to roll", strings.ReplaceAll(said.Against, "-", " "), by))
		}
	} else if said.Against != "" {
		if item, _ := srd521.WornImmunity(pc.Stats, said.Against, now); item != "" {
			missed = append(missed, fmt.Sprintf("%s makes the character immune to the %s condition, so there is nothing to roll", item, said.Against))
		}
	}
	helps, reason, err := checkHelps(ctx, database, campaign, pc, now, check, said)
	if err != nil {
		return check, nil, err
	}
	if reason != "" {
		missed = append(missed, reason)
	}
	ruled = said.Rule(check, gear, helps)
	if suit := srd521.HotArmor(pc.Stats); said.Against == srd521.AgainstExtremeHeat && suit != "" {
		ruled.Ruling.Disadvantage = append(ruled.Ruling.Disadvantage, suit+" in extreme heat")
	}
	return ruled, missed, nil
}

// wornPerfume is the Perfume that the storyteller names, when the character put it on less than
// an hour ago. The vial itself is empty then.
func wornPerfume(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, now int, name string) (srd521.CheckGear, string, error) {
	perfume := srd521.CheckGear{Identity: srd521.EquipmentIdentityForSlug(srd521.PerfumeID), Name: "Perfume", Applied: true}
	if listed, err := srd521.EquipmentNamed(name); err != nil || listed.Identity != perfume.Identity {
		return srd521.CheckGear{}, "", nil
	}
	effects, err := ReadPotions(ctx, database, campaign, pc.ID, now)
	if err != nil || !slices.ContainsFunc(effects, func(p srd521.PotionEffect) bool { return p.Potion == srd521.PerfumeID }) {
		return srd521.CheckGear{}, "", err
	}
	return perfume, "", nil
}

// checkHelps are the live effects on a character that give a check Advantage for
// what it involves or is against.
func checkHelps(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, now int, check srd521.Check, said srd521.Circumstances) (helps []srd521.Term, reason string, err error) {
	if slices.Contains(said.Involves, srd521.InvolvesClimbing) && check.Skill == "athletics" {
		potions, err := ReadPotions(ctx, database, campaign, pc.ID, now)
		if err != nil {
			return nil, "", err
		}
		if slices.ContainsFunc(potions, func(p srd521.PotionEffect) bool { return p.Potion == srd521.PotionOfClimbingID }) {
			helps = append(helps, srd521.Term{Label: "Potion of Climbing", SourceID: srd521.EquipmentIdentityForSlug(srd521.PotionOfClimbingID)})
		}
	}
	if slices.Contains(said.Involves, srd521.InvolvesQuarry) {
		sheet := armoredSheet(pc)
		switch {
		case sheet == nil || !srd521.HuntersMarkLive(sheet.Concentration, now):
			reason = "the character has marked no quarry with Hunter's Mark"
		case check.Skill == "perception" || check.Skill == "survival":
			helps = append(helps, srd521.Term{Label: "Hunter's Mark", SourceID: srd521.HuntersMarkSource})
		}
	}
	if said.Against == srd521.ConditionPoisoned {
		effects, err := srd521.DecodeRangerEffects(pc.Stats)
		if err != nil {
			return nil, "", err
		}
		warded := slices.ContainsFunc(effects, func(e srd521.RangerEffect) bool {
			return e.Spell == srd521.ProtectionFromPoisonSpell && e.StartedAt <= now && now < e.ExpiresAt
		})
		if srd521.ProtectionFromPoisonSaveAdvantage(warded, said.Against) {
			helps = append(helps, srd521.Term{Label: "Protection from Poison", SourceID: srd521.SourceID(srd521.ProtectionFromPoisonSpell)})
		}
	}
	return helps, reason, nil
}

// checkGear finds the item a character uses for a check by the name the
// storyteller gives it. reason says why it can't use it.
func checkGear(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, now int, name string) (gear srd521.CheckGear, reason string, err error) {
	var stats struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &stats); err != nil {
		return gear, "", fmt.Errorf("read the character: %w", err)
	}
	if srd521.GearAway(&stats.Build, now) {
		return gear, "the character is in the shape of an animal and can't use " + name, nil
	}
	if mist, err := GaseousFormOn(ctx, database, campaign, pc.ID, now); err != nil {
		return gear, "", err
	} else if mist != nil {
		return gear, "the character is a cloud of mist and can't use " + name, nil
	}
	if srd521.WindWalkOn(pc.Stats, now).IsCloud(now) {
		return gear, "the character is a wisp of cloud and can't use " + name, nil
	}
	rows, err := database.Query(ctx, `SELECT id,name,properties FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 ORDER BY created_at,id`, db.ToPgUUID(campaign), pc.ID)
	if err != nil {
		return gear, "", fmt.Errorf("read the inventory: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (carriedItem, error) {
		var i carriedItem
		err := row.Scan(&i.id, &i.name, &i.properties)
		i.identity = readItemIdentity(i.properties)
		return i, err
	})
	if err != nil {
		return gear, "", fmt.Errorf("read the inventory: %w", err)
	}
	if items = itemsNamed(items, name); len(items) == 0 {
		return gear, fmt.Sprintf("the character has nothing called %q; use the name in their inventory, or leave gear out", name), nil
	}
	transports, err := ReadTransports(ctx, database, campaign, false)
	if err != nil {
		return gear, "", fmt.Errorf("read animals and vehicles: %w", err)
	}
	for _, item := range items {
		if carrierOf(transports, item.id) != nil {
			continue
		}
		gear, ok := srd521.CheckGearFor(item.identity.Identity, item.name, pc.Stats)
		if !ok {
			return gear, item.name + " has no rule of its own for a check; leave gear out, and give Advantage with a reason if it helps", nil
		}
		return gear, "", nil
	}
	return gear, items[0].name + " is loaded on an animal or a vehicle", nil
}

// itemsNamed keeps the items that carry a name, or the listed name of what they
// are.
func itemsNamed(items []carriedItem, name string) []carriedItem {
	listed, _ := srd521.EquipmentNamed(name)
	return slices.DeleteFunc(items, func(i carriedItem) bool {
		return srd521.EquipmentNameKey(i.name) != srd521.EquipmentNameKey(name) && (listed.Identity == "" || i.identity.Identity != listed.Identity)
	})
}

// ruleAskedCheck adds to the preview of a plain roll what the storyteller said
// about the check it answers.
func ruleAskedCheck(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, result *StoredAction) error {
	p := result.Preview
	if p.Intent.EntryID != "" || p.Intent.Kind != srd521.AbilityCheck && p.Intent.Kind != srd521.SavingThrow {
		return nil
	}
	asked, err := ReadAskedCheck(ctx, database, campaign.ID)
	if err != nil {
		return err
	}
	if !asked.AnsweredBy(pc.ID, p.Intent.Kind, p.Intent.Ability, p.Intent.Skill) || !asked.Circumstances.Any() {
		return nil
	}
	now, err := ReadSpellClock(ctx, database, campaign.ID)
	if err != nil {
		return err
	}
	check, missed, err := ruleCheck(ctx, database, campaign.ID, pc, now, srd521.Check{Kind: p.Intent.Kind, Ability: p.Intent.Ability, Skill: p.Intent.Skill}, asked.Circumstances)
	if err != nil {
		return err
	}
	sheet := armoredSheet(pc)
	if check.Kind == srd521.AbilityCheck {
		modifier, sources, err := srd521.CheckModifier(sheet, check)
		if err != nil {
			return err
		}
		p.Modifier = &modifier
		addSources(p, sources)
	}
	notes, sources := srd521.RulingNotes(sheet, check)
	p.Options = append(p.Options, notes...)
	addSources(p, sources)
	for _, reason := range missed {
		p.Options = append(p.Options, "Not applied: "+reason+".")
	}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, asked.Turn, asked.Circumstances, check.Ruling, check.Tool, missed})
	if err != nil {
		return err
	}
	p.ExpectedRevision = fmt.Sprintf("asked-check-v1:%x", sha256.Sum256(encoded))
	result.Ruled = &check
	return nil
}

func addSources(p *ActionPreview, sources []string) {
	for _, id := range sources {
		if !slices.Contains(p.SourceIDs, id) {
			p.SourceIDs = append(p.SourceIDs, id)
		}
	}
}
