package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"time"
)

type OilDouseTarget struct {
	ID      uuid.UUID
	Facts   *CreatureFacts
	Object  *CohortTarget
	Cover   string
	Coating *srd521.OilCoating
}
type OilDousePlan struct {
	ItemID     uuid.UUID
	Properties []byte
	Quantity   int
	DC         int
	Targets    []OilDouseTarget
}

func (p *OilDousePlan) Target(id uuid.UUID) *OilDouseTarget {
	if p != nil {
		for i := range p.Targets {
			if p.Targets[i].ID == id {
				return &p.Targets[i]
			}
		}
	}
	return nil
}

// Only an ordinary Attack action/remaining attack can throw Oil. Haste's
// limited extra weapon/Unarmed attack and a Pact-only extra attack cannot.
func OilAttackAvailable(enc *combat.Encounter, actor uuid.UUID) bool {
	return enc != nil && enc.Status == "active" && enc.Active().ID == actor && !enc.Budget.PactExtra && (enc.Budget.Attacks > 0 || enc.Budget.Action || enc.Budget.SurgeAction)
}
func prepareOilDouse(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: pc.ID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	p.Intent = intent
	a := &StoredAction{Preview: p}
	if !p.Available {
		return a, nil
	}
	p.Available, p.Modifier, p.Reason = false, nil, "Choose an owned flask of ordinary Oil."
	if intent != (ActionIntent{ActorID: pc.ID, Kind: srd521.OilDouse, EntryID: intent.EntryID}) {
		return a, nil
	}
	id, err := uuid.Parse(intent.EntryID)
	if err != nil || id == uuid.Nil {
		return a, nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	var props []byte
	var qty int
	var kind, rarity string
	var updated time.Time
	err = db.QueryRow(ctx, `SELECT properties,quantity,item_type,rarity,updated_at FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND id=$3 AND quantity>0`+locking, campaign.ID, pc.ID, id).Scan(&props, &qty, &kind, &rarity, &updated)
	if err == pgx.ErrNoRows {
		return a, nil
	}
	if err != nil {
		return nil, err
	}
	item := readItemIdentity(props)
	if item.Unreadable || item.CoinRecord || item.Base != "" || item.Barding != "" || item.Identity != srd521.OilDouseIdentity || (kind != "misc" && kind != "consumable") || (rarity != "common" && rarity != "none") {
		return a, nil
	}
	all, err := ReadTransports(ctx, db, campaign.ID, lock)
	if err != nil {
		return nil, err
	}
	if carrierOf(all, id) != nil {
		p.Reason = "Unload the Oil before throwing it."
		return a, nil
	}
	gear, err := readGear(ctx, db, campaign.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	packed, err := packedOwner(gear, id)
	if err != nil {
		return nil, err
	}
	if packed != uuid.Nil {
		p.Reason = "Take the Oil out of its Backpack before throwing it."
		return a, nil
	}
	enc, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	a.Encounter = enc
	if !OilAttackAvailable(enc, pc.ID) {
		p.Reason = "Throwing Oil needs one ordinary Attack action attack on your turn, not a Bonus Action or Haste/Pact-only attack."
		return a, nil
	}
	if enc.Reaction != nil && enc.Reaction.Pending != nil || enc.AlertSwap {
		p.Reason = "Resolve the pending encounter choice first."
		return a, nil
	}
	// A detached trial uses the real action budget/Slow/condition owner.
	raw, err := json.Marshal(enc)
	if err != nil {
		return nil, err
	}
	var trial combat.Encounter
	if err = json.Unmarshal(raw, &trial); err != nil {
		return nil, err
	}
	if err = trial.Spend(pc.ID, combat.EncounterForgoAttack); err != nil {
		p.Reason = err.Error()
		return a, nil
	}
	now, err := ReadSpellClock(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	a.Clock = now
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return a, nil
	}
	dex, ok := sheet.Abilities["dexterity"]
	if !ok {
		return a, nil
	}
	plan := &OilDousePlan{ItemID: id, Properties: props, Quantity: qty, DC: srd521.OilDouseDC(dex.Modifier.Value, sheet.Proficiency.Value)}
	p.Targets = []ActionTarget{}
	for _, actor := range enc.Actors {
		if actor.Player || !enc.IsFoe(actor.ID) || actor.HP <= 0 || enc.Unseen(actor.ID) || enc.Away(actor.ID) {
			continue
		}
		space := enc.SpaceOf(actor.ID)
		if space == nil || space.Validate() != nil || !*space.LineOfSight || space.Cover == "total" || *space.DistanceFeet > srd521.OilDouseRange {
			continue
		}
		facts, err := ReadCreatureFacts(ctx, db, campaign.ID, actor.ID, pc.ID, pc.CurrentLocationID, lock)
		if err != nil {
			return nil, err
		}
		if facts == nil {
			continue
		}
		var envelope map[string]json.RawMessage
		if json.Unmarshal(facts.Properties, &envelope) != nil {
			return nil, fmt.Errorf("unreadable creature facts")
		}
		coating, err := srd521.DecodeOilCoating(envelope[srd521.OilCoatingKey])
		if err != nil {
			return nil, err
		}
		// The currently bounded repeat policy makes no guess about overlapping
		// oily layers, so an already-wet target is unavailable for a new dose.
		if coating.Live(now) {
			continue
		}
		plan.Targets = append(plan.Targets, OilDouseTarget{ID: actor.ID, Facts: facts, Cover: space.Cover, Coating: coating})
		p.Targets = append(p.Targets, ActionTarget{ID: actor.ID, Label: facts.Name, DistanceFeet: space.DistanceFeet})
	}
	// The agreed Glass Bottle is a distinct scene object without ability
	// scores, so the pinned Breaking Objects rule makes the save fail.
	objects, err := readCohortObjects(ctx, db, campaign, pc, nil, cohortNeeds{rangeFeet: srd521.OilDouseRange}, lock)
	if err != nil {
		return nil, err
	}
	for _, t := range objects {
		if t.GlassBottle == nil || t.OilCoating.Live(now) {
			continue
		}
		object := t
		distance := t.Distance
		plan.Targets = append(plan.Targets, OilDouseTarget{ID: t.ID, Object: &object, Coating: t.OilCoating})
		p.Targets = append(p.Targets, ActionTarget{ID: t.ID, Label: t.Name + " (agreed object)", DistanceFeet: &distance})
	}
	if len(plan.Targets) == 0 {
		p.Reason = "No known eligible creature or agreed object within 20 feet and a clear path; unqualified objects and overlapping Oil are unavailable."
		return a, nil
	}
	a.OilDouse = plan
	revision, err := json.Marshal([]any{p.ExpectedRevision, pc.UpdatedAt, intent, props, qty, kind, rarity, updated, enc, now, plan})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("oil-douse-v1:%x", sha256.Sum256(revision))
	p.Available, p.Reason = true, ""
	p.Options = []string{fmt.Sprintf("Replace exactly one attack of the ordinary Attack action with one Oil flask. The known creature within 20 feet makes a Dexterity saving throw DC %d (8 + Dexterity %d + proficiency %d). An agreed ordinary object without ability scores automatically fails the save. Failure coats the target until the oil dries after 1 minute; qualifying Fire damage before then gains 5 Fire damage. No attack roll or Bonus Action.", plan.DC, dex.Modifier.Value, sheet.Proficiency.Value)}
	p.Costs = []ActionCost{{ResourceID: "item:" + id.String(), Amount: 1}, {ResourceID: "attack", Amount: 1}}
	p.SourceIDs = []string{srd521.OilDouseIdentity, "srd-5.2.1:content/actions/attack", "srd-5.2.1:content/d20-tests/saving-throws"}
	p.CostStatus = "fixture-only"
	return a, nil
}
