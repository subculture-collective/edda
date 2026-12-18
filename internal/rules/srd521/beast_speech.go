package srd521

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const BeastPerceptionWindow = 24 * 60 * 60

type BeastPerception struct {
	At   *int   `json:"campaign_second"`
	Text string `json:"text"`
}
type BeastInfluenceRuling struct {
	Skill   string `json:"skill"`
	Request string `json:"request"`
	Posture string `json:"posture"`
}
type BeastSpeechRuling struct {
	MutualSpeech        *bool                  `json:"mutual_speech"`
	VoluntaryDisclosure *bool                  `json:"voluntary_disclosure"`
	Attitude            string                 `json:"attitude"`
	Perceptions         []BeastPerception      `json:"perceptions"`
	Influence           []BeastInfluenceRuling `json:"influence"`
}

func BeastInfluenceAbility(skill string) string {
	switch skill {
	case "animal-handling":
		return "wisdom"
	case "deception", "intimidation", "performance", "persuasion":
		return "charisma"
	default:
		return ""
	}
}

func validSpeechText(s string, max int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= max && strings.TrimSpace(s) != "" && !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' })
}

func (r BeastSpeechRuling) Valid(now int) bool {
	if r.MutualSpeech == nil || r.VoluntaryDisclosure == nil || len(r.Perceptions) > 16 || len(r.Influence) > 5 {
		return false
	}
	switch r.Attitude {
	case "friendly", "indifferent", "hostile":
	default:
		return false
	}
	seen := map[string]bool{}
	for _, p := range r.Perceptions {
		if p.At == nil || *p.At < 0 || *p.At > now || !validSpeechText(p.Text, 400) {
			return false
		}
	}
	for _, i := range r.Influence {
		if BeastInfluenceAbility(i.Skill) == "" || seen[i.Skill] || !validSpeechText(i.Request, 180) {
			return false
		}
		switch i.Posture {
		case "willing", "hesitant", "unwilling":
		default:
			return false
		}
		seen[i.Skill] = true
	}
	return true
}
