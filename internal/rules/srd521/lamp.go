package srd521

import "fmt"

// SRD 5.2.1 pp.98–100: one Oil flask fuels a Lamp for six cumulative
// hours. The Dim radius is thirty additional feet.
const LampFuelSeconds = 6 * 3600
const LampBrightFeet = 15
const LampDimFeet = 30
const LampFuelKey = "srd521_lamp_fuel"

type LampFuel struct {
	Remaining   int  `json:"remaining_seconds"`
	LitAt       *int `json:"lit_at"`
	HoodLowered bool `json:"hood_lowered,omitempty"`
}

func (f LampFuel) At(now int) (remaining int, burning bool, err error) {
	if now < 0 || f.Remaining < 0 || f.Remaining > LampFuelSeconds || f.LitAt != nil && (*f.LitAt < 0 || *f.LitAt > now || f.Remaining == 0) {
		return 0, false, fmt.Errorf("invalid saved lamp fuel")
	}
	if f.LitAt == nil {
		return f.Remaining, false, nil
	}
	remaining = max(0, f.Remaining-(now-*f.LitAt))
	return remaining, remaining > 0, nil
}

// ChangeLampFuel never assumes a flask or inline ignition. The caller binds
// a real flask if one is needed and checks the Tinderbox/action budget.
func ChangeLampFuel(f LampFuel, now int, ignite, newFlask bool) (LampFuel, error) {
	remaining, burning, err := f.At(now)
	if err != nil {
		return f, err
	}
	if ignite {
		if burning {
			return f, fmt.Errorf("The lamp is already burning.")
		}
		if remaining == 0 && !newFlask {
			return f, fmt.Errorf("The lamp needs one flask of Oil.")
		}
		if remaining > 0 && newFlask {
			return f, fmt.Errorf("The lamp already has unused fuel.")
		}
		if newFlask {
			remaining = LampFuelSeconds
		}
		return LampFuel{Remaining: remaining, LitAt: &now, HoodLowered: f.HoodLowered}, nil
	}
	if !burning {
		return f, fmt.Errorf("The lamp is not burning.")
	}
	return LampFuel{Remaining: remaining, HoodLowered: f.HoodLowered}, nil
}

type LampReceipt struct {
	Before       LampFuel `json:"before"`
	After        LampFuel `json:"after"`
	OilFlaskUsed bool     `json:"oil_flask_used"`
}
