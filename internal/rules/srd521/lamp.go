package srd521

import "fmt"

// SRD 5.2.1 pp.98–100: one Oil flask fuels a Lamp for six cumulative
// hours. The Dim radius is thirty additional feet.
const LampFuelSeconds = 6 * 3600
const LampBrightFeet = 15
const LampDimFeet = 30
const LampFuelKey = "srd521_lamp_fuel"

// FlameSeconds is how long a Candle or a Torch burns.
const FlameSeconds = 3600

// The Lanterns' slugs in the equipment catalogue.
const (
	HoodedLantern   = "lantern-hooded"
	BullseyeLantern = "lantern-bullseye"
)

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
			return f, fmt.Errorf("It is already burning.")
		}
		if remaining == 0 && !newFlask {
			return f, fmt.Errorf("It needs one flask of Oil.")
		}
		if remaining > 0 && newFlask {
			return f, fmt.Errorf("It already has unused fuel.")
		}
		if newFlask {
			remaining = LampFuelSeconds
		}
		return LampFuel{Remaining: remaining, LitAt: &now, HoodLowered: f.HoodLowered}, nil
	}
	if !burning {
		return f, fmt.Errorf("It isn't burning.")
	}
	return LampFuel{Remaining: remaining, HoodLowered: f.HoodLowered}, nil
}

// ChangeFlame lights a Candle or a Torch, or puts it out with the time it has
// left. One that has burnt out can't be lit again.
func ChangeFlame(f LampFuel, now int, ignite bool) (LampFuel, error) {
	remaining, burning, err := f.At(now)
	switch {
	case err != nil:
		return f, err
	case f == (LampFuel{}):
		remaining = FlameSeconds
	case f.Remaining > FlameSeconds || f.HoodLowered:
		return f, fmt.Errorf("invalid saved lamp fuel")
	case remaining == 0:
		return f, fmt.Errorf("It has burnt out.")
	}
	switch {
	case ignite && burning:
		return f, fmt.Errorf("It is already burning.")
	case ignite:
		return LampFuel{Remaining: remaining, LitAt: &now}, nil
	case !burning:
		return f, fmt.Errorf("It isn't burning.")
	}
	return LampFuel{Remaining: remaining}, nil
}

type LampReceipt struct {
	Before       LampFuel `json:"before"`
	After        LampFuel `json:"after"`
	OilFlaskUsed bool     `json:"oil_flask_used"`
}
