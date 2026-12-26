package game

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const (
	// wishRedoKey holds the roll that the next Wish for Roll Redo makes again, on its caster.
	wishRedoKey     = "srd521_wish_redo"
	wishRedoProfile = "wish-redo-v1"

	redoTextMax  = 40
	redoTotalMax = 1000
	redoNeedsMax = 60
	roundSeconds = 6
)

// WishRedo is the roll that a Wish makes again.
type WishRedo struct {
	// Roll is a roll that Edda kept.
	Roll *combat.RecentRoll `json:",omitempty"`
	// Told is one that the storyteller described instead, and Who the creature whose Hit
	// Points it can change.
	Told *redoRuling   `json:",omitempty"`
	Who  *CohortTarget `json:",omitempty"`
}

// Label says which roll it is.
func (r *WishRedo) Label(caster uuid.UUID) string { return redoLabel(*r.Roll, caster) }

func redoLabel(r combat.RecentRoll, caster uuid.UUID) string {
	who, hit, fail := r.OfName, "hits", "fails"
	if r.Of == caster {
		who, fail = "you", "fail"
	}
	if r.Save != "" {
		return fmt.Sprintf("%s %s a %s saving throw against %s from %s: %d against DC %d", capitalized(who), fail, capitalized(r.Save), r.What, r.ByName, r.Total, r.Needs)
	}
	if r.Critical {
		hit = "scores a Critical Hit on"
	}
	return fmt.Sprintf("%s %s %s with %s: %d against AC %d", r.ByName, hit, who, r.What, r.Total, r.Needs)
}

// readWishRedo is the roll that the player named for the next Wish, or uuid.Nil.
func readWishRedo(stats []byte, location *uuid.UUID) uuid.UUID {
	var fact struct {
		Profile  string    `json:"profile"`
		Location uuid.UUID `json:"location_id"`
		Roll     uuid.UUID `json:"roll"`
	}
	if location == nil || !readContact(stats, wishRedoKey, &fact) || fact.Profile != wishRedoProfile || fact.Location != *location {
		return uuid.Nil
	}
	return fact.Roll
}

// rollsToRedo are the rolls of the last round of a fight that a Wish can make again. A
// creature that died is only brought back where it lies.
func rollsToRedo(ctx context.Context, database statedb.DBTX, pc domain.PlayerCharacter, enc *combat.Encounter) ([]combat.RecentRoll, error) {
	if enc == nil || enc.Status != "active" {
		return nil, nil
	}
	rolls := enc.RollsToRedo()
	var fallen []uuid.UUID
	for _, r := range rolls {
		if r.Felled {
			fallen = append(fallen, r.Of)
		}
	}
	if len(fallen) == 0 {
		return rolls, nil
	}
	rows, err := database.Query(ctx, `SELECT id FROM npcs WHERE campaign_id=$1 AND id=ANY($2) AND NOT alive AND location_id IS DISTINCT FROM $3::uuid`, pc.CampaignID, fallen, pc.CurrentLocationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	gone := map[uuid.UUID]bool{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		gone[id] = true
	}
	return slices.DeleteFunc(rolls, func(r combat.RecentRoll) bool { return gone[r.Of] }), rows.Err()
}

// prepareRedo reads which kept roll a Wish makes again, or says why none can be.
func prepareRedo(ctx context.Context, database statedb.DBTX, pc domain.PlayerCharacter, plan *CohortPlan, enc *combat.Encounter) (string, error) {
	if enc == nil {
		return "Edda keeps the rolls of a fight only. Choose the other Roll Redo, and describe the roll.", nil
	}
	rolls, err := rollsToRedo(ctx, database, pc, enc)
	if err != nil {
		return "", err
	}
	if len(rolls) == 0 {
		return "No foe hit you or an ally in the last round, and neither you nor an ally failed a saving throw, with an effect that still lasts. For another roll, choose the other Roll Redo.", nil
	}
	named := readWishRedo(pc.Stats, pc.CurrentLocationID)
	i := slices.IndexFunc(rolls, func(r combat.RecentRoll) bool { return r.ID == named })
	if i < 0 {
		return "Say first which roll is made again.", nil
	}
	plan.Redo = &WishRedo{Roll: &rolls[i]}
	return "", nil
}

// wishRedo asks which of the last round's rolls is made again. The player alone decides it.
func (b *sceneBuilder) wishRedo() (*SceneForm, error) {
	rolls, err := rollsToRedo(b.ctx, b.db, b.pc, b.enc)
	// The preview says why there is nothing to ask.
	if err != nil || len(rolls) == 0 {
		return nil, err
	}
	roll := SceneField{ID: "roll", Player: true, Label: "The roll that is made again", Kind: SceneOne}
	slices.Reverse(rolls)
	for _, r := range rolls {
		roll.Options = append(roll.Options, SceneOption{ID: r.ID.String(), Label: redoLabel(r, b.pc.ID), Detail: redoCost(r, b.pc.ID)})
	}
	named := readWishRedo(b.pc.Stats, b.pc.CurrentLocationID).String()
	if roll.offers(named) {
		roll.Value = []string{named}
	}
	form := &SceneForm{Title: "The roll you undo", Fields: []SceneField{roll},
		Help: "A foe's attack is rolled again with Disadvantage, and a saving throw of your side with Advantage. The better of the two rolls for you counts."}
	return b.settle(form, wishRedoKey, "", func(stats []byte) bool {
		return !roll.offers(readWishRedo(stats, b.pc.CurrentLocationID).String())
	}, func(v SceneAnswers) (any, error) {
		return b.fact(wishRedoProfile, map[string]any{"roll": v.one("roll")}), nil
	}), nil
}

// redoCost says what a roll did. How many Hit Points another creature lost stays private.
func redoCost(r combat.RecentRoll, caster uuid.UUID) string {
	var out []string
	switch {
	case r.Felled:
		out = append(out, "it died of it")
	case r.Lost > 0 && r.Of == caster:
		out = append(out, fmt.Sprintf("%d Hit Points", r.Lost))
	case r.Lost > 0:
		out = append(out, "Hit Points")
	}
	if len(r.Instances) > 0 {
		out = append(out, "a condition")
	}
	if r.Prone {
		out = append(out, "Prone")
	}
	if r.Lowered != "" {
		out = append(out, "a lower Hit Point maximum")
	}
	if r.Curse != "" {
		out = append(out, "a curse")
	}
	return "It cost: " + strings.Join(out, ", ")
}

// redoRules say what a Wish does with a kept roll.
func redoRules(plan *CohortPlan, caster uuid.UUID) string {
	if plan.Redo == nil || plan.Redo.Roll == nil {
		return "A foe's attack that hit you or an ally in the last round is rolled again with Disadvantage, or a saving throw that one of you failed with Advantage. If it turns out otherwise, what it did is undone."
	}
	r := plan.Redo.Roll
	out := redoLabel(*r, caster) + ". "
	if r.Save != "" {
		return out + "The saving throw is made again with Advantage. If it succeeds, what the failure did is undone: Hit Points lost, conditions, and a lower Hit Point maximum."
	}
	out += "The attack is rolled again with Disadvantage. If it misses, what the hit did is undone: Hit Points lost, conditions, a lower Hit Point maximum, and a curse."
	if r.Critical {
		out += " If it still hits but is no longer a Critical Hit, the damage of the extra dice is undone."
	}
	return out
}

// redoRuling is a roll that the storyteller described.
type redoRuling struct {
	srd521.RedoneRoll
	// Higher says that the caster wants a higher roll.
	Higher bool `json:"higher"`
	// Who is the creature whose Hit Points the roll can change, or uuid.Nil.
	Who uuid.UUID `json:"who"`
	// At is the campaign second, and Round the round of a fight, or 0 outside one.
	At    int `json:"at"`
	Round int `json:"round"`
}

// stands reports a roll that was made within the last round.
func (r *redoRuling) stands(enc *combat.Encounter, now int) bool {
	round := 0
	if enc != nil && enc.Status == "active" {
		round = enc.Round
	}
	return r != nil && r.Round == round && r.At <= now && now-r.At <= roundSeconds
}

// Redo rolls it again.
func (r *redoRuling) Redo(dice srd521.Dice) (*srd521.Redone, error) {
	return r.RedoneRoll.Redo(r.Higher, dice)
}

const (
	redoHigher = "higher"
	redoLower  = "lower"
)

// redoFields are the questions about a roll that Edda didn't keep. What the storyteller
// says of it stays private until the spell is cast.
func (b *sceneBuilder) redoFields(now *storyRuling) ([]SceneField, error) {
	possible := &SceneWhen{Field: "possible", Option: yes}
	aim := SceneField{ID: "aim", Player: true, Label: "What you want the roll to be", Kind: SceneOne, Options: []SceneOption{{ID: redoHigher, Label: "Higher"}, {ID: redoLower, Label: "Lower"}}}
	if now != nil && now.Wish != nil && now.Wish.Redo != nil {
		aim.Value = []string{redoLower}
		if now.Wish.Redo.Higher {
			aim.Value = []string{redoHigher}
		}
	}
	known, options, _, err := b.creatures(anywhereFeet)
	if err != nil {
		return nil, err
	}
	who := SceneField{ID: "who", about: "what", When: possible, Optional: true, Label: "Whose Hit Points change with the roll. Leave it empty if nobody's do", Kind: SceneOne}
	for i, t := range known {
		if t.Kind != "creature" || t.MaxHP > 0 {
			who.Options = append(who.Options, options[i])
		}
	}
	kind := SceneField{ID: "kind", about: "what", When: possible, Label: "What kind of roll it was", Kind: SceneOne, Options: []SceneOption{
		{ID: srd521.RedoAttack, Label: "An attack roll"},
		{ID: srd521.RedoTest, Label: "A saving throw or an ability check"},
		{ID: srd521.RedoDamage, Label: "The dice of damage that somebody took"},
		{ID: srd521.RedoHealing, Label: "The dice of Hit Points that somebody regained"},
		{ID: srd521.RedoOther, Label: "Something else, such as Initiative or a die for chance"},
	}}
	effect := SceneField{ID: "effect", about: "what", When: possible, Optional: true, Label: "For an attack roll, a saving throw or an ability check: what the other outcome does to Hit Points. Leave it empty if it does nothing to them", Kind: SceneOne, Options: []SceneOption{
		{ID: srd521.RedoHarms, Label: "Somebody takes damage"},
		{ID: srd521.RedoGivesBack, Label: "Somebody gets back Hit Points that the roll cost them"},
	}}
	damage := SceneField{ID: "type", about: "what", When: possible, Optional: true, Label: "The type of the damage, if there is any", Kind: SceneOne}
	for _, t := range srd521.GroundDamageTypes() {
		damage.Options = append(damage.Options, SceneOption{ID: t, Label: capitalized(t)})
	}
	return []SceneField{aim, kind,
		{ID: "dice", about: "what", When: possible, Label: "The dice with what was added to them, as in 1d20+7 or 8d6", Kind: SceneText, Max: redoTextMax},
		{ID: "was", about: "what", When: possible, Label: "What the roll came to, with what was added", Kind: SceneNumber, Min: -redoNeedsMax, Max: redoTotalMax},
		{ID: "needs", about: "what", When: possible, Optional: true, Label: "The Armor Class or the DC that an attack roll, a saving throw or an ability check had to reach", Kind: SceneNumber, Min: 1, Max: redoNeedsMax},
		effect, who,
		{ID: "amount", about: "what", When: possible, Optional: true, Label: "How many Hit Points the other outcome costs or gives back: dice, as in 2d6+4, or a number", Kind: SceneText, Max: redoTextMax},
		damage}, nil
}

// redoAnswers are the answers to redoFields.
func (b *sceneBuilder) redoAnswers(v SceneAnswers) (*redoRuling, error) {
	r := &redoRuling{Higher: v.one("aim") == redoHigher, At: b.now}
	if b.fighting() {
		r.Round = b.enc.Round
	}
	if v.one("possible") != yes {
		return r, nil
	}
	r.RedoneRoll = srd521.RedoneRoll{Kind: v.one("kind"), Dice: v.one("dice"), Was: v.number("was"), Needs: v.number("needs"), Effect: v.one("effect"), Amount: v.one("amount"), Type: v.one("type")}
	if who := v.one("who"); who != "" {
		id, err := uuid.Parse(who)
		if err != nil {
			return nil, err
		}
		r.Who = id
	}
	return r, r.check()
}

// check says what is wrong with the storyteller's account of the roll, or nothing.
func (r *redoRuling) check() error {
	if err := r.Check(); err != nil {
		return err
	}
	switch {
	case r.Changes() && r.Who == uuid.Nil:
		return errors.New("Say whose Hit Points change with the roll.")
	case !r.Changes() && r.Who != uuid.Nil:
		return errors.New("Say what the other outcome does to Hit Points, or name nobody.")
	}
	return nil
}

// prepareRedoTold prepares a Wish for a roll that the storyteller described. It returns
// why that can't be, or "".
func prepareRedoTold(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, enc *combat.Encounter, now int, lock bool) (string, error) {
	told := plan.Story.Ruling.Wish.Redo
	if !told.stands(enc, now) {
		plan.Story.Ruling = nil
		return "More than a round has passed since that roll. Say again which roll is made again, and ask the storyteller.", nil
	}
	plan.Redo = &WishRedo{Told: told}
	if told.Who == uuid.Nil {
		return "", nil
	}
	here, err := areaCreatures(ctx, database, campaign, pc, lock)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(here, func(t CohortTarget) bool { return t.ID == told.Who })
	if i < 0 {
		return "Somebody the roll concerns is no longer here. Say again which roll is made again, and ask the storyteller.", nil
	}
	plan.Redo.Who = &here[i]
	return "", nil
}

// note is what the preview says of a described roll besides the player's words.
func (r *redoRuling) note() string {
	if r == nil {
		return ""
	}
	if r.Higher {
		return " You want a higher roll."
	}
	return " You want a lower roll."
}
