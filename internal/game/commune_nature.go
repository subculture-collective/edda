package game

import (
	"bytes"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"io"
)

func readNatureAnswers(stats []byte, location *uuid.UUID, choice string) ([]string, string) {
	const unavailable = "Commune with Nature needs the selected facts and terrain ruled by the GM for your current location."
	var stored map[string]json.RawMessage
	if location == nil || json.Unmarshal(stats, &stored) != nil {
		return nil, unavailable
	}
	var r srd521.NatureRuling
	d := json.NewDecoder(bytes.NewReader(stored[srd521.CommuneNatureKey]))
	d.DisallowUnknownFields()
	if d.Decode(&r) != nil || d.Decode(new(any)) != io.EOF {
		return nil, unavailable
	}
	answers, err := r.Answers(location.String(), choice)
	if err != nil {
		return nil, unavailable
	}
	return answers, ""
}
