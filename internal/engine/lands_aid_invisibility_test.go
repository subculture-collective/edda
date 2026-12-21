package engine

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestLandsAidRevealsOnlyAfterActualDamage(t *testing.T) {
	if endsInvisibility(game.ActionIntent{Kind: combat.EncounterLandsAid}) {
		t.Fatal("Land's Aid is neither an attack roll nor a cast")
	}
	for _, c := range []struct {
		name    string
		r       *srd521.LandsAidReceipt
		reveals bool
	}{
		{"absent", nil, false},
		{"heal only", &srd521.LandsAidReceipt{Healing: 12, Results: []srd521.ChannelResult{{Healing: 12}}}, false},
		{"fully prevented", &srd521.LandsAidReceipt{DamageTotal: 12, Results: []srd521.ChannelResult{{Damage: 0}}}, false},
		{"actual damage, even if another creature healed", &srd521.LandsAidReceipt{DamageTotal: 12, Healing: 7, Results: []srd521.ChannelResult{{Healing: 7}, {Damage: 0}, {Damage: 1}}}, true},
	} {
		if dealtDamageWithoutRoll(c.r) != c.reveals {
			t.Errorf("%s: wrong reveal", c.name)
		}
	}
}
