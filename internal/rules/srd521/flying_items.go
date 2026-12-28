package srd521

import (
	"fmt"
	"strings"
)

// Magic items that carry whoever uses them through the air (SRD 5.2.1 PDF pp. 214-216;
// adapted, see Attribution), and the ring that sees through walls (p. 236). They are worn
// powers too: a broom or a carpet that is out counts as worn.
const (
	BroomOfFlyingID  = "broom-of-flying"
	CarpetOfFlyingID = "carpet-of-flying"
	CloakOfTheBatID  = "cloak-of-the-bat"
	XRayRingID       = "ring-of-x-ray-vision"

	// ItemSizeKey is which of the four sizes a Carpet of Flying has, from 1.
	ItemSizeKey = "srd521_size"
	// ItemStrainKey marks a ring that was used since its wearer's last Long Rest.
	ItemStrainKey = "srd521_used_since_rest"
	// LadenEntry ends the entry of an item that somebody uses with a heavy load on it.
	LadenEntry = ":laden"
	// XRaySaveDC is the DC of the save for a second use of the ring before a Long Rest.
	XRaySaveDC = 15

	broomFeet, broomLadenFeet, broomLadenOver, broomMost = 50, 30, 200, 400
	usualCarpet                                          = 2
)

type carpetSize struct{ most, width, length, pounds, feet int }

// carpetSizes is the table of sizes, by the highest number of the d100.
var carpetSizes = []carpetSize{{20, 3, 5, 200, 80}, {55, 4, 6, 400, 60}, {80, 5, 7, 600, 40}, {100, 6, 9, 800, 30}}

// rollCarpet is the size of a carpet that somebody finds or buys.
func rollCarpet(dice Dice) (map[string]any, error) {
	_, face, err := RollCohortDice(1, 100, dice)
	if err != nil {
		return nil, err
	}
	for i, size := range carpetSizes {
		if face <= size.most {
			return map[string]any{ItemSizeKey: i + 1}, nil
		}
	}
	return nil, fmt.Errorf("no carpet has the size %d", face)
}

// text says how big the carpet is and what it carries.
func (c carpetSize) text() string {
	return fmt.Sprintf("this one is %d by %d feet, carries up to %d pounds with a Fly Speed of %d feet, and up to twice that weight at %d feet", c.width, c.length, c.pounds, c.feet, c.feet/2)
}

// HeavyLoad is the weight in pounds above which a broom or a carpet flies slower, or 0 for
// an item that flies nobody or that no load slows.
func (m MagicItem) HeavyLoad() int { return wornPowers[m.Family].sized(m.Size).LadenOver }

// Loads reports an item that flies slower under a heavy load.
func (p WornPower) Loads() bool { return p.Laden > 0 }

// LoadText says what a carpet of this size carries, and with which weight on it somebody
// flies.
func (p WornPower) LoadText(size int, laden bool) []string {
	if !p.Loads() {
		return nil
	}
	p = p.sized(size)
	under, feet := "up to", p.Feet
	if laden {
		under, feet = "more than", p.Laden
	}
	out := []string{fmt.Sprintf("With %s %d pounds on it: a Fly Speed of %d feet.", under, p.LadenOver, feet)}
	if p.ID == CarpetOfFlyingID && size > 0 {
		text := carpetSizes[carpetAt(size)-1].text()
		out = append(out, strings.ToUpper(text[:1])+text[1:]+".")
	}
	return out
}

// flying is the choice that its effect keeps: the size of a carpet and a heavy load.
func (p WornPower) flying(size int, laden bool) string {
	choice := ""
	if p.ID == CarpetOfFlyingID {
		choice = fmt.Sprintf("size-%d", carpetAt(size))
	}
	if laden {
		choice += LadenEntry
	}
	return choice
}

func carpetAt(size int) int {
	if size < 1 || size > len(carpetSizes) {
		return usualCarpet
	}
	return size
}

// sized is the power of a carpet of this size.
func (p WornPower) sized(size int) WornPower {
	if p.ID == CarpetOfFlyingID {
		c := carpetSizes[carpetAt(size)-1]
		p.Feet, p.Laden, p.LadenOver = c.feet, c.feet/2, c.pounds
	}
	return p
}

// chosen is the power with the choice that a live effect keeps, or false for one that it
// doesn't have.
func (p WornPower) chosen(choice string) (WornPower, bool) {
	for size := range len(carpetSizes) + 1 {
		for _, laden := range []bool{false, true} {
			if (size == 0) == (p.ID == CarpetOfFlyingID) || laden && !p.sized(size).Loads() || p.flying(size, laden) != choice {
				continue
			}
			p = p.sized(size)
			if laden {
				p.Feet = p.Laden
			}
			return p, true
		}
	}
	return p, false
}
