package game

import (
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// repair prepares one paid repair of a berthed vessel the actor or the party
// owns. EntryID names the vessel and Quantity the whole Hit Points. The price,
// the time and the restored Hit Points commit together or not at all.
func (e *economyPreparation) repair(ctx context.Context) error {
	e.preview.SourceIDs = []string{srd521.ShipRepairSourceID, srd521.CoinSourceID}
	all, err := ReadTransports(ctx, e.database, e.campaign.ID, e.lock)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(all, func(t Transport) bool {
		return t.ID.String() == e.intent.EntryID && t.Kind == srd521.TransportVessel && (t.CharacterID == nil || t.OwnedBy(e.pc.ID))
	})
	if i < 0 {
		return e.refuse("Choose a vessel you or your party own.")
	}
	vessel := all[i]
	row, ok := srd521.VesselRowNamed(vessel.RowID)
	hp := vessel.State.HitPoints
	if !ok || hp == nil || *hp < 0 || *hp > row.HitPoints {
		return e.refuse("The vessel has no valid saved Hit Points.")
	}
	e.say("%s: %d of %d Hit Points.", vessel.Title(), *hp, row.HitPoints)
	berth := vessel.State.Berth
	switch {
	case berth == nil:
		return e.refuse("Repairs need a berthed vessel, and the GM has not said where this one is.")
	case !berth.Berthed:
		return e.refuse("The vessel is at sea. Repairs can be made only while it is berthed.")
	}
	price, seconds, err := srd521.ShipRepairCost(e.intent.Quantity, row.HitPoints-*hp, berth.Abundant)
	if err != nil {
		return e.refuse("Cannot repair: " + err.Error() + ".")
	}
	rate := "At the ordinary rate"
	if berth.Abundant {
		rate = "With abundant supplies and skilled labor"
	}
	e.say("%s, repairing %d Hit Points takes %s and costs %s.", rate, e.intent.Quantity, srd521.FormatDays(seconds), srd521.FormatCoinValue(price))
	if ok, err := e.pay(ctx, price); err != nil || !ok {
		return err
	}
	now, err := ReadSpellClock(ctx, e.database, e.campaign.ID)
	if err != nil {
		return err
	}
	restored := *hp + e.intent.Quantity
	after := vessel.State
	after.HitPoints = &restored
	e.plan.Repair = &RepairPlan{Vessel: vessel, After: after}
	e.plan.Receipt.Repair = &srd521.VesselRepair{Row: row.Name, Repaired: e.intent.Quantity, Before: *hp, After: restored, Maximum: row.HitPoints, Abundant: berth.Abundant, PriceCP: price, Seconds: seconds, TimeFrom: now, TimeAfter: now + seconds}
	e.plan.Receipt.Reason = "A berthed vessel was repaired and paid for."
	e.plan.Receipt.SourceIDs = []string{srd521.ShipRepairSourceID, vessel.RowID}
	e.plan.Narrative = fmt.Sprintf("%s paid %s to repair %d Hit Points of a %s over %s; Hit Points %d to %d.", e.pc.Name, srd521.FormatCoinValue(price), e.intent.Quantity, row.Name, srd521.FormatDays(seconds), *hp, restored)
	return nil
}
