package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Clockwork devices (SRD 5.2.1 PDF p. 85): a Rock Gnome spends 10 minutes
// casting Prestidigitation to make a Tiny device (AC 5, 1 HP) that produces one
// effect of that spell when a creature touches it with a Bonus Action.

const (
	// ClockworkSeconds is the time it takes to make a device.
	ClockworkSeconds  = 10 * 60
	clockworkLifetime = 8 * 3600
	clockworkMaximum  = 3

	// ClockworkSource is the Gnome species record, which holds the trait.
	ClockworkSource = speciesSource + "gnome"

	clockworkMake      = "clockwork/make/"
	clockworkUse       = "clockwork/use/"
	clockworkDismantle = "clockwork/dismantle/"
)

// ClockworkDevice is one device a Rock Gnome made. Effect is the
// Prestidigitation option chosen when it was made.
type ClockworkDevice struct {
	ID     string `json:"id"`
	Effect string `json:"effect"`
	MadeAt int    `json:"made_at"`
}

func (r SpeciesRecord) validateDevices() error {
	if len(r.Devices) == 0 {
		return nil
	}
	if r.Lineage != "rock-gnome" || len(r.Devices) > clockworkMaximum {
		return fmt.Errorf("a Rock Gnome has at most three clockwork devices")
	}
	seen := map[string]bool{}
	for _, d := range r.Devices {
		if d.ID == "" || seen[d.ID] || clockworkOption(d.Effect) == nil || d.MadeAt < 0 {
			return fmt.Errorf("invalid saved clockwork device")
		}
		seen[d.ID] = true
	}
	return nil
}

func clockworkOption(effect string) *prestidigitationOption {
	i := slices.IndexFunc(prestidigitationOptions, func(o prestidigitationOption) bool { return o.id == effect })
	if i < 0 {
		return nil
	}
	return &prestidigitationOptions[i]
}

// Label names the device by its effect, with the time left at second now.
func (d ClockworkDevice) Label(now int) string {
	return fmt.Sprintf("%s (%s left)", clockworkOption(d.Effect).label, timeLeft(d.MadeAt+clockworkLifetime-now))
}

// Outcome is what the device does when it is touched.
func (d ClockworkDevice) Outcome() string { return clockworkOption(d.Effect).outcome }

// LiveDevices are the devices still running at campaign second now.
func (r SpeciesRecord) LiveDevices(now int) []ClockworkDevice {
	return slices.DeleteFunc(slices.Clone(r.Devices), func(d ClockworkDevice) bool { return now >= d.MadeAt+clockworkLifetime })
}

// Device is the live device with this ID, or nil.
func (r SpeciesRecord) Device(id string, now int) *ClockworkDevice {
	for _, d := range r.LiveDevices(now) {
		if d.ID == id {
			return &d
		}
	}
	return nil
}

// ParseClockworkEntry reads a clockwork entry of a SpeciesAction: what it does
// ("make", "use" or "dismantle") and the effect or device it names.
func ParseClockworkEntry(entry string) (verb, name string) {
	for prefix, verb := range map[string]string{clockworkMake: "make", clockworkUse: "use", clockworkDismantle: "dismantle"} {
		if name, ok := strings.CutPrefix(entry, prefix); ok {
			return verb, name
		}
	}
	return "", ""
}

// ClockworkMakeReason is why the character can't make a device with this
// effect at second now, or "".
func ClockworkMakeReason(sheet *CharacterSheet, r SpeciesRecord, effect string, now int) string {
	switch {
	case !HasSpeciesTrait(sheet, TraitClockworkDevice):
		return "Only a Rock Gnome makes clockwork devices."
	case clockworkOption(effect) == nil:
		return "Choose one Prestidigitation effect for the device."
	case len(r.LiveDevices(now)) >= clockworkMaximum:
		return "You already have three clockwork devices. Dismantle one, or wait until one stops working."
	}
	return ""
}

// MakeClockworkDevice adds a device finished at second now. Devices that have
// stopped working are forgotten.
func MakeClockworkDevice(b *Build, sheet *CharacterSheet, id, effect string, now int) (ClockworkDevice, error) {
	d := ClockworkDevice{ID: id, Effect: effect, MadeAt: now}
	if b == nil || b.Species == nil || ClockworkMakeReason(sheet, *b.Species, effect, now) != "" {
		return d, fmt.Errorf("this character can't make that clockwork device")
	}
	next := *b.Species
	next.Devices = append(next.LiveDevices(now), d)
	if err := next.validateDevices(); err != nil {
		return d, err
	}
	b.Species = &next
	return d, nil
}

// DismantleClockworkDevice removes the character's own live device.
func DismantleClockworkDevice(b *Build, id string, now int) (ClockworkDevice, error) {
	if b == nil || b.Species == nil || b.Species.Device(id, now) == nil {
		return ClockworkDevice{}, fmt.Errorf("this character has no such clockwork device")
	}
	d, next := *b.Species.Device(id, now), *b.Species
	next.Devices = slices.DeleteFunc(next.LiveDevices(now), func(d ClockworkDevice) bool { return d.ID == id })
	b.Species = &next
	return d, nil
}

// OwnSpeciesActions are the species actions the character has at second now:
// Stonecunning, making a device and dismantling its own.
func OwnSpeciesActions(sheet *CharacterSheet, r SpeciesRecord, now int) []CreationChoice {
	var out []CreationChoice
	add := func(entry, label string) {
		out = append(out, CreationChoice{Kind: SpeciesAction, EntryID: entry, Label: label})
	}
	if HasSpeciesTrait(sheet, TraitStonecunning) {
		add(StonecunningEntry, fmt.Sprintf("Stonecunning: Tremorsense for 10 minutes on stone (Bonus Action; %d left)", SpeciesUsesLeft(sheet, TraitStonecunning)))
	}
	if HasSpeciesTrait(sheet, TraitClockworkDevice) {
		for _, d := range r.LiveDevices(now) {
			add(clockworkDismantle+d.ID, "Dismantle your clockwork device (Utilize action): "+d.Label(now))
		}
		for _, o := range prestidigitationOptions {
			add(clockworkMake+o.id, "Make a clockwork device (10 minutes): "+o.label)
		}
	}
	return out
}

// TouchDeviceAction is the action that sets off a live device. maker names who
// made it, or is "" for the character's own.
func TouchDeviceAction(d ClockworkDevice, maker string, now int) CreationChoice {
	whose := "your clockwork device"
	if maker != "" {
		whose = maker + "'s clockwork device"
	}
	return CreationChoice{Kind: SpeciesAction, EntryID: clockworkUse + d.ID, Label: "Touch " + whose + " (Bonus Action): " + d.Label(now)}
}
