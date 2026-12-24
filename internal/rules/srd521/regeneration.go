package srd521

import "fmt"

const (
	// ItemRegeneratedKey is the campaign second, saved on a Ring of Regeneration,
	// up to which its wearer has had what the ring gives. It is there only while
	// the ring is worn and works.
	ItemRegeneratedKey = "srd521_regenerated_at"

	// A Ring of Regeneration gives 1d6 Hit Points every regenerateSeconds.
	regenerateSeconds = 10 * 60
	regenerateDie     = 6
)

// Regeneration is what a Ring of Regeneration gave back for the time that
// passed.
type Regeneration struct {
	Name      string   `json:"name"`
	Item      string   `json:"item"`
	Dice      []int    `json:"dice"`
	HPBefore  int      `json:"hp_before"`
	HPAfter   int      `json:"hp_after"`
	SourceIDs []string `json:"source_ids"`
}

// Regenerate pays the full 10 minutes that passed between campaign seconds
// since and now, one 1d6 each until the wearer is at its maximum, and returns
// the second it has paid up to. A wearer at 0 Hit Points, or one that can't
// regain any, gets nothing for that time.
func Regenerate(since, now, hp, maxHP int, blocked bool, dice Dice) (int, *Regeneration, error) {
	if now < since {
		return now, nil, nil
	}
	times := (now - since) / regenerateSeconds
	paid := since + times*regenerateSeconds
	if times == 0 || hp < 1 || hp >= maxHP || blocked {
		return paid, nil, nil
	}
	r := &Regeneration{Dice: []int{}, HPBefore: hp, HPAfter: hp, SourceIDs: []string{itemIdentityPrefix + RingOfRegenerationID}}
	for ; times > 0 && r.HPAfter < maxHP; times-- {
		rolls, total, err := RollCohortDice(1, regenerateDie, dice)
		if err != nil {
			return 0, nil, err
		}
		r.Dice, r.HPAfter = append(r.Dice, rolls...), min(maxHP, r.HPAfter+total)
	}
	return paid, r, nil
}

// Note is the ring's line for the turn's narrative.
func (r *Regeneration) Note() string {
	return fmt.Sprintf(" %s regains %d Hit Points from the %s (%dd6 over the time that passed), %d to %d.", r.Name, r.HPAfter-r.HPBefore, r.Item, len(r.Dice), r.HPBefore, r.HPAfter)
}
