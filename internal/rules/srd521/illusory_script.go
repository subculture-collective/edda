package srd521

import (
	"fmt"
	"github.com/google/uuid"
	"slices"
	"strings"
	"time"
	"unicode"
)

const IllusoryScriptSpell = "illusory-script"
const ScriptRulingKey = "srd521_illusory_script_declaration"
const ScriptReadKey = "srd521_illusory_script_read"
const ScriptItemKey = "srd521_illusory_script"
const ScriptDismiss = "dismiss-script"
const ScriptSeconds = 10 * 86400
const ScriptSource = prefix + "spells/illusory-script"

// The declaration records actual material, touch duration and the caster's
// own writing/reader choice as attested by the campaign owner.
type ScriptDeclaration struct {
	Profile      string      `json:"profile"`
	Location     uuid.UUID   `json:"location_id"`
	Material     uuid.UUID   `json:"material_id"`
	TouchSeconds int         `json:"touch_seconds"`
	Suitable     *bool       `json:"suitable_writing_material"`
	Original     string      `json:"original"`
	Readers      []uuid.UUID `json:"readers"`
	Mode         string      `json:"mode"`
	Alternate    string      `json:"alternate"`
	Handwriting  string      `json:"handwriting"`
	Language     string      `json:"language"`
}

func plainScript(s string, max int) bool {
	return s != "" && len(s) <= max && strings.TrimSpace(s) == s && !strings.ContainsFunc(s, unicode.IsControl)
}

// Common is the actual universal language granted by the existing creation
// source. Additional languages require composed origin provenance, not a
// class fixture's invented language record.
func ScriptLanguageKnown(language string) bool {
	grants, _, err := CreationLanguages(nil)
	return err == nil && slices.ContainsFunc(grants, func(g LanguageProvenance) bool { return g.Language == language })
}
func (d ScriptDeclaration) Validate(loc uuid.UUID) error {
	if d.Profile != "illusory-script-declaration-v1" || loc == uuid.Nil || d.Location != loc || d.Material == uuid.Nil || d.TouchSeconds < 0 || d.Suitable == nil || !*d.Suitable || !plainScript(d.Original, 4096) || len(d.Readers) > 20 {
		return fmt.Errorf("invalid Illusory Script declaration")
	}
	seen := map[uuid.UUID]bool{}
	for _, r := range d.Readers {
		if r == uuid.Nil || seen[r] {
			return fmt.Errorf("invalid designated reader")
		}
		seen[r] = true
	}
	switch d.Mode {
	case "unintelligible":
		if d.Alternate != "" || d.Handwriting != "" || d.Language != "" {
			return fmt.Errorf("unexpected alternate script")
		}
	case "alternate":
		if !plainScript(d.Alternate, 4096) || !plainScript(d.Handwriting, 160) || !ScriptLanguageKnown(d.Language) {
			return fmt.Errorf("alternate script needs your actual known language")
		}
	default:
		return fmt.Errorf("unknown script mode")
	}
	return nil
}

type ScriptMark struct {
	CastID     uuid.UUID         `json:"cast_id"`
	Caster     uuid.UUID         `json:"caster_id"`
	CasterName string            `json:"caster_name"`
	ItemName   string            `json:"item_name"`
	Started    int               `json:"started_at"`
	Expires    int               `json:"expires_at"`
	Dismissed  bool              `json:"dismissed,omitempty"`
	Script     ScriptDeclaration `json:"script"`
}

func (m ScriptMark) Valid() bool {
	return m.CastID != uuid.Nil && m.Caster != uuid.Nil && m.CasterName != "" && m.ItemName != "" && m.Started >= 0 && m.Expires-m.Started == ScriptSeconds && m.Script.Validate(m.Script.Location) == nil
}
func (m ScriptMark) Live(now int) bool {
	return m.Valid() && !m.Dismissed && m.Started <= now && now < m.Expires
}
func DecodeScriptMark(raw []byte) (*ScriptMark, error) {
	var m ScriptMark
	ok, err := strictKey(raw, ScriptItemKey, &m)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	if !m.Valid() {
		return nil, fmt.Errorf("invalid Illusory Script mark")
	}
	return &m, nil
}

type ScriptReadRuling struct {
	Profile     string    `json:"profile"`
	Location    uuid.UUID `json:"location_id"`
	Item        uuid.UUID `json:"item_id"`
	Readable    *bool     `json:"readable"`
	Distance    *int      `json:"distance_feet,omitempty"`
	ClearPath   *bool     `json:"clear_path,omitempty"`
	EffectKnown *bool     `json:"effect_known,omitempty"`
}

func (r ScriptReadRuling) Valid(loc uuid.UUID) bool {
	return r.Profile == "illusory-script-read-v1" && loc != uuid.Nil && r.Location == loc && r.Item != uuid.Nil && r.Readable != nil && ((r.Distance == nil && r.ClearPath == nil) || (r.Distance != nil && *r.Distance >= 0 && r.ClearPath != nil))
}

// ClearReadWithin requires explicit current measured range and unobstructed access.
func (r ScriptReadRuling) ClearReadWithin(feet int) bool {
	return r.Readable != nil && *r.Readable && r.Distance != nil && *r.Distance >= 0 && *r.Distance <= feet && r.ClearPath != nil && *r.ClearPath
}

// ScriptReadAccess is produced by the locked GM read owner, never supplied
// by the player. A different holder or cast cannot inherit a reading grant.
type ScriptReadAccess struct {
	Ruling        ScriptReadRuling `json:"ruling"`
	Reader        uuid.UUID        `json:"reader_id,omitempty"`
	ReaderUpdated time.Time        `json:"reader_updated,omitempty"`
	HolderUpdated time.Time        `json:"holder_updated,omitempty"`
	ItemUpdated   time.Time        `json:"item_updated,omitempty"`
	Holder        uuid.UUID        `json:"holder_id"`
	CastID        uuid.UUID        `json:"cast_id"`
}
type ScriptView struct{ Text, Handwriting, Language string }

func (m ScriptMark) View(reader uuid.UUID, now int) ScriptView {
	return m.ViewWithTruesight(reader, now, false)
}

func (m ScriptMark) ViewWithTruesight(reader uuid.UUID, now int, trueSight bool) ScriptView {
	if trueSight || reader == m.Caster || slices.Contains(m.Script.Readers, reader) || !m.Live(now) {
		return ScriptView{Text: m.Script.Original, Handwriting: m.CasterName + "'s original handwriting", Language: "original"}
	}
	if m.Script.Mode == "alternate" {
		return ScriptView{Text: m.Script.Alternate, Handwriting: m.Script.Handwriting, Language: m.Script.Language}
	}
	return ScriptView{Text: "Unintelligible magical script."}
}
