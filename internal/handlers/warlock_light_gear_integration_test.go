//go:build integration

package handlers_test

import (
	"fmt"
	"github.com/google/uuid"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestIntegrationWarlockLightGear(t *testing.T) {
	for _, tc := range []struct{ score, base, extra int }{{14, 6, 4}, {8, 3, 3}} {
		t.Run(fmt.Sprintf("strength-%d", tc.score), func(t *testing.T) {
			f := newResourceTable(t, "warlock", 1, 16)
			f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,strength}',to_jsonb($2::int)) WHERE id=$1`, f.actor, tc.score)
			f.monkWolfFoe(5)
			f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			sickle := f.equip("sickle", "Sickle")
			dagger := f.alsoEquip("dagger", "Dagger")
			f.refused(attackIntent(sickle, "light"), "follows an attack")
			f.refused(attackIntent(sickle, "throw"), "")
			first := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, sickle.String(), f.target, 15, 4))
			if first.Damage != tc.base || first.Modifier.Value != (tc.score-10)/2+2 || first.DamageType != "slashing" || first.Mastery != nil || f.encounter().Budget.LightWeapon != sickle.String() {
				t.Fatalf("sickle: %+v", first)
			}
			f.refused(attackIntent(sickle, "light"), "different Light weapon")
			f.refused(attackIntent(dagger, "nick"), "Nick needs")
			terminal, err := f.featureEngine().PreviewWeaponAttack(t.Context(), f.campaign, dagger, "light")
			if err != nil || terminal == nil || !terminal.Available {
				t.Fatalf("Terminal Light: %+v %v", terminal, err)
			}
			p := f.previewIntent(attackIntent(dagger, "light"))
			if !p.Available || p.ExpectedRevision != terminal.ExpectedRevision || !strings.Contains(strings.Join(p.Options, " "), "Bonus Action") {
				t.Fatalf("light preview: %+v", p)
			}
			request := f.request(p, f.target)
			f.rollsBack(request, []int{15, 4}, actionStages[1:]...)
			request, result := f.races(request, 15, 4)
			extra := receiptAs[srd521.AttackReceipt](t, result)
			if extra.Damage != 4 || f.encounter().Budget.BonusAction || !f.encounter().Budget.LightUsed {
				t.Fatalf("dagger extra: %+v", extra)
			}
			f.replays(request, result)
			f.refused(attackIntent(dagger, "light"), "already made")

			// Sickle lacks Finesse and therefore keeps a negative STR modifier, even
			// where the Dagger can use this fixture's higher Dexterity.
			f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
			f.act(srd521.MartialAttack, dagger.String(), f.target, 15, 4)
			p = f.previewIntent(attackIntent(sickle, "light"))
			result = f.roll(f.request(p, f.target), 15, 4)
			if r := receiptAs[srd521.AttackReceipt](t, result); r.Damage != tc.extra {
				t.Fatalf("sickle extra: %+v", r)
			}
		})
	}
}
