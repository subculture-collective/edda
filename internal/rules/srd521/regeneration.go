package srd521

import (
	"fmt"
	"strings"
)

// ItemRegeneratedKey is the campaign second, saved on a worn item that gives Hit
// Points as time passes, up to which its wearer has had them. It is there only
// while the item is worn and works.
const ItemRegeneratedKey = "srd521_regenerated_at"

// Regenerator is a worn item that gives its wearer Hit Points as time passes:
// die, a roll of it, or flat for each span of seconds.
type Regenerator struct {
	Name               string
	source             string
	seconds, die, flat int
}

// regenerators are the items that do, by family/variant.
var regenerators = map[string]Regenerator{
	RingOfRegenerationID + "/standard": {seconds: 10 * 60, die: 6},
	IounStoneID + "/regeneration":      {seconds: 3600, flat: 15},
}

// RegeneratorItems are the regenerators' catalogue identities.
func RegeneratorItems() []string {
	var out []string
	for kind := range regenerators {
		family, variant, _ := strings.Cut(kind, "/")
		out = append(out, itemIdentityPrefix+family+"/variant/"+variant)
	}
	return out
}

// Regenerators are the items the character wears that give it Hit Points as time
// passes, by item record. Of two of one kind only the first counts.
func Regenerators(stats []byte, now int) map[string]Regenerator {
	out := map[string]Regenerator{}
	for kind, r := range regenerators {
		if item, ok := wornNow(stats, now, func(i wornItem) bool { return i.Family+"/"+i.Variant == kind }); ok {
			r.Name, r.source = item.Name, itemIdentityPrefix+item.Family
			out[item.id] = r
		}
	}
	return out
}

// Regeneration is what a regenerator gave back for the time that passed: its
// dice, or its fixed Hit Points for each hour.
type Regeneration struct {
	Name      string   `json:"name"`
	Item      string   `json:"item"`
	Dice      []int    `json:"dice"`
	Hours     int      `json:"hours,omitempty"`
	HPBefore  int      `json:"hp_before"`
	HPAfter   int      `json:"hp_after"`
	SourceIDs []string `json:"source_ids"`
}

// Pay gives the full spans that passed between campaign seconds since and now,
// one after the other until the wearer is at its maximum, and returns the second
// it has paid up to. A wearer at 0 Hit Points, or one that can't regain any,
// gets nothing for that time.
func (g Regenerator) Pay(since, now, hp, maxHP int, blocked bool, dice Dice) (int, *Regeneration, error) {
	if now < since {
		return now, nil, nil
	}
	times := (now - since) / g.seconds
	paid := since + times*g.seconds
	if times == 0 || hp < 1 || hp >= maxHP || blocked {
		return paid, nil, nil
	}
	r := &Regeneration{Item: g.Name, Dice: []int{}, HPBefore: hp, HPAfter: hp, SourceIDs: []string{g.source}}
	for ; times > 0 && r.HPAfter < maxHP; times-- {
		gain := g.flat
		if g.die > 0 {
			rolls, total, err := RollCohortDice(1, g.die, dice)
			if err != nil {
				return 0, nil, err
			}
			gain, r.Dice = total, append(r.Dice, rolls...)
		} else {
			r.Hours++
		}
		r.HPAfter = min(maxHP, r.HPAfter+gain)
	}
	return paid, r, nil
}

// Note is the item's line for the turn's narrative.
func (r *Regeneration) Note() string {
	over := fmt.Sprintf("%dd6 over the time that passed", len(r.Dice))
	if r.Hours > 0 {
		over = fmt.Sprintf("15 at the end of each hour, %d hours", r.Hours)
		if r.Hours == 1 {
			over = "15 at the end of an hour"
		}
	}
	return fmt.Sprintf(" %s regains %d Hit Points from the %s (%s), %d to %d.", r.Name, r.HPAfter-r.HPBefore, r.Item, over, r.HPBefore, r.HPAfter)
}
