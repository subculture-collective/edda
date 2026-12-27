package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// A Wight's Life Drain on a creature, and the Zombies that rise from the Humanoids it
// slays (docs/wight.md).

// drainable reports that a Wight with this stat block uses Life Drain on target.
func drainable(encounter *combat.Encounter, wight srd521.FoeStatBlock, target uuid.UUID) bool {
	facts, ok := encounter.FactsOf(target)
	if !ok {
		return false
	}
	m, err := npcRecord(facts)
	return err == nil && m != nil && wight.DrainsLife(*m)
}

// drainCreature settles Life Drain on another creature, as lifeDrain does on the
// player's character. A Humanoid that dies of it will rise as the Wight's Zombie.
func (r *emanationRun) drainCreature(ctx context.Context, e *combat.Encounter, wight, target *combat.EncounterActor, foe srd521.FoeStatBlock) error {
	saver, err := statBlockSaver(ctx, r.tx, r.campaignID, wight.ID, target, "constitution", srd521.WightLifeDrainDC, e)
	if err != nil {
		return err
	}
	if saver == nil {
		return ErrActionRefresh
	}
	save, err := saver.Save.Roll(r.dice)
	if err != nil {
		return err
	}
	receipt, err := srd521.ResolveLifeDrain(foe, save, r.dice)
	if err != nil {
		return err
	}
	receipt.Target = target.Name
	note := lifeDrainNote(wight.Name, target.Name, save, saver.Notes)
	watch, humanoid := watchRoll(e, target.ID), npcType(e, target.ID) == "humanoid"
	if !save.Success {
		// A summon's stat block can halve or ignore the damage, or keep it up.
		hit := &srd521.AttackReceipt{DamageType: "necrotic", Damage: receipt.Rolled, Outcome: "hit"}
		var summon *srd521.Summon
		if facts, ok := e.FactsOf(target.ID); ok {
			summon = facts.Summon
		}
		amount, err := summonDamage(summon, target.HP, hit, srd521.SavedBy(r.dice, target.ID.String(), target.Name))
		if err != nil {
			return err
		}
		hp, taken, resisted, err := damageCreature(withSummonTraits(withoutKillTracking(ctx)), r.tx, r.campaignID, target.ID, srd521.DamagePart{Type: "necrotic", Amount: amount}, e)
		if err != nil {
			return err
		}
		e.SetHP(target.ID, hp)
		receipt.Damage, receipt.Resistance = taken, resisted
		note += fmt.Sprintf(" %d necrotic damage.%s", taken, srd521.ResistanceNote(resisted))
		switch {
		case hp <= 0:
			if humanoid {
				if receipt.Rises, err = r.markDrained(ctx, e, wight.ID, target.ID, false); err != nil {
					return err
				}
			}
		case taken > 0:
			receipt.MaxHPBefore = target.MaxHP
			lowered, err := reduceCreatureHitPointMaximum(ctx, r.tx, r.campaignID, game.CohortTarget{ID: target.ID, MaxHP: target.MaxHP}, e, srd521.HPMaxReduction{ID: uuid.NewString(), Source: srd521.WightSource, Amount: taken})
			if err != nil {
				return err
			}
			receipt.MaxHPAfter = target.MaxHP
			receipt.Reduction = receipt.MaxHPBefore - receipt.MaxHPAfter
			note += " " + capitalWord(strings.TrimPrefix(lowered, "; ")) + "."
		}
	}
	if receipt.Rises {
		note += willRise(target.Name)
	}
	r.lifeDrains = append(r.lifeDrains, receipt)
	r.areaNotes = append(r.areaNotes, note)
	return watch.noteSave(ctx, r.tx, r.campaignID, e, wight.ID, "Life Drain", "constitution", save)
}

// lifeDrainNote tells of Life Drain's saving throw.
func lifeDrainNote(wight, target string, save srd521.SaveRoll, notes []string) string {
	word := "succeeds on"
	if !save.Success {
		word = "fails"
	}
	note := fmt.Sprintf("%s uses Life Drain: %s %s a Constitution saving throw (d20 %d = %d against DC %d).", wight, target, word, save.Die, save.Total, save.DC)
	for _, from := range notes {
		note += saveNote(from)
	}
	return note
}

func willRise(name string) string {
	return fmt.Sprintf(" The body of %s will rise as a Zombie in 24 hours, unless %s is brought back to life or the body is destroyed.", name, name)
}

// markDrained marks the body of a Humanoid that a Wight's Life Drain killed. It
// reports false for one that isn't dead after all.
func (r *emanationRun) markDrained(ctx context.Context, e *combat.Encounter, wight, body uuid.UUID, character bool) (bool, error) {
	now, err := r.now(ctx, e)
	if err != nil {
		return false, err
	}
	mark, err := json.Marshal(srd521.Rises{Wight: wight.String(), At: now + srd521.WightZombieSeconds, Feet: max(0, e.DistanceTo(body))})
	if err != nil {
		return false, err
	}
	sql := `UPDATE npcs SET properties=jsonb_set(properties,'{` + srd521.RisesKey + `}',$3::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2 AND NOT alive`
	if character {
		sql = `UPDATE player_characters SET stats=jsonb_set(stats,'{` + srd521.RisesKey + `}',$3::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2 AND COALESCE((stats#>>'{srd521_death_saves,dead}')::boolean,false)`
	}
	tag, err := r.tx.Exec(ctx, sql, r.campaignID, body, mark)
	return err == nil && tag.RowsAffected() == 1, err
}

// riseForWight has a body that a Wight's Life Drain killed rise as the Wight's Zombie
// once its 24 hours are over and no fight is on. It stays dead when the creature lives
// again, nothing is left of the body, a Gentle Repose protects it or the Wight already
// controls twelve Zombies. The note is empty where no character sees the body.
func riseForWight(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, fighting bool, b slainBody, mark *srd521.Rises, now int) (string, error) {
	if b.Alive || srd521.LeftNoBody(b.Data) {
		return "", b.forget(ctx, tx, campaign)
	}
	if now < mark.At || fighting {
		return "", nil
	}
	if srd521.UnderGentleRepose(b.Data, mark.At) {
		return "", b.forget(ctx, tx, campaign)
	}
	var wight struct {
		Name        string
		Alive       bool
		Disposition int
		Bond        []byte
		Zombies     int
	}
	err := tx.QueryRow(ctx, `SELECT w.name,w.alive,w.disposition,w.properties->'`+srd521.SummonKey+`',
			(SELECT count(*) FROM npcs z WHERE z.campaign_id=w.campaign_id AND z.alive AND z.properties->>'`+srd521.WightZombieKey+`'=w.id::text)
		FROM npcs w WHERE w.id=$1::uuid AND w.campaign_id=$2 FOR UPDATE OF w`, mark.Wight, campaign).Scan(&wight.Name, &wight.Alive, &wight.Disposition, &wight.Bond, &wight.Zombies)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("read the Wight: %w", err)
	}
	var seen bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM player_characters WHERE campaign_id=$1 AND current_location_id=$2 AND id<>$3)`, campaign, b.Location, b.ID).Scan(&seen); err != nil {
		return "", err
	}
	if wight.Alive && wight.Zombies >= srd521.WightZombies {
		note := ""
		if seen {
			note = fmt.Sprintf("%s doesn't rise: %s already controls %d Zombies.", b.Name, wight.Name, wight.Zombies)
		}
		return note, b.forget(ctx, tx, campaign)
	}
	m, _, err := srd521.ZombieRecord()
	if err != nil {
		return "", err
	}
	follows, disposition := "nobody: the Wight that killed it is destroyed", -100
	properties := map[string]any{srd521.WightZombieKey: ""}
	if wight.Alive {
		follows, disposition = wight.Name, wight.Disposition
		properties[srd521.WightZombieKey] = mark.Wight
		// A Wight that obeys its caster brings its Zombies to the caster's side.
		if bond, err := srd521.DecodeSummon(wight.Bond); err == nil && bond != nil && bond.Source == srd521.CreateUndeadSpell && now < bond.ControlledUntil {
			summon, _, err := srd521.NewWightZombie(*bond, mark.Wight)
			if err != nil {
				return "", ErrActionRefresh
			}
			caster, err := uuid.Parse(summon.CasterID)
			if err != nil {
				return "", ErrActionRefresh
			}
			facts, err := game.SummonTargetFacts(caster, game.CohortTarget{Distance: mark.Feet, Cover: "none"}, nil)
			if err != nil {
				return "", err
			}
			properties[srd521.SummonKey], properties["srd521_target"] = summon, json.RawMessage(facts)
		}
	}
	encoded, err := json.Marshal(properties)
	if err != nil {
		return "", err
	}
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,description,disposition,hp,location_id,properties) VALUES($1,$2,$3,$4,$5,$6,$7::jsonb) RETURNING id`,
		campaign, b.Name+" ("+m.Name+")", "The body of "+b.Name+", which walks as a Zombie since a Wight's Life Drain killed it.", disposition, m.HP.Average, b.Location, encoded).Scan(&id); err != nil {
		return "", fmt.Errorf("raise the drained: %w", err)
	}
	if err := b.risen(ctx, tx, campaign); err != nil || !seen {
		return "", err
	}
	note := fmt.Sprintf("%s rises as a %s with %d Hit Points, 24 hours after a Wight's Life Drain, and follows %s.", b.Name, m.Name, m.HP.Average, follows)
	return note, logRisen(ctx, tx, campaign, "Life Drain", []uuid.UUID{id}, note)
}

// freeWightZombies ends the control of a Wight that is destroyed over its Zombies,
// which then obey nobody. The note names those that a character sees.
func freeWightZombies(ctx context.Context, tx pgx.Tx, campaign uuid.UUID) (string, error) {
	rows, err := tx.Query(ctx, `UPDATE npcs z SET disposition=-100,properties=jsonb_set(z.properties-'`+srd521.SummonKey+`'-'srd521_target','{`+srd521.WightZombieKey+`}','""'),updated_at=clock_timestamp()
		WHERE z.campaign_id=$1 AND z.alive AND z.properties->>'`+srd521.WightZombieKey+`'<>''
		AND NOT EXISTS(SELECT 1 FROM npcs w WHERE w.campaign_id=z.campaign_id AND w.id::text=z.properties->>'`+srd521.WightZombieKey+`' AND w.alive)
		RETURNING z.name,EXISTS(SELECT 1 FROM player_characters p WHERE p.campaign_id=z.campaign_id AND p.current_location_id=z.location_id)`, campaign)
	if err != nil {
		return "", fmt.Errorf("free a Wight's Zombies: %w", err)
	}
	type zombie struct {
		Name string
		Seen bool
	}
	freed, err := pgx.CollectRows(rows, pgx.RowToStructByPos[zombie])
	if err != nil {
		return "", fmt.Errorf("free a Wight's Zombies: %w", err)
	}
	var names []string
	for _, z := range freed {
		if z.Seen {
			names = append(names, z.Name)
		}
	}
	if len(names) == 0 {
		return "", nil
	}
	slices.Sort(names)
	return "With the Wight destroyed, nobody controls " + strings.Join(names, ", ") + " any more.", nil
}

// riseInStory is raiseTheSlain after a story tool, which can let time pass. The note
// goes to the storyteller with the tool's result.
func riseInStory(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, result *tools.ToolResult) error {
	encounter, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil || activeEncounter(encounter) {
		return err
	}
	risen, err := raiseTheSlain(ctx, tx, campaign, nil)
	if err != nil || risen == "" {
		return err
	}
	if result.Data == nil {
		result.Data = map[string]any{}
	}
	result.Data["risen"] = risen
	return nil
}
