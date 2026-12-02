package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// hasteLethargy gives each creature whose Haste just ended its wave of
// lethargy: the Incapacitated condition, through the shared condition adapter
// (so it ends any Concentration the creature holds), and a Speed of 0, until the
// end of its next turn. atStart says the Haste ran out as the turn of the
// active creature began, which that turn then covers. renewed says the caster
// now concentrates on a new Haste, which takes the place of the one that ended:
// that is no ending.
func (r *emanationRun) hasteLethargy(ctx context.Context, encounter *combat.Encounter, atStart, renewed bool) error {
	for _, id := range encounter.TakeLethargyDue() {
		a := encounterActor(encounter, id)
		if renewed || a == nil || a.HP <= 0 || encounter.Lethargic(id) {
			continue
		}
		instance := srd521.ConditionInstance{ID: "haste-lethargy-" + uuid.NewString(), Condition: srd521.ConditionIncapacitated, Source: srd521.SourceID(srd521.HasteSpell)}
		receipt, err := ApplyConditionInstance(ctx, r.tx, r.campaignID, id, encounter, instance, r.dice)
		if err != nil {
			return err
		}
		if !receipt.Applied {
			continue
		}
		r.concentration = append(r.concentration, receipt.Concentration...)
		encounter.AddLethargy(id, instance.ID, atStart && encounter.Active().ID == id)
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("Haste ends on %s: a wave of lethargy leaves it Incapacitated with a Speed of 0 until the end of its next turn.", actorName(encounter, id)))
	}
	return nil
}
