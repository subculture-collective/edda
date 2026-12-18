package srd521

import "regexp"

// BookStudy is a GM-declared, public question and an assessment of one
// nonfiction book (SRD 5.2.1 p. 96). Never infer accuracy from the title.
type BookStudy struct {
	Accurate   bool   `json:"accurate"`
	Nonfiction bool   `json:"nonfiction"`
	Subject    string `json:"subject"`
	Topic      string `json:"topic"`
	Skill      string `json:"skill"`
	DC         int    `json:"dc"`
}

var bookTopic = regexp.MustCompile(`^[a-z][a-z0-9-]{0,47}$`)

func (b BookStudy) Roll() (Check, bool) {
	if !b.Accurate || !b.Nonfiction || b.Subject != b.Topic || !bookTopic.MatchString(b.Topic) || b.DC < 1 || b.DC > 30 {
		return Check{}, false
	}
	switch b.Skill {
	case "arcana", "history", "nature", "religion":
		return Check{Kind: AbilityCheck, Ability: "intelligence", Skill: b.Skill, Senses: CheckSenses{Sight: true}, bookSkill: b.Skill}, true
	}
	return Check{}, false
}
