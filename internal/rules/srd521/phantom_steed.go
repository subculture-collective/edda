package srd521

import (
	"fmt"
	"maps"
)

// Phantom Steed (SRD 5.2.1 PDF p. 152; adapted, see Attribution): a level 3 story spell
// whose steed is a summon (summons.go) with the Riding Horse stat block and a Speed of 100
// feet. The steed stays in the scene for as long as its caster's story spell lasts. Then,
// and when it takes any damage, it fades for a minute, the time its rider has to dismount
// (db.SettleFleeting).
const (
	PhantomSteedFeet = 100
	// PhantomFadeSeconds is how long the steed takes to fade.
	PhantomFadeSeconds = 60
	// PhantomSteedNear is where the steed appears: in a free space beside its caster.
	PhantomSteedNear = 5
)

// NewPhantomSteed is the steed of a cast whose spell lasts until campaign second until.
func NewPhantomSteed(caster, cast string, until int) (Summon, Monster, error) {
	horse, version, err := FormRecord(RidingHorseForm)
	if err != nil {
		return Summon{}, Monster{}, err
	}
	s := Summon{Profile: SummonProfile, Kind: RidingHorseForm, Version: version, Source: PhantomSteedSpell, CasterID: caster, CastID: cast,
		ControlledUntil: until + PhantomFadeSeconds, MaxHP: horse.HP.Average}
	if err := s.Validate(); err != nil {
		return Summon{}, Monster{}, err
	}
	m, err := s.Record()
	return s, m, err
}

// Phantom reports the steed of a Phantom Steed.
func (s Summon) Phantom() bool { return s.Source == PhantomSteedSpell }

// phantomValid checks what only a Phantom Steed's bond says.
func (s Summon) phantomValid() bool {
	return s.ControlledUntil > 0 && s.MaxHP > 0 && s.Command == "" && s.Type == "" && !s.Stays && !s.Dismissed && !s.ChainForm && !s.WildCompanion
}

// phantomRecord is the Riding Horse at the steed's Speed.
func phantomRecord(s Summon) (Monster, error) {
	if s.Kind != RidingHorseForm {
		return Monster{}, fmt.Errorf("unsupported summon")
	}
	m, version, err := FormRecord(s.Kind)
	if err != nil {
		return Monster{}, err
	}
	if version != s.Version {
		return Monster{}, fmt.Errorf("unsupported summon revision")
	}
	m.Speeds = maps.Clone(m.Speeds)
	m.Speeds["walk"] = PhantomSteedFeet
	return m, nil
}
