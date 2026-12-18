package srd521

import "strings"

const AmmunitionVariantPrefix = "srd-5.2.1:content/items/ammunition/variant/"

// AmmunitionBundle reads the printed purchase unit. It does not convert
// a stack that already counts loose pieces.
func AmmunitionBundle(identity string) (string, int) {
	slug, ok := strings.CutPrefix(identity, AmmunitionVariantPrefix)
	if !ok {
		return "", 0
	}
	n := gearCount(identity, "bundle-amount", "pieces")
	if n == 0 {
		return "", 0
	}
	return slug, n
}

// AmmunitionCapacity returns only a printed piece limit for a matching
// ammunition store. Pouches have no general piece limit.
func AmmunitionCapacity(identity, slug string) int {
	if identity == EquipmentIdentityForSlug("quiver") && slug == "arrows" || identity == EquipmentIdentityForSlug("case-crossbow-bolt") && slug == "bolts" {
		return gearCount(identity, "capacity", slug)
	}
	return 0
}

func gearCount(identity, name, unit string) int {
	l, err := EquipmentListingFor(identity)
	if err != nil || l.gear == nil {
		return 0
	}
	for _, m := range l.gear.Measures {
		if m.Name == name && m.Unit == unit && m.Denominator == 1 && m.Numerator > 0 {
			return m.Numerator
		}
	}
	return 0
}
