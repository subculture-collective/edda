package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmTold casts an older spell that the storyteller plays (srd521.ToldSpell), or uses
// a live one again.
func confirmTold(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, first game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	story, choice := plan.Story, srd521.CastChoice(plan.Choice)
	spell := story.Spell
	if story.Told == nil || spell.StoryAsks(choice) && (story.Ruling == nil || story.Ruling.Told == nil || story.SaysNo() && spell.Fails == "") {
		return ErrActionRefresh
	}
	if srd521.ToldUse(spell.ID, choice) {
		return useTold(ctx, tx, campaign, pc, plan, first, encounter, r)
	}
	if plan.Material != nil && plan.Spell.ComponentNeed().Consumed {
		if err := consumeMaterial(ctx, tx, campaign, pc.ID, plan.Material); err != nil {
			return err
		}
	}
	says := func(target, outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{Target: target, Outcome: outcome})
	}
	if story.SaysNo() {
		says(spell.Label, "“"+story.Ruling.What+"”. "+spell.Fails)
		return nil
	}
	slot := max(spell.Level, request.Intent.SlotLevel)
	cast := game.StoryMagic{Cast: request.ActionID, Spell: spell.ID, Slot: slot, Choice: choice, Location: *pc.CurrentLocationID, Place: story.Place, At: r.TimeAfter, Told: &game.ToldRecord{}}
	if story.Ruling != nil {
		cast.What, cast.Tells = story.Ruling.What, story.Ruling.Tells
		cast.Told.Message = story.Ruling.Told.Message
	}
	if spell.Illusion {
		cast.DC = dc
	}
	span := spell.Span(choice, slot, plan.Metamagic != nil && plan.Metamagic.Plan.ExtendsSpell(spell.ID))
	if span > 0 {
		cast.Until = r.TimeAfter + span
	}
	if plan.Item != nil && plan.Item.Record.ID == srd521.HatOfDisguiseID {
		cast.Told.Hat = request.Intent.ItemID
	}
	switch spell.ID {
	case srd521.SendingSpell:
		face, arrives, err := srd521.SendingArrival(!story.Ruling.Told.Elsewhere, dice)
		if err != nil {
			return err
		}
		if !arrives {
			says(spell.Label, fmt.Sprintf("“%s”. You said: “%s”. The message doesn't get to the other plane (d20 %d), and you know it", cast.What, cast.Told.Message, face))
			return nil
		}
	case srd521.AnimalMessengerSpell:
		beast := srd521.TinyBeastNamed(story.Ruling.Told.Beast)
		if beast == nil {
			return ErrActionRefresh
		}
		if beast.Refuses {
			says(beast.Name, "succeeds on its Charisma saving throw by itself, because its Challenge Rating isn't 0. It doesn't carry your message")
			return nil
		}
		save, err := srd521.AreaSave{DC: dc, Modifier: beast.Save}.Roll(dice)
		if err != nil {
			return err
		}
		if save.Success {
			says(beast.Name, fmt.Sprintf("succeeds on its Charisma saving throw (%d against DC %d). It doesn't carry your message", save.Total, dc))
			return nil
		}
		says(beast.Name, fmt.Sprintf("fails its Charisma saving throw (%d against DC %d) and sets off", save.Total, dc))
		cast.Told.Beast = beast.Name
		if there := r.TimeAfter + beast.Travels(story.Ruling.Told.Miles); there <= cast.Until {
			cast.Told.Arrives = there
		}
	case srd521.SeemingSpell:
		for _, t := range story.Told.Who {
			if slices.Contains(story.Told.Unwilling, t.ID) {
				saver, err := saverFor(ctx, tx, campaign, pc.ID, pc.CurrentLocationID, t.ID, "charisma", "", dc, encounter)
				if err != nil {
					return err
				}
				save, err := saver.Save.Roll(dice)
				if err != nil {
					return err
				}
				if save.Success {
					says(t.Name, fmt.Sprintf("succeeds on a Charisma saving throw (%d against DC %d)%s and looks as before", save.Total, dc, saver.from()))
					continue
				}
				says(t.Name, fmt.Sprintf("fails a Charisma saving throw (%d against DC %d)%s", save.Total, dc, saver.from()))
			}
			cast.Told.Who = append(cast.Told.Who, game.ToldOne{ID: t.ID, Name: t.Name})
		}
		if len(cast.Told.Who) == 0 {
			says(spell.Label, "changes nobody")
			return nil
		}
	}
	outcome := storySaid(cast)
	if cast.Told.Message != "" {
		outcome += "The message: “" + cast.Told.Message + "”. "
	}
	outcome += spell.EffectFor(choice, slot)
	switch {
	case spell.Permanent(slot), spell.Dispelled:
		outcome += " It lasts until dispelled"
	case span > 0 && spell.Concentration == 0:
		outcome += " It lasts " + srd521.TimeLeft(span)
	}
	says(spell.Label, strings.TrimSuffix(outcome, "."))
	if !spell.Lasts() {
		return nil
	}
	live := slices.Clone(story.Live)
	if spell.Once {
		live = slices.DeleteFunc(live, func(m game.StoryMagic) bool {
			again := m.Spell == spell.ID && m.Told != nil
			if again && encounter != nil {
				encounter.ForgetNotices(m.Cast)
			}
			return again
		})
	}
	foesNotice(encounter, story.Told.Notices, cast)
	return game.SaveStoryMagic(ctx, tx, campaign, pc.ID, append(live, cast))
}

// useTold uses a live told spell again.
func useTold(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, target game.CohortTarget, encounter *combat.Encounter, r *srd521.CohortCastReceipt) error {
	story := plan.Story
	live := slices.Clone(story.Live)
	i := slices.IndexFunc(live, func(m game.StoryMagic) bool {
		return m.Cast == target.ID && m.Spell == plan.Spell.ID && m.Told != nil
	})
	if i < 0 {
		return ErrActionRefresh
	}
	m, outcome := &live[i], ""
	if story.Ruling != nil {
		if !story.Spell.Looks(plan.Choice) {
			m.What = story.Ruling.What
		}
		m.Tells = story.Ruling.Tells
	}
	switch plan.Choice {
	case srd521.ClairvoyanceSwitch:
		if m.Choice == srd521.ClairvoyanceHearing {
			m.Choice, outcome = srd521.ClairvoyanceSeeing, "you see through it now. "
		} else {
			m.Choice, outcome = srd521.ClairvoyanceHearing, "you hear through it now. "
		}
		outcome += storySaid(*m)
	case srd521.DancingLightsMove:
		outcome = "move up to 60 feet"
	case srd521.SilentImageMove, srd521.MajorImageMove:
		// The image is something new for whoever took it for real.
		if encounter != nil {
			encounter.ForgetNotices(m.Cast)
		}
		foesNotice(encounter, story.Told.Notices, *m)
		fallthrough
	default:
		outcome = storySaid(*m)
	}
	if plan.Choice != srd521.CohortSense && plan.Choice != srd521.ClairvoyanceSwitch {
		m.Location, m.Place = *pc.CurrentLocationID, story.Place
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: plan.Spell.Label, Outcome: strings.TrimSuffix(strings.TrimSpace(outcome), ".")})
	return game.SaveStoryMagic(ctx, tx, campaign, pc.ID, live)
}

// foesNotice has the enemies in a fight act on an illusion, as the storyteller said.
func foesNotice(encounter *combat.Encounter, notices []combat.Notice, m game.StoryMagic) {
	if !activeEncounter(encounter) {
		return
	}
	for _, n := range notices {
		if n.Cast, n.DC = m.Cast, m.DC; !m.Knows(n.Foe) {
			encounter.Notice(n)
		}
	}
}

// noticed is the turn of an enemy that acts on an illusion of the player's. It reports
// whether that took its turn.
func (r *emanationRun) noticed(ctx context.Context, encounter *combat.Encounter) (bool, error) {
	foe := encounter.Active()
	n := encounter.NoticeOf(foe.ID)
	if n == nil || foe.Player || foe.Ally || !encounter.Budget.Action || encounter.Budget.Turned || encounter.Budget.Commanded != "" || foe.IsIncapacitated() || foe.CantTakeActions() {
		return false, nil
	}
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return false, err
	}
	now, err := game.ReadSpellClock(ctx, r.tx, r.campaignID)
	if err != nil {
		return false, err
	}
	image := game.LiveIllusion(caster.Stats, caster.Location, now, n.Cast)
	if image == nil {
		encounter.ForgetNotices(n.Cast)
		return false, nil
	}
	spell, name, does, dc := image.Contract(), foe.Name, n.Does, n.DC
	known := func() error {
		one := game.ToldOne{ID: foe.ID, Name: name}
		done := combat.Notice{Cast: image.Cast, Foe: one.ID, Does: srd521.NoticeIgnores}
		encounter.Notice(done)
		return game.KnowIllusion(ctx, r.tx, r.campaignID, caster.ID, now, image.Cast, one)
	}
	switch does {
	case srd521.NoticeTouches:
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s spends its turn on your %s, finds nothing solid there and knows it for an illusion.", name, spell.Label))
		return true, known()
	case srd521.NoticeStudies:
		modifier, ok := game.FoeCheckModifier(encounter, foe.ID, "investigation", "int")
		if !ok {
			n.Does = ""
			return false, nil
		}
		rolled, err := foeStudies(ctx, r.tx, r.campaignID, encounter, modifier, dc, r.dice)
		if err != nil {
			return false, err
		}
		found := "finds nothing wrong with it"
		if rolled.Success {
			found = "knows it for an illusion"
			if err := known(); err != nil {
				return false, err
			}
		} else {
			n.Does = ""
		}
		r.areaSaves = append(r.areaSaves, &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: image.Cast.String(), Spell: spell.ID, CreatureID: foe.ID.String(), Creature: name, Trigger: "action", Success: rolled.Success, SourceIDs: []string{srd521.SourceID(spell.ID)},
			Reason: fmt.Sprintf("%s takes a Study action to examine your %s, an Intelligence (Investigation) check (%d against DC %d), and %s.", name, spell.Label, rolled.Total, dc, found)})
		return true, nil
	}
	n.Does = ""
	note := "%s takes your %s for real and spends its turn on it."
	if srd521.Disguises(spell.ID) {
		note = "%s is taken in by your %s and spends its turn on something other than the fight."
	}
	r.areaNotes = append(r.areaNotes, fmt.Sprintf(note, name, spell.Label))
	return true, nil
}

// settleDisguiseHats ends the disguise from every Hat of Disguise that is no longer worn.
// The note says what ended.
func settleDisguiseHats(ctx context.Context, tx pgx.Tx, campaign uuid.UUID) (string, error) {
	rows, err := tx.Query(ctx, `SELECT p.id,p.name,p.stats->'srd521_story_magic' FROM player_characters p
		WHERE p.campaign_id=$1 AND EXISTS(SELECT 1 FROM jsonb_path_query(p.stats,'$.srd521_story_magic[*].told.hat_id') h
			WHERE NOT EXISTS(SELECT 1 FROM items i WHERE i.id::text=h#>>'{}' AND i.player_character_id=p.id AND i.equipped)) ORDER BY p.id FOR UPDATE`, campaign)
	if err != nil {
		return "", err
	}
	type character struct {
		ID    uuid.UUID
		Name  string
		Magic []byte
	}
	characters, err := pgx.CollectRows(rows, pgx.RowToStructByPos[character])
	if err != nil {
		return "", err
	}
	note := ""
	for _, c := range characters {
		var magic []json.RawMessage
		if err := json.Unmarshal(c.Magic, &magic); err != nil {
			return "", err
		}
		kept := []json.RawMessage{}
		for _, raw := range magic {
			var one struct {
				Told struct {
					Hat uuid.UUID `json:"hat_id"`
				} `json:"told"`
			}
			if err := json.Unmarshal(raw, &one); err != nil {
				return "", err
			}
			if one.Told.Hat != uuid.Nil {
				var worn bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND equipped)`, one.Told.Hat, campaign, c.ID).Scan(&worn); err != nil {
					return "", err
				}
				if !worn {
					continue
				}
			}
			kept = append(kept, raw)
		}
		if err := saveSpellEnvelope(ctx, tx, campaign, c.ID, game.StoryMagicKey, kept); err != nil {
			return "", err
		}
		note += fmt.Sprintf(" The disguise from the hat ends, and %s looks as before.", c.Name)
	}
	return note, nil
}
