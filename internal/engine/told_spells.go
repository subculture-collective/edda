package engine

import (
	"cmp"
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
		return useTold(ctx, tx, campaign, pc, plan, first, encounter, r, dc, dice)
	}
	if plan.Material != nil && plan.Spell.ComponentNeed().Consumed {
		if err := consumeMaterial(ctx, tx, campaign, pc.ID, plan.Material); err != nil {
			return err
		}
	}
	says := func(target, outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{Target: target, Outcome: outcome})
	}
	if plan.Item != nil && plan.Item.Casting.Harms > 0 {
		return readsWrong(ctx, tx, campaign, pc, encounter, plan.Item, r, dice)
	}
	if r.Charges != nil && r.Charges.Failed {
		says(spell.Label, cmp.Or(r.Charges.Became, strings.TrimSpace(plan.Item.Casting.Fails)))
		return nil
	}
	if plan.Item != nil && plan.Item.Casting.GP > 0 {
		if err := paySupplies(ctx, tx, campaign, pc.ID, plan); err != nil {
			return err
		}
	}
	if r.Charges != nil && r.Charges.Became != "" {
		says(spell.Label, r.Charges.Became)
		return nil
	}
	if spell.ID == srd521.WandOfWonderID {
		return releasesWonder(ctx, tx, campaign, pc, plan, encounter, request, r, dice)
	}
	if story.SaysNo() {
		says(spell.Label, "“"+story.Ruling.What+"”. "+spell.Fails)
		story.Told.Over = spell.Concentration > 0
		return nil
	}
	slot := max(spell.Level, request.Intent.SlotLevel)
	cast := game.StoryMagic{Cast: request.ActionID, Spell: spell.ID, Slot: slot, Choice: choice, Location: *pc.CurrentLocationID, Place: story.Place, At: r.TimeAfter, Told: &game.ToldRecord{}}
	if story.Ruling != nil {
		cast.What, cast.Tells = story.Ruling.What, story.Ruling.Tells
		cast.Told.Message = story.Ruling.Told.Message
	}
	if spell.Illusion || plan.Item != nil {
		cast.DC = dc
	}
	cast.Unheld = plan.Item != nil && plan.Item.Casting.Free
	span := spell.Span(choice, slot, plan.Metamagic != nil && plan.Metamagic.Plan.ExtendsSpell(spell.ID))
	if span > 0 {
		cast.Until = r.TimeAfter + span
	}
	if plan.Item != nil && plan.Item.Record.ID == srd521.HatOfDisguiseID {
		cast.Told.Hat = request.Intent.ItemID
	}
	if plan.Item != nil && spell.Kept {
		cast.Told.Hat = request.Intent.ItemID
	} else if srd521.IsToldItem(spell.ID) && plan.Item.Casting.Dose == "" && (r.Charges == nil || !r.Charges.Destroyed()) {
		cast.Told.Item = request.Intent.ItemID
		if srd521.SpendsItem(spell.ID) {
			if err := setItemProperties(ctx, tx, campaign, pc.ID, request.Intent.ItemID, map[string]any{srd521.ItemWorksKey: request.ActionID.String()}); err != nil {
				return err
			}
		}
	}
	if plan.Item != nil && spell.ID == srd521.ScryingSpell {
		cast.Told.Note = plan.Item.Casting.Note
	}
	live := slices.Clone(story.Live)
	if bonus := srd521.BreaksWith(spell.ID, slotCharges(plan)); spell.Breaks != "" {
		check, err := srd521.AreaSave{DC: story.Ruling.Told.Save, Modifier: bonus}.Roll(dice)
		if err != nil {
			return err
		}
		word := fmt.Sprintf("“%s”. Strength check %d vs DC %d: ", cast.What, check.Total, story.Ruling.Told.Save)
		if check.Success {
			says(spell.Label, word+"it breaks")
		} else {
			says(spell.Label, word+"it holds")
		}
		return nil
	}
	rolled, err := srd521.RollTold(spell.ID, dice)
	if err != nil {
		return err
	}
	if rolled != nil {
		cast.Told.Note = rolled.Text
	}
	if spell.Saves != "" {
		save, err := srd521.AreaSave{DC: dc, Modifier: story.Ruling.Told.Save, Advantage: story.Ruling.Told.Eased}.Roll(dice)
		if err != nil {
			return err
		}
		word := fmt.Sprintf("“%s”. The creature %s a %s saving throw (%d against DC %d). ", cast.What, map[bool]string{true: "succeeds on", false: "fails"}[save.Success], abilityLabel(spell.Saves), save.Total, dc)
		if save.Success {
			says(spell.Label, word+strings.TrimSuffix(spell.Resisted, "."))
			return nil
		}
		says(spell.Label, strings.TrimSuffix(word, ". "))
	}
	switch spell.ID {
	case srd521.ContactOtherPlaneSpell:
		if choice != srd521.ContactPatronChoice {
			reached, err := reachesPlane(ctx, tx, campaign, pc, encounter, request.ActionID, r, dice)
			if err != nil || !reached {
				return err
			}
		}
	case srd521.ScryingSpell:
		if choice == srd521.ScryingLocationChoice {
			break
		}
		save, err := srd521.AreaSave{DC: dc, Modifier: story.Ruling.Told.Save}.Roll(dice)
		if err != nil {
			return err
		}
		if save.Success {
			says(spell.Label, "“"+cast.What+"”. The creature succeeds on its Wisdom saving throw. No sensor appears, and you can't use this spell on it again for 24 hours")
			story.Told.Over = true
			return game.ResistScrying(ctx, tx, campaign, pc, cast.What, r.TimeAfter)
		}
	case srd521.DetectThoughtsSpell:
		if choice == srd521.CohortReadThoughts {
			cast.Told.Read = game.ReadNow(encounter)
		}
	case srd521.SensorThoughts:
		cast.Told.Read = game.ReadNow(encounter)
	case srd521.MagicAuraSpell:
		days, err := game.RenewStory(ctx, tx, campaign, pc, story.Ruling.Told.Area, &cast, r.TimeAfter)
		if err != nil {
			return err
		}
		cast.Told.Area, cast.Told.Days = days.Area, days.Days
		live = slices.DeleteFunc(live, func(m game.StoryMagic) bool {
			return m.Spell == spell.ID && m.Told != nil && m.Told.Area == days.Area
		})
	case srd521.SendingSpell, srd521.StoneSending:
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
	if rolled != nil {
		outcome += fmt.Sprintf("The roll is %d: %s ", rolled.Face, rolled.Text)
	}
	outcome += spell.EffectFor(choice, slot)
	gained, err := grantYields(ctx, tx, campaign, pc.ID, plan, r.TimeAfter)
	if err != nil {
		return err
	}
	outcome += gained
	switch {
	case spell.ID == srd521.MagicAuraSpell && cast.Until == 0:
		outcome += fmt.Sprintf(" You have cast it on this target for %d days in a row, so it lasts until dispelled", cast.Told.Days)
	case spell.ID == srd521.MagicAuraSpell && cast.Told.Days > 1:
		outcome += fmt.Sprintf(" It lasts %s. That is day %d in a row of %d", srd521.TimeLeft(span), cast.Told.Days, srd521.MagicAuraDays)
	case spell.Permanent(slot), spell.Dispelled:
		outcome += " It lasts until dispelled"
	case span > 0 && spell.Concentration == 0:
		outcome += " It lasts " + srd521.TimeLeft(span)
	}
	if spell.Departs && activeEncounter(encounter) {
		encounter.Depart()
		outcome = strings.TrimSuffix(outcome, ".") + ". You are out of the fight"
	}
	says(spell.Label, strings.TrimSuffix(outcome, "."))
	if !spell.Lasts() {
		return nil
	}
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

// slotCharges is how many charges an item's casting takes.
func slotCharges(plan *game.CohortPlan) int {
	if plan.Item == nil {
		return 0
	}
	return plan.Item.Casting.Charges
}

// useTold uses a live told spell again.
func useTold(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, target game.CohortTarget, encounter *combat.Encounter, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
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
	_, does, ends, power := srd521.PowerUse(m.Spell, plan.Choice)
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
	case srd521.CohortReadThoughtsAgain:
		m.Told.Read, m.Told.Probed = game.ReadNow(encounter), false
		outcome = storySaid(*m)
	case srd521.CohortProbeThoughts:
		said, over, err := probesMind(m, story.Ruling.Told, cmp.Or(m.DC, dc), dice)
		if err != nil {
			return err
		}
		if outcome = said; over {
			story.Told.Over = true
			live = slices.Delete(live, i, i+1)
		}
	case srd521.CohortSense:
		if m.Spell == srd521.DetectThoughtsSpell {
			// The caster no longer pays attention to one mind.
			m.What, m.Told.Read, m.Told.Probed = "", nil, false
		}
		outcome = storySaid(*m)
	case srd521.SilentImageMove, srd521.MajorImageMove, srd521.MisleadMove:
		// The image is something new for whoever took it for real.
		if encounter != nil {
			encounter.ForgetNotices(m.Cast)
		}
		foesNotice(encounter, story.Told.Notices, *m)
		fallthrough
	default:
		outcome = storySaid(*m)
	}
	if power {
		outcome += does
		if ends {
			story.Told.Over = true
			live = slices.Delete(live, i, i+1)
		}
	}
	if !story.Told.Over && !slices.Contains([]string{srd521.CohortSense, srd521.ClairvoyanceSwitch, srd521.MisleadSense}, plan.Choice) {
		m.Location, m.Place = *pc.CurrentLocationID, story.Place
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: plan.Spell.Label, Outcome: strings.TrimSuffix(strings.TrimSpace(outcome), ".")})
	return game.SaveStoryMagic(ctx, tx, campaign, pc.ID, live)
}

// probesMind has the caster of Detect Thoughts probe deeper into the mind that they read.
// It returns what happens, and whether the spell is over.
func probesMind(m *game.StoryMagic, ruling *game.ToldRuling, dc int, dice srd521.Dice) (string, bool, error) {
	save, err := srd521.AreaSave{DC: dc, Modifier: ruling.Save}.Roll(dice)
	if err != nil {
		return "", false, err
	}
	out := "“" + m.What + "”. "
	if save.Success {
		return out + "The creature succeeds on its Wisdom saving throw. It knows that you probed its mind, and the spell ends", true, nil
	}
	m.Told.Read, m.Told.Probed = nil, true
	out += "The creature fails its Wisdom saving throw. " + m.TellsLabel() + ": “" + m.Tells + "”. It knows that you are in its mind"
	if !ruling.Resists {
		return out, false, nil
	}
	check, err := srd521.AreaSave{DC: dc, Modifier: ruling.Arcana}.Roll(dice)
	if err != nil {
		return "", false, err
	}
	if check.Success {
		return out + ", and throws you out with an Intelligence (Arcana) check. The spell ends", true, nil
	}
	return out + ". It tries to throw you out with an Intelligence (Arcana) check, and fails", false, nil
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
		check, ok := game.FoeCheck(encounter, foe.ID, "investigation", "int")
		if !ok {
			n.Does = ""
			return false, nil
		}
		rolled, err := foeChecks(ctx, r.tx, r.campaignID, encounter, "intelligence", check, dc, r.dice)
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

// settleItemMagic ends the disguise from every Hat of Disguise that is no longer worn, what
// a wand tells its holder when nobody holds it, and what an item does for a user who no
// longer has it. The note says what ended.
func settleItemMagic(ctx context.Context, tx pgx.Tx, campaign uuid.UUID) (string, error) {
	lasting, err := settleItemMagicIn(ctx, tx, campaign, game.StoryMagicKey)
	if err != nil {
		return "", err
	}
	here, err := settleItemMagicIn(ctx, tx, campaign, game.StoryHereKey)
	return lasting + here, err
}

func settleItemMagicIn(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, key string) (string, error) {
	rows, err := tx.Query(ctx, `SELECT p.id,p.name,p.stats->'`+key+`' FROM player_characters p
		WHERE p.campaign_id=$1 AND EXISTS(SELECT 1 FROM jsonb_path_query(p.stats,'$.`+key+`[*].told.hat_id') h
			WHERE NOT EXISTS(SELECT 1 FROM items i WHERE i.id::text=h#>>'{}' AND i.player_character_id=p.id AND i.equipped))
		OR p.campaign_id=$1 AND EXISTS(SELECT 1 FROM jsonb_path_query(p.stats,'$.`+key+`[*].told.item_id') h
			WHERE NOT EXISTS(SELECT 1 FROM items i WHERE i.id::text=h#>>'{}' AND i.player_character_id=p.id)) ORDER BY p.id FOR UPDATE`, campaign)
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
				Spell string `json:"spell"`
				Told  struct {
					Hat  uuid.UUID `json:"hat_id"`
					Item uuid.UUID `json:"item_id"`
				} `json:"told"`
			}
			if err := json.Unmarshal(raw, &one); err != nil {
				return "", err
			}
			if kept := one.Told.Hat != uuid.Nil; kept || one.Told.Item != uuid.Nil {
				var has bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND (equipped OR NOT $4))`, cmp.Or(one.Told.Hat, one.Told.Item), campaign, c.ID, kept).Scan(&has); err != nil {
					return "", err
				}
				if !has {
					if power, _ := srd521.CohortSpellByID(one.Spell); srd521.IsToldItem(one.Spell) {
						verb := "has"
						if kept {
							verb = "holds"
						}
						note += fmt.Sprintf(" %s no longer %s the %s, and its %s ends.", c.Name, verb, srd521.PowerItemName(one.Spell), power.Label)
					} else {
						note += fmt.Sprintf(" The disguise from the hat ends, and %s looks as before.", c.Name)
					}
					continue
				}
			}
			kept = append(kept, raw)
		}
		if err := saveSpellEnvelope(ctx, tx, campaign, c.ID, key, kept); err != nil {
			return "", err
		}
	}
	return note, nil
}
