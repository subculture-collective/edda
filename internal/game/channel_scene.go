package game

import (
	"context"
	"encoding/json"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// prepareChannel previews one Channel Divinity effect in a fight or a Gathering.
func prepareChannel(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, scene *combat.Encounter, result *StoredAction, lock bool) error {
	p := result.Preview
	if intent.EntryID == srd521.SacredWeaponEnd {
		return prepareSacredWeaponEnd(ctx, database, campaign, pc, intent, result, lock)
	}
	switch srd521.ChannelEntryBase(intent.EntryID) {
	case srd521.ChannelSacredWeapon:
		return prepareSacredWeapon(ctx, database, campaign, pc, intent, scene, p, lock)
	case srd521.ChannelDivineSense:
		prepareDivineSense(pc, intent, scene, result)
		return nil
	}
	if prepareChannelDivinity(pc, intent, scene, p); !p.Available {
		return nil
	}
	ready, err := presentsSymbol(ctx, database, campaign.ID, pc.ID, intent.EntryID, lock)
	if err == nil && ready != "" {
		p.Available, p.Reason = false, ready
	}
	return err
}

// presentsSymbol is why the character can't present the Holy Symbol that an effect needs,
// or, for Abjure Foes, a weapon in its hands; "" when it can.
func presentsSymbol(ctx context.Context, database statedb.DBTX, campaign, pc uuid.UUID, entry string, lock bool) (string, error) {
	symbol, weapon := srd521.PresentsSymbol(entry)
	if !symbol {
		return "", nil
	}
	carried, err := readHolySymbol(ctx, database, campaign, pc, lock)
	if err != nil || carried != nil {
		return "", err
	}
	if !weapon {
		return "This Channel Divinity needs a Holy Symbol that you carry with you.", nil
	}
	held, err := readHeldWeapons(ctx, database, campaign, pc)
	if err != nil || len(held) > 0 {
		return "", err
	}
	return "Abjure Foes needs a Holy Symbol that you carry with you, or a weapon in your hand.", nil
}

// heldItem is an item in the character's hands.
type heldItem struct {
	HeldWeapon
	Properties []byte
}

// readHeldWeapons are the weapons in the character's hands.
func readHeldWeapons(ctx context.Context, database statedb.DBTX, campaign, pc uuid.UUID) ([]heldItem, error) {
	rows, err := database.Query(ctx, `SELECT id,name,properties FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND item_type='weapon' AND equipped AND quantity>0 ORDER BY name,id`, campaign, pc)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var held []heldItem
	for rows.Next() {
		var item heldItem
		if err := rows.Scan(&item.ID, &item.Name, &item.Properties); err != nil {
			return nil, err
		}
		if _, ok := srd521.HandWeapon(item.Properties); ok {
			held = append(held, item)
		}
	}
	return held, rows.Err()
}

// ImbuedWeapon is the weapon of a live Sacred Weapon.
type ImbuedWeapon struct {
	HeldWeapon
	Held   bool
	Effect srd521.SacredWeaponEffect
}

// ReadImbuedWeapon is the weapon that carries the character's live Sacred Weapon, or nil.
func ReadImbuedWeapon(ctx context.Context, database statedb.DBTX, campaign, pc uuid.UUID, now int) (*ImbuedWeapon, error) {
	rows, err := database.Query(ctx, `SELECT id,name,equipped,properties FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 AND properties ? '`+srd521.SacredWeaponKey+`' ORDER BY id`, campaign, pc)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found *ImbuedWeapon
	for rows.Next() {
		var item ImbuedWeapon
		var properties []byte
		if err := rows.Scan(&item.ID, &item.Name, &item.Held, &properties); err != nil {
			return nil, err
		}
		if effect := srd521.DecodeSacredWeapon(properties); found == nil && effect.Live(pc.String(), now) {
			item.Effect, found = *effect, &item
		}
	}
	return found, rows.Err()
}

// prepareSacredWeaponEnd previews ending a Sacred Weapon, which costs nothing.
func prepareSacredWeaponEnd(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction, lock bool) error {
	p := result.Preview
	refuse := func(reason string) error { p.Available, p.Reason = false, reason; return nil }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		return refuse("Channel Divinity needs a Cleric or Paladin.")
	}
	if reason := srd521.ChannelUnavailableReason(sheet, intent.EntryID); reason != "" {
		return refuse(reason)
	}
	weapon, err := ReadImbuedWeapon(ctx, database, campaign.ID, pc.ID, result.Clock)
	if err != nil {
		return err
	}
	if weapon == nil {
		return refuse("No weapon of yours is a Sacred Weapon now.")
	}
	p.Modifier, p.Targets, p.Costs = nil, []ActionTarget{}, []ActionCost{}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:character/feature/paladin/oath-of-devotion/sacred-weapon"}
	p.Options = []string{"End the Sacred Weapon on your " + weapon.Name + " at no cost. It has " + srd521.TimeLeft(weapon.Effect.ExpiresAt-result.Clock) + " left. The Channel Divinity use stays spent."}
	p.Available, p.Reason = true, ""
	return nil
}

// radiantLines are the lights of a Paladin's own magic, for the storyteller.
func radiantLines(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, b *srd521.Build, now int) ([]string, error) {
	if b == nil || b.Class != "paladin" {
		return nil, nil
	}
	var out []string
	weapon, err := ReadImbuedWeapon(ctx, database, campaign, actor, now)
	if err != nil {
		return nil, err
	}
	if weapon != nil && weapon.Held {
		out = append(out, "holds a "+weapon.Name+" that glows with holy light, bright for 20 feet and dim for 20 more (Sacred Weapon, "+srd521.TimeLeft(weapon.Effect.ExpiresAt-now)+" left)")
	}
	if until, shines := srd521.HolyNimbusActiveUntil(b, now); shines {
		out = append(out, "stands in an aura of sunlight (Holy Nimbus, "+srd521.TimeLeft(until-now)+" left)")
	}
	if line := divineSenseLine(b, now); line != "" {
		out = append(out, line)
	}
	return out, nil
}

// NimbusFeet is the radius of the sunlight of a character's Holy Nimbus, or 0. It goes out
// for as long as the character is Incapacitated, like the aura that it fills.
func NimbusFeet(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, conditions *srd521.Conditions, now int) (int, error) {
	var stats []byte
	var level, hp, maxHP, xp int
	if err := database.QueryRow(ctx, `SELECT stats,level,hp,max_hp,experience FROM player_characters WHERE id=$1 AND campaign_id=$2`, actor, campaign).Scan(&stats, &level, &hp, &maxHP, &xp); err != nil {
		return 0, err
	}
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &envelope) != nil {
		return 0, nil
	}
	if _, shines := srd521.HolyNimbusActiveUntil(envelope.Build, now); !shines {
		return 0, nil
	}
	if conditions == nil {
		saved, err := srd521.DecodeConditions(stats)
		if err != nil {
			return 0, nil
		}
		conditions = &saved
	}
	sheet, err := srd521.Project(stats, level, hp, maxHP, xp)
	if err != nil || conditions.IsIncapacitated() || !srd521.HasFeature(sheet, srd521.FeatureHolyNimbus) {
		return 0, nil
	}
	return srd521.AuraRadius(srd521.PaladinLevel(sheet)), nil
}

// inNimbus are the creatures of a fight that the sunlight of the character's Holy Nimbus
// reaches, itself among them.
func inNimbus(encounter *combat.Encounter, actor uuid.UUID, feet int) (lit []uuid.UUID) {
	if feet <= 0 {
		return nil
	}
	lit = []uuid.UUID{actor}
	for _, a := range encounter.Actors {
		if d := encounter.DistanceTo(a.ID); !a.Player && d >= 0 && d <= feet {
			lit = append(lit, a.ID)
		}
	}
	return slices.Compact(lit)
}
