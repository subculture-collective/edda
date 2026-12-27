package srd521

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const spellReconciliationPath = "docs/investigations/issue-277-spell-reconciliation.json"

// spellReconciliation is the #277 reconciliation of every SRD spell record
// and required mechanic key against the runtime resolvers.
type spellReconciliation struct {
	SchemaVersion int               `json:"schema_version"`
	SourceSHA256  string            `json:"source_sha256"`
	Attribution   string            `json:"attribution"`
	Issue         int               `json:"issue"`
	Tracker       int               `json:"tracker"`
	ObservedHead  string            `json:"observed_head"`
	About         string            `json:"about"`
	Rules         map[string]string `json:"rules"`
	Counts        struct {
		Records      map[string]int `json:"records"`
		MechanicKeys map[string]int `json:"mechanic_keys"`
	} `json:"counts"`
	Deduplication     map[string]string `json:"deduplication"`
	QualificationGate struct {
		Issue            int      `json:"issue"`
		Tracker          int      `json:"tracker"`
		BlockedByIssues  []int    `json:"blocked_by_issues"`
		BlockedByItems   []string `json:"blocked_by_items"`
		BlockedByTracker int      `json:"blocked_by_tracker"`
		Title            string   `json:"title"`
		NativeBlockedBy  []int    `json:"native_blocked_by"`
		NativeNote       string   `json:"native_note"`
		Note             string   `json:"note"`
	} `json:"qualification_gate"`
	Followups []struct {
		Item    string   `json:"item"`
		Title   string   `json:"title"`
		Scope   string   `json:"scope"`
		Records []string `json:"records"`
		Pages   []int    `json:"pages"`
	} `json:"followups"`
	Records      []reconciledSpell        `json:"records"`
	MechanicKeys map[string]reconciledKey `json:"mechanic_keys"`
}

type reconciledSpell struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Level             int      `json:"level"`
	SourcePage        int      `json:"source_page"`
	DataFile          string   `json:"data_file"`
	RequiredMechanics []string `json:"required_mechanics"`
	Status            string   `json:"status"`
	Resolver          string   `json:"resolver"`
	Evidence          *struct {
		Code        []string `json:"code"`
		Tests       []string `json:"tests"`
		Integration []string `json:"integration"`
	} `json:"evidence"`
	Gaps   []string `json:"gaps"`
	Owners []struct {
		Issue   int    `json:"issue"`
		Item    string `json:"item"`
		Tracker int    `json:"tracker"`
	} `json:"owners"`
}

type reconciledKey struct {
	Status  string   `json:"status"`
	Records []string `json:"records"`
	Owners  []any    `json:"owners"`
}

// ownerRef is an owner as a gate or key lists it: an issue number or a
// follow-up item code.
func ownerRef(issue int, item string) string {
	if item != "" {
		return item
	}
	return fmt.Sprint(issue)
}

// checkSpellReconciliation refuses a reconciliation whose records or keys drift
// from the spell data, whose cited evidence is gone, or that leaves an
// unsupported record or key without an owner blocking the qualification gate.
func checkSpellReconciliation(repo fs.FS, m spellReconciliation, data map[string]SpellRecord) error {
	if m.SchemaVersion != 1 || m.SourceSHA256 != "8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87" || m.Attribution != "docs/srd-5.2.1-conformance.md" || m.Issue != 277 || m.QualificationGate.Issue != 279 {
		return fmt.Errorf("source pin, attribution, issue or gate changed")
	}
	decls := map[string]map[string]bool{}
	witness := func(ref string, test bool) error {
		path, name, ok := strings.Cut(ref, ":")
		if !ok || !strings.HasSuffix(path, ".go") || test != strings.HasSuffix(path, "_test.go") || (test && !strings.HasPrefix(name, "Test")) {
			return fmt.Errorf("malformed witness %q", ref)
		}
		if decls[path] == nil {
			names, err := goDeclarations(repo, path)
			if err != nil {
				return err
			}
			decls[path] = names
		}
		if !decls[path][name] {
			return fmt.Errorf("witness %q is not declared", ref)
		}
		return nil
	}
	followups := map[string][]string{}
	for _, f := range m.Followups {
		if f.Item == "" || f.Title == "" || f.Scope == "" || len(f.Records) == 0 || len(f.Pages) == 0 || followups[f.Item] != nil {
			return fmt.Errorf("follow-up %q is incomplete or repeated", f.Item)
		}
		followups[f.Item] = f.Records
	}
	gate := map[string]bool{}
	for _, n := range m.QualificationGate.BlockedByIssues {
		gate[fmt.Sprint(n)] = true
	}
	for _, it := range m.QualificationGate.BlockedByItems {
		if followups[it] == nil {
			return fmt.Errorf("gate names unknown follow-up %q", it)
		}
		gate[it] = true
	}
	if m.QualificationGate.BlockedByTracker < 1 {
		return fmt.Errorf("gate names no follow-up tracker")
	}

	status := map[string]string{}
	owners := map[string][]string{}
	counts := map[string]int{}
	for _, r := range m.Records {
		d, ok := data[r.ID]
		if !ok || status[r.ID] != "" {
			return fmt.Errorf("record %q is unknown or repeated", r.ID)
		}
		if d.Name != r.Name || d.Level != r.Level || d.SourcePage != r.SourcePage || !slices.Equal(d.RequiredMechanics, r.RequiredMechanics) {
			return fmt.Errorf("%s: record drifted from its spell data", r.ID)
		}
		if _, err := fs.Stat(repo, r.DataFile); err != nil {
			return fmt.Errorf("%s: %w", r.ID, err)
		}
		status[r.ID] = r.Status
		counts[r.Status]++
		switch r.Status {
		case "supported", "partial":
			e := r.Evidence
			if e == nil || len(e.Code) == 0 || len(e.Tests)+len(e.Integration) == 0 {
				return fmt.Errorf("%s: %s without code and test evidence", r.ID, r.Status)
			}
			for _, ref := range e.Code {
				if err := witness(ref, false); err != nil {
					return fmt.Errorf("%s: %w", r.ID, err)
				}
			}
			for _, ref := range slices.Concat(e.Tests, e.Integration) {
				if err := witness(ref, true); err != nil {
					return fmt.Errorf("%s: %w", r.ID, err)
				}
			}
			for _, ref := range e.Integration {
				if !strings.HasPrefix(ref[strings.Index(ref, ":")+1:], "TestIntegration") {
					return fmt.Errorf("%s: %q is not a PostgreSQL integration test", r.ID, ref)
				}
			}
			switch r.Resolver {
			case "spell-cohort":
				if _, ok := CohortSpellByID(strings.TrimPrefix(r.ID, prefix+"spells/")); !ok {
					return fmt.Errorf("%s: the spell cohort no longer casts it", r.ID)
				}
			case "class-casting":
				// Bless casts through its own code for each class that lists it.
				if r.ID != "srd-5.2.1:content/spells/"+BlessSpell {
					return fmt.Errorf("%s: only Bless has a casting of its own", r.ID)
				}
			case "bounded-fixture":
				if r.Status != "partial" {
					return fmt.Errorf("%s: a bounded fixture is only partial", r.ID)
				}
			default:
				return fmt.Errorf("%s: unknown resolver %q", r.ID, r.Resolver)
			}
			if (r.Status == "partial") != (len(r.Gaps) > 0) {
				return fmt.Errorf("%s: partial records, and only they, name their gaps", r.ID)
			}
		case "unavailable":
			if r.Evidence != nil || r.Resolver != "" || len(r.Gaps) > 0 {
				return fmt.Errorf("%s: unavailable records cite no resolver", r.ID)
			}
		default:
			return fmt.Errorf("%s: unknown status %q", r.ID, r.Status)
		}
		if (r.Status == "supported") != (len(r.Owners) == 0) {
			return fmt.Errorf("%s: every unsupported record, and no supported one, needs an owner", r.ID)
		}
		for _, o := range r.Owners {
			ref := ownerRef(o.Issue, o.Item)
			if o.Tracker < 1 || (o.Issue < 1) == (o.Item == "") || !gate[ref] {
				return fmt.Errorf("%s: owner %s is malformed or does not block gate #279", r.ID, ref)
			}
			if o.Item != "" && (o.Tracker != m.QualificationGate.BlockedByTracker || !slices.Contains(followups[o.Item], r.ID)) {
				return fmt.Errorf("%s: follow-up %s does not list it", r.ID, o.Item)
			}
			owners[r.ID] = append(owners[r.ID], ref)
		}
	}
	if len(status) != len(data) {
		return fmt.Errorf("%d of %d spell records reconciled", len(status), len(data))
	}
	for item, ids := range followups {
		for _, id := range ids {
			if !slices.Contains(owners[id], item) {
				return fmt.Errorf("follow-up %s lists %s, which does not name it", item, id)
			}
		}
	}
	for s, n := range m.Counts.Records {
		if counts[s] != n {
			return fmt.Errorf("record count %s: %d, want %d", s, n, counts[s])
		}
	}

	// Keys: every required key appears once, with the status and owners its
	// records give it.
	uses := map[string][]string{}
	for _, r := range m.Records {
		for _, k := range r.RequiredMechanics {
			uses[k] = append(uses[k], r.ID)
		}
	}
	if len(uses) != len(m.MechanicKeys) {
		return fmt.Errorf("%d mechanic keys reconciled, data requires %d", len(m.MechanicKeys), len(uses))
	}
	keyCounts := map[string]int{}
	for k, ids := range uses {
		e, ok := m.MechanicKeys[k]
		if !ok {
			return fmt.Errorf("mechanic key %q is not reconciled", k)
		}
		var slugs []string
		want, supported, unavailable := []string{}, true, true
		for _, id := range ids {
			slugs = append(slugs, strings.TrimPrefix(id, prefix+"spells/"))
			supported = supported && status[id] == "supported"
			unavailable = unavailable && status[id] == "unavailable"
			for _, o := range owners[id] {
				if !slices.Contains(want, o) {
					want = append(want, o)
				}
			}
		}
		st := "partial"
		if supported {
			st = "supported"
		} else if unavailable {
			st = "unavailable"
		}
		var got []string
		for _, o := range e.Owners {
			got = append(got, fmt.Sprint(o))
		}
		slices.Sort(want)
		slices.Sort(got)
		if e.Status != st || !slices.Equal(e.Records, slugs) || !slices.Equal(got, want) {
			return fmt.Errorf("mechanic key %q: status %q, records or owners do not follow its records", k, e.Status)
		}
		keyCounts[st]++
	}
	for s, n := range m.Counts.MechanicKeys {
		if keyCounts[s] != n {
			return fmt.Errorf("key count %s: %d, want %d", s, n, keyCounts[s])
		}
	}
	return nil
}

func TestSpellReconciliation(t *testing.T) {
	repo := os.DirFS("../../..")
	raw, err := fs.ReadFile(repo, spellReconciliationPath)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	var m spellReconciliation
	if err := dec.Decode(&m); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("testdata/spells_[0-9]*.json")
	if err != nil || len(files) != 29 {
		t.Fatalf("want the 29 spell data batches, got %d (%v)", len(files), err)
	}
	data := map[string]SpellRecord{}
	for _, f := range files {
		file, err := os.Open(f)
		if err != nil {
			t.Fatal(err)
		}
		records, err := DecodeSpellRecords(file)
		file.Close()
		if err != nil {
			t.Fatal(f, err)
		}
		for _, r := range records.Records {
			data[r.ID] = r
		}
	}
	if len(data) != 339 {
		t.Fatalf("want 339 spell records, got %d", len(data))
	}
	if err := checkSpellReconciliation(repo, m, data); err != nil {
		t.Fatal(err)
	}

	// The checker refuses evidence that disappears and an unowned record.
	broken := m
	broken.Records = slices.Clone(m.Records)
	for i, r := range broken.Records {
		if r.Status == "supported" {
			e := *r.Evidence
			e.Code = []string{"internal/rules/srd521/spell_cohort.go:NoSuchSpell"}
			broken.Records[i].Evidence = &e
			break
		}
	}
	if checkSpellReconciliation(repo, broken, data) == nil {
		t.Fatal("missing code evidence passed")
	}
	broken.Records = slices.Clone(m.Records)
	broken.Records[0].Status, broken.Records[0].Gaps, broken.Records[0].Owners = "partial", []string{"It has a gap."}, nil
	if err := checkSpellReconciliation(repo, broken, data); err == nil || !strings.Contains(err.Error(), "owner") {
		t.Fatalf("an unowned record passed: %v", err)
	}
}
