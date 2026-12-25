package srd521

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// True Polymorph (SRD 5.2.1 PDF pp. 169-170; adapted, see Attribution) turns a creature
// into another creature or into an object, or an object into a creature. All three save
// the marker of Polymorph (Polymorphed) on the creature. An object that became a creature
// is a summon besides (summons.go): it obeys its caster for an hour at most. Once the
// caster has concentrated for the whole duration, the shape lasts until it is dispelled.
const (
	TruePolymorphSpell = "true-polymorph"

	// What a casting turns into what.
	TrueCreature = "creature"
	TrueAnimate  = "animate-object"
	TrueObject   = "object"

	// TrueAnimateCR is the highest Challenge Rating of a creature made of an object.
	TrueAnimateCR = "9"
	// TrueControlSeconds is how long that creature obeys its caster.
	TrueControlSeconds = storyHour
	// TrueCommandFeet is how far Edda lets the caster's orders carry. The rules name no
	// distance.
	TrueCommandFeet = 60
)

// truePolymorphChoices are what a casting turns into what.
func truePolymorphChoices(id string) []SpellChoice {
	if id != TruePolymorphSpell {
		return nil
	}
	return []SpellChoice{
		{ID: TrueCreature, Label: "Turn a creature into another creature"},
		{ID: TrueAnimate, Label: "Turn an object into a creature"},
		{ID: TrueObject, Label: "Turn a creature into an object"},
	}
}

// truePolymorphEffect is what a casting with choice does.
func truePolymorphEffect(choice string) string {
	lasts := " An unwilling creature makes a Wisdom saving throw, and a success keeps its shape."
	switch choice {
	case TrueAnimate:
		return "A nonmagical object that nobody wears or carries becomes a creature no larger than itself, of Challenge Rating 9 or lower. The creature is Friendly to the caster and their allies, acts right after the caster in a fight and obeys the caster for an hour at most."
	case TrueObject:
		return "A creature becomes a nonmagical object no larger than itself, with everything it wears and carries. It remembers nothing of that time afterwards." + lasts
	}
	return "A creature becomes another one, of a Challenge Rating no higher than its own or its level. It keeps its Hit Points, its alignment and its personality, and it gains the new shape's Hit Points as Temporary Hit Points. It can't speak or cast spells, and its gear is part of the shape." + lasts
}

// ShapedObject is the object a creature has become, or the one it was. AC and HP are
// what a ruling gave an object that a creature became.
type ShapedObject struct {
	Name string `json:"name"`
	Size string `json:"size"`
	AC   int    `json:"ac,omitempty"`
	HP   int    `json:"hp,omitempty"`
}

// Is names the object with its article.
func (o *ShapedObject) Is() string { return Indefinite(o.Name) }

// Facts are its size and, for one that a creature became, its AC and Hit Points.
func (o *ShapedObject) Facts() string {
	if o.AC == 0 {
		return titleWord(o.Size)
	}
	return fmt.Sprintf("%s, AC %d, %d Hit Points", titleWord(o.Size), o.AC, o.HP)
}

// Indefinite is a noun with "a" or "an".
func Indefinite(name string) string {
	if name != "" && strings.ContainsAny(strings.ToLower(name[:1]), "aeiou") {
		return "an " + name
	}
	return "a " + name
}

// IsObject reports a creature that a spell turned into an object.
func (p *Polymorphed) IsObject() bool { return p != nil && p.Object != nil && p.Form == "" }

// WasObject reports an object that a spell turned into a creature.
func (p *Polymorphed) WasObject() bool { return p != nil && p.Object != nil && p.Form != "" }

// Outlasts reports a shape that stays until it is dispelled once its caster has
// concentrated for the whole duration.
func (p *Polymorphed) Outlasts() bool { return p.SpellID() == TruePolymorphSpell }

// Lasting reports that it does so at campaign second now.
func (p *Polymorphed) Lasting(now int) bool { return p.Outlasts() && 0 < p.Until && p.Until <= now }

// TrueShapeReason names why True Polymorph can't turn the creature called name, with this
// Challenge Rating or level, into f, or "".
func TrueShapeReason(f CreatureForm, name, limit string) string {
	if reason := ShapeReason(TruePolymorphSpell, f, 0); reason != "" {
		return reason
	}
	return shapeLimitReason(f, name, limit)
}

// TrueAnimateSize is the size of the creature that an object of this size becomes: the
// largest one its stat block and the object allow. It errors when the object can't become it.
func TrueAnimateSize(f CreatureForm, object string) (string, error) {
	if reason := ShapeReason(TruePolymorphSpell, f, 0); reason != "" {
		return "", errors.New(reason)
	}
	rating, _ := challengeEighths(f.Monster.CR)
	if most, _ := challengeEighths(TrueAnimateCR); rating > most {
		return "", fmt.Errorf("%s has Challenge Rating %s, and an object can become a creature of %s at most.", f.Monster.Name, f.Monster.CR, TrueAnimateCR)
	}
	size := ""
	for _, s := range f.Monster.Sizes {
		if SizeRank(s) <= SizeRank(object) && SizeRank(s) > SizeRank(size) {
			size = s
		}
	}
	if size == "" {
		return "", fmt.Errorf("%s is larger than the object: a %s object can become a %s creature at most.", f.Monster.Name, titleWord(object), titleWord(object))
	}
	return size, nil
}

// TrueShapeNames are the creatures of this Challenge Rating or lower that True Polymorph
// can make, by name.
func TrueShapeNames(most string) []string {
	limit, _ := challengeEighths(most)
	return shapeNames(func(f CreatureForm) bool {
		rating, _ := challengeEighths(f.Monster.CR)
		return rating <= limit && ShapeReason(TruePolymorphSpell, f, 0) == ""
	})
}

// HigherLimit is the higher one of two Challenge Ratings or levels.
func HigherLimit(a, b string) string {
	x, _ := challengeEighths(a)
	if y, _ := challengeEighths(b); y > x {
		return b
	}
	return a
}

// ObjectStatistics says which AC and Hit Points an object has, for the ruling of one that
// a creature becomes (SRD 5.2.1 PDF p. 178, Breaking Objects).
const ObjectStatistics = "AC by what it is made of: cloth, paper or rope 11; crystal, glass or ice 13; wood 15; stone 17; iron or steel 19; mithral 21; adamantine 23. Hit Points by its size, fragile or resilient: Tiny (a bottle, a lock) 2 or 5; Small (a chest, a lute) 3 or 10; Medium (a barrel, a chandelier) 4 or 18; Large (a cart, a dining table) 5 or 27."

// NewTransformedObject is the creature that caster makes of an object of this size at
// campaign second now, with its stat block.
func NewTransformedObject(slug, object, caster, cast string, now int) (Summon, Monster, error) {
	f, err := CreatureFormRecord(slug)
	if err != nil {
		return Summon{}, Monster{}, err
	}
	size, err := TrueAnimateSize(f, object)
	if err != nil {
		return Summon{}, Monster{}, err
	}
	_, version, err := FoeRecord(slug)
	if err != nil {
		return Summon{}, Monster{}, err
	}
	s := Summon{Profile: SummonProfile, Kind: slug, Version: version, Source: TruePolymorphSpell, CasterID: caster, CastID: cast, ControlledUntil: now + TrueControlSeconds, Size: size}
	if now < 0 {
		return Summon{}, Monster{}, fmt.Errorf("unsupported summon")
	}
	if err := s.Validate(); err != nil {
		return Summon{}, Monster{}, err
	}
	m, err := s.Record()
	return s, m, err
}

// Transformed reports a creature that True Polymorph made of an object.
func (s Summon) Transformed() bool { return s.Source == TruePolymorphSpell }

// transformedRecord is that creature's stat block in the size it has.
func transformedRecord(s Summon) (Monster, error) {
	m, err := s.Roster().Record()
	if err != nil {
		return Monster{}, err
	}
	if !slices.Contains(m.Sizes, s.Size) {
		return Monster{}, fmt.Errorf("unsupported summon")
	}
	m.Sizes = []string{s.Size}
	return m, nil
}
