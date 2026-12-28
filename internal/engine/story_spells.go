package engine

import (
	"cmp"
	"context"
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

// confirmStory casts a prepared story spell, or uses a live one. It pays the
// consumed material, keeps what lasts and says what happens. The storyteller
// plays the rest.
func confirmStory(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, build *srd521.Build, plan *game.CohortPlan, first game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	story := plan.Story
	if story != nil && story.Spell.Told && !srd521.StoryUse(plan.Choice) && pc.CurrentLocationID != nil {
		return confirmTold(ctx, tx, campaign, pc, plan, first, encounter, request, r, dc, dice)
	}
	if story == nil || pc.CurrentLocationID == nil || story.Spell.StoryAsks(plan.Choice) && story.Load == nil && (story.Ruling == nil || !story.Ruling.Possible) {
		return ErrActionRefresh
	}
	var journey *traveller
	if story.Trip != nil {
		journey = &traveller{ctx: ctx, tx: tx, campaign: campaign, pc: pc, spell: story.Spell, plan: story.Trip, encounter: encounter, action: request.ActionID, landing: story.Landing, receipt: r, dice: dice}
	}
	if srd521.JarUse(plan.Choice) {
		return useJar(ctx, tx, campaign, pc, plan, first, encounter, r, dice)
	}
	if srd521.StoryUse(plan.Choice) {
		return useStory(ctx, tx, campaign, pc, build, plan, first, encounter, journey, request.ActionID, r, dice)
	}
	if story.Spell.ID == srd521.AstralProjectionSpell {
		return journey.project(story, max(story.Spell.Level, request.Intent.SlotLevel))
	}
	if story.Trip != nil && !story.Trip.Trip.Link && !story.Trip.Trip.Stay {
		return journey.confirm()
	}
	if story.Spell.ID == srd521.TimeStopSpell {
		return stopTime(story.Spell.Label, encounter, r, dice)
	}
	if plan.Choice == srd521.RecallPrepare {
		r.Results = append(r.Results, srd521.CohortResult{Target: story.Spell.Label, Outcome: story.Place + " is your sanctuary now"})
		return saveSpellEnvelope(ctx, tx, campaign, pc.ID, game.RecallKey, game.TripPlace{ID: *pc.CurrentLocationID, Name: story.Place})
	}
	spell, live := story.Spell, story.Live
	if spell.ID == srd521.TruePolymorphSpell && r.After == nil {
		return nil // Its target saved.
	}
	if plan.Material != nil && plan.Spell.ComponentNeed().Consumed {
		if err := consumeMaterial(ctx, tx, campaign, pc.ID, plan.Material); err != nil {
			return err
		}
	}
	slot := max(spell.Level, request.Intent.SlotLevel)
	cast := game.StoryMagic{Cast: request.ActionID, Spell: spell.ID, Slot: slot, Location: *pc.CurrentLocationID, Place: story.Place, At: r.TimeAfter}
	if spell.ChoiceRequired() {
		cast.Choice = plan.Choice
	}
	var brought *srd521.CohortResult
	if journey != nil && story.Trip.Trip.Link {
		to, err := journey.destination()
		if story.Trip.Trip.Named && err == nil {
			to, brought, err = journey.bring()
		}
		if err != nil {
			return err
		}
		if cast.What, cast.To = story.Trip.Ruling.Thing, &to; story.Trip.Trip.Portal {
			cast.What = fmt.Sprintf("%d feet across, %s", story.Trip.Ruling.Wide, cast.What)
			cast.Tells, cast.Plane = story.Trip.Ruling.Sees, story.Trip.From.Plane
		}
	}
	if story.Ruling != nil {
		cast.What, cast.Tells = story.Ruling.What, story.Ruling.Tells
	}
	if spell.Room {
		if n := story.Ruling.Room; n > 0 {
			cast.Room = n
			cast.What += fmt.Sprintf(" (to room %d, made with “%s”)", n, story.Rooms[n-1])
		} else {
			cast.Room = len(story.Rooms) + 1
			if err := saveSpellEnvelope(ctx, tx, campaign, pc.ID, game.StoryRoomsKey, append(slices.Clone(story.Rooms), cast.What)); err != nil {
				return err
			}
		}
	}
	extended := plan.Metamagic != nil && plan.Metamagic.Plan.ExtendsSpell(spell.ID)
	span := spell.Span(cast.Choice, slot, extended)
	if span > 0 {
		cast.Until = r.TimeAfter + span
	}
	switch spell.ID {
	case srd521.ControlWeatherSpell, srd521.MoveEarthSpell:
		delay, err := storyDelay(spell.ID, dice)
		if err != nil {
			return err
		}
		cast.Ready = r.TimeAfter + delay
	case srd521.SecretChestSpell:
		ends, err := srd521.SecretChestEnds(dice)
		if err != nil {
			return err
		}
		cast.Hidden, cast.Until = true, r.TimeAfter+ends
		if err := stow(ctx, tx, campaign, pc.ID, &cast, story.Load); err != nil {
			return err
		}
		if plan.Material != nil {
			cast.Chest = plan.Material.ID
		}
	}
	if spell.Stays {
		var err error
		if cast.Clone, err = growClone(ctx, tx, campaign, pc.ID, story, r.TimeAfter); err != nil {
			return err
		}
	}
	if spell.ID == srd521.MagicJarSpell {
		// When the spell ends the container is destroyed, so nobody gets it back.
		if plan.Material == nil {
			return ErrActionRefresh
		}
		if err := consumeMaterial(ctx, tx, campaign, pc.ID, plan.Material); err != nil {
			return err
		}
		cast.Jar, cast.DC = &game.JarRecord{}, dc
	}
	if spell.Ward {
		var err error
		if live, err = game.SetWard(ctx, tx, campaign, pc, story, &cast, r.TimeAfter); err != nil {
			return err
		}
		cast.DC = dc
	}
	// The casting that makes a Forbiddance last uses up the ruby dust.
	if spell.ID == srd521.ForbiddanceSpell && cast.Until == 0 && plan.Material != nil {
		if err := consumeMaterial(ctx, tx, campaign, pc.ID, plan.Material); err != nil {
			return err
		}
	}
	if story.HeldMaterial != nil {
		if err := consumeMaterial(ctx, tx, campaign, pc.ID, story.HeldMaterial); err != nil {
			return err
		}
	}
	if spell.ID == srd521.ContingencySpell && plan.Material != nil && !plan.Material.Waived {
		cast.Ward.Statuette = plan.Material.ID
	}
	posted, err := postHound(plan, cast, encounter)
	if err != nil {
		return err
	}
	var raised []srd521.CohortResult
	if spell.Wall {
		var err error
		cast.DC = dc
		if raised, err = raiseWall(ctx, tx, campaign, pc, story.Wall, &cast, encounter, r.TimeAfter, dice); err != nil {
			return err
		}
	}
	if spell.Barrier {
		if story.Barrier == nil {
			return ErrActionRefresh
		}
		cast.Barrier, cast.DC = story.Barrier, dc
		if spell.ID == srd521.AntimagicFieldSpell {
			var err error
			if live, err = quell(ctx, tx, campaign, pc, build, cast, encounter); err != nil {
				return err
			}
		}
	}
	if spell.ID == srd521.TruePolymorphSpell {
		one, err := castTruePolymorph(ctx, tx, campaign, pc, build, story.Shapes, first, &cast, encounter, r.TimeAfter)
		if err != nil {
			return err
		}
		raised = append(raised, one)
	} else if spell.Shape {
		var err error
		if live, raised, err = castShapes(ctx, tx, campaign, pc, build, story, live, &cast, encounter, r.TimeAfter); err != nil {
			return err
		}
	}
	if spell.Serves {
		one, err := castService(ctx, tx, campaign, pc, story, first, &cast, dc, encounter, dice)
		if err != nil {
			return err
		}
		if raised = append(raised, one); cast.Servant == nil {
			r.Results = append(r.Results, raised...)
			return nil
		}
	}
	if spell.ID == srd521.PhantomSteedSpell {
		one, err := summonPhantomSteed(ctx, tx, campaign, pc, cast)
		if err != nil {
			return err
		}
		raised = append(raised, one)
	}
	outcome := storySaid(cast) + spell.EffectFor(cast.Choice, slot)
	if cast.Clone != nil {
		outcome = "a clone of " + cast.Clone.Name + ". " + outcome
	}
	if spell.ID == srd521.EtherealnessSpell {
		var gone string
		if cast.Ethereal, gone = stepEthereal(pc, story.Trip, encounter); gone != "" {
			outcome = gone + " " + outcome
		}
		// Blink ends for a caster who is on the Ethereal Plane already.
		live = slices.DeleteFunc(slices.Clone(live), func(m game.StoryMagic) bool { return m.Spell == srd521.BlinkSpell })
	}
	if spell.ID == srd521.WindWalkSpell {
		var with string
		var err error
		if live, with, err = takeToWind(ctx, tx, campaign, pc, story.Trip, live, &cast); err != nil {
			return err
		}
		outcome = with + outcome
	}
	switch {
	case cast.Ready > 0:
		outcome += fmt.Sprintf(" The change is complete in %s.", srd521.TimeLeft(cast.Ready-r.TimeAfter))
	case spell.ID == srd521.AwakenSpell || spell.ID == srd521.SecretChestSpell:
	case cast.Until > 0 && spell.Concentration == 0:
		outcome += " It lasts " + srd521.TimeLeft(span) + "."
	}
	if spell.Ward {
		outcome += cast.CastNotes() + posted
	}
	r.Results = append(append(r.Results, srd521.CohortResult{Target: spell.Label, Outcome: outcome}), raised...)
	if brought != nil {
		r.Results = append(r.Results, *brought)
	}
	if !spell.Lasts() {
		return nil
	}
	if spell.Once {
		live = slices.DeleteFunc(slices.Clone(live), func(m game.StoryMagic) bool { return m.Spell == spell.ID })
	}
	return game.SaveStoryMagic(ctx, tx, campaign, pc.ID, append(slices.Clone(live), cast))
}

// storySaid is what the player said and the storyteller answered, as the start
// of a result.
func storySaid(m game.StoryMagic) string {
	out := ""
	if m.What != "" {
		out = "“" + m.What + "”. "
	}
	if m.To != nil {
		out += "It leads to " + m.To.Name + ". "
	}
	if m.Tells != "" {
		out += m.TellsLabel() + ": “" + m.Tells + "”. "
	}
	return out
}

// storyDelay is how long a change of the weather or the ground takes.
func storyDelay(spell string, dice srd521.Dice) (int, error) {
	if spell == srd521.MoveEarthSpell {
		return srd521.MoveEarthDelay, nil
	}
	return srd521.WeatherDelay(dice)
}

// useStory ends, commands or changes the live story spell the target names.
func useStory(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, build *srd521.Build, plan *game.CohortPlan, target game.CohortTarget, encounter *combat.Encounter, journey *traveller, action uuid.UUID, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if plan.Choice == srd521.StoryGround {
		return standOnGround(plan, encounter, r)
	}
	if plan.Choice == srd521.StoryTerrain {
		return standInMirage(plan, encounter, r)
	}
	live, cast := slices.Clone(plan.Story.Live), target.ID
	if post, ok := houndPost(plan, target.ID); ok {
		if err := encounter.PostHound(post.Cast, post.Beside); err != nil {
			return ErrActionRefresh
		}
		cast = post.Cast
	}
	i := slices.IndexFunc(live, func(m game.StoryMagic) bool { return m.Cast == cast && m.Spell == plan.Spell.ID })
	if i < 0 {
		return ErrActionRefresh
	}
	m, outcome := &live[i], ""
	about := ""
	if m.What != "" {
		about = ": “" + m.What + "”"
	}
	switch plan.Choice {
	case srd521.StoryStep, srd521.StorySend:
		if journey == nil || m.Exit() == nil {
			return ErrActionRefresh
		}
		// The way stays open where it is.
		return journey.through(*m.Exit(), plan.Choice == srd521.StorySend)
	case srd521.StoryStride:
		outcome = "“" + plan.Story.Ruling.What + "”. You step into the tree and out of the other"
		if encounter != nil && encounter.Status == "active" {
			text, moved, err := teleportTo(ctx, tx, campaign, pc, encounter, plan.Story.Landing, dice)
			if err != nil {
				return err
			}
			if outcome += "; " + text; !moved {
				outcome = "“" + plan.Story.Ruling.What + "”. You step into the tree, but you " + text
			}
		}
	case srd521.StorySpring:
		if m.Spell == srd521.ContingencySpell {
			return holdInFight(ctx, tx, campaign, pc.ID, *m, plan.Story.Spring, encounter, r, dice)
		}
		return springInFight(ctx, tx, campaign, pc.ID, *pc.CurrentLocationID, *m, plan.Story.Spring, encounter, r, dice)
	case srd521.StoryEnd:
		outcome = "is over" + about
		if err := game.SendHome(ctx, tx, campaign, *m); err != nil {
			return err
		}
		if m.Spell == srd521.PlanarAllySpell {
			outcome = m.Servant.Name + " goes back to its home plane"
		}
		if m.Ward != nil {
			endWardInFight(encounter, m.Cast)
			if err := game.EndWardHolds(ctx, tx, campaign, m.Cast, m.Held); err != nil {
				return err
			}
		}
		if m.Spell == srd521.WindWalkSpell {
			if err := game.EndWindWalk(ctx, tx, campaign, m.Cast.String(), uuid.Nil, r.TimeAfter); err != nil {
				return err
			}
			outcome = "is over for everybody it holds. Whoever is in the air sinks up to 600 feet, gently"
		}
		if m.Spell == srd521.EtherealnessSpell {
			over := *m
			return comeBack(ctx, tx, campaign, pc.ID, plan, over, slices.Delete(live, i, i+1), encounter, action, r, dice)
		}
		if err := game.RecordCharmOver(ctx, tx, campaign, pc.ID, *m, m.Held, 0); err != nil {
			return err
		}
		if err := game.EndTrance(ctx, tx, campaign, *m); err != nil {
			return err
		}
		live = slices.Delete(live, i, i+1)
	case srd521.StoryFold:
		if err := game.FoldWell(ctx, tx, campaign, pc.ID); err != nil {
			return err
		}
		outcome = "the cloth is folded up, and the portal is closed"
		live = slices.Delete(live, i, i+1)
	case srd521.StoryHome:
		// settleAstral puts everybody back into their body.
		outcome = "is over for everybody"
		if activeEncounter(encounter) {
			encounter.Depart()
			outcome += ". You are out of the fight"
		}
		live = slices.Delete(live, i, i+1)
	case srd521.StoryEnterDream:
		if plan.Story.Dream == nil {
			return ErrActionRefresh
		}
		m.Dream = plan.Story.Dream
		over, err := enterDream(ctx, tx, campaign, pc.ID, *m, r, dice)
		if err != nil {
			return err
		}
		if over {
			if err := game.EndTrance(ctx, tx, campaign, *m); err != nil {
				return err
			}
			live = slices.Delete(live, i, i+1)
		}
		return game.SaveStoryMagic(ctx, tx, campaign, pc.ID, live)
	case srd521.StoryBlinkBack:
		text, _, err := teleportTo(ctx, tx, campaign, pc, encounter, plan.Story.Landing, dice)
		if err != nil {
			return err
		}
		outcome = "you come back in another space; " + text
	case srd521.StoryRoll:
		outcome = "you push against the wall of the sphere, and it rolls with you"
		if encounter != nil && encounter.Status == "active" {
			outcome += fmt.Sprintf(". You can move up to %d feet more this turn", encounter.Budget.Movement)
		}
	case srd521.StoryCommand:
		outcome = "takes your command. It moves up to 15 feet and interacts with an object"
	case srd521.StoryWeather, srd521.StoryArea:
		delay, err := storyDelay(m.Spell, dice)
		if err != nil {
			return err
		}
		m.What, m.Tells, m.Ready = plan.Story.Ruling.What, plan.Story.Ruling.Tells, r.TimeAfter+delay
		m.Location, m.Place = *pc.CurrentLocationID, plan.Story.Place
		outcome = storySaid(*m) + "The change is complete in " + srd521.TimeLeft(delay)
	case srd521.StoryRecall, srd521.StoryHide:
		var err error
		if outcome, live, err = moveChest(ctx, tx, campaign, pc.ID, live, i, plan.Story.Load, r.TimeAfter); err != nil {
			return err
		}
	case srd521.StoryWake, srd521.StoryGather:
		return useClone(ctx, tx, campaign, pc, plan.Choice, live, i, encounter, r)
	case srd521.FoesNotice:
		if plan.Story.Told == nil || !activeEncounter(encounter) {
			return ErrActionRefresh
		}
		foesNotice(encounter, plan.Story.Told.Notices, *m)
		outcome = "your enemies act on it on their next turns, as the storyteller said" + about
	case srd521.StoryHound, srd521.StoryImage:
		outcome = directs(plan, target, encounter)
	case srd521.StoryOrder, srd521.StoryRepair, srd521.StoryBargain:
		one, err := useServant(ctx, tx, campaign, pc, plan.Story, plan.Choice, m, r.TimeAfter)
		if err != nil {
			return err
		}
		r.Results = append(r.Results, one)
		return game.SaveStoryMagic(ctx, tx, campaign, pc.ID, live)
	case srd521.StoryShift:
		shifted, err := shiftShapes(ctx, tx, campaign, pc, build, plan.Story.Shapes, m, encounter, r.TimeAfter)
		if err != nil {
			return err
		}
		r.Results = append(r.Results, shifted...)
		return game.SaveStoryMagic(ctx, tx, campaign, pc.ID, live)
	default:
		effect := srd521.WaterAgain(plan.Choice)
		if effect == "" {
			return ErrActionRefresh
		}
		m.Choice, m.What = effect, plan.Story.Ruling.What
		outcome = storySaid(*m) + m.Contract().EffectFor(effect, m.Slot)
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: plan.Spell.Label, Outcome: strings.TrimSuffix(outcome, ".")})
	return game.SaveStoryMagic(ctx, tx, campaign, pc.ID, live)
}

// stow puts what goes into a Secret Chest there.
func stow(ctx context.Context, tx pgx.Tx, campaign, caster uuid.UUID, m *game.StoryMagic, load *game.ChestLoad) error {
	if load == nil {
		return ErrActionRefresh
	}
	if all, err := game.StowInChest(ctx, tx, campaign, caster, *load); err != nil || !all {
		return cmp.Or(err, ErrActionRefresh)
	}
	m.Load, m.What = load, load.What()
	return nil
}

// moveChest calls a Secret Chest back, or sends it away with a load. A spell that ended
// unseen shows only now: a chest that was away then is lost with what is in it.
func moveChest(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, live []game.StoryMagic, i int, load *game.ChestLoad, now int) (string, []game.StoryMagic, error) {
	m := &live[i]
	with := func() string {
		if m.What == "" {
			return ""
		}
		return " with what is in it: “" + m.What + "”"
	}
	if m.Ended(now) {
		said := "the spell has ended, and the chest stays on the Ethereal Plane" + with()
		if err := game.LoseChest(ctx, tx, campaign, actor, *m); err != nil {
			return "", nil, err
		}
		return said, slices.Delete(live, i, i+1), nil
	}
	if !m.Hidden {
		m.Hidden = true
		if err := stow(ctx, tx, campaign, actor, m, load); err != nil {
			return "", nil, err
		}
		return "the chest goes back to the Ethereal Plane" + with(), live, nil
	}
	m.Hidden = false
	back, err := game.OpenChest(ctx, tx, campaign, actor, m.Load)
	if err != nil {
		return "", nil, err
	}
	said := "the chest appears within 5 feet of you" + strings.Replace(with(), " with", ", with", 1)
	if len(back) > 0 {
		said += ". Back in your inventory: " + strings.Join(back, ", ")
	}
	return said, live, nil
}
