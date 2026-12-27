package engine

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// resolveDragonWings manifests, dismisses or restores the isolated Draconic
// Sorcerer's Dragon Wings in the active encounter; the caller already spent
// the Bonus Action a manifestation takes. The saved wings and the encounter's
// Speed change together: the encounter's Fly Speed is the wings'.
func resolveDragonWings(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, entry string, now int) (*srd521.DragonWingsReceipt, error) {
	if encounter == nil || encounter.Status != "active" {
		return nil, ErrActionRefresh
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	var (
		r   *srd521.DragonWingsReceipt
		err error
	)
	switch entry {
	case "":
		r, err = srd521.ManifestDragonWings(&envelope.Build, sheet, now)
		if err == nil {
			walk := sheet.WalkingSpeed()
			if walk == 0 {
				walk = 30
			}
			fly := srd521.DragonWingsFlySpeed + largeFormFeet(pc.Stats, now)
			encounter.SetActiveSpeed(max(walk, fly))
			if walk < fly {
				encounter.Active().WalkBeforeFlight = walk
			}
		}
	case srd521.DragonWingsDismissEntry:
		r, err = srd521.DismissDragonWings(&envelope.Build, sheet, now)
		if err == nil {
			encounter.SetActiveSpeed(sheet.WalkingSpeed())
		}
	case srd521.DragonWingsRestoreEntry:
		r, err = srd521.RestoreDragonWings(&envelope.Build, sheet)
	default:
		err = ErrActionRefresh
	}
	if err != nil {
		return nil, ErrActionRefresh
	}
	features, err := json.Marshal(envelope.Build.Features)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, features, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID)); err != nil {
		return nil, err
	}
	return r, nil
}

// encounterSpeeds is the Speed a character starts a fight with and, when flight
// supplies the larger movement budget, the walking allowance under it. Wild Shape
// and Polymorph replace the walking form.
func encounterSpeeds(pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, now, flight int, mist bool) (speed, walkBeforeFlight int) {
	walk := sheet.WalkingSpeed()
	if form := beastShape(pc.Stats, now); form != nil {
		walk = form.Speeds["walk"]
	}
	return flyingSpeed(walk, flight, mist)
}

// flyingSpeed is the movement budget of a creature with a Speed of walk feet, or 0
// for the usual 30, and a Fly Speed of flight feet, and the walking allowance it
// keeps under a higher Fly Speed. A cloud of mist only flies, however slowly.
func flyingSpeed(walk, flight int, mist bool) (speed, walkBeforeFlight int) {
	feet := walk
	if feet == 0 {
		feet = 30
	}
	if mist {
		return flight, feet
	}
	if flight <= feet {
		return walk, 0
	}
	return flight, feet
}

// flightFeet is the greatest Fly Speed a character has from a Fly spell, a flying
// item it uses, Wind Walk or Dragon Wings, or 0. A Potion of Flying gives no more than the
// character's own Speed, so it changes no budget. mist reports Gaseous Form, whose
// own Fly Speed replaces every other way to move.
func flightFeet(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, sheet *srd521.CharacterSheet, stats []byte, now int) (flight int, mist bool, err error) {
	form, err := game.GaseousFormOn(ctx, tx, campaignID, actorID, now)
	if err != nil {
		return 0, false, err
	}
	if form != nil {
		return srd521.GaseousFormFlyFeet, true, nil
	}
	live, err := game.ReadCohortEffects(ctx, tx, campaignID, actorID, srd521.FlySpell, now)
	if err != nil {
		return 0, false, err
	}
	for _, e := range live {
		if !e.Potion {
			flight = max(flight, e.FlyFeet(0))
		}
	}
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &envelope) == nil && beastShape(stats, now) == nil {
		flight = max(flight, srd521.DragonWingsFlyAt(envelope.Build, sheet, now))
	}
	if shape := srd521.PolymorphShape(envelope.Build); shape != nil {
		flight = max(flight, shape.Monster.Speeds["fly"])
	}
	if srd521.WindWalkOn(stats, now).IsCloud(now) {
		flight = max(flight, srd521.WindWalkFlyFeet)
	}
	if flight > 0 {
		flight += largeFormFeet(stats, now)
	}
	return flight, false, nil
}

// settleFlight brings the acting character's Speed in the fight into step with the
// flight it has now. A Fly spell, a flying item or Gaseous Form that starts or ends changes the
// encounter's Speed as it would have at the start.
func settleFlight(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, sheet *srd521.CharacterSheet, encounter *combat.Encounter) error {
	if !activeEncounter(encounter) {
		return nil
	}
	a := encounterActor(encounter, actorID)
	if a == nil {
		return nil
	}
	now, err := game.ReadSpellClock(ctx, tx, campaignID)
	if err != nil {
		return err
	}
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, actorID, campaignID).Scan(&stats); err != nil {
		return err
	}
	flight, mist, err := flightFeet(ctx, tx, campaignID, actorID, sheet, stats, now)
	if err != nil {
		return err
	}
	// Nobody flies underwater.
	if encounter.Underwater() && !mist {
		flight = 0
	}
	encounter.Swim(actorID, swimFeet(sheet, stats, actorID, now))
	walk := a.Speed
	if a.WalkBeforeFlight > 0 {
		walk = a.WalkBeforeFlight
	}
	if speed, before := flyingSpeed(walk, flight, mist); speed != a.Speed || before != a.WalkBeforeFlight {
		encounter.SetFlight(actorID, speed, before)
	}
	return nil
}

// swimFeet is the character's Swim Speed now, or 0: its form's, or its own with the
// Aquatic Adaptation of Alter Self.
func swimFeet(sheet *srd521.CharacterSheet, stats []byte, actorID uuid.UUID, now int) int {
	if form := beastShape(stats, now); form != nil {
		return form.Speeds["swim"]
	}
	if self := game.ActiveAlterSelf(stats, actorID, now); self != nil && self.Choice == srd521.AlterSelfAquatic {
		return max(sheet.SwimSpeed, sheet.WalkingSpeed())
	}
	return sheet.SwimSpeed
}

// beastShape is the Beast the character is, through Polymorph or a live Wild Shape,
// or nil.
func beastShape(stats []byte, now int) *srd521.Monster {
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &envelope) != nil {
		return nil
	}
	if shape := srd521.PolymorphShape(envelope.Build); shape != nil {
		return &shape.Monster
	}
	shape := srd521.ActiveWildShape(envelope.Build, now)
	if shape == nil {
		return nil
	}
	form, _, err := srd521.WildShapeRecord(shape.Form)
	if err != nil {
		return nil
	}
	return &form
}
