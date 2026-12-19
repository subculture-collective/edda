package engine

import (
	"context"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// preciseHunter gives an attack roll against target the Advantage Precise
// Hunter grants while the Ranger's own live Hunter's Mark is on that creature
// (SRD 5.2.1 PDF p. 59; adapted, see Attribution).
func preciseHunter(facts *srd521.IncomingAttack, sources *[]string, sheet *srd521.CharacterSheet, target uuid.UUID, now int) {
	if srd521.PreciseHunterApplies(sheet, target.String(), now) {
		facts.Advantage = append(facts.Advantage, srd521.PreciseHunterAdvantage)
		*sources = append(*sources, "srd-5.2.1:content/ranger/precise-hunter")
	}
}

// applyColossusSlayer rolls Colossus Slayer's extra damage into a weapon hit
// before its damage lands: the creature must be missing Hit Points now, by its
// trusted maximum, and the feature works once per turn, whoever's turn it is.
func applyColossusSlayer(sheet *srd521.CharacterSheet, encounter *combat.Encounter, target *game.MartialTarget, attack *srd521.AttackReceipt, dice srd521.Dice) error {
	if encounter == nil || encounter.Status != "active" {
		return nil
	}
	hp, maxHP := 0, 0
	if actor := encounterActor(encounter, target.ID); actor != nil {
		hp, maxHP = actor.HP, actor.MaxHP
	}
	if srd521.ColossusSlayerReason(sheet, attack, hp, maxHP, encounter.Budget.ColossusSlayerUsed) != "" {
		return nil
	}
	if err := srd521.ApplyColossusSlayer(sheet, attack, dice); err != nil {
		return err
	}
	encounter.Budget.ColossusSlayerUsed = true
	return nil
}

// applyHordeBreaker makes Horde Breaker's second attack (SRD 5.2.1 PDF p. 61;
// adapted, see Attribution) after the Hunter's first weapon attack on first,
// hit or miss: another attack with the same weapon against a different living
// foe ruled within 5 feet of the first, within the weapon's range from where the
// Hunter stands, that it has not attacked this turn. It happens once on each of
// the Hunter's own turns and costs no action. The second attack is an ordinary
// weapon attack on its own target, with its own riders, and goes on the first
// attack's receipt. It returns the sentence the narration adds, which says why
// no second attack was made when none was; only a state that no longer
// matches the preview is refused.
func applyHordeBreaker(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, first *game.MartialTarget, horde string, attack *srd521.AttackReceipt, dice srd521.Dice) (string, error) {
	id, err := uuid.Parse(horde)
	if err != nil {
		return "", ErrActionRefresh
	}
	second := preparedTarget(prepared, id)
	if second == nil || second.ID == first.ID || !encounter.Multi() || encounter.Status != "active" {
		return "", ErrActionRefresh
	}
	own := encounter.Active().ID == pc.ID
	if reason := srd521.HordeBreakerReason(sheet, own, encounter.Budget.HordeBreakerUsed, encounter.AttackedThisTurn(second.ID)); reason != "" {
		return " " + reason, nil
	}
	if !encounter.Living(second.ID) {
		return fmt.Sprintf(" Horde Breaker has no effect: %s is down.", second.Name), nil
	}
	near, nearErr := encounter.Within5(first.ID, second.ID)
	switch {
	case nearErr != nil:
		return " Horde Breaker has no effect: " + nearErr.Error(), nil
	case !near:
		return fmt.Sprintf(" Horde Breaker has no effect: %s is not within 5 feet of %s.", second.Name, first.Name), nil
	}
	// One more piece of ammunition for the second attack.
	next := *prepared
	if prepared.Ammo != nil {
		weapon, ok := srd521.LookupWeapon(prepared.Weapon)
		if !ok {
			return "", ErrActionRefresh
		}
		ammo, reason, err := game.ReadAmmunition(ctx, tx, campaignID, pc.ID, weapon, true)
		if err != nil {
			return "", err
		}
		if reason != "" || ammo == nil {
			return " Horde Breaker has no effect: no second piece of ammunition.", nil
		}
		next.Ammo = ammo
	}
	// The same weapon, now without the Horde Breaker choice, against the second
	// creature, which is the focus while its attack resolves.
	var kept []string
	for _, part := range strings.Split(request.Intent.EntryID, "+") {
		if !strings.HasPrefix(part, "horde-") {
			kept = append(kept, part)
		}
	}
	entry := strings.Join(kept, "+")
	if err := encounter.FocusOn(second.ID); err != nil {
		return "", ErrActionRefresh
	}
	again := request
	again.Intent.EntryID = entry
	// The use is spent by the attempt, and the second creature counts as attacked
	// whatever its roll does.
	encounter.Budget.HordeBreakerUsed = true
	hit, text, err := confirmWeaponAttack(ctx, tx, campaignID, pc, &next, sheet, encounter, again, second, dice)
	if err != nil {
		return "", err
	}
	attack.HordeBreaker = hit
	if err := encounter.FocusOn(first.ID); err != nil {
		return "", ErrActionRefresh
	}
	return " Horde Breaker: " + text, nil
}
