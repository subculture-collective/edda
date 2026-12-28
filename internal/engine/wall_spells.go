package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The walls that spells raise are in their caster's record. The encounter holds a
// copy that says whom they keep apart, and syncWalls keeps it true.

// syncWalls puts the walls of the caster that stand now between the creatures of
// the fight.
func (r *emanationRun) syncWalls(ctx context.Context, encounter *combat.Encounter, caster *areaCaster, now int) error {
	if slices.ContainsFunc(r.stone, func(s game.StoneCast) bool { return s.Until <= now }) {
		if err := game.KeepStone(ctx, r.tx, r.campaignID, r.stone, now); err != nil {
			return err
		}
		if err := r.tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, caster.ID, r.campaignID).Scan(&caster.Stats); err != nil {
			return err
		}
	}
	walls := game.Walls(game.StoryMagicOn(caster.Stats, caster.Location, now), caster.Location)
	if len(walls) > 0 || len(encounter.Walls) > 0 {
		encounter.SetWalls(walls)
	}
	return nil
}

// crossWalls follows the creatures that went through the place where a Wall of Ice
// is broken: they are on its other side now, and the air there harms each once in a
// turn. The layers of a Prismatic Wall harm a creature each time it goes through, and
// its light can blind one that comes near.
func (r *emanationRun) crossWalls(ctx context.Context, encounter *combat.Encounter) error {
	if err := r.treadGear(ctx, encounter); err != nil {
		return err
	}
	for _, x := range encounter.TakeCrossings() {
		w, err := r.wallSpring(ctx, encounter, x.Wall)
		if err != nil {
			return err
		}
		actor := encounterActor(encounter, x.Creature)
		if w == nil || actor == nil || actor.HP <= 0 && !actor.Player {
			continue
		}
		m, one := &w.ward, wardCreature{ID: actor.ID, Name: actor.Name, Character: actor.Player}
		if x.Near {
			if seesGlare(actor) {
				if err := r.glare(w, one); err != nil {
					return err
				}
			}
			continue
		}
		m.Cross(game.WallOne{ID: actor.ID, Name: actor.Name, Character: actor.Player, Caster: actor.ID == w.caster})
		if err := game.SaveWall(ctx, r.tx, r.campaignID, w.caster, *m); err != nil {
			return err
		}
		if m.WallFacts().Layered {
			if m.Wall.Spares(actor.ID) {
				continue
			}
			outcome, err := w.layers(one)
			if err != nil {
				return err
			}
			r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s goes through the Prismatic Wall. %s", actor.Name, outcome))
			continue
		}
		if slices.Contains(encounter.Chilled, x.Creature) {
			continue
		}
		encounter.Chilled = append(encounter.Chilled, x.Creature)
		results, err := w.burst(srd521.FrigidAir(m.Slot), []wardCreature{one})
		if err != nil {
			return err
		}
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s goes through the frigid air, %s.", actor.Name, results[0].Outcome))
	}
	return nil
}

// burst has a strike that isn't a ward's own hit creatures: the ice of a wall, or
// the air where it broke. The saving throws use the spell's DC.
func (w *wardSpring) burst(strike srd521.WardStrike, creatures []wardCreature) ([]srd521.CohortResult, error) {
	w.strike = strike
	if err := w.roll(); err != nil {
		return nil, err
	}
	results := []srd521.CohortResult{}
	for _, c := range creatures {
		saved, outcome, err := w.saves(c)
		if err != nil {
			return nil, err
		}
		w.note = ""
		takes, _, err := w.hurt(c, w.last, saved)
		if err != nil {
			return nil, err
		}
		outcome += takes
		if note := strings.TrimSpace(w.note); note != "" {
			outcome += ". " + strings.TrimSuffix(note, ".")
		}
		results = append(results, srd521.CohortResult{TargetID: c.ID.String(), Target: c.Name, Outcome: outcome})
	}
	return results, nil
}

// saves rolls the saving throw of the strike for a creature and says how it went.
func (w *wardSpring) saves(c wardCreature) (bool, string, error) {
	saver, err := w.saver(c)
	if err != nil {
		return false, "", err
	}
	saver.against(w.strike.Condition)
	if err := w.favors(c, saver); err != nil {
		return false, "", err
	}
	w.last = saver
	saved, err := saver.Save.Resolve(w.dice)
	if err != nil {
		return false, "", err
	}
	return saved, saveWord(saved, w.strike.Ability) + saver.from(), nil
}

// raiseWall does to creatures what a wall does as it springs up, and records whom
// it keeps apart.
func raiseWall(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.WallPlan, cast *game.StoryMagic, encounter *combat.Encounter, now int, dice srd521.Dice) ([]srd521.CohortResult, error) {
	if plan == nil {
		return nil, ErrActionRefresh
	}
	record := plan.Record
	cast.Wall = &record
	w := &wardSpring{ctx: ctx, tx: tx, campaign: campaign, caster: pc.ID, location: cast.Location, ward: *cast, encounter: encounter, now: now, dice: dice}
	switch {
	case cast.Spell == srd521.WallOfIceSpell && len(plan.Cuts) > 0:
		creatures := []wardCreature{}
		for _, one := range plan.Cuts {
			creatures = append(creatures, wardCreature{ID: one.ID, Name: one.Name, Character: one.Character})
		}
		return w.burst(srd521.WallCuts(cast.Slot), creatures)
	case cast.Spell == srd521.WallOfStoneSpell && record.Around:
		return w.surround(cast)
	}
	return nil, nil
}

// surround gives each creature that a Wall of Stone would close in its Dexterity
// saving throw to get out. A character stays, since the caster means it to.
func (w *wardSpring) surround(cast *game.StoryMagic) ([]srd521.CohortResult, error) {
	w.strike = srd521.WardStrike{Ability: "dexterity"}
	results := []srd521.CohortResult{}
	for _, one := range slices.Clone(cast.Wall.Shut) {
		c := wardCreature{ID: one.ID, Name: one.Name, Character: one.Character}
		if c.Character {
			continue
		}
		saved, outcome, err := w.saves(c)
		if err != nil {
			return nil, err
		}
		switch fight := w.fight(c); {
		case !saved:
			outcome += ": the wall closes around it"
		case fight != nil && !fight.StepAside(c.ID):
			outcome += ", but it can't use a Reaction to move: the wall closes around it"
		default:
			outcome += " and uses its Reaction to get out"
			cast.Cross(one)
		}
		results = append(results, srd521.CohortResult{TargetID: c.ID.String(), Target: c.Name, Outcome: outcome})
	}
	return results, nil
}

// walledTurn is the turn of a creature that a wall keeps from the player. It
// strikes a wall that it can break and holds otherwise. It reports whether the wall
// decided the turn.
func (r *emanationRun) walledTurn(ctx context.Context, encounter *combat.Encounter) ([]*srd521.AttackReceipt, bool, error) {
	npc, space := encounter.Active(), encounter.Space
	if space.Behind == nil || space.Behind.Bars || space.Behind.Layers && encounter.WalksThrough() {
		return nil, false, nil
	}
	hold := func() ([]*srd521.AttackReceipt, bool, error) {
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("The %s keeps %s from you.", space.Behind.Label, npc.Name))
		return nil, true, nil
	}
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return nil, false, err
	}
	now, err := r.now(ctx, encounter)
	if err != nil {
		return nil, false, err
	}
	var wall *game.StoryMagic
	for _, m := range game.StoryMagicOn(caster.Stats, caster.Location, now) {
		if m.Wall == nil || m.Wall.Open || m.Wall.Has(npc.ID) == m.Wall.Has(caster.ID) {
			continue
		}
		// Behind two walls, the one that it can't break decides.
		if wall = &m; m.WallFacts().HP == 0 {
			break
		}
	}
	blows := wallBlows(encounter)
	if wall == nil || wall.WallFacts().HP == 0 || len(blows) == 0 || npc.IsIncapacitated() || !encounter.Budget.Action || encounter.NPCCharmed() {
		return hold()
	}
	if err := encounter.Spend(npc.ID, srd521.MartialAttack); err != nil {
		return hold()
	}
	if encounter.Slowed(npc.ID) || encounter.Budget.OneAttack || encounter.Budget.Dazed {
		blows = blows[:1]
	}
	receipts := []*srd521.AttackReceipt{}
	label := wall.Contract().Label
	for _, id := range blows {
		attack, err := strikeObject(encounter, npc, id, "wall", wall.WallFacts().AC, r.dice)
		if err != nil {
			return nil, false, err
		}
		attack.Target = "the " + label
		receipts = append(receipts, attack)
		if attack.Outcome == "miss" {
			r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s strikes at the %s and misses.", npc.Name, label))
			continue
		}
		breaks, taken := false, 0
		for _, part := range append([]srd521.FoeDamage{{Damage: attack.Damage, DamageType: attack.DamageType}}, attack.FoeExtra...) {
			if !breaks {
				var takes int
				takes, breaks = wall.StrikeWall(part.Damage, part.DamageType)
				taken += takes
			}
		}
		attack.Damage = taken
		note := fmt.Sprintf("%s strikes the %s: a section takes %d damage", npc.Name, label, taken)
		if breaks {
			r.areaNotes = append(r.areaNotes, note+" and is destroyed. "+brokenWall(*wall))
			break
		}
		r.areaNotes = append(r.areaNotes, note+fmt.Sprintf(" and has %d Hit Points left.", wall.Sections()))
	}
	if err := game.SaveWall(ctx, r.tx, r.campaignID, caster.ID, *wall); err != nil {
		return nil, false, err
	}
	return receipts, true, r.syncAreas(ctx, encounter)
}

// brokenWall says what a destroyed section of the wall leaves.
func brokenWall(m game.StoryMagic) string {
	if m.Spell == srd521.WallOfIceSpell {
		return "Frigid air hangs where it stood."
	}
	return "There is a way through now."
}

// wallBlows are the attacks that the active creature makes against a wall beside
// it.
func wallBlows(encounter *combat.Encounter) []string {
	switch {
	case encounter.Disarmed(encounter.Active().ID):
		return nil
	case encounter.Foe != nil:
		if id := combat.MeleeAttack(encounter.Foe); id != "" {
			return encounter.Foe.ActionSequence(id, false)
		}
		return nil
	case encounter.Beast != nil:
		_, actions, err := encounter.Beast.Record()
		if err != nil {
			return nil
		}
		ids := []string{}
		for _, a := range actions {
			ids = append(ids, a.ID)
		}
		return ids
	}
	return []string{""}
}

// strikeObject rolls one attack of the active creature against a wall or another object.
func strikeObject(encounter *combat.Encounter, npc *combat.EncounterActor, id, object string, ac int, dice srd521.Dice) (*srd521.AttackReceipt, error) {
	conditions, err := srd521.ConditionAttack(srd521.Combatant{ID: npc.ID.String(), Conditions: npc.Conditions}, srd521.Combatant{ID: object}, true, encounter.Sees)
	if err != nil {
		return nil, ErrActionRefresh
	}
	incoming, strength := srd521.IncomingAttack{Disadvantage: conditions.Disadvantage}, true
	switch {
	case encounter.Bandit != nil:
		strength = srd521.BanditStrengthAttack(*encounter.Bandit)
	case encounter.Beast != nil:
		strength = srd521.BeastStrengthAttack(*encounter.Beast, id)
	case encounter.Foe != nil:
		strength = srd521.FoeStrengthAttack(*encounter.Foe, id)
	}
	foeRollEffects(encounter, npc.ID, strength, &incoming)
	waterHinders(encounter, npc.ID, encounter.Bandit, encounter.Foe, id, &incoming)
	var attack *srd521.AttackReceipt
	switch {
	case encounter.Bandit != nil:
		attack, err = srd521.ResolveBanditAttackAgainst(*encounter.Bandit, ac, incoming, dice)
	case encounter.Beast != nil:
		attack, err = srd521.ResolveBeastAttack(*encounter.Beast, srd521.BeastAttack{ActionID: id, ArmorClass: ac, Disadvantage: incoming.Disadvantage, AttackerBane: incoming.AttackerBane}, dice)
	case encounter.Foe != nil:
		attack, err = srd521.ResolveFoeAttack(*encounter.Foe, id, ac, 5, incoming, dice)
	default:
		attack, err = srd521.ResolveFixtureUnarmedAgainst(ac, incoming, dice)
	}
	if err != nil {
		return nil, err
	}
	encounter.RevealFoe(npc.ID)
	attack.SaveRider, attack.FormHit = nil, nil
	attack.CiteWater()
	return attack, alterDamage(encounter, npc.ID, attack, dice)
}

// caged rolls the Charisma saving throw that a Forcecage asks of a character who
// leaves it by magic. It returns what to say when the character stays, or "".
func caged(ctx context.Context, tx pgx.Tx, campaign, character uuid.UUID, encounter *combat.Encounter, dc int, dice srd521.Dice) (string, error) {
	if encounterActor(encounter, character) == nil {
		encounter = nil
	}
	saver, err := saverForFacts(ctx, tx, campaign, character, character, "charisma", "none", dc, encounter, nil)
	if err != nil {
		return "", err
	}
	saved, err := saver.Save.Resolve(dice)
	if err != nil || saved {
		return "", err
	}
	return saveWord(false, "charisma") + saver.from() + fmt.Sprintf(" against DC %d: the Forcecage holds you, and the magic is wasted", dc), nil
}

// cagedTraveller rolls the saving throw of a character who travels by magic out of
// the Forcecage it is in. It returns what to say when the character stays, or "".
func cagedTraveller(ctx context.Context, tx pgx.Tx, campaign, character uuid.UUID, encounter *combat.Encounter, now int, dice srd521.Dice) (string, error) {
	wall, err := game.Enclosed(ctx, tx, campaign, character, now)
	if err != nil || wall == nil || wall.Spell != srd521.ForcecageSpell {
		return "", err
	}
	return caged(ctx, tx, campaign, character, encounter, wall.DC, dice)
}

// teleportTo takes the character to a space in the fight, through the walls that
// the storyteller said stand before it. It returns what to say of it, and false when
// a Forcecage keeps the character where it is.
func teleportTo(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter, to *game.Teleport, dice srd521.Dice) (string, bool, error) {
	if stays, err := leaveCage(ctx, tx, campaign, pc.ID, encounter, to, dice); err != nil || stays != "" {
		return stays, false, err
	}
	text, err := land(ctx, tx, campaign, pc, encounter, to, nil)
	return text, err == nil, err
}

// leaveCage rolls the saving throw of a character whose teleport ends outside the
// Forcecage it is in. It returns what to say when the character stays, or "".
func leaveCage(ctx context.Context, tx pgx.Tx, campaign, character uuid.UUID, encounter *combat.Encounter, to *game.Teleport, dice srd521.Dice) (string, error) {
	if to.FeetFrom(encounter) == nil {
		return "", ErrActionRefresh
	}
	if cage := encounter.CageAround(); cage != nil && slices.Contains(to.Crosses, cage.CastID) {
		return caged(ctx, tx, campaign, character, encounter, cage.DC, dice)
	}
	return "", nil
}

// land puts the character, and who comes along, in a space of the fight. It returns how
// far everybody is then.
func land(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter, to *game.Teleport, company []game.Traveller) (string, error) {
	feet := to.FeetFrom(encounter)
	if feet == nil || encounter.TeleportTo(feet) != nil {
		return "", ErrActionRefresh
	}
	if err := crossByMagic(ctx, tx, campaign, pc, encounter, to.Crosses, company); err != nil {
		return "", err
	}
	return game.TeleportText(encounter, feet), nil
}

// crossByMagic puts the character on the other side of its walls that casts name, and
// the company on the same side.
func crossByMagic(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter, casts []uuid.UUID, company []game.Traveller) error {
	if len(casts) == 0 {
		return nil
	}
	h, _, _, err := game.ReadCasterMagic(ctx, tx, campaign, pc.ID)
	if err != nil {
		return err
	}
	for i := range h.Magic {
		if m := &h.Magic[i]; m.Wall != nil && slices.Contains(casts, m.Cast) {
			m.Cross(game.WallOne{ID: pc.ID, Name: pc.Name, Character: true, Caster: true})
			for _, c := range company {
				if m.Wall.Has(c.ID) != m.Wall.Has(pc.ID) {
					m.Cross(game.WallOne{ID: c.ID, Name: c.Name, Character: c.Party})
				}
			}
		}
	}
	if err := game.SaveHeldMagic(ctx, tx, campaign, h); err != nil {
		return err
	}
	live := slices.DeleteFunc(h.Magic, func(m game.StoryMagic) bool {
		return !slices.ContainsFunc(encounter.Walls, func(w combat.Wall) bool { return w.CastID == m.Cast })
	})
	encounter.SetWalls(game.Walls(live, pc.CurrentLocationID))
	return nil
}

// encloseInSphere records the Resilient Sphere around its target, when its cast took
// hold.
func encloseInSphere(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, target game.CohortTarget, held *srd521.Concentration, r *srd521.CohortCastReceipt, dc int) error {
	if held == nil {
		return nil
	}
	cast, err := uuid.Parse(held.ID)
	if err != nil {
		return ErrActionRefresh
	}
	h, location, place, err := game.ReadCasterMagic(ctx, tx, campaign, pc.ID)
	if err != nil {
		return err
	}
	inside := game.WallOne{ID: target.ID, Name: target.Name, Character: target.Kind == "self" || target.Kind == "character", Caster: target.ID == pc.ID}
	h.Magic = append(h.Magic, game.StoryMagic{Cast: cast, Spell: srd521.ResilientSphereSpell, Slot: r.SlotLevel, Location: location, Place: place, At: r.TimeAfter, DC: dc,
		Wall: &game.WallRecord{Shut: []game.WallOne{inside}, Around: true}})
	return game.SaveHeldMagic(ctx, tx, campaign, h)
}

// encloseInForce records the sphere that a Bead of Force leaves around whoever it caught.
func encloseInForce(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, inside []game.WallOne, cast uuid.UUID, r *srd521.CohortCastReceipt, dc int) error {
	h, location, place, err := game.ReadCasterMagic(ctx, tx, campaign, pc.ID)
	if err != nil {
		return err
	}
	h.Magic = append(h.Magic, game.StoryMagic{Cast: cast, Spell: srd521.BeadOfForceID, Location: location, Place: place, At: r.TimeAfter, Until: r.TimeAfter + 60, DC: dc, Wall: &game.WallRecord{Shut: inside, Around: true}})
	return game.SaveHeldMagic(ctx, tx, campaign, h)
}

// disintegrateMagic turns the lasting spell that Disintegrate hits to dust.
func disintegrateMagic(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, on []game.OngoingSpell, r *srd521.CohortCastReceipt) error {
	if len(on) != 1 {
		return ErrActionRefresh
	}
	outcome, err := game.DisintegrateMagic(ctx, tx, campaign, on[0], r.TimeBefore)
	if err != nil {
		return err
	}
	label, known := srd521.CohortSpellByID(on[0].Spell)
	if outcome == "" || !known {
		return ErrActionRefresh
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: on[0].Cast, Target: label.Label, Outcome: outcome})
	r.SourceIDs = append(r.SourceIDs, srd521.SourceID(on[0].Spell))
	return nil
}

// dustCreature records that a creature that Disintegrate or a Rotting Fist killed left no body, so only
// True Resurrection brings it back.
func dustCreature(ctx context.Context, tx pgx.Tx, campaign, creature uuid.UUID) error {
	return causeOfDeath(ctx, tx, campaign, creature, srd521.DeathByDust)
}

// causeOfDeath changes what the record of a creature's death says it died of.
func causeOfDeath(ctx context.Context, tx pgx.Tx, campaign, creature uuid.UUID, cause string) error {
	_, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,'{`+srd521.DeathRecordKey+`,cause}',to_jsonb($3::text)),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2 AND properties ? '`+srd521.DeathRecordKey+`'`,
		campaign, creature, cause)
	return err
}

// wallTool changes the walls of a character for the storyteller, inside the
// transaction of the story turn.
type wallTool struct{}

func (wallTool) HarmWall(ctx context.Context, campaign, actor uuid.UUID, plan tools.WallHarm) (map[string]any, error) {
	tx, ok := ctx.Value(toolTxKey{}).(pgx.Tx)
	if !ok {
		return nil, errors.New("a wall changes only in a story turn")
	}
	return HarmWall(ctx, tx, campaign, actor, plan, actionDice{})
}

// HarmWall does what the story does with a wall of the acting character outside a
// fight, and returns what comes of it.
func HarmWall(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, plan tools.WallHarm, dice srd521.Dice) (map[string]any, error) {
	ready, err := game.NewStoryService(tx).ReadyWall(ctx, campaign, actor, plan)
	if err != nil {
		return nil, err
	}
	m, label := ready.Magic, ready.Magic.Contract().Label
	out := []string{}
	w := &wardSpring{ctx: ctx, tx: tx, campaign: campaign, caster: actor, location: m.Location, ward: m, now: ready.Now, dice: dice}
	ends := func(said string) (map[string]any, error) {
		over := game.OngoingSpell{Caster: actor, Cast: m.Cast.String(), Spell: m.Spell}
		if _, err := game.DispelStoryMagic(ctx, tx, campaign, over, uuid.Nil, ready.Now); err != nil {
			return nil, err
		}
		return map[string]any{"name": label, "reason": plan.Reason, "results": []string{said}}, nil
	}
	switch {
	case m.Hand != nil:
		takes, breaks := m.StrikeHand(plan.Damage, plan.DamageType)
		if breaks {
			return ends(fmt.Sprintf("The hand takes %d damage and has no Hit Points left. The spell ends.", takes))
		}
		said := fmt.Sprintf("The hand takes %d damage and has %d Hit Points left.", takes, m.Hand.HP)
		return map[string]any{"name": label, "reason": plan.Reason, "results": []string{said}}, game.SaveHand(ctx, tx, campaign, actor, m)
	case m.Wall != nil && m.WallFacts().Layered && (plan.Damage > 0 || plan.Means != ""):
		said, gone := strikeLayer(&m, plan.Damage, plan.DamageType, plan.Means)
		if gone {
			return ends(said)
		}
		out = append(out, said)
	case plan.Damage > 0:
		takes, breaks := m.StrikeWall(plan.Damage, plan.DamageType)
		said := fmt.Sprintf("A section of the %s takes %d damage", label, takes)
		if breaks {
			said += " and is destroyed. " + brokenWall(m)
		} else {
			said += fmt.Sprintf(" and has %d Hit Points left.", m.Sections())
		}
		out = append(out, said)
	case plan.Collapses:
		return ends("The rest of the wall falls down.")
	default:
		if m.Barrier != nil {
			if out, err = w.passCircle(&m, ready.Creatures, plan.Teleports); err != nil {
				return nil, err
			}
			return map[string]any{"name": label, "reason": plan.Reason, "results": out}, game.SaveBarrier(ctx, tx, campaign, actor, m)
		}
		if plan.Near {
			out, err = w.near(ready.Creatures)
		} else {
			out, err = w.goThrough(&m, ready.Creatures, plan.Teleports)
		}
		if err != nil {
			return nil, err
		}
	}
	if err := game.SaveWall(ctx, tx, campaign, actor, m); err != nil {
		return nil, err
	}
	// The damage may have ended another spell's hold.
	freed, err := settleHeld(ctx, tx, campaign, nil, func(uuid.UUID) bool { return false }, dice)
	if err != nil {
		return nil, err
	}
	souls, err := settleHosts(ctx, tx, campaign, nil, uuid.Nil, nil, false, dice)
	if err != nil {
		return nil, err
	}
	freed += souls
	if freed = strings.TrimSpace(freed); freed != "" {
		out = append(out, freed)
	}
	return map[string]any{"name": label, "reason": plan.Reason, "results": out}, nil
}

// goThrough takes creatures to the other side of the wall m outside a fight, on foot
// where a section is destroyed or by teleportation. A Forcecage asks a saving throw of
// the ones who teleport, and the frigid air of a Wall of Ice of the ones on foot. The
// layers of a Prismatic Wall work on those on foot whom it can harm.
func (w *wardSpring) goThrough(m *game.StoryMagic, creatures []game.WardCreature, teleports bool) ([]string, error) {
	out := []string{}
	for _, c := range creatures {
		one := wardCreature{ID: c.ID, Name: c.Name, Character: c.Block == nil, Block: c.Block}
		said := "gets to the other side"
		switch {
		case teleports && m.Spell == srd521.ForcecageSpell:
			w.strike = srd521.WardStrike{Ability: "charisma"}
			saved, outcome, err := w.saves(one)
			if err != nil {
				return nil, err
			}
			if !saved {
				out = append(out, c.Name+" "+outcome+": the Forcecage holds it, and the magic is wasted.")
				continue
			}
			said = outcome + " and " + said
		case !teleports && m.Spell == srd521.WallOfIceSpell:
			results, err := w.burst(srd521.FrigidAir(m.Slot), []wardCreature{one})
			if err != nil {
				return nil, err
			}
			said = "goes through the frigid air, " + results[0].Outcome
		case m.WallFacts().Layered && !teleports && !m.Wall.Spares(c.ID):
			outcome, err := w.layers(one)
			if err != nil {
				return nil, err
			}
			m.Cross(game.WallOne{ID: c.ID, Name: c.Name, Character: c.Block == nil, Caster: c.ID == w.caster})
			out = append(out, c.Name+" goes through the light. "+outcome)
			continue
		case m.WallFacts().Layered:
			said += " unharmed"
		}
		m.Cross(game.WallOne{ID: c.ID, Name: c.Name, Character: c.Block == nil, Caster: c.ID == w.caster})
		out = append(out, c.Name+" "+said+".")
	}
	return out, nil
}

// near has the light of a Prismatic Wall work on creatures that see it from near outside
// a fight.
func (w *wardSpring) near(creatures []game.WardCreature) ([]string, error) {
	out := []string{}
	for _, c := range creatures {
		if w.ward.Wall.Spares(c.ID) {
			out = append(out, c.Name+" is near the light without harm.")
			continue
		}
		outcome, err := w.glares(wardCreature{ID: c.ID, Name: c.Name, Character: c.Block == nil, Block: c.Block})
		if err != nil {
			return nil, err
		}
		out = append(out, c.Name+" "+outcome+".")
	}
	return out, nil
}
