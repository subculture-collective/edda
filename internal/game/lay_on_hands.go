package game

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// LayOnHandsTargetOf is the creature a Paladin's Lay On Hands
// touches in the encounter: the Paladin itself (id is nil or its own), with
// its Hit Points from the sheet and its conditions from the encounter, or a
// living ally, with its own Hit Points, conditions and ruled distance. A foe or
// a creature outside the encounter is not offered.
func LayOnHandsTargetOf(pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, id uuid.UUID) (srd521.LayOnHandsTarget, bool) {
	for _, actor := range encounter.Actors {
		switch {
		case actor.Player && actor.ID == pc.ID && (id == uuid.Nil || id == pc.ID):
			return srd521.LayOnHandsTarget{ID: pc.ID.String(), Self: true, HP: sheet.HP.Value, MaxHP: sheet.MaxHP.Value, Conditions: actor.Conditions.Clone(), NoHealing: sheet.NoHealing()}, true
		case actor.ID == id && encounter.CanHeal(actor):
			target := srd521.LayOnHandsTarget{ID: id.String(), HP: actor.HP, MaxHP: actor.MaxHP, Conditions: actor.Conditions.Clone()}
			if encounter.HealingBlocked(id) {
				target.NoHealing = "That creature can't regain Hit Points now."
			}
			if d := encounter.DistanceTo(id); d >= 0 {
				target.DistanceFeet = &d
			}
			return target, true
		}
	}
	return srd521.LayOnHandsTarget{}, false
}

// layOnHandsPlanFor is the plan an entry makes on one target. On an ally it
// must name its points: heal-max would read the ally's private Hit Points, and
// a refusal never says how many it is missing.
func layOnHandsPlanFor(b *srd521.Build, sheet *srd521.CharacterSheet, target srd521.LayOnHandsTarget, entry string) (srd521.LayOnHandsPlan, error) {
	if !target.Self {
		if e, ok := srd521.ParseLayOnHandsRestoring(entry); ok && e.HealMax {
			return srd521.LayOnHandsPlan{}, fmt.Errorf("On another creature, name the points to spend; its Hit Points are private.")
		}
	}
	plan, err := srd521.LayOnHandsPlanOf(sheet, target, entry)
	if err == nil {
		err = srd521.CheckLayOnHandsPlan(b, sheet, target, plan)
	}
	if err != nil && !target.Self && strings.Contains(err.Error(), "missing only") {
		err = fmt.Errorf("Lay On Hands can't restore that many Hit Points to this creature.")
	}
	return plan, err
}

// touched is a creature within reach of a Lay On Hands.
type touched struct {
	name       string
	conditions srd521.Conditions
}

// layOnHandsChoices are the other uses of the pool that lead on from the one previewed:
// each amount of healing, and each condition of a creature within reach that the touch can
// end, added to the entry or taken out of it.
func layOnHandsChoices(intent ActionIntent, sheet *srd521.CharacterSheet, near []touched) []srd521.CreationChoice {
	entry, ok := srd521.ParseLayOnHandsRestoring(intent.EntryID)
	if !ok {
		return nil
	}
	pool, _ := resourceOf(sheet, srd521.FeatureLayOnHands)
	var out []srd521.CreationChoice
	add := func(e srd521.LayOnHandsEntry, label string) {
		id := e.String()
		if id != "" && !slices.ContainsFunc(out, func(c srd521.CreationChoice) bool { return c.EntryID == id }) {
			out = append(out, srd521.CreationChoice{Kind: intent.Kind, EntryID: id, Label: label})
		}
	}
	healing := func(e srd521.LayOnHandsEntry) string {
		switch {
		case e.HealMax:
			return "Heal yourself as much as the pool allows"
		case e.Healing > 0:
			return fmt.Sprintf("Heal %d Hit Points", e.Healing)
		}
		return "Heal nothing"
	}
	ends := srd521.LayOnHandsPlan{Poison: entry.Poison, Ends: entry.EndIDs}.Cost()
	also := ""
	if ends > 0 {
		also = fmt.Sprintf(" and end what you chose (%d points)", ends)
	}
	add(entry, healing(entry)+also)
	with := func(n int, whole bool) {
		e := entry
		e.Healing, e.HealMax = n, whole
		add(e, healing(e)+also)
	}
	with(0, true)
	with(0, false)
	with(1, false)
	for n := 5; n <= pool-ends; n += 5 {
		with(n, false)
	}
	poisoned := entry
	if poisoned.Poison = !entry.Poison; entry.Poison {
		add(poisoned, "Don't remove Poisoned")
	} else if slices.ContainsFunc(near, func(c touched) bool { return c.conditions.Has(srd521.ConditionPoisoned) }) {
		add(poisoned, fmt.Sprintf("Also remove Poisoned (%d points)", srd521.PoisonedRemovalCost))
	}
	if !srd521.HasFeature(sheet, srd521.FeatureRestoringTouch) {
		return out
	}
	for _, c := range near {
		for _, i := range c.conditions.Instances {
			if !slices.Contains(srd521.RestoringTouchConditions, i.Condition) || i.ID == "" {
				continue
			}
			e, what := entry, capitalized(i.Condition)
			if at := slices.Index(entry.EndIDs, i.ID); at >= 0 {
				e.EndIDs = slices.Delete(slices.Clone(entry.EndIDs), at, at+1)
				add(e, "Don't end "+what+": "+c.name)
				continue
			}
			e.EndIDs = append(slices.Clone(entry.EndIDs), i.ID)
			add(e, fmt.Sprintf("Also end %s (%d points): %s", what, srd521.RestoringTouchCost, c.name))
		}
	}
	return out
}

// prepareLayOnHands previews a Paladin's Lay On Hands with a Bonus Action on the
// player's turn, or outside a fight. It touches the Paladin itself or a companion within
// reach. It rolls nothing: the entry names the healing points and the conditions to end.
func prepareLayOnHands(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Lay On Hands needs a Paladin.")
		return
	}
	if reason := srd521.LayOnHandsReason(sheet); reason != "" {
		unavailable(reason)
		return
	}
	if encounter == nil || encounter.Status != "active" || !encounter.Active().Player {
		unavailable("Lay On Hands needs your active encounter turn.")
		return
	}
	if !encounter.Budget.BonusAction {
		unavailable("Your Bonus Action is already spent this turn.")
		return
	}
	// Each creature to touch is offered with its own availability: the
	// Paladin itself, then each living ally.
	ids := []uuid.UUID{pc.ID}
	for _, a := range encounter.Actors {
		if encounter.CanHeal(a) {
			ids = append(ids, a.ID)
		}
	}
	p.Targets = []ActionTarget{}
	var plan *srd521.LayOnHandsPlan
	var self srd521.LayOnHandsTarget
	var near []touched
	selfReason := ""
	for _, id := range ids {
		target, ok := LayOnHandsTargetOf(pc, sheet, encounter, id)
		if !ok {
			unavailable("Lay On Hands needs your active encounter turn.")
			return
		}
		option := ActionTarget{ID: id, Label: "Yourself", DistanceFeet: target.DistanceFeet}
		if !target.Self {
			option.Label = encounterActorName(encounter, id)
		}
		if d := target.DistanceFeet; target.Self || d != nil && *d <= srd521.LayOnHandsTouchFeet {
			near = append(near, touched{option.Label, target.Conditions})
		}
		use, err := layOnHandsPlanFor(envelope.Build, sheet, target, intent.EntryID)
		switch {
		case err != nil:
			option.UnavailableReason = err.Error()
		case plan == nil:
			plan = &use
		}
		if target.Self {
			self, selfReason = target, option.UnavailableReason
		}
		p.Targets = append(p.Targets, option)
	}
	p.Choices = layOnHandsChoices(intent, sheet, near)
	if plan == nil {
		unavailable(selfReason)
		return
	}
	healing, poison := plan.Healing, plan.Poison
	pool, maximum := resourceOf(sheet, srd521.FeatureLayOnHands)
	cost := plan.Cost()
	p.Modifier = nil
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}, {ResourceID: srd521.FeatureLayOnHands, Amount: cost}}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:character/feature/paladin/lay-on-hands"}
	p.Options = []string{fmt.Sprintf("Lay On Hands: with a Bonus Action, touch a creature and spend %d of %d pool points (%d left), restoring %d Hit Points.", cost, pool, pool-cost, healing)}
	if selfReason == "" {
		p.Options[0] = fmt.Sprintf("Lay On Hands: with a Bonus Action, touch yourself and spend %d of %d pool points (%d left), restoring %d Hit Points (%d to %d).", cost, pool, pool-cost, healing, self.HP, self.HP+healing)
	}
	if healing == 0 {
		p.Options[0] = fmt.Sprintf("Lay On Hands: with a Bonus Action, touch a creature and spend %d of %d pool points (%d left); no Hit Points are restored.", cost, pool, pool-cost)
	}
	if poison {
		p.Options = append(p.Options, fmt.Sprintf("The Poisoned condition is removed for %d of those points; they heal nothing.", srd521.PoisonedRemovalCost))
	}
	if len(plan.Ends) > 0 {
		p.Options = append(p.Options, fmt.Sprintf("Restoring Touch ends %d chosen condition instance(s) for %d points each; those points heal nothing, and every other instance stays.", len(plan.Ends), srd521.RestoringTouchCost))
	}
	p.Options = append(p.Options, fmt.Sprintf("The pool holds %d points (%d per Paladin level). Only a Long Rest restores it. Choose yourself, or a companion within %d feet of you.", maximum, srd521.LayOnHandsPerLevel, srd521.LayOnHandsTouchFeet))
}

// encounterActorName is an encounter actor's name.
func encounterActorName(encounter *combat.Encounter, id uuid.UUID) string {
	for _, a := range encounter.Actors {
		if a.ID == id {
			return a.Name
		}
	}
	return ""
}
