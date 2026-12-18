package srd521

import (
	"encoding/json"
	"fmt"
	"math"
)

const (
	BodyAgeKey     = "srd521_archdruid_body_age"
	BodyAgeProfile = "archdruid-body-age-v1"
	BodyAgeSource  = prefix + "mechanic/druid/archdruid/longevity-ten-years-per-body-year"
)

type BodyAgeBaseline struct {
	Profile     string  `json:"profile"`
	Action      string  `json:"action_id"`
	At          int     `json:"campaign_second"`
	DaysPerYear int     `json:"days_per_year"`
	Age         BodyAge `json:"age"`
}

type BodyAgeProjection struct {
	BodyAge
	ElapsedYears   int    `json:"elapsed_years"`
	CampaignSecond int    `json:"campaign_second"`
	BaselineSecond int    `json:"baseline_second"`
	DaysPerYear    int    `json:"days_per_year"`
	Source         string `json:"source_id"`
}

func DecodeBodyAgeBaseline(stats []byte) (*BodyAgeBaseline, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(stats, &obj); err != nil {
		return nil, err
	}
	if len(obj[BodyAgeKey]) == 0 {
		return nil, nil
	}
	var b BodyAgeBaseline
	if json.Unmarshal(obj[BodyAgeKey], &b) != nil || !b.Valid() {
		return nil, fmt.Errorf("unreadable Archdruid age baseline")
	}
	return &b, nil
}

func (b BodyAgeBaseline) Valid() bool {
	return b.Profile == BodyAgeProfile && b.Action != "" && b.At >= 0 && b.DaysPerYear > 0 && b.DaysPerYear <= math.MaxInt/86400 && b.Age.ActualYears >= 0 && b.Age.BodyYears >= 0 && b.Age.CarriedYears == 0
}

func (b BodyAgeBaseline) Project(level, now int) (BodyAgeProjection, error) {
	if !b.Valid() || level != archdruidLevel || now < b.At {
		return BodyAgeProjection{}, fmt.Errorf("unsupported Archdruid body age")
	}
	years := (now - b.At) / (b.DaysPerYear * 86400)
	if math.MaxInt-years < b.Age.ActualYears || math.MaxInt-years < b.Age.BodyYears {
		return BodyAgeProjection{}, fmt.Errorf("unsupported Archdruid body age")
	}
	age, err := AdvanceBodyAge(level, b.Age, years)
	if err != nil {
		return BodyAgeProjection{}, err
	}
	return BodyAgeProjection{BodyAge: age, ElapsedYears: years, CampaignSecond: now, BaselineSecond: b.At, DaysPerYear: b.DaysPerYear, Source: BodyAgeSource}, nil
}
