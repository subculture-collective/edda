package srd521

// OtherworldlySteed supplements SpellSteed (Find Steed, pp. 130–131).
// Source and adaptation notice travel with the enclosing SpellCreature.
type OtherworldlySteed struct {
	Name, Size, Alignment          string
	AC, HP, HitDice                SteedScaling
	HitDieSides                    int
	WalkFeet, FlyFeet, FlyMinLevel int
	Abilities                      map[string]MonsterAbility
	Senses                         MonsterSenses
	TelepathyFeet                  int
	TelepathyCasterOnly            bool
	CR                             string
	XP                             int
	ProficiencyBonus               string
	LifeBond                       SteedLifeBond
	Slam                           SteedSlam
	BonusActions                   map[string]SteedBonus
}

type SteedScaling struct{ Base, PerSpellLevel int }
type SteedLifeBond struct {
	RangeFeet, MinimumHealingSpellLevel int
	Healing                             string
}
type SteedSlam struct {
	AttackBonus                    string
	ReachFeet, DiceCount, DieSides int
	Bonus                          SteedScaling
	DamageByType                   map[string]string
}
type SteedBonus struct {
	Name, Recharge                      string
	RangeFeet                           int
	Target, Save, DC, Failure, Teleport string
	HealingDice, HealingSides           int
	HealingBonus                        SteedScaling
}

func steedBlock() *OtherworldlySteed {
	return &OtherworldlySteed{
		Name: "Otherworldly Steed", Size: "large", Alignment: "neutral",
		AC: SteedScaling{10, 1}, HP: SteedScaling{5, 10}, HitDice: SteedScaling{0, 1}, HitDieSides: 10,
		WalkFeet: 60, FlyFeet: 60, FlyMinLevel: 4,
		Abilities: map[string]MonsterAbility{
			"strength": {18, 4, 4}, "dexterity": {12, 1, 1}, "constitution": {14, 2, 2},
			"intelligence": {6, -2, -2}, "wisdom": {12, 1, 1}, "charisma": {8, -1, -1}},
		Senses: MonsterSenses{PassivePerception: 11}, TelepathyFeet: 5280, TelepathyCasterOnly: true,
		CR: "none", XP: 0, ProficiencyBonus: "caster-proficiency-bonus",
		LifeBond: SteedLifeBond{5, 1, "same-hp-as-caster-regained-from-spell"},
		Slam: SteedSlam{AttackBonus: "caster-spell-attack-modifier", ReachFeet: 5, DiceCount: 1, DieSides: 8, Bonus: SteedScaling{0, 1},
			DamageByType: map[string]string{"celestial": "radiant", "fey": "psychic", "fiend": "necrotic"}},
		BonusActions: map[string]SteedBonus{
			"fiend":     {Name: "Fell Glare", Recharge: "long-rest", RangeFeet: 60, Target: "one-creature-steed-can-see", Save: "wisdom", DC: "caster-spell-save-dc", Failure: "frightened-until-end-of-casters-next-turn"},
			"fey":       {Name: "Fey Step", Recharge: "long-rest", RangeFeet: 60, Target: "steed-and-rider", Teleport: "caster-chosen-unoccupied-space"},
			"celestial": {Name: "Healing Touch", Recharge: "long-rest", RangeFeet: 5, Target: "one-creature", HealingDice: 2, HealingSides: 8, HealingBonus: SteedScaling{0, 1}},
		},
	}
}
