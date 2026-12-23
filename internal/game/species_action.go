package game

import (
	"context"
	"crypto/sha256"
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

// SpeciesPlan is what a previewed species action does, for confirmation.
type SpeciesPlan struct {
	// Verb is srd521.StonecunningEntry, or "make", "use" or "dismantle" for a
	// clockwork device. Effect is the Prestidigitation effect to make.
	Verb   string
	Effect string
	Device *srd521.ClockworkDevice
	// Maker names the other character who made the touched device, or is "".
	Maker string
	Build *srd521.Build
}

// sceneDevice is a live clockwork device within the character's reach.
type sceneDevice struct {
	srd521.ClockworkDevice
	maker string
}

// readSceneDevices lists the live devices the character can touch: their own
// and, outside an encounter, those of the same player's other characters in
// the same place. Edda keeps a device with the character who made it.
func readSceneDevices(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter, now int) ([]sceneDevice, error) {
	fighting := encounter != nil && encounter.Status == "active"
	rows, err := db.Query(ctx, `SELECT id,name,stats#>'{srd521,species}' FROM player_characters WHERE campaign_id=$1 AND (id=$2 OR (NOT $5 AND current_location_id=$3 AND user_id=$4 AND status='active')) AND jsonb_typeof(stats#>'{srd521,species,devices}')='array' ORDER BY id<>$2,id`, campaign, pc.ID, pc.CurrentLocationID, pc.UserID, fighting)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []sceneDevice
	for rows.Next() {
		var id uuid.UUID
		var name string
		var raw []byte
		if err := rows.Scan(&id, &name, &raw); err != nil {
			return nil, err
		}
		var species srd521.SpeciesRecord
		if json.Unmarshal(raw, &species) != nil {
			continue
		}
		if id == pc.ID {
			name = ""
		}
		for _, d := range species.LiveDevices(now) {
			out = append(out, sceneDevice{d, name})
		}
	}
	return out, rows.Err()
}

// ApplySpeciesActions lists on a sheet the actions the character's species
// gives, the clockwork devices they can touch and a running Tremorsense.
func ApplySpeciesActions(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, now int) error {
	encounter, err := ReadEncounter(ctx, db, campaign)
	if err != nil {
		return err
	}
	build, err := speciesBuild(pc.Stats)
	if err != nil || build == nil {
		return err
	}
	if build.Species != nil && srd521.ActiveWildShape(build, now) == nil {
		sheet.SpeciesActions = srd521.OwnSpeciesActions(sheet, *build.Species, now)
		if feet, _ := build.Species.Tremorsense(now); feet > 0 {
			ground, err := ReadSceneGround(ctx, db, campaign, pc.CurrentLocationID)
			if err != nil {
				return err
			}
			srd521.ApplyTremorsense(*build.Species, sheet, ground.Ground() == srd521.GroundStone, now)
		}
	}
	devices, err := readSceneDevices(ctx, db, campaign, pc, encounter, now)
	if err != nil {
		return err
	}
	var touch []srd521.CreationChoice
	for _, d := range devices {
		touch = append(touch, srd521.TouchDeviceAction(d.ClockworkDevice, d.maker, now))
	}
	sheet.SpeciesActions = append(touch, sheet.SpeciesActions...)
	return nil
}

func speciesBuild(stats []byte) (*srd521.Build, error) {
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	err := json.Unmarshal(stats, &envelope)
	return envelope.Build, err
}

// offGroundReason is why the character isn't standing on the ground, or "".
func offGroundReason(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter) (string, error) {
	if encounter != nil && encounter.Status == "active" {
		if encounter.Mount != nil {
			return "you are mounted", nil
		}
		if i := slices.IndexFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.ID == pc.ID }); i >= 0 && encounter.Actors[i].WalkBeforeFlight > 0 {
			return "you are flying", nil
		}
	}
	flight, err := ReadFlight(ctx, db, campaign, pc.ID, pc.Stats)
	if err != nil || flight == nil {
		return "", err
	}
	return "you are flying", nil
}

// feltThroughStone is how far, in feet, the character's Tremorsense reaches
// from where they stand now, or 0 when it isn't running or they don't stand on
// ground the owner ruled to be stone.
func feltThroughStone(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter, now int) (int, error) {
	build, err := speciesBuild(pc.Stats)
	if err != nil || build == nil || build.Species == nil {
		return 0, nil
	}
	feet, _ := build.Species.Tremorsense(now)
	if feet == 0 || srd521.ActiveWildShape(build, now) != nil {
		return 0, nil
	}
	ground, err := ReadSceneGround(ctx, db, campaign, pc.CurrentLocationID)
	if err != nil || ground.Ground() != srd521.GroundStone {
		return 0, err
	}
	if off, err := offGroundReason(ctx, db, campaign, pc, encounter); err != nil || off != "" {
		return 0, err
	}
	return feet, nil
}

// felt reports whether a Tremorsense reaching feet locates the target: it is
// in range, ruled to share the character's ground, and can't fly.
func (t MartialTarget) felt(feet int) bool {
	s := t.Space
	if feet == 0 || s.DistanceFeet == nil || *s.DistanceFeet > feet || s.GroundPath == nil || !*s.GroundPath {
		return false
	}
	block, err := t.statBlock()
	return err == nil && block != nil && block.Speeds["fly"] == 0
}

// prepareSpeciesAction previews Stonecunning or making, touching or
// dismantling a clockwork device. It writes nothing.
func prepareSpeciesAction(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	// A neutral base: Wisdom checks stay open in untrained armor.
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	result := &StoredAction{Preview: p}
	p.Intent = intent
	if !p.Available {
		return result, nil
	}
	p.Available, p.Modifier, p.Targets = false, nil, []ActionTarget{}
	refuse := func(reason string) (*StoredAction, error) { p.Reason = reason; return result, nil }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return refuse("Action previews are unavailable for this character build.")
	}
	build, err := speciesBuild(pc.Stats)
	if err != nil || build == nil || pc.UserID == uuid.Nil || pc.UserID != campaign.CreatedBy || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		return refuse("Choose one of your species' actions.")
	}
	plan := &SpeciesPlan{Build: build, Verb: intent.EntryID}
	var name string
	if intent.EntryID != srd521.StonecunningEntry {
		if plan.Verb, name = srd521.ParseClockworkEntry(intent.EntryID); plan.Verb == "" {
			return refuse("Choose one of your species' actions.")
		}
	}
	result.Species = plan
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	fighting := encounter != nil && encounter.Status == "active"
	now, err := ReadSpellClock(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	result.Clock = now
	names := map[string]string{srd521.StonecunningEntry: "Stonecunning", "make": "clockwork devices", "dismantle": "clockwork devices"}
	if reason := srd521.SpeciesFormReason(build, names[plan.Verb], now); plan.Verb != "use" && reason != "" {
		return refuse(reason)
	}
	own := srd521.SpeciesRecord{}
	if build.Species != nil {
		own = *build.Species
	}
	facts := []any{p.ExpectedRevision, now, encounter, own}
	p.CostStatus, p.Costs = "fixture-only", []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
	switch plan.Verb {
	case srd521.StonecunningEntry:
		ground, err := ReadSceneGround(ctx, database, campaign.ID, pc.CurrentLocationID)
		if err != nil {
			return nil, err
		}
		if reason := srd521.StonecunningReason(sheet, ground.Ground()); reason != "" {
			return refuse(reason)
		}
		off, err := offGroundReason(ctx, database, campaign.ID, pc, encounter)
		if err != nil {
			return nil, err
		}
		if off != "" {
			return refuse("Stonecunning needs you to touch the stone, and " + off + ".")
		}
		facts = append(facts, ground)
		p.Costs = append(p.Costs, ActionCost{ResourceID: srd521.TraitStonecunning, Amount: 1})
		p.SourceIDs = []string{sheet.SpeciesSource(), srd521.TremorsenseSourceID}
		p.Options = []string{
			fmt.Sprintf("Take a Bonus Action and spend 1 of your %d Stonecunning uses: for 10 minutes you have Tremorsense out to 60 feet while you stand on stone.", srd521.SpeciesUsesLeft(sheet, srd521.TraitStonecunning)),
			"In a fight you can locate and attack a creature on the same stone within 60 feet even when you can't see it, with Disadvantage. Tremorsense isn't sight: you still can't use anything that needs you to see the target.",
		}
	case "make":
		if fighting {
			return refuse("Making a clockwork device takes 10 minutes, and you are in a fight.")
		}
		if reason := srd521.ClockworkMakeReason(sheet, own, name, now); reason != "" {
			return refuse(reason)
		}
		// The device is made by casting Prestidigitation, so whatever stops the
		// cantrip stops the making.
		cast, err := PrepareStoredAction(ctx, database, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.SpellCast, EntryID: srd521.PrestidigitationSpell + ":" + srd521.PrestiLight}, lock)
		if err != nil {
			return nil, err
		}
		if !cast.Preview.Available {
			return refuse("You make the device by casting Prestidigitation, and you can't cast it now. " + cast.Preview.Reason)
		}
		plan.Effect = name
		outcome := srd521.ClockworkDevice{Effect: name}.Outcome()
		p.Costs = []ActionCost{}
		p.SourceIDs = []string{sheet.SpeciesSource(), srd521.SourceID(srd521.PrestidigitationSpell)}
		p.Options = []string{
			fmt.Sprintf("Spend 10 minutes casting Prestidigitation to make a Tiny clockwork device (Armor Class 5, 1 Hit Point). You now have %d of at most 3.", len(own.LiveDevices(now))),
			fmt.Sprintf("When a creature takes a Bonus Action to touch it: %s. A device does only this one effect.", outcome),
			"It works for 8 hours, or until you take a Utilize action to dismantle it.",
		}
	case "use", "dismantle":
		devices, err := readSceneDevices(ctx, database, campaign.ID, pc, encounter, now)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(devices, func(d sceneDevice) bool { return d.ID == name })
		if i < 0 {
			return refuse("That clockwork device isn't here, or it no longer works.")
		}
		d := devices[i]
		plan.Device, plan.Maker = &d.ClockworkDevice, d.maker
		facts = append(facts, d.ClockworkDevice)
		p.SourceIDs = []string{srd521.ClockworkSource}
		if plan.Verb == "use" {
			p.Options = []string{fmt.Sprintf("Take a Bonus Action to touch the device: %s.", d.Outcome())}
			break
		}
		if d.maker != "" {
			return refuse("Only the Gnome who made a clockwork device can dismantle it.")
		}
		p.Costs = []ActionCost{{ResourceID: "action", Amount: 1}}
		p.Options = []string{"Take a Utilize action to dismantle the device. It stops working for good."}
	}
	if fighting {
		if reason := speciesTurnReason(encounter, pc.ID, SpendKind(intent)); reason != "" {
			return refuse(reason)
		}
		result.Encounter = encounter
	}
	encoded, err := json.Marshal(facts)
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("species-v1:%x", sha256.Sum256(encoded))
	p.Available, p.Reason = true, ""
	return result, nil
}

// speciesTurnReason is why the character can't spend this on a species action
// in a fight now, or "".
func speciesTurnReason(encounter *combat.Encounter, actor uuid.UUID, kind string) string {
	if encounter.Reaction != nil && encounter.Reaction.Pending != nil {
		return "Choose or decline the pending reaction before continuing."
	}
	if !encounter.Active().Player || encounter.Active().ID != actor {
		return "This needs your own encounter turn."
	}
	trial := *encounter
	trial.Actors = slices.Clone(encounter.Actors)
	if err := trial.Spend(actor, kind); err != nil {
		reason := err.Error()
		return strings.ToUpper(reason[:1]) + strings.TrimSuffix(reason[1:], ".") + "."
	}
	return ""
}
