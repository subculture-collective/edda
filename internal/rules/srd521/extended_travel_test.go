package srd521

import "testing"

func TestTravelExtendedBoundaryLedger(t *testing.T) {
	ledger := &TravelDay{Day: 1, Seconds: 7*3600 + 1800}
	now := 10 * 3600
	next, checks, err := AdvanceTravel(ledger, now, 1800)
	if err != nil || len(checks) != 0 || next.Seconds != 8*3600 || ledger.Seconds != 7*3600+1800 {
		t.Fatal("eighth hour/preview", next, checks, err)
	}
	next, checks, err = AdvanceTravel(next, now+1800, 1800)
	if err != nil || len(checks) != 0 || next.Seconds != 8*3600+1800 {
		t.Fatal("partial ninth hour", next, checks, err)
	}
	next, checks, err = AdvanceTravel(next, now+3600, 1800)
	if err != nil || len(checks) != 1 || checks[0].Hour != 9 || checks[0].DC != 11 || checks[0].At != now+5400 {
		t.Fatal("ninth hour", next, checks, err)
	}
	if next.Validate() == nil {
		t.Fatal("elapsed extra hour without saved authority")
	}
	b := checks[0]
	dc := b.DC
	save := ExtendedTravelSave{TravelBoundary: b, Check: CheckReceipt{RulesVersion: "srd-5.2.1", Kind: SavingThrow, Ability: "constitution", DC: &dc, Outcome: "success", Total: 11}}
	if err := next.AttachTravelSave(save); err != nil || next.Validate() != nil {
		t.Fatal("saved receipt", err)
	}
	if err := next.AttachTravelSave(save); err == nil {
		t.Fatal("duplicated boundary receipt")
	}
	// Complete hour ten exactly at midnight. Its save belongs to day one;
	// the remaining half-hour belongs to the next day.
	next.Seconds = 9*3600 + 1800
	next, checks, err = AdvanceTravel(next, TravelCalendarSeconds-1800, 3600)
	if err != nil || len(checks) != 1 || checks[0].Day != 1 || checks[0].Hour != 10 || checks[0].At != TravelCalendarSeconds || checks[0].DC != 12 || next.Day != 2 || next.Seconds != 1800 {
		t.Fatal("midnight split", next, checks, err)
	}
	b = checks[0]
	dc10 := b.DC
	save = ExtendedTravelSave{TravelBoundary: b, Check: CheckReceipt{RulesVersion: "srd-5.2.1", Kind: SavingThrow, Ability: "constitution", DC: &dc10, Outcome: "success", Total: 12}}
	if err := next.AttachTravelSave(save); err != nil || next.Validate() != nil || len(next.Previous) != 1 || len(next.Previous[0].Saves) != 2 {
		t.Fatal("archived own receipts", next, err)
	}
}
