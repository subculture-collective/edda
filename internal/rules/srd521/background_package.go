package srd521

// BackgroundPackage is the fixed output of a single SRD background choice
// (PDF pp. 19–20, 83, 94). It does not admit a build, execute a feat or
// grant inventory. Feat includes the fixed spell list where applicable.
type BackgroundPackage struct {
	Background    string
	Feat          string
	Proficiencies []CreationGrant
	Equipment     EquipmentPackage
}

// ResolveBackgroundPackage accepts only the decisions the player makes.
// All other fields are derived from the shared background and tool records.
func ResolveBackgroundPackage(background, option, gamingSet string) (BackgroundPackage, bool) {
	bg, ok := originBackgrounds[background]
	if !ok || (option != EquipmentPackageA && option != EquipmentPackageB) || (background == "soldier") != (gamingSet != "") {
		return BackgroundPackage{}, false
	}
	tool := bg.tool
	var setName string
	if background == "soldier" {
		for _, family := range itemManifest253.Families {
			if family.Slug != "gaming-set" {
				continue
			}
			for _, v := range family.Variants {
				if v.Slug == gamingSet {
					tool = "gaming-set/variant/" + v.Slug
					setName = v.Name
				}
			}
		}
		if setName == "" {
			return BackgroundPackage{}, false
		}
	}
	source := subclassCatalogue + "origin/" + background
	out := BackgroundPackage{Background: background, Feat: bg.feat, Equipment: EquipmentPackage{ID: option}}
	for _, skill := range bg.skills {
		out.Proficiencies = append(out.Proficiencies, CreationGrant{"skill", skill, SkillFromBackground, source})
	}
	out.Proficiencies = append(out.Proficiencies, CreationGrant{"tool", tool, SkillFromBackground, source})
	pack := &out.Equipment
	if option == EquipmentPackageB {
		pack.Gold = 50
		return out, true
	}
	misc := func(id, name string, n int) EquipmentGrant { return grant(id, name, "misc", n) }
	clothes := misc("clothes-travelers", "Traveler's Clothes", 1)
	switch background {
	case "acolyte", "sage":
		subject, sheets := "prayers", 10
		if background == "sage" {
			subject, sheets = "history", 8
			pack.Items = append(pack.Items, grant("quarterstaff", "Quarterstaff", "weapon", 1))
		}
		pack.Items = append(pack.Items, misc(tool, "Calligrapher's Supplies", 1), misc("book", "Book ("+subject+")", 1))
		if background == "acolyte" {
			pack.Items = append(pack.Items, misc("holy-symbol", "Holy Symbol", 1))
		}
		pack.Items = append(pack.Items, misc("parchment", "Parchment", sheets), misc("robe", "Robe", 1))
		pack.Gold = 8
	case "criminal":
		pack.Items = []EquipmentGrant{grant("dagger", "Dagger", "weapon", 2), misc(tool, "Thieves' Tools", 1), misc("crowbar", "Crowbar", 1), misc("pouch", "Pouch", 2), clothes}
		pack.Gold = 16
	case "soldier":
		pack.Items = []EquipmentGrant{grant("spear", "Spear", "weapon", 1), grant("shortbow", "Shortbow", "weapon", 1), misc("ammunition/variant/arrows", "Arrows", 20), misc(tool, "Gaming Set ("+setName+")", 1), misc("healers-kit", "Healer's Kit", 1), misc("quiver", "Quiver", 1), clothes}
		pack.Gold = 14
	default:
		return BackgroundPackage{}, false
	}
	return out, true
}
