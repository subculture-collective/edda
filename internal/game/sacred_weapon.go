package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// SacredWeaponItem is one held Melee weapon a Paladin can imbue.
type SacredWeaponItem struct {
	ID         uuid.UUID
	Name       string
	Weapon     string
	Properties []byte
}

// ReadSacredWeaponItem reads the weapon item an entry names: an equipped Melee
// SRD weapon of the character's. It reports false for any other item, so a
// ranged, unheld or foreign item is never imbued.
func ReadSacredWeaponItem(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc uuid.UUID, entry string, lock bool) (*SacredWeaponItem, error) {
	raw, ok := srd521.SacredWeaponItem(entry)
	if !ok {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT name,properties FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND item_type='weapon' AND equipped AND quantity>0`+locking, dbutil.ToPgtype(id), dbutil.ToPgtype(campaign), dbutil.ToPgtype(pc))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	item := &SacredWeaponItem{ID: id}
	if err := rows.Scan(&item.Name, &item.Properties); err != nil {
		return nil, err
	}
	weapon, ok := srd521.HandWeapon(item.Properties)
	if !ok || !srd521.SacredWeaponImbuable(weapon.ID) {
		return nil, nil
	}
	item.Weapon = weapon.ID
	return item, rows.Err()
}

// prepareSacredWeapon previews imbuing one held Melee weapon. It costs one
// Channel Divinity use and no action: it is part of taking the Attack action,
// so that action must still be to take or under way. It rolls and writes
// nothing.
func prepareSacredWeapon(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview, lock bool) error {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Channel Divinity needs a Cleric or Paladin.")
		return nil
	}
	srd521.BindChannel(nil, sheet, intent.EntryID)
	if reason := srd521.ChannelUnavailableReason(sheet, intent.EntryID); reason != "" {
		unavailable(reason)
		return nil
	}
	if encounter == nil || encounter.Status != "active" || !encounter.Active().Player {
		unavailable("Channel Divinity needs your active encounter turn.")
		return nil
	}
	if !encounter.Budget.Action && encounter.Budget.Attacks < 1 {
		unavailable("Sacred Weapon is used when you take the Attack action: your action is already spent this turn.")
		return nil
	}
	item, err := ReadSacredWeaponItem(ctx, database, campaign.ID, pc.ID, intent.EntryID, lock)
	if err != nil {
		return err
	}
	if item == nil {
		unavailable("Sacred Weapon imbues one Melee weapon you are holding: choose an equipped Melee weapon of yours.")
		return nil
	}
	uses, maximum := resourceOf(sheet, srd521.FeatureChannelDivinity)
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{{ResourceID: sheet.ResourceID(srd521.FeatureChannelDivinity), Amount: 1}}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:character/feature/paladin/channel-divinity", "srd-5.2.1:character/feature/paladin/oath-of-devotion/sacred-weapon"}
	p.Options = []string{fmt.Sprintf("Spend 1 of %d Channel Divinity uses (%d of %d remain) as part of your Attack action; no action of its own. For 10 minutes, or until you use this feature again, your %s adds +%d (your Charisma modifier, at least +1) to its attack rolls, each hit deals its normal damage type or Radiant (chosen for that hit with +%s), and %s. It ends early if you stop carrying it.", uses, uses-1, maximum, item.Name, srd521.SacredWeaponAttackBonus(sheet), srd521.SacredRadiantOption, srd521.SacredWeaponLightText())}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, item.ID, item.Properties})
	if err != nil {
		return err
	}
	p.ExpectedRevision = fmt.Sprintf("sacred-weapon-v1:%x", sha256.Sum256(encoded))
	p.Available, p.Reason = true, ""
	return nil
}
