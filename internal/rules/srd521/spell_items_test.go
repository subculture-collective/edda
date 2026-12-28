package srd521

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

func chargedWand(id string, charges int) ItemFacts {
	w := ownedItem(id)
	w.Held, w.Attuned, w.Charges = true, true, intp(charges)
	return w
}

// #2357 I23: the wand table is the catalogue's own: charges, costs, save DCs,
// recharge, last charge and who may attune.
func TestChargedItemsMatchTheCatalogue(t *testing.T) {
	batch244, err := LoadItems244()
	if err != nil {
		t.Fatal(err)
	}
	batch245, err := LoadItems245()
	if err != nil {
		t.Fatal(err)
	}
	type source struct {
		max, dc, die, plus, lastDie, destroyedOn int
		caster                                   bool
		costs                                    map[string]int
		most                                     int
	}
	records := map[string]source{}
	for _, f := range batch244.Families {
		if d := f.Variants[0].Details.Binding; d != nil {
			costs := map[string]int{}
			for _, s := range d.Spells {
				costs[s.Spell] = s.ChargeCost
			}
			records[f.ID] = source{d.MaxCharges, d.SaveDC, d.Recharge.Dice.Sides, d.Recharge.Bonus, d.LastCharge.DieSides, d.LastCharge.DestroyedOn, false, costs, 0}
		}
	}
	single := func(spell string, cost int) map[string]int { return map[string]int{spell: cost} }
	for _, f := range batch245.Families {
		switch d := f.Variants[0].Details; {
		case d.Fear != nil:
			costs := map[string]int{}
			for _, s := range d.Fear.Spells {
				costs[s.Spell] = s.ChargeCost
			}
			records[f.ID] = source{d.Fear.MaxCharges, d.Fear.SaveDC, d.Fear.Recharge.Dice.Sides, d.Fear.Recharge.Bonus, d.Fear.LastCharge.DieSides, d.Fear.LastCharge.DestroyedOn, false, costs, 0}
		case d.Fireballs != nil:
			p := d.Fireballs
			records[f.ID] = source{p.MaxCharges, p.SaveDC, p.Recharge.Dice.Sides, p.Recharge.Bonus, p.LastCharge.DieSides, p.LastCharge.DestroyedOn, len(p.AttunementByAnyOf) > 0, single(p.Spell, p.BaseChargeCost), p.MaximumChargesPerCast}
		case d.LightningBolts != nil:
			p := d.LightningBolts
			records[f.ID] = source{p.MaxCharges, p.SaveDC, p.Recharge.Dice.Sides, p.Recharge.Bonus, p.LastCharge.DieSides, p.LastCharge.DestroyedOn, len(p.AttunementByAnyOf) > 0, single(p.Spell, p.BaseChargeCost), p.MaximumChargesPerCast}
		case d.Paralysis != nil:
			p := d.Paralysis
			records[f.ID] = source{p.MaxCharges, p.SaveDC, p.Recharge.Dice.Sides, p.Recharge.Bonus, p.LastCharge.DieSides, p.LastCharge.DestroyedOn, len(p.AttunementByAnyOf) > 0, single(WandOfParalysisID, p.ChargeCost), 0}
			power := itemPowers[WandOfParalysisID]
			if power.RangeFeet != p.RangeFeet || afflictions[WandOfParalysisID].Seconds != 60*p.DurationMinutes || afflictions[WandOfParalysisID].Ability != p.SaveAbility {
				t.Errorf("paralysis: %+v %+v", power, p)
			}
		case d.Polymorph != nil:
			p := d.Polymorph
			records[f.ID] = source{p.MaxCharges, p.SaveDC, p.Recharge.Dice.Sides, p.Recharge.Bonus, p.LastCharge.DieSides, p.LastCharge.DestroyedOn, len(p.AttunementByAnyOf) > 0, single(p.Spell, p.ChargeCost), 0}
		case d.EnemyDetection != nil:
			p := d.EnemyDetection
			records[f.ID] = source{p.MaxCharges, 0, p.Recharge.Dice.Sides, p.Recharge.Bonus, p.LastCharge.DieSides, p.LastCharge.DestroyedOn, false, single(WandOfEnemyDetectionID, p.ChargeCost), 0}
			if power, _ := told(WandOfEnemyDetectionID); power.Seconds != 60*p.DurationMinutes || p.RevealsDistance {
				t.Errorf("enemy detection: %+v %+v", power, p)
			}
		case d.Secrets != nil:
			// Its text gives no roll after the last charge.
			p := d.Secrets
			records[f.ID] = source{p.MaxCharges, 0, p.RechargeDice.Sides, 0, lastChargeDie, 1, false, single(WandOfSecretsID, p.ChargeCost), 0}
			if row := spellItems[WandOfSecretsID]; row.ends != "" {
				t.Errorf("secrets: %+v", row)
			}
		case d.MagicDetection != nil:
			p := d.MagicDetection
			records[f.ID] = source{p.MaxCharges, 0, p.RechargeDice.Sides, 0, lastChargeDie, 1, false, single(DetectMagicID, p.ChargeCost), 0}
			if row := spellItems[WandOfMagicDetectionID]; row.ends != "" {
				t.Errorf("magic detection: %+v", row)
			}
		case d.Web != nil:
			p := d.Web
			records[f.ID] = source{p.MaxCharges, p.SaveDC, p.Recharge.Dice.Sides, p.Recharge.Bonus, p.LastCharge.DieSides, p.LastCharge.DestroyedOn, len(p.AttunementByAnyOf) > 0, single(p.Spell, p.ChargeCost), 0}
		}
	}
	played := 0
	for id, want := range records {
		id = strings.TrimPrefix(id, itemIdentityPrefix)
		item, ok := spellItems[id]
		if !ok {
			t.Errorf("%s: not in the table", id)
			continue
		}
		played++
		if item.max != want.max || item.die != want.die || item.plus != want.plus || lastChargeDie != want.lastDie || want.destroyedOn != 1 || item.caster != want.caster || len(item.spells) != len(want.costs) {
			t.Errorf("%s: %+v, printed %+v", id, item, want)
		}
		for _, s := range item.spells {
			if want.costs[s.id] != s.cost || s.dc != want.dc || s.most != want.most {
				t.Errorf("%s: %s %+v, printed %+v", id, s.id, s, want)
			}
			if _, ok := CohortSpellByID(s.id); !ok {
				t.Errorf("%s: Edda does not cast %s", id, s.id)
			}
		}
	}
	if wands := len(slices.DeleteFunc(SpellItems(), func(id string) bool { return !strings.HasPrefix(id, "wand-") || spellItems[id].wild != nil })); played != wands {
		t.Errorf("%d of %d wands compared", played, wands)
	}
	if fear := spellItems[WandOfFearID].spells[1]; fear.feet != 60 {
		t.Errorf("fear %+v", fear)
	}
}

// The worn, carried and once-a-day items match their catalogue records: where
// they must be, who can use them, and every number.
func TestSpellItemsMatchTheCatalogue(t *testing.T) {
	want := map[string]spellItem{}
	places := map[string]itemPlace{"hold": placeHeld, "wear": placeWorn, "touch": placeTouched, "none": placeTouched}
	only := func(s ...itemSpell) []itemSpell { return s }
	add := func(id, equip string, attuned bool, item spellItem) {
		item.place, item.open = places[equip], !attuned
		want[strings.TrimPrefix(id, itemIdentityPrefix)] = item
	}
	b225, e14 := LoadItems225()
	b246, e15 := LoadItems246()
	b226, e0 := LoadItems226()
	b227, e1 := LoadItems227()
	b228, e2 := LoadItems228()
	b229, e3 := LoadItems229()
	b231, e4 := LoadItems231()
	b232, e5 := LoadItems232()
	b233, e6 := LoadItems233()
	b235, e7 := LoadItems235()
	b238, e8 := LoadItems238()
	b239, e11 := LoadItems239()
	b240, e9 := LoadItems240()
	b241, e10 := LoadItems241()
	b236, e12 := LoadItems236()
	b237, e13 := LoadItems237()
	for _, err := range []error{e0, e1, e2, e3, e4, e5, e6, e7, e8, e9, e10, e11, e12, e13, e14, e15} {
		if err != nil {
			t.Fatal(err)
		}
	}
	// sensor is a spell that a Crystal Ball casts through its Scrying.
	sensor := func(spell string, dc int, daily bool) itemSpell {
		for id := range toldItems {
			if itemCasts(id) == spell {
				return itemSpell{id: id, dc: dc, daily: daily}
			}
		}
		t.Fatalf("no item casts %s in its own way", spell)
		return itemSpell{}
	}
	for _, f := range b226.Families {
		if v := f.Variants[0]; v.Details.Levitation != nil && v.Details.Levitation.Target == "self" {
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{spells: only(itemSpell{id: v.Details.Levitation.Spell})})
		}
	}
	for _, f := range b239.Families {
		if v := f.Variants[0]; v.Details.Telekinesis != nil {
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{spells: only(itemSpell{id: v.Details.Telekinesis.Spell})})
		}
	}
	for _, f := range b227.Families {
		if v := f.Variants[0]; v.Details.Cape != nil {
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{spells: only(itemSpell{id: v.Details.Cape.Casts, daily: v.Details.Cape.Uses == 1})})
		}
	}
	for _, f := range b228.Families {
		v := f.Variants[0]
		var item spellItem
		switch d := v.Details; {
		case d.Chime != nil:
			item = spellItem{recharge: recharge{max: d.Chime.Uses}, uses: true, spells: only(itemSpell{id: d.Chime.Spell, cost: 1})}
		case d.Circlet != nil:
			item = spellItem{spells: only(itemSpell{id: d.Circlet.Spell, daily: d.Circlet.Uses == 1, attack: d.Circlet.AttackBonus})}
		case d.CrystalBall != nil:
			item = spellItem{spells: only(itemSpell{id: d.CrystalBall.Spell, dc: d.CrystalBall.SaveDC})}
		case d.MindReading != nil:
			item = spellItem{spells: only(itemSpell{id: d.MindReading.Spell, dc: d.MindReading.SaveDC}, sensor(d.MindReading.ExtraSpell, d.MindReading.ExtraSaveDC, false))}
		case d.Arachnida != nil:
			item = spellItem{spells: only(itemSpell{id: d.Arachnida.WebSpell, dc: d.Arachnida.WebSaveDC, daily: d.Arachnida.WebUses == 1})}
		default:
			continue
		}
		add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", item)
	}
	for _, f := range b229.Families {
		v := f.Variants[0]
		if d := v.Details.Telepathy; d != nil {
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{spells: only(itemSpell{id: d.Spell, dc: d.SaveDC}, sensor(d.ExtraSpell, d.ExtraSaveDC, d.ExtraUses == 1))})
		} else if d := v.Details.TrueSeeing; d != nil {
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{spells: only(itemSpell{id: d.Spell, dc: d.SaveDC})})
		}
	}
	// Planar items (#2357 I46): the amulet's check, the cube's faces, the gate's two spells and
	// the portal of the well, which needs hours to open again.
	for _, f := range b225.Families {
		v := f.Variants[0]
		if d := v.Details.Planes; d != nil {
			if d.FailureRadiusFeet != AmuletFeet {
				t.Errorf("the amulet: %+v", d)
			}
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{spells: only(itemSpell{id: d.SuccessCasts, check: d.Check.DC})})
		}
	}
	for _, f := range b229.Families {
		v := f.Variants[0]
		if d := v.Details.CubeForce; d != nil {
			var spells []itemSpell
			for _, face := range d.Faces {
				s := itemSpell{id: face.Spell, cost: face.ChargeCost}
				if s.id == ResilientSphereSpell {
					s.dc = d.SaveDC // The only one of them with a saving throw.
				}
				spells = append(spells, s)
			}
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{recharge: recharge{max: d.StartingCharges, die: d.RegainDice.Sides}, spells: spells})
		} else if d := v.Details.CubicGate; d != nil {
			if d.Sides != cubicGateSides || d.MaterialPlaneSides != 1 {
				t.Errorf("the gate: %+v", d)
			}
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{recharge: recharge{max: d.MaxCharges, die: d.RegainDice.Sides}, spells: only(itemSpell{id: d.GateSpell, cost: d.ChargeCost}, itemSpell{id: d.PlaneShiftSpell, cost: d.ChargeCost})})
		}
	}
	for _, f := range b246.Families {
		v := f.Variants[0]
		if d := v.Details.Well; d != nil {
			if d.Portal.DiameterFeet != WellFeet || d.Close.WithinFeet != 5 {
				t.Errorf("the well: %+v", d)
			}
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{spells: only(itemSpell{id: WellOfManyWorldsID, rest: d.ReuseAfter.Sides})})
		}
	}
	for _, f := range b231.Families {
		v := f.Variants[0]
		if d := v.Details.EyesCharming; d != nil {
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{recharge: recharge{max: d.MaxCharges, full: true}, spells: only(itemSpell{id: d.Spell, cost: d.BaseCharges, most: d.MaxCharges, dc: d.SaveDC})})
		}
	}
	for _, f := range b232.Families {
		v := f.Variants[0]
		if d := v.Details.HatDisguise; d != nil {
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{spells: only(itemSpell{id: d.Spell})})
		}
	}
	for _, f := range b233.Families {
		v := f.Variants[0]
		if d := v.Details.HelmLanguages; d != nil {
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{spells: only(itemSpell{id: d.Spell})})
		} else if d := v.Details.HelmTelepathy; d != nil {
			var spells []itemSpell
			for _, id := range d.Spells {
				s := itemSpell{id: id, daily: true}
				if id == d.SaveDCSpell {
					s.dc = d.SaveDC
				}
				spells = append(spells, s)
			}
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{spells: spells})
		} else if d := v.Details.HelmTeleport; d != nil {
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{recharge: recharge{max: d.MaxCharges, die: d.RegainDice.Sides}, spells: only(itemSpell{id: d.Spell, cost: d.ChargeCost})})
		}
	}
	for _, f := range b235.Families {
		v := f.Variants[0]
		if d := v.Details.Etherealness; d != nil {
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{spells: only(itemSpell{id: d.Spell, seconds: d.DurationHours * potionHour})})
		}
		if d := v.Details.Medallion; d != nil {
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{recharge: recharge{max: d.MaxCharges, die: d.Recharge.Sides, plus: d.Recharge.Bonus}, spells: only(itemSpell{id: d.Spell, cost: d.ChargesPerCast, dc: d.SaveDC})})
		}
	}
	for _, f := range b238.Families {
		v := f.Variants[0]
		if d := v.Details.AnimalInfluence; d != nil {
			var spells []itemSpell
			for _, id := range d.Spells {
				spells = append(spells, itemSpell{id: id, cost: d.ChargeCost, dc: d.SaveDC, beasts: id == FearSpell})
			}
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{recharge: recharge{max: d.MaxCharges, die: d.Recharge.Sides}, spells: spells})
		}
	}
	for _, f := range b240.Families {
		v := f.Variants[0]
		if d := v.Details.WaterWalking; d != nil {
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{spells: only(itemSpell{id: d.Spell, self: true})})
		} else if d := v.Details.ThreeWishes; d != nil {
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{recharge: recharge{max: d.MaxCharges}, sure: true, plain: d.AfterLastCharge == "becomes-nonmagical", spells: only(itemSpell{id: d.Spell, cost: d.ChargeCost})})
		}
	}
	for _, f := range b241.Families {
		v := f.Variants[0]
		if d := v.Details.Resurrection; d != nil {
			var spells []itemSpell
			for _, s := range d.Spells {
				spells = append(spells, itemSpell{id: s.Spell, cost: s.ChargeCost})
			}
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{recharge: recharge{max: d.MaxCharges, plus: d.RechargeCharges}, spells: spells})
		}
	}
	for _, f := range b236.Families {
		v := f.Variants[0]
		if d := v.Details.Slipperiness; d != nil {
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{spells: only(itemSpell{id: d.PourSpell, seconds: d.PourDurationHours * potionHour})})
		} else if d := v.Details.AnimalFriend; d != nil {
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{spells: only(itemSpell{id: d.Spell, dc: d.SaveDC})})
		}
	}
	for _, f := range b237.Families {
		v := f.Variants[0]
		if d := v.Details.Clairvoyance; d != nil {
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{spells: only(itemSpell{id: d.Spell, free: !d.ConcentrationRequired})})
		} else if d := v.Details.MindReading; d != nil {
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{spells: only(itemSpell{id: d.Spell, dc: d.SaveDC, free: !d.ConcentrationRequired, seconds: 60 * d.DurationMinutes})})
		}
	}
	for _, f := range b241.Families {
		v := f.Variants[0]
		if d := v.Details.SendingStones; d != nil {
			if d.Spell != itemCasts(StoneSending) || d.SharedReuseAfter == "" {
				t.Errorf("sending stones: %+v", d)
			}
			add(f.ID, v.Equip.Mode, v.Attunement.Mode != "none", spellItem{spells: only(itemSpell{id: StoneSending, daily: true})})
		}
	}
	for id, item := range spellItems {
		if strings.HasPrefix(id, "wand-") || item.staff || item.stores > 0 || wonderItems[id].power != "" || strikeItems[id].power != "" || regalia[id].spells != nil || willfulItems[id].spells != nil || holeItems[id].spells != nil || usefulItems[id].spells != nil || wildItems[id].wild != nil || id == CloakOfTheBatID {
			continue // Their own tests compare them.
		}
		printed, ok := want[id]
		if !ok {
			t.Errorf("%s: no catalogue record compared", id)
			continue
		}
		if item.recharge != printed.recharge || item.place != printed.place || item.open != printed.open || item.uses != printed.uses || item.sure != printed.sure || item.plain != printed.plain || len(item.spells) != len(printed.spells) {
			t.Errorf("%s: %+v, printed %+v", id, item, printed)
			continue
		}
		for i, s := range item.spells {
			p := printed.spells[i]
			s.note, s.choices = "", nil
			if s.id == SpeakWithAnimalsSpell {
				s.dc = p.dc // It has no saving throw.
			}
			if s.id != p.id || s.cost != p.cost || s.most != p.most || s.daily != p.daily || s.dc != p.dc || s.attack != p.attack || s.self != p.self || s.beasts != p.beasts || s.free != p.free || s.seconds != p.seconds || s.check != p.check || s.rest != p.rest {
				t.Errorf("%s: %+v, printed %+v", id, s, p)
			}
			if _, ok := CohortSpellByID(s.id); !ok {
				t.Errorf("%s: Edda does not cast %s", id, s.id)
			}
		}
	}
}

// #2357 I25: the staffs match their catalogue records.
func TestStaffsMatchTheCatalogue(t *testing.T) {
	type cost struct {
		Spell  string `json:"spell"`
		Charge int    `json:"charge_cost"`
	}
	compared := 0
	for _, file := range []string{"items_242", "items_243"} {
		raw, err := os.ReadFile("testdata/" + file + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var batch struct {
			Families []struct {
				ID       string `json:"id"`
				Variants []struct {
					Details map[string]struct {
						Classes    []string `json:"attunement_by_any_of"`
						Max        int      `json:"max_charges"`
						Resistance string   `json:"resistance"`
						Weapon     int      `json:"attack_bonus"`
						Damage     int      `json:"damage_bonus"`
						Spells     []cost   `json:"spells"`
						SpellBonus int      `json:"spell_attack_bonus"`
						Cast       struct {
							Charge int      `json:"charge_cost"`
							Spells []string `json:"spells"`
						} `json:"cast_spell"`
						Cure struct {
							Per int `json:"charges_per_spell_level"`
							Max int `json:"maximum_spell_level"`
						} `json:"cure_wounds"`
						Recharge struct {
							Dice  ItemDice `json:"dice"`
							Bonus int      `json:"bonus"`
						} `json:"recharge"`
						RechargeDice ItemDice `json:"recharge_dice"`
						Last         struct {
							Sides     int    `json:"die_sides"`
							Destroyed int    `json:"destroyed_on"`
							Result    string `json:"result"`
						} `json:"last_charge"`
					} `json:"details"`
				} `json:"variants"`
			} `json:"families"`
		}
		if err := json.Unmarshal(raw, &batch); err != nil {
			t.Fatal(err)
		}
		for _, f := range batch.Families {
			id := strings.TrimPrefix(f.ID, itemIdentityPrefix)
			item, ok := spellItems[id]
			if !ok || !item.staff {
				continue
			}
			compared++
			for _, d := range f.Variants[0].Details {
				want := map[string]itemSpell{}
				for _, s := range d.Spells {
					want[s.Spell] = itemSpell{cost: s.Charge}
				}
				for _, s := range d.Cast.Spells {
					want[s] = itemSpell{cost: d.Cast.Charge}
				}
				if d.Cure.Max > 0 {
					want[CureWoundsSpell] = itemSpell{cost: d.Cure.Per, most: d.Cure.Per * d.Cure.Max}
				}
				for _, s := range item.spells {
					w, printed := want[s.id]
					if _, played := CohortSpellByID(s.id); !printed || !played || s.cost != w.cost || s.most != w.most || s.dc != 0 || s.attack != 0 {
						t.Errorf("%s: %+v, printed %+v", id, s, w)
					}
				}
				die, plus := d.Recharge.Dice.Sides+d.RechargeDice.Sides, d.Recharge.Bonus
				if len(item.spells) != len(want) || item.recharge != (recharge{max: d.Max, die: die, plus: plus}) || !slices.Equal(item.classes, d.Classes) || item.held.damage != d.Resistance || item.weapon != d.Weapon || item.weapon != d.Damage || item.held.spellAttack != d.SpellBonus || d.Last.Sides != lastChargeDie || d.Last.Destroyed != 1 || item.plain != strings.HasPrefix(d.Last.Result, "becomes") {
					t.Errorf("%s: %+v, printed %+v", id, item, d)
				}
			}
		}
	}
	staffs := 0
	for _, item := range spellItems {
		if item.staff {
			staffs++
		}
	}
	if compared != staffs {
		t.Errorf("%d of %d staffs compared", compared, staffs)
	}
}

// #2357 I24, I25: a staff is a Quarterstaff and an Arcane Focus, and gives its
// bonuses only to whoever holds it and is attuned to it.
func TestHeldItemBonuses(t *testing.T) {
	wizard := completeProgressionWizard(t, 5)
	sheet := func(held ...[]byte) *CharacterSheet {
		t.Helper()
		var worn []json.RawMessage
		for i, raw := range held {
			var item map[string]any
			if err := json.Unmarshal(raw, &item); err != nil {
				t.Fatal(err)
			}
			item["id"] = fmt.Sprint("item-", i)
			encoded, err := json.Marshal(item)
			if err != nil {
				t.Fatal(err)
			}
			worn = append(worn, encoded)
		}
		s, err := Project(wizard.stats(map[string]any{WornItemsKey: worn}), wizard.level, wizard.hp, wizard.hp, wizard.xp)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	record := func(id, variant string, attuned bool) []byte {
		return []byte(fmt.Sprintf(`{"srd521_item":%q,"srd521_attuned":%v}`, itemIdentityPrefix+id+"/variant/"+variant, attuned))
	}
	fire := record(StaffOfFireID, "standard", true)
	if s := sheet(fire); len(s.Resistances) != 1 || s.Resistances[0].DamageType != "fire" || s.Resistances[0].Name != "Staff of Fire" {
		t.Errorf("the Staff of Fire resists %+v", s.Resistances)
	}
	if s := sheet(record(StaffOfFireID, "standard", false)); len(s.Resistances) != 0 {
		t.Errorf("without attunement: %+v", s.Resistances)
	}
	bolt, _ := CohortSpellByID(FireBoltSpell)
	attack := func(s *CharacterSheet) int {
		t.Helper()
		r, err := ResolveChoiceSpellAttack(s, bolt, 5, 0, "", 40, IncomingAttack{}, &zeroFaces{10})
		if err != nil {
			t.Fatal(err)
		}
		return r.Total - 10
	}
	own := attack(sheet())
	for n := 1; n <= 3; n++ {
		s := sheet(record(WandOfTheWarMageID, fmt.Sprint("plus-", n), true))
		if attack(s) != own+n || !SpellsPassHalfCover(s) {
			t.Errorf("the +%d wand attacks at %+d, own %+d, past Half Cover %v", n, attack(s), own, SpellsPassHalfCover(s))
		}
	}
	if s := sheet(record(WandOfTheWarMageID, "plus-3", false)); attack(s) != own || SpellsPassHalfCover(s) {
		t.Error("an unattuned wand helps")
	}
	woodlands := record(StaffOfWoodlandsID, "standard", true)
	if s := sheet(woodlands); attack(s) != own+2 || SpellsPassHalfCover(s) {
		t.Errorf("the Staff of the Woodlands attacks at %+d", attack(s))
	}
	if w, ok := HandWeapon(woodlands); !ok || w.ID != "quarterstaff" || WeaponBonus(woodlands) != 2 || WeaponBonus(record(StaffOfWoodlandsID, "standard", false)) != 0 || WeaponBonus(fire) != 0 {
		t.Errorf("in the hand: %+v %v", w, ok)
	}
	if h, ok := ReadHandItem(fire); !ok || h.Focus != FocusArcane {
		t.Errorf("as a focus: %+v %v", h, ok)
	}
	m, ok := ReadMagicItem(record(WandOfTheWarMageID, "plus-2", true))
	if !ok || m.Name != "+2 Wand of the War Mage" || !m.Playable() || !m.NeedsAttunement() || m.Gives() != "+2 to spell attack rolls and your spell attacks ignore Half Cover while you hold it; you must be attuned to it" {
		t.Errorf("%+v: %q", m, m.Gives())
	}
	m, _ = ReadMagicItem(woodlands)
	if want := "it holds 6 charges and regains 1d6 each dawn, and spending the last one risks destroying it; +2 to spell attack rolls while you hold it; it is also a Quarterstaff with +2 to attack and damage rolls; you must be attuned to it"; !strings.HasSuffix(m.Gives(), want) {
		t.Errorf("%q", m.Gives())
	}
}

// #2357 I23: the levels an item offers are the ones its charges pay for.
func TestSpellItemCasting(t *testing.T) {
	fireball, _ := CohortSpellByID(FireballSpell)
	command, _ := CohortSpellByID(CommandSpell)
	fear, _ := CohortSpellByID(FearSpell)
	web, _ := CohortSpellByID(WebSpell)
	for name, tc := range map[string]struct {
		item       ItemFacts
		spell      CohortSpell
		level      int
		cost, want int
		reason     string
	}{
		"at its lowest":              {chargedWand(WandOfFireballsID, 7), fireball, 0, 1, 3, ""},
		"named at its lowest":        {chargedWand(WandOfFireballsID, 7), fireball, 3, 1, 3, ""},
		"two levels higher":          {chargedWand(WandOfFireballsID, 3), fireball, 5, 3, 5, ""},
		"three levels higher":        {chargedWand(WandOfFireballsID, 7), fireball, 6, 0, 0, "The Wand of Fireballs does not cast Fireball at that level."},
		"below its level":            {chargedWand(WandOfFireballsID, 7), fireball, 2, 0, 0, "The Wand of Fireballs does not cast Fireball at that level."},
		"with too few charges":       {chargedWand(WandOfFireballsID, 2), fireball, 5, 0, 0, "The Wand of Fireballs has 2 charges left, and this takes 3."},
		"with none left":             {chargedWand(WandOfFireballsID, 0), fireball, 0, 0, 0, "The Wand of Fireballs has 0 charges left, and this takes 1."},
		"a spell it doesn't have":    {chargedWand(WandOfFireballsID, 7), fear, 0, 0, 0, "The Wand of Fireballs does not cast Fear."},
		"the first of two spells":    {chargedWand(WandOfFearID, 7), command, 0, 1, 1, ""},
		"the second of two spells":   {chargedWand(WandOfFearID, 7), fear, 3, 3, 3, ""},
		"a level it can't raise":     {chargedWand(WandOfFearID, 7), fear, 4, 0, 0, "The Wand of Fear does not cast Fear at that level."},
		"the web":                    {chargedWand(WandOfWebID, 1), web, 0, 1, 2, ""},
		"more charges than it holds": {chargedWand(WandOfWebID, 8), web, 0, 0, 0, "The charges of the Wand of Web are not known."},
	} {
		casting, reason := SpellItemCasting(tc.item, tc.spell, tc.level)
		if reason != tc.reason || (casting == nil) != (tc.reason != "") {
			t.Errorf("%s: %+v %q", name, casting, reason)
			continue
		}
		if casting != nil && (casting.Charges != tc.cost || casting.Level != tc.want || casting.Source != prefix+"magic-items/"+tc.item.ID) {
			t.Errorf("%s: %+v", name, casting)
		}
	}
	for name, tc := range map[string]struct {
		change func(*ItemFacts)
		reason string
	}{
		"someone else's": {func(i *ItemFacts) { i.Owned = false }, "Edda casts no spell from that item."},
		"not attuned":    {func(i *ItemFacts) { i.Attuned = false }, "You must be attuned to the Wand of Web."},
		"in the pack":    {func(i *ItemFacts) { i.Held = false }, "You must hold the Wand of Web."},
		"unknown":        {func(i *ItemFacts) { i.Charges = nil }, "The charges of the Wand of Web are not known."},
		"another item":   {func(i *ItemFacts) { i.ID = MissileWandID }, "Edda casts no spell from that item."},
	} {
		item := chargedWand(WandOfWebID, 7)
		tc.change(&item)
		if casting, reason := SpellItemCasting(item, web, 0); casting != nil || reason != tc.reason {
			t.Errorf("%s: %+v %q", name, casting, reason)
		}
		if spells := SpellItemSpells(item); spells != nil {
			t.Errorf("%s: offers %+v", name, spells)
		}
	}
}

// #2357 I23: the sheet lists what the charges left can cast.
func TestSpellItemSpells(t *testing.T) {
	list := func(item ItemFacts) string {
		var out []string
		for _, s := range SpellItemSpells(item) {
			levels := make([]string, len(s.SlotLevels))
			for i, l := range s.SlotLevels {
				levels[i] = string(rune('0' + l))
			}
			out = append(out, s.ID+":"+strings.Join(levels, ","))
		}
		return strings.Join(out, " ")
	}
	for _, tc := range []struct {
		item ItemFacts
		want string
	}{
		{chargedWand(WandOfFireballsID, 7), "fireball:3,4,5"},
		{chargedWand(WandOfFireballsID, 2), "fireball:3,4"},
		{chargedWand(WandOfFireballsID, 0), ""},
		{chargedWand(WandOfBindingID, 7), "hold-monster:5 hold-person:2"},
		{chargedWand(WandOfBindingID, 4), "hold-person:2"},
		{chargedWand(WandOfFearID, 2), "command:1"},
		{chargedWand(WandOfParalysisID, 1), "wand-of-paralysis:"},
		{chargedWand(WandOfPolymorphID, 3), "polymorph:4"},
	} {
		if got := list(tc.item); got != tc.want {
			t.Errorf("%s with %d: %q, want %q", tc.item.ID, *tc.item.Charges, got, tc.want)
		}
	}
	var choices []string
	for _, c := range SpellItemSpells(chargedWand(WandOfFearID, 7))[0].Choices {
		choices = append(choices, c.ID)
	}
	slices.Sort(choices)
	want := []string{CommandFlee, CommandGrovel}
	slices.Sort(want)
	if !slices.Equal(choices, want) {
		t.Errorf("the Wand of Fear commands %v", choices)
	}
	if !SpellItemSpells(chargedWand(WandOfParalysisID, 1))[0].GrantedAction {
		t.Error("the ray is listed as a spell")
	}
}

// #2357 I23: an item's spell needs no component, and only its own options.
func TestChargedSupplied(t *testing.T) {
	fear, _ := CohortSpellByID(FearSpell)
	casting, _ := SpellItemCasting(chargedWand(WandOfFearID, 7), fear, 0)
	spell := casting.Supplied(fear)
	area, ok := spell.Area()
	if !spell.NoVerbal || spell.Somatic || spell.MaterialText != "" || spell.Costly || !ok || area.SizeFeet != 60 {
		t.Errorf("%+v %+v", spell, area)
	}
	if own, _ := fear.Area(); own.SizeFeet != 30 {
		t.Errorf("the caster's own Fear reaches %d feet", own.SizeFeet)
	}
	command, _ := CohortSpellByID(CommandSpell)
	casting, _ = SpellItemCasting(chargedWand(WandOfFearID, 7), command, 0)
	if reason := casting.accessReason(command, CommandFlee, 1); reason != "" {
		t.Error(reason)
	}
	for _, c := range command.Choices() {
		if c.ID != CommandFlee && c.ID != CommandGrovel && casting.accessReason(command, c.ID, 1) == "" {
			t.Errorf("the Wand of Fear commands %s", c.ID)
		}
	}
	// A scroll still needs its Verbal and Somatic components.
	if spell := (&ItemCasting{Scroll: true, Label: SpellScrollItem, Spell: FearSpell, Level: 3}).Supplied(fear); spell.NoVerbal || !spell.Somatic {
		t.Errorf("%+v", spell)
	}
}

// #2357 I23: charges are spent with the last charge's d20, and Use Magic
// Device can keep them.
func TestUseSpellItem(t *testing.T) {
	fireball, _ := CohortSpellByID(FireballSpell)
	plain, thief := rogueBuild(t, 13).sheet(), thiefBuild(t, 13).sheet()
	for name, tc := range map[string]struct {
		sheet       *CharacterSheet
		charges     int
		level       int
		dice        zeroFaces
		after, roll int
		destroyed   bool
		line        string
	}{
		"some of them":       {plain, 7, 5, nil, 4, 0, false, " The Wand of Fireballs spends 3 charges and has 4 left."},
		"the last, kept":     {plain, 1, 3, zeroFaces{2}, 0, 2, false, " The Wand of Fireballs spends 1 charge and has 0 left. It spent its last charge: 1d20 shows 2, so it survives."},
		"the last, lost":     {plain, 3, 5, zeroFaces{1}, 0, 1, true, " The Wand of Fireballs spends 3 charges and has 0 left. It spent its last charge: 1d20 shows 1, and the Wand of Fireballs crumbles into ashes."},
		"a Thief keeps them": {thief, 1, 3, zeroFaces{6}, 1, 0, false, " Use Magic Device: a 6 on the d6 spends no charge from the Wand of Fireballs; it has 1 left."},
		"a Thief spends":     {thief, 2, 3, zeroFaces{5}, 1, 0, false, " The Wand of Fireballs spends 1 charge and has 1 left."},
	} {
		item := chargedWand(WandOfFireballsID, tc.charges)
		casting, reason := SpellItemCasting(item, fireball, tc.level)
		if casting == nil {
			t.Fatalf("%s: %s", name, reason)
		}
		use, err := UseSpellItem(tc.sheet, item, casting, &tc.dice)
		if err != nil || use.Before != tc.charges || use.After != tc.after || use.LastRoll != tc.roll || use.Destroyed() != tc.destroyed || use.Line() != tc.line || len(tc.dice) != 0 {
			t.Errorf("%s: %v %+v %q", name, err, use, use.Line())
		}
		if *item.Charges != tc.charges {
			t.Errorf("%s: changed the caller's item", name)
		}
	}
	casting, _ := SpellItemCasting(chargedWand(WandOfFireballsID, 7), fireball, 5)
	for name, item := range map[string]ItemFacts{"too few charges": chargedWand(WandOfFireballsID, 2), "another item": ownedItem("tinderbox")} {
		if use, err := UseSpellItem(plain, item, casting, &zeroFaces{}); err == nil {
			t.Errorf("%s: %+v", name, use)
		}
	}
}

// #2357 I23: every dawn the item hasn't had gives its charges, once, and its
// daily spells back.
func TestRechargeItems(t *testing.T) {
	dawn := func(id string) WandRechargeEvent { return WandRechargeEvent{ID: id, Kind: RechargeDawn} }
	for id, want := range map[string]struct {
		dice  zeroFaces
		after [3]int
	}{
		WandOfFearID:          {zeroFaces{3, 6}, [3]int{5, 7, 7}},
		MissileWandID:         {zeroFaces{3, 6}, [3]int{5, 7, 7}},
		MedallionOfThoughtsID: {zeroFaces{1, 4}, [3]int{2, 5, 5}},
		RingOfAnimalsID:       {zeroFaces{1, 3}, [3]int{2, 3, 3}},
		HelmOfTeleportationID: {zeroFaces{2}, [3]int{3, 3, 3}},
		EyesOfCharmingID:      {nil, [3]int{3, 3, 3}},
		RodOfResurrectionID:   {nil, [3]int{2, 3, 4}},
	} {
		item := chargedWand(id, 1)
		got, err := Recharge(&item, []WandRechargeEvent{dawn("d1"), dawn("d2"), dawn("d3"), dawn("d1")}, &want.dice)
		if err != nil || len(got) != 3 || got[0].Before != 1 || got[0].After != want.after[0] || got[1].After != want.after[1] || got[2].After != want.after[2] || *item.Charges != want.after[2] || len(want.dice) != 0 {
			t.Errorf("%s: %v %+v", id, err, got)
			continue
		}
		if again, err := Recharge(&item, []WandRechargeEvent{dawn("d2")}, &zeroFaces{}); err != nil || len(again) != 0 {
			t.Errorf("%s again: %v %+v", id, err, again)
		}
		if want := MissileWandSource; id == MissileWandID && got[0].SourceIDs[0] != want {
			t.Errorf("source %v", got[0].SourceIDs)
		}
	}
	helm := ownedItem(HelmOfTelepathyID)
	helm.Spent = []string{SuggestionSpell}
	if got, err := Recharge(&helm, []WandRechargeEvent{dawn("d1")}, &zeroFaces{}); err != nil || len(got) != 1 || !slices.Equal(got[0].Spells, []string{SuggestionSpell}) || len(helm.Spent) != 0 {
		t.Errorf("a daily spell: %v %+v %+v", err, got, helm)
	}
	chime := chargedWand(ChimeOfOpeningID, 2)
	for name, item := range map[string]ItemFacts{"nothing spent": helm, "a chime": chime, "a tinderbox": ownedItem("tinderbox")} {
		if got, err := Recharge(&item, []WandRechargeEvent{dawn("d2")}, &zeroFaces{}); err != nil || got != nil {
			t.Errorf("%s: %v %+v", name, err, got)
		}
	}
	if ids := ClockItems(); slices.Contains(ids, ChimeOfOpeningID) || slices.Contains(ids, CrystalBallID) || !slices.Contains(ids, CircletOfBlastingID) || !slices.Contains(ids, MissileWandID) {
		t.Errorf("a dawn changes %v", ids)
	}
}

// An item casts once until the next dawn, at will or from its uses, and only
// where it must be.
func TestSpellItemUses(t *testing.T) {
	find := func(id string) CohortSpell { s, _ := CohortSpellByID(id); return s }
	worn := func(id string, change ...func(*ItemFacts)) ItemFacts {
		item := ownedItem(id)
		item.Worn = true
		for _, c := range change {
			c(&item)
		}
		return item
	}
	attuned := func(i *ItemFacts) { i.Attuned = true }
	with := func(n int) func(*ItemFacts) { return func(i *ItemFacts) { i.Charges = intp(n) } }
	spent := func(ids ...string) func(*ItemFacts) { return func(i *ItemFacts) { i.Spent = ids } }
	for name, tc := range map[string]struct {
		item   ItemFacts
		spell  string
		level  int
		reason string
	}{
		"a circlet":                        {worn(CircletOfBlastingID), ScorchingRaySpell, 0, ""},
		"a circlet used today":             {worn(CircletOfBlastingID, spent(ScorchingRaySpell)), ScorchingRaySpell, 0, "The Circlet of Blasting can't cast Scorching Ray again until the next dawn."},
		"a circlet higher":                 {worn(CircletOfBlastingID), ScorchingRaySpell, 3, "The Circlet of Blasting does not cast Scorching Ray at that level."},
		"a circlet in the pack":            {ownedItem(CircletOfBlastingID), ScorchingRaySpell, 0, "You must wear the Circlet of Blasting."},
		"a helm's other spell":             {worn(HelmOfTelepathyID, attuned, spent(SuggestionSpell)), DetectThoughtsSpell, 0, ""},
		"a helm without attunement":        {worn(HelmOfTelepathyID), DetectThoughtsSpell, 0, "You must be attuned to the Helm of Telepathy."},
		"a helm with a charge":             {worn(HelmOfTeleportationID, attuned, with(1)), TeleportSpell, 0, ""},
		"a helm with no charge":            {worn(HelmOfTeleportationID, attuned, with(0)), TeleportSpell, 0, "The Helm of Teleportation has 0 charges left, and this takes 1."},
		"boots without attunement":         {worn(BootsOfLevitationID), LevitateSpell, 0, "You must be attuned to the Boots of Levitation."},
		"boots at will":                    {worn(BootsOfLevitationID, attuned), LevitateSpell, 0, ""},
		"a ring at will":                   {worn(RingOfTelekinesisID, attuned), TelekinesisSpell, 0, ""},
		"lenses for three charges":         {worn(EyesOfCharmingID, attuned, with(3)), CharmPersonSpell, 3, ""},
		"a ring nobody knows the state of": {worn(RingOfAnimalsID, with(0)), FearSpell, 0, "The Ring of Animal Influence has too few charges left for this."},
		"a chime in the pack":              {func() ItemFacts { c := ownedItem(ChimeOfOpeningID); c.Charges = intp(1); return c }(), KnockSpell, 0, ""},
		"a chime that cracked":             {func() ItemFacts { c := ownedItem(ChimeOfOpeningID); c.Charges = intp(0); return c }(), KnockSpell, 0, "The Chime of Opening has too few uses left for this."},
	} {
		casting, reason := SpellItemCasting(tc.item, find(tc.spell), tc.level)
		if reason != tc.reason || (casting == nil) != (reason != "") {
			t.Errorf("%s: %+v %q", name, casting, reason)
		}
		if listed := slices.ContainsFunc(SpellItemSpells(tc.item), func(s Spell) bool { return s.ID == tc.spell }); listed != (reason == "" || tc.level > 0 && reason != "") {
			t.Errorf("%s: listed %v", name, listed)
		}
	}
	fighter := resourceBuild(t, "fighter", 5, 10).sheet()
	for name, tc := range map[string]struct {
		item       ItemFacts
		spell      string
		note, line string
		spent      []string
	}{
		"a circlet": {worn(CircletOfBlastingID), ScorchingRaySpell, "Cast Scorching Ray from the Circlet of Blasting at level 2. It takes no spell slot and no component; +5 to hit. It can't cast it again until the next dawn.", "", []string{ScorchingRaySpell}},
		"a helm":    {worn(HelmOfLanguagesID), ComprehendLanguagesSpell, "Cast Comprehend Languages from the Helm of Comprehending Languages at level 1. It takes no spell slot and no component.", "", nil},
		"a ring":    {worn(RingOfAnimalsID, with(2)), FearSpell, "Cast Fear from the Ring of Animal Influence at level 3. It takes 1 charge, no spell slot and no component; save DC 13. It affects only Beasts.", " The Ring of Animal Influence spends 1 charge.", nil},
		"a chime":   {worn(ChimeOfOpeningID, with(1)), KnockSpell, "Cast Knock from the Chime of Opening at level 2. It takes 1 use, no spell slot and no component. The chime's clear tone, audible out to 300 feet, replaces the spell's knock.", " The Chime of Opening spends 1 use. That was the last: the Chime of Opening cracks and is useless.", nil},
	} {
		casting, reason := SpellItemCasting(tc.item, find(tc.spell), 0)
		if reason != "" {
			t.Errorf("%s: %s", name, reason)
			continue
		}
		if note := casting.CastNote(tc.item, find(tc.spell)); note != tc.note {
			t.Errorf("%s: %q", name, note)
		}
		use, err := UseSpellItem(fighter, tc.item, casting, &zeroFaces{})
		if err != nil || use.Line() != tc.line || !slices.Equal(use.Spent, tc.spent) || use.Destroyed() {
			t.Errorf("%s: %v %+v %q", name, err, use, use.Line())
		}
	}
}

// #2357 I23: "Requires Attunement by a Spellcaster" is anyone who can cast a
// spell of their own.
func TestChargedItemAttunement(t *testing.T) {
	fighter, caster := resourceBuild(t, "fighter", 5, 10).sheet(), completeProgressionWizard(t, 5).sheet()
	if caster.Spellcasting == nil || len(caster.Spellcasting.Spells) == 0 {
		t.Fatalf("no spells: %+v", caster.Spellcasting)
	}
	for id, item := range spellItems {
		req := AttuneRequest{ItemFacts: ownedItem(id), FocusedShortRest: true}
		if reason := AttuneReason(caster, nil, req); (reason != "") != (item.open || len(item.classes) > 0 && !slices.Contains(item.classes, "wizard")) {
			t.Errorf("a Wizard and the %s: %s", id, reason)
		}
		reason, want := AttuneReason(fighter, nil, req), ""
		switch {
		case item.open:
			want = "The " + itemLabel(id) + " needs no attunement."
		case item.caster:
			want = "Only a spellcaster can attune to the " + itemLabel(id) + "."
		case id == StaffOfHealingID:
			want = "Only a Bard, Cleric or Druid can attune to the Staff of Healing."
		case id == StaffOfWoodlandsID:
			want = "Only a Druid can attune to the Staff of the Woodlands."
		case len(item.classes) > 0:
			want = reason
			if !strings.HasPrefix(reason, "Only a ") {
				t.Errorf("a Fighter attunes to the %s", id)
			}
		}
		if reason != want {
			t.Errorf("a Fighter and the %s: %q", id, reason)
		}
	}
	// A live spell an item cast doesn't make its user a spellcaster.
	fighter.Spellcasting = &Spellcasting{Spells: []Spell{{ID: WebSpell, GrantedAction: true}}}
	if CanAttuneTo(fighter, WandOfWebID) == "" {
		t.Error("a follow-up of an item's spell counts as a spell of one's own")
	}
}

// #2357 I23: only whoever is attuned knows the charges; Identify tells anyone.
func TestKnownCharges(t *testing.T) {
	record := func(attuned bool, extra map[string]any) []byte {
		if extra == nil {
			extra = map[string]any{}
		}
		if attuned {
			extra["srd521_attuned"] = true
		}
		return magicProperties(t, WandOfFearID, "", "", extra)
	}
	if charges, most := KnownCharges(record(true, map[string]any{"srd521_charges": 4})); charges == nil || *charges != 4 || most != 7 {
		t.Errorf("attuned: %v of %d", charges, most)
	}
	// A wand nobody has used is full.
	if charges, most := KnownCharges(record(true, nil)); charges == nil || *charges != 7 || most != 7 {
		t.Errorf("new: %v of %d", charges, most)
	}
	if charges, most := KnownCharges(record(false, map[string]any{"srd521_charges": 4})); charges != nil || most != 0 {
		t.Errorf("not attuned: %v of %d", charges, most)
	}
	got, ok := IdentifyMagicItem(record(false, map[string]any{"srd521_charges": 4}))
	if !ok || got.Charges == nil || *got.Charges != 4 || got.AttunementRequired == nil || !*got.AttunementRequired {
		t.Errorf("identified: %+v", got)
	}
	if len(got.Properties) != 1 || got.Properties[0] != "While you hold it, casts Command (Flee or Grovel only) for 1 charge or Fear in a 60-foot Cone for 3 charges (save DC 15), with no spell slot or component; it holds 7 charges and regains 1d6 + 1 each dawn, and spending the last one risks destroying it; you must be attuned to it." {
		t.Errorf("identified: %q", got.Properties)
	}
}

// #2357 I23: the Wand of Paralysis's ray is a power, not a spell.
func TestItemPower(t *testing.T) {
	if !IsItemPower(WandOfParalysisID) || IsItemPower(WebSpell) || SourceID(WandOfParalysisID) != prefix+"magic-items/"+WandOfParalysisID || !MagicalSource(SourceID(WandOfParalysisID)) {
		t.Errorf("source %q", SourceID(WandOfParalysisID))
	}
	if AfflictionCondition(WandOfParalysisID, "") != ConditionParalyzed || AfflictionLine(WandOfParalysisID, "") == "" {
		t.Error("the ray paralyzes nobody")
	}
	ray, _ := CohortSpellByID(WandOfParalysisID)
	casting, reason := SpellItemCasting(chargedWand(WandOfParalysisID, 1), ray, 0)
	if reason != "" || casting.SaveDC != 15 {
		t.Fatalf("%+v %q", casting, reason)
	}
	want := "Use the Wand of Paralysis: Paralyzing Ray, which casts no spell. It takes 1 charge of the 1 left, no spell slot and no component; save DC 15. That is the last of them: 1d20 is rolled, and on a 1 the Wand of Paralysis crumbles into ashes."
	if got := casting.CastNote(chargedWand(WandOfParalysisID, 1), ray); got != want {
		t.Errorf("%q", got)
	}
}

// #2051: an item that states no save DC uses its user's own, with the best of
// their spellcasting abilities, or +0 without one.
func TestItemCastingUsesOwnValues(t *testing.T) {
	disguise, _ := CohortSpellByID(DisguiseSelfSpell)
	hat := ownedItem(HatOfDisguiseID)
	hat.Worn, hat.Attuned = true, true
	bind := func(b *Build, sheet *CharacterSheet) (*ItemCasting, *CharacterSheet) {
		casting, reason := SpellItemCasting(hat, disguise, 0)
		if reason != "" {
			t.Fatal(reason)
		}
		BindItemCasting(b, sheet, DisguiseSelfSpell, casting)
		return casting, sheet
	}
	fighter := resourceBuild(t, "fighter", 5, 16)
	b := readBuild(fighter.stats(nil))
	casting, sheet := bind(b, fighter.sheet())
	if casting.SaveDC != 11 || casting.Attack != 3 || sheet.Spellcasting.Ability != "" || b.Casting == nil || SpellSaveDC(sheet) != 11 || SpellAttackModifier(sheet).Value != 3 {
		t.Errorf("a Fighter: %+v %+v", casting, sheet.Spellcasting)
	}
	// A wand's own save DC stays.
	fireball, _ := CohortSpellByID(FireballSpell)
	wand, _ := SpellItemCasting(chargedWand(WandOfFireballsID, 7), fireball, 0)
	if BindItemCasting(b, sheet, FireballSpell, wand); wand.SaveDC != 15 {
		t.Errorf("the wand's save DC is %d", wand.SaveDC)
	}
	// Magic Initiate's Charisma beats a Wizard's Intelligence.
	wizard := completeProgressionWizard(t, 5)
	b = readBuild(wizard.stats(nil))
	own := wizard.sheet()
	b.Features.Feats = append(b.Features.Feats, SelectedFeat{Grant: "level-4", Feat: magicInitiateFeat, Spells: &MagicInitiateChoice{List: "cleric", Ability: "charisma", Cantrips: []string{"guidance", "light"}, Spell: "cure-wounds"}})
	own.Abilities["charisma"] = Ability{Score: 30, Modifier: Value{Value: 10}}
	casting, own = bind(b, own)
	if own.Spellcasting.Ability != "charisma" || casting.SaveDC != 8+own.Proficiency.Value+10 {
		t.Errorf("the best ability: %+v %+v", casting, own.Spellcasting)
	}
}
