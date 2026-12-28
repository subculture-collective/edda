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

// quiverShots is how many Arrows, Bolts and things like them an Efficient Quiver holds.
const quiverShots = 60

// MixesAmmunition reports a store that holds more than one kind of ammunition at once.
func MixesAmmunition(identity string) bool {
	return identity == EquipmentIdentityForSlug(EfficientQuiverID)
}

// AmmunitionCapacity returns only a printed piece limit for a matching
// ammunition store. Pouches have no general piece limit.
func AmmunitionCapacity(identity, slug string) int {
	if MixesAmmunition(identity) && (slug == "arrows" || slug == "bolts" || slug == "needles") {
		return quiverShots
	}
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

const PouchIdentity = "srd-5.2.1:content/items/pouch/variant/standard"

// PouchAmmunition identifies only the three printed Pouch ammunition types.
func PouchAmmunition(slug string) bool {
	return slug == "bullets-firearm" || slug == "bullets-sling" || slug == "needles"
}

// AmmunitionPieceWeight divides the listed bundle weight by the exact printed
// count. It is for established piece rows only, not legacy bundle rows.
func AmmunitionPieceWeight(slug string) (Pounds, bool) {
	identity := AmmunitionVariantPrefix + slug
	_, pieces := AmmunitionBundle(identity)
	listing, err := EquipmentListingFor(identity)
	if err != nil || pieces <= 0 || !listing.weight.listed || !listing.weight.bundle {
		return Pounds{}, false
	}
	w := listing.weight.pounds
	return reducePounds(w.Numerator, w.Denominator*int64(pieces)), true
}

// PouchAmmunitionLimits uses both positive printed Pouch capacities. The
// volume conversion is accepted only when exact in measurement units.
func PouchAmmunitionLimits() (int64, int64, bool) {
	l, err := EquipmentListingFor(PouchIdentity)
	if err != nil || l.gear == nil {
		return 0, 0, false
	}
	var pounds, milliCuFt int64
	for _, m := range l.gear.Measures {
		switch {
		case m.Name == "capacity-weight" && m.Unit == "pounds" && m.Denominator == 1:
			pounds = int64(m.Numerator)
		case m.Name == "capacity-volume" && m.Unit == "cubic-foot" && m.Denominator > 0:
			n := int64(m.Numerator) * 1000
			if n%int64(m.Denominator) == 0 {
				milliCuFt = n / int64(m.Denominator)
			}
		}
	}
	return pounds, milliCuFt, pounds > 0 && milliCuFt > 0
}
