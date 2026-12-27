package srd521

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// qualificationManifest is docs/investigations/qualification-gates.json: the
// finite prerequisite gates and the code and tests that witness each input.
type qualificationManifest struct {
	SchemaVersion int                           `json:"schema_version"`
	SourceSHA256  string                        `json:"source_sha256"`
	Attribution   string                        `json:"attribution"`
	About         string                        `json:"about"`
	Inputs        map[string]qualificationInput `json:"inputs"`
	// Shared rows witness several issues with the same code and tests.
	Shared []sharedQualification `json:"shared"`
	// Decisions are the items that only split work into other items.
	Decisions map[string]qualificationDecision `json:"decisions"`
	// Spells lists the issues each spell's reconciled record witnesses.
	Spells  map[string][]int    `json:"spells"`
	Gates   []qualificationGate `json:"gates"`
	Skipped []qualificationSkip `json:"skipped"`
}

type qualificationInput struct {
	Title       string   `json:"title"`
	PR          int      `json:"pr"`
	Outputs     []string `json:"outputs"`
	Code        []string `json:"code"`
	Tests       []string `json:"tests"`
	Integration []string `json:"integration"`
	Clients     []string `json:"clients"`
	Documents   []string `json:"documents"`
	// Offline says why an item has no PostgreSQL test: it holds source data
	// only, and its own acceptance criteria ask for offline tests.
	Offline string `json:"offline"`
}

// qualificationDecision is an item that supplied no output of its own. It
// counts once every item that it split off is witnessed, or is a decision too.
type qualificationDecision struct {
	Title string `json:"title"`
	// Document names the item and records what became of it.
	Document string `json:"document"`
	Children []int  `json:"children"`
	// Later names items it split off that are still open and that no gate here
	// consumes.
	Later []int `json:"later"`
}

type sharedQualification struct {
	Issues []int `json:"issues"`
	qualificationInput
}

type qualificationGate struct {
	Issue   int    `json:"issue"`
	Tracker int    `json:"tracker"`
	Title   string `json:"title"`
	Inputs  []int  `json:"inputs"`
	// Requires names gates whose qualified outputs this gate consumes; each
	// must itself qualify in the manifest.
	Requires []int `json:"requires"`
	// Scope is the scope file whose gates name the rosters; it defaults to the
	// Wizard scope.
	Scope string `json:"scope"`
	// Roster is the gate key in Scope whose fixture or body lists the exact
	// consumers.
	Roster string `json:"roster"`
	// Records is a reconciliation file whose every record this gate consumes:
	// it qualifies only while all of them are supported.
	Records   string `json:"records"`
	Consumers int    `json:"consumers"`
	Unblocks  string `json:"unblocks"`
}

const (
	wizardScopePath = "docs/investigations/issue-332-wizard-scope.json"
	// The Warlock gates are listed in the native proposal; its bodies, not a
	// fixture, name each roster.
	warlockScopePath = "docs/investigations/issue-331-native-proposal.json"
)

// rosterScope is the part of a scope file that names consumer rosters.
type rosterScope struct {
	Gates []struct {
		Key     string   `json:"key"`
		Title   string   `json:"title"`
		Depends []string `json:"depends"`
		Fixture string   `json:"fixture"`
		Body    string   `json:"body"`
	} `json:"gates"`
	Rosters map[string][]string `json:"finite_protocol_rosters"`
	// SpellOwners maps each Warlock consumed spell to its source keys.
	SpellOwners map[string][]string `json:"spell_owners"`
}

func loadRosterScope(repo fs.FS, path string) (rosterScope, error) {
	var scope rosterScope
	data, err := fs.ReadFile(repo, path)
	if err != nil {
		return scope, err
	}
	err = json.Unmarshal(data, &scope)
	return scope, err
}

func loadWizardScope(repo fs.FS) (rosterScope, error) { return loadRosterScope(repo, wizardScopePath) }

// gateRoster returns the consumer roster of a scope gate: its fixture's list,
// or, without a fixture, the comma-separated list its body gives.
func gateRoster(fixture, body string) ([]string, error) {
	if fixture != "" {
		return scopeRoster(fixture)
	}
	for _, marker := range []string{"leaf roster: ", "use this output: "} {
		if _, list, ok := strings.Cut(body, marker); ok {
			list, _, _ = strings.Cut(list, "\n")
			return strings.Split(strings.TrimSuffix(list, "."), ", "), nil
		}
	}
	return nil, fmt.Errorf("body names no roster")
}

// scopeRoster returns the consumer roster a scope gate's fixture lists.
func scopeRoster(fixture string) ([]string, error) {
	_, list, ok := strings.Cut(fixture, "roster: ")
	if !ok {
		// The advancement gate names its roster as "Exact22 consumers: [...]".
		_, list, ok = strings.Cut(fixture, " consumers: ")
	}
	if !ok {
		return nil, fmt.Errorf("fixture names no roster")
	}
	end := strings.Index(list, "]")
	if end < 0 {
		return nil, fmt.Errorf("unterminated roster")
	}
	var roster []string
	err := json.Unmarshal([]byte(list[:end+1]), &roster)
	return roster, err
}

type qualificationSkip struct {
	Issue   int      `json:"issue"`
	Tracker int      `json:"tracker"`
	Title   string   `json:"title"`
	Missing []string `json:"missing"`
}

func loadQualificationManifest(t *testing.T) qualificationManifest {
	t.Helper()
	data, err := os.ReadFile("../../../docs/investigations/qualification-gates.json")
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	var m qualificationManifest
	if err := dec.Decode(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

// goDeclarations lists a Go file's top-level names: functions, types,
// constants and variables, with methods as Type.Method.
func goDeclarations(repo fs.FS, path string) (map[string]bool, error) {
	src, err := fs.ReadFile(repo, path)
	if err != nil {
		return nil, err
	}
	file, err := parser.ParseFile(token.NewFileSet(), path, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			name := d.Name.Name
			if d.Recv != nil && len(d.Recv.List) == 1 {
				typ := d.Recv.List[0].Type
				if star, ok := typ.(*ast.StarExpr); ok {
					typ = star.X
				}
				if id, ok := typ.(*ast.Ident); ok {
					name = id.Name + "." + name
				}
			}
			names[name] = true
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					names[s.Name.Name] = true
				case *ast.ValueSpec:
					for _, n := range s.Names {
						names[n.Name] = true
					}
				}
			}
		}
	}
	return names, nil
}

// checkQualificationManifest refuses a gate whose inputs lack a runtime
// output contract: every input needs code, unit tests and PostgreSQL
// integration tests that exist, and every skip names what is missing. Source
// data needs a reason and a document in place of the PostgreSQL tests, and a
// decision needs all the items that it split off.
func checkQualificationManifest(repo fs.FS, m qualificationManifest) error {
	if m.SchemaVersion != 1 || m.SourceSHA256 != "8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87" || m.Attribution != "docs/srd-5.2.1-conformance.md" {
		return fmt.Errorf("source pin or attribution changed")
	}
	if _, err := fs.Stat(repo, m.Attribution); err != nil {
		return err
	}
	decls := map[string]map[string]bool{}
	symbol := func(ref string, test bool) error {
		path, name, ok := strings.Cut(ref, ":")
		if !ok || !strings.HasSuffix(path, ".go") || name == "" || test != strings.HasSuffix(path, "_test.go") || (test && !strings.HasPrefix(name, "Test")) {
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
	known := map[int]bool{}
	add := func(issue int) error {
		if issue < 1 || known[issue] {
			return fmt.Errorf("input #%d is not an issue or is witnessed twice", issue)
		}
		known[issue] = true
		return nil
	}
	witnessed := func(key string, in qualificationInput) error {
		if in.Title == "" || in.PR < 1 {
			return fmt.Errorf("input #%s needs a title and merged PR", key)
		}
		if len(in.Outputs) == 0 || len(in.Code) == 0 || len(in.Tests) == 0 || (len(in.Integration) == 0) != (in.Offline != "") {
			return fmt.Errorf("input #%s has no runtime output contract", key)
		}
		if in.Offline != "" && len(in.Documents) == 0 {
			return fmt.Errorf("input #%s holds source data without a document", key)
		}
		for _, ref := range in.Code {
			if err := symbol(ref, false); err != nil {
				return fmt.Errorf("input #%s: %w", key, err)
			}
		}
		for _, ref := range append(append([]string{}, in.Tests...), in.Integration...) {
			if err := symbol(ref, true); err != nil {
				return fmt.Errorf("input #%s: %w", key, err)
			}
		}
		for _, ref := range in.Integration {
			if !strings.HasPrefix(ref[strings.Index(ref, ":")+1:], "TestIntegration") {
				return fmt.Errorf("input #%s: %q is not a PostgreSQL integration test", key, ref)
			}
		}
		for _, path := range append(append([]string{}, in.Clients...), in.Documents...) {
			if _, err := fs.Stat(repo, path); err != nil {
				return fmt.Errorf("input #%s: %w", key, err)
			}
		}
		return nil
	}
	for key, in := range m.Inputs {
		n, err := strconv.Atoi(key)
		if err != nil {
			return fmt.Errorf("input %q is not an issue number", key)
		}
		if err := add(n); err != nil {
			return err
		}
		if err := witnessed(key, in); err != nil {
			return err
		}
	}
	for _, row := range m.Shared {
		if len(row.Issues) == 0 {
			return fmt.Errorf("shared row %q names no issue", row.Title)
		}
		for _, n := range row.Issues {
			if err := add(n); err != nil {
				return err
			}
		}
		if err := witnessed(strconv.Itoa(row.Issues[0]), row.qualificationInput); err != nil {
			return err
		}
	}
	if err := checkQualifiedSpells(repo, m.Spells, add); err != nil {
		return err
	}
	for _, d := range m.Decisions {
		if d.Title == "" || len(d.Children) == 0 {
			return fmt.Errorf("decision %q names no item that it split off", d.Title)
		}
		for _, n := range d.Children {
			if _, decision := m.Decisions[strconv.Itoa(n)]; !known[n] && !decision {
				return fmt.Errorf("decision %q split off #%d, which has no witness", d.Title, n)
			}
		}
		for _, n := range d.Later {
			if known[n] || slices.ContainsFunc(m.Gates, func(g qualificationGate) bool { return slices.Contains(g.Inputs, n) || slices.Contains(g.Requires, n) }) {
				return fmt.Errorf("decision %q calls #%d open, but the manifest consumes it", d.Title, n)
			}
		}
	}
	for key, d := range m.Decisions {
		n, err := strconv.Atoi(key)
		if err != nil {
			return fmt.Errorf("decision %q is not an issue number", key)
		}
		if err := add(n); err != nil {
			return err
		}
		text, err := fs.ReadFile(repo, d.Document)
		if err != nil {
			return fmt.Errorf("decision #%s: %w", key, err)
		}
		if !regexp.MustCompile(`#` + key + `\b`).Match(text) {
			return fmt.Errorf("decision #%s is not in %s", key, d.Document)
		}
	}
	seen := map[int]bool{}
	for _, g := range m.Gates {
		if g.Issue < 1 || seen[g.Issue] || g.Tracker < 1 || g.Title == "" || g.Consumers < 1 || g.Unblocks == "" || len(g.Inputs)+len(g.Requires) == 0 {
			return fmt.Errorf("gate #%d is incomplete or repeated", g.Issue)
		}
		seen[g.Issue] = true
		for _, n := range g.Inputs {
			if !known[n] {
				return fmt.Errorf("gate #%d consumes unknown input #%d", g.Issue, n)
			}
		}
	}
	scopes := map[string]rosterScope{}
	for _, g := range m.Gates {
		if g.Records != "" {
			if err := allSupported(repo, g.Records, g.Consumers); err != nil {
				return fmt.Errorf("gate #%d: %w", g.Issue, err)
			}
		}
		for _, n := range g.Requires {
			if n == g.Issue || !seen[n] {
				return fmt.Errorf("gate #%d requires #%d, which does not qualify here", g.Issue, n)
			}
		}
		if g.Roster == "" {
			continue
		}
		path := g.Scope
		if path == "" {
			path = wizardScopePath
		}
		scope, ok := scopes[path]
		if !ok {
			loaded, err := loadRosterScope(repo, path)
			if err != nil {
				return err
			}
			scope, scopes[path] = loaded, loaded
		}
		found := false
		for _, sg := range scope.Gates {
			if sg.Key != g.Roster {
				continue
			}
			found = true
			roster, err := gateRoster(sg.Fixture, sg.Body)
			if err != nil {
				return fmt.Errorf("gate #%d roster %q: %w", g.Issue, g.Roster, err)
			}
			if sg.Title != g.Title || len(roster) != g.Consumers {
				return fmt.Errorf("gate #%d does not match scope gate %q: %d consumers, title %q", g.Issue, g.Roster, len(roster), sg.Title)
			}
		}
		if !found {
			return fmt.Errorf("gate #%d names unknown roster %q", g.Issue, g.Roster)
		}
	}
	for _, s := range m.Skipped {
		if s.Issue < 1 || seen[s.Issue] || s.Tracker < 1 || s.Title == "" || len(s.Missing) == 0 {
			return fmt.Errorf("skipped #%d must name its missing outputs and not also qualify", s.Issue)
		}
		seen[s.Issue] = true
	}
	return nil
}

// checkQualifiedSpells checks the issues of each spell: the spell's reconciled
// record is supported, with code, unit and integration tests that
// TestSpellReconciliation checks, and a published issue is one of that spell's.
func checkQualifiedSpells(repo fs.FS, spells map[string][]int, add func(int) error) error {
	var records struct {
		Records []struct {
			ID       string `json:"id"`
			Status   string `json:"status"`
			Evidence *struct{ Code, Tests, Integration []string }
		}
	}
	if err := readRepoJSON(repo, "docs/investigations/issue-277-spell-reconciliation.json", &records); err != nil {
		return err
	}
	played := map[string]bool{}
	for _, r := range records.Records {
		e := r.Evidence
		played[r.ID[strings.LastIndex(r.ID, "/")+1:]] = r.Status == "supported" && e != nil && len(e.Code) > 0 && len(e.Tests) > 0 && len(e.Integration) > 0
	}
	keys, err := publishedKeys(repo)
	if err != nil {
		return err
	}
	owner := map[int]string{}
	for key, issue := range keys {
		_, owner[issue], _ = strings.Cut(key, ":")
	}
	plain := func(s string) string { return strings.ReplaceAll(s, "-", "") }
	for spell, issues := range spells {
		if !played[spell] || len(issues) == 0 {
			return fmt.Errorf("spell %q has no supported record with code, unit and integration tests, or no issue", spell)
		}
		for _, n := range issues {
			if err := add(n); err != nil {
				return err
			}
			if key := owner[n]; key != "" && !strings.HasPrefix(plain(key), "spell"+plain(spell)) {
				return fmt.Errorf("#%d is published as %q, not %s", n, key, spell)
			}
		}
	}
	return nil
}

// allSupported refuses a reconciliation file with a record that isn't supported,
// or with another number of records than the gate consumes.
func allSupported(repo fs.FS, path string, records int) error {
	var file struct {
		Records []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"records"`
	}
	if err := readRepoJSON(repo, path, &file); err != nil {
		return err
	}
	if len(file.Records) != records {
		return fmt.Errorf("%s holds %d records, not %d", path, len(file.Records), records)
	}
	for _, r := range file.Records {
		if r.Status != "supported" {
			return fmt.Errorf("%s is %s", r.ID, r.Status)
		}
	}
	return nil
}

func readRepoJSON(repo fs.FS, path string, v any) error {
	data, err := fs.ReadFile(repo, path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// publishedKeys are the issues of the Sorcerer (330), Warlock (331) and Wizard
// (332) scopes by "scope:key".
func publishedKeys(repo fs.FS) (map[string]int, error) {
	var registry struct {
		Nodes map[string]struct {
			Number int `json:"number"`
		} `json:"nodes"`
	}
	if err := readRepoJSON(repo, "docs/investigations/issue-331-verified-registry.json", &registry); err != nil {
		return nil, err
	}
	keys := map[string]int{}
	for key, node := range registry.Nodes {
		keys[key] = node.Number
	}
	return keys, nil
}

// publishedGate is a gate as its scope file publishes it.
type publishedGate struct {
	Title    string
	Blockers []int
}

// publishedGates reads the gates and their blockers from the scope files.
func publishedGates(repo fs.FS) (map[int]publishedGate, error) {
	keys, err := publishedKeys(repo)
	if err != nil {
		return nil, err
	}
	type published struct {
		Issue         int      `json:"issue"`
		Key           string   `json:"key"`
		Title         string   `json:"title"`
		Depends       []string `json:"depends"`
		Prerequisites []int    `json:"prerequisites"`
		Blockers      []int    `json:"blocked_by_issues"`
		// Native lists GitHub's own blockers, of which it keeps at most 100.
		Native []int `json:"native_blocked_by"`
	}
	gates := map[int]publishedGate{}
	for _, file := range []struct{ path, scope string }{
		{"docs/investigations/issue-330-sorcerer-scope.json", "330"},
		{warlockScopePath, "331"},
		{wizardScopePath, "332"},
		{"docs/investigations/issue-324-druid-scope.json", ""},
		{"docs/investigations/issue-328-ranger-scope.json", ""},
		{"docs/investigations/issue-327-paladin-scope.json", ""},
		{"docs/investigations/issue-329-rogue-scope.json", ""},
		{"docs/investigations/issue-326-monk-scope.json", ""},
		{"docs/investigations/issue-323-cleric-scope.json", ""},
		{"docs/investigations/issue-325-fighter-scope.json", ""},
		{"docs/investigations/issue-321-barbarian-scope.json", ""},
		{"docs/investigations/issue-322-bard-scope.json", ""},
		{"docs/investigations/issue-277-spell-reconciliation.json", ""},
	} {
		var scope struct {
			Gates, Tasks []published
			Published    []published `json:"published_issues"`
			Subordinate  []published `json:"subordinate_gates"`
			Gate         published   `json:"qualification_gate"`
			// The Bard scope names its gate, which waits for every issue it
			// lists and every one it reuses.
			GateIssue int             `json:"gate_issue"`
			GateTitle string          `json:"gate_title"`
			Reused    []int           `json:"reused_terminals"`
			Issues    json.RawMessage `json:"issues"`
		}
		if err := readRepoJSON(repo, file.path, &scope); err != nil {
			return nil, err
		}
		own := map[string]int{}
		for _, g := range slices.Concat(scope.Gates, scope.Tasks) {
			own[g.Key] = g.Issue
		}
		all := slices.Concat(scope.Gates, scope.Published, scope.Subordinate)
		if scope.Gate.Issue != 0 {
			all = append(all, scope.Gate)
		}
		if scope.GateIssue != 0 {
			gate := published{Issue: scope.GateIssue, Title: scope.GateTitle, Blockers: scope.Reused}
			var listed []published
			if err := json.Unmarshal(scope.Issues, &listed); err != nil {
				return nil, err
			}
			for _, row := range listed {
				gate.Blockers = append(gate.Blockers, row.Issue)
			}
			all = append(all, gate)
		}
		// The Warlock scope lists the gates of single features among its tasks.
		for _, task := range scope.Tasks {
			if file.scope != "" && strings.HasPrefix(task.Title, "Qualify ") {
				all = append(all, task)
			}
		}
		for _, g := range all {
			issue := g.Issue
			if file.scope != "" {
				issue = keys[file.scope+":"+g.Key]
			}
			blockers := slices.Concat(g.Blockers, g.Native)
			if blockers == nil {
				blockers = slices.Clone(g.Prerequisites)
				for _, d := range g.Depends {
					n, err := strconv.Atoi(d)
					switch {
					case err == nil:
					case strings.Contains(d, ":"):
						n = keys[d]
					case file.scope == "":
						n = own[d]
					default:
						n = keys[file.scope+":"+d]
						// The Sorcerer aggregate names the other two casters' outputs.
						if n == 0 {
							n = keys[map[string]string{"warlock-shared-output": "331:shared-output", "wizard-shared-output": "332:shared-output"}[d]]
						}
					}
					blockers = append(blockers, n)
				}
			}
			// The decisions #320 to #332 and the issues #333 to #336, which split
			// work into others, supply no output.
			blockers = slices.DeleteFunc(blockers, func(n int) bool { return n >= 320 && n <= 336 })
			slices.Sort(blockers)
			gates[issue] = publishedGate{g.Title, slices.Compact(blockers)}
		}
	}
	return gates, nil
}

// matchesScope reports a gate that consumes other issues than its scope file
// publishes. A gate may restate the inputs of the gates it requires.
func matchesScope(g qualificationGate, gates []qualificationGate, published map[int]publishedGate) error {
	want, ok := published[g.Issue]
	if !ok {
		return fmt.Errorf("gate #%d is in no scope file", g.Issue)
	}
	blockers := want.Blockers
	if g.Issue == 1738 {
		// Its scope names the whole Warlock grant record (#430). The gate names
		// the two outputs it reads: the source grants and choices (#1486) and
		// the Pact of the Blade bond (#1530).
		blockers = []int{1486, 1530}
	}
	restated := map[int]bool{}
	for _, r := range gates {
		if slices.Contains(g.Requires, r.Issue) {
			for _, n := range r.Inputs {
				restated[n] = !slices.Contains(blockers, n)
			}
		}
	}
	got := slices.Concat(g.Inputs, g.Requires)
	got = slices.DeleteFunc(got, func(n int) bool { return restated[n] })
	slices.Sort(got)
	if g.Title != want.Title || !slices.Equal(got, blockers) {
		return fmt.Errorf("gate #%d %q consumes %v, but its scope publishes %q with %v", g.Issue, g.Title, got, want.Title, blockers)
	}
	return nil
}

func TestQualificationGates(t *testing.T) {
	repo := os.DirFS("../../..")
	m := loadQualificationManifest(t)
	if err := checkQualificationManifest(repo, m); err != nil {
		t.Fatal(err)
	}
	published, err := publishedGates(repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range m.Gates {
		if err := matchesScope(g, m.Gates, published); err != nil {
			t.Error(err)
		}
	}

	// The three Wizard execution consumer gates consume only the qualified
	// execution-output #2041, and their rosters partition its 192 consumers
	// in order, without overlap.
	scope, err := loadWizardScope(repo)
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string][]string{}
	for _, sg := range scope.Gates {
		if strings.HasPrefix(sg.Key, "execution-consumers-") && fmt.Sprint(sg.Depends) != "[execution-output]" {
			t.Errorf("scope gate %s depends on %v", sg.Key, sg.Depends)
		}
		if strings.HasPrefix(sg.Key, "casting-consumers-") && fmt.Sprint(sg.Depends) != "[casting-output]" {
			t.Errorf("scope gate %s depends on %v", sg.Key, sg.Depends)
		}
		if roster, err := gateRoster(sg.Fixture, sg.Body); err == nil {
			byKey[sg.Key] = roster
		}
	}
	// The Wizard consumer gates of each output consume only that qualified
	// output, and their rosters partition its roster in order, without overlap.
	for _, family := range []struct {
		name   string
		output int
		gates  []int
		size   int
	}{{"execution", 2041, []int{2042, 2043, 2044}, 192}, {"casting", 2008, []int{2038, 2039, 2040}, 183}} {
		var consumers []string
		for i, n := range family.gates {
			var gate *qualificationGate
			for j := range m.Gates {
				if m.Gates[j].Issue == n {
					gate = &m.Gates[j]
				}
			}
			roster := fmt.Sprintf("%s-consumers-%d", family.name, i+1)
			if gate == nil || fmt.Sprint(gate.Requires) != fmt.Sprintf("[%d]", family.output) || gate.Roster != roster {
				t.Fatalf("gate #%d must require #%d and name roster %s", n, family.output, roster)
			}
			consumers = append(consumers, byKey[gate.Roster]...)
		}
		all := scope.Rosters[family.name]
		if len(all) != family.size || fmt.Sprint(consumers) != fmt.Sprint(all) {
			t.Errorf("Wizard %s consumer rosters %d do not partition the %d-entry %s roster", family.name, len(consumers), len(all), family.name)
		}
		unique := map[string]bool{}
		for _, c := range consumers {
			unique[c] = true
		}
		if len(unique) != len(consumers) {
			t.Errorf("Wizard %s consumer rosters overlap", family.name)
		}
	}

	// The Warlock gates match the proposal's titles. Both output gates have the
	// 244 execution consumers, and cohort 1 consumes both outputs and lists the
	// first 90 of those consumers, without overlap.
	warlock, err := loadRosterScope(repo, warlockScopePath)
	if err != nil {
		t.Fatal(err)
	}
	gate := func(issue int) qualificationGate {
		for _, g := range m.Gates {
			if g.Issue == issue {
				return g
			}
		}
		t.Fatalf("gate #%d does not qualify", issue)
		return qualificationGate{}
	}
	// #1095 must cover each published Rogue row exactly once, including
	// later entry. A list of 21 valid but unrelated inputs is insufficient.
	var rogue struct {
		Published []struct {
			Issue    int    `json:"issue"`
			Key      string `json:"key"`
			Title    string `json:"title"`
			Blockers []int  `json:"blocked_by_issues"`
		} `json:"published_issues"`
	}
	data, err := fs.ReadFile(repo, "docs/investigations/issue-329-rogue-scope.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &rogue); err != nil {
		t.Fatal(err)
	}
	levels := gate(1095)
	seen := map[int]bool{}
	for _, row := range rogue.Published {
		if row.Issue == levels.Issue {
			if row.Key != "levels" || row.Title != levels.Title || !slices.Equal(row.Blockers, levels.Inputs) || levels.Consumers != len(row.Blockers) || levels.Tracker != 2158 {
				t.Fatalf("Rogue gate differs from published levels: %+v", levels)
			}
		} else if i := slices.Index(levels.Inputs, row.Issue); i >= 0 {
			key := fmt.Sprintf("level-%d", i+1)
			if i == 20 {
				key = "later-1"
			}
			if row.Key != key || row.Title != m.Inputs[strconv.Itoa(row.Issue)].Title {
				t.Errorf("Rogue row #%d does not match %s", row.Issue, key)
			}
		} else {
			continue
		}
		if seen[row.Issue] {
			t.Errorf("duplicate Rogue row #%d", row.Issue)
		}
		seen[row.Issue] = true
	}
	if len(seen) != 22 {
		t.Fatalf("missing Rogue gate or input: %v", seen)
	}

	scopeGate := func(title string) (string, []string, []string) {
		for _, sg := range warlock.Gates {
			if sg.Title == title {
				roster, _ := gateRoster(sg.Fixture, sg.Body)
				return sg.Key, sg.Depends, roster
			}
		}
		t.Fatalf("no Warlock scope gate titled %q", title)
		return "", nil, nil
	}
	var executionRoster []string
	for _, n := range []int{1732, 1736} {
		g := gate(n)
		key, depends, roster := scopeGate(g.Title)
		if len(depends) != 0 || (n == 1732 && len(roster) != 244) || g.Consumers != 244 {
			t.Errorf("Warlock gate #%d (%s): %d consumers, depends %v, roster %d, want 244", n, key, g.Consumers, depends, len(roster))
		}
		if n == 1732 {
			executionRoster = roster
		}
	}
	// The three execution cohorts each consume both outputs, and their
	// rosters partition the 244 execution consumers in order.
	var cohorts []string
	for _, n := range []int{1733, 1734, 1735} {
		cohort := gate(n)
		cohortKey, depends, cohortRoster := scopeGate(cohort.Title)
		var required []string
		for _, r := range cohort.Requires {
			key, _, _ := scopeGate(gate(r).Title)
			required = append(required, key)
		}
		slices.Sort(required)
		if cohortKey != cohort.Roster || fmt.Sprint(cohort.Requires) != "[1732 1736]" || !slices.Equal(depends, required) {
			t.Errorf("Warlock cohort %s depends on %v but requires %v (%v)", cohortKey, depends, cohort.Requires, required)
		}
		cohorts = append(cohorts, cohortRoster...)
	}
	if !slices.Equal(cohorts, executionRoster) || len(slices.Compact(slices.Sorted(slices.Values(cohorts)))) != 244 {
		t.Errorf("Warlock cohort rosters %d do not partition the %d-entry execution roster", len(cohorts), len(executionRoster))
	}
	// The casting gate consumes the four shared casting seams #1447-#1450 for
	// exactly the proposal's 117 Warlock consumed spells.
	casting := gate(1737)
	if key, depends, _ := scopeGate(casting.Title); key != "casting-output" || fmt.Sprint(depends) != "[330:cast-components 330:cast-cost-privacy 330:cast-long-ritual 330:effect-time-span-stack]" || casting.Scope != warlockScopePath || casting.Consumers != len(warlock.SpellOwners) || casting.Consumers != 117 {
		t.Errorf("Warlock casting gate %s depends on %v: %d consumers, %d spell owners", key, depends, casting.Consumers, len(warlock.SpellOwners))
	}

	// The provenance gate's consumers are exactly the proposal's tasks that
	// depend on its output.
	provenance := gate(1738)
	var proposal struct {
		Tasks []struct {
			Depends []string `json:"depends"`
		} `json:"tasks"`
	}
	raw, err := fs.ReadFile(repo, warlockScopePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &proposal); err != nil {
		t.Fatal(err)
	}
	dependents := 0
	for _, task := range proposal.Tasks {
		if slices.Contains(task.Depends, "provenance-output") {
			dependents++
		}
	}
	if key, _, _ := scopeGate(provenance.Title); key != "provenance-output" || provenance.Consumers != dependents || dependents != 30 {
		t.Errorf("Warlock provenance gate %s: %d consumers, %d dependent tasks", key, provenance.Consumers, dependents)
	}

	// Each violation is rejected on its own. The roster cases change a Warlock
	// cohort gate, which names a roster in its own scope.
	cohort := func(m *qualificationManifest) *qualificationGate {
		return &m.Gates[slices.IndexFunc(m.Gates, func(g qualificationGate) bool { return g.Issue == 1735 })]
	}
	for name, mutate := range map[string]func(*qualificationManifest){
		"missing test": func(m *qualificationManifest) {
			in := m.Inputs["65"]
			in.Tests = []string{"internal/rules/srd521/attack_test.go:TestNoSuchAttack"}
			m.Inputs["65"] = in
		},
		"missing code": func(m *qualificationManifest) {
			in := m.Inputs["353"]
			in.Code = []string{"internal/rules/srd521/concentration_events.go:NoSuchResolver"}
			m.Inputs["353"] = in
		},
		"no integration": func(m *qualificationManifest) {
			in := m.Inputs["64"]
			in.Integration = nil
			m.Inputs["64"] = in
		},
		"unit test as integration": func(m *qualificationManifest) {
			in := m.Inputs["61"]
			in.Integration = []string{"internal/rules/srd521/check_test.go:TestResolveCheck"}
			m.Inputs["61"] = in
		},
		"offline item with an integration test": func(m *qualificationManifest) {
			in := m.Inputs["64"]
			in.Offline = "It holds source data only."
			m.Inputs["64"] = in
		},
		"offline item without a document": func(m *qualificationManifest) {
			in := m.Inputs["194"]
			in.Documents = nil
			m.Inputs["194"] = in
		},
		"offline item without a reason": func(m *qualificationManifest) {
			in := m.Inputs["194"]
			in.Offline = ""
			m.Inputs["194"] = in
		},
		"decision without its items": func(m *qualificationManifest) {
			d := m.Decisions["181"]
			d.Children = nil
			m.Decisions["181"] = d
		},
		"decision with an item left": func(m *qualificationManifest) {
			d := m.Decisions["181"]
			d.Children = append(slices.Clone(d.Children), 183)
			m.Decisions["181"] = d
		},
		"decision that its document does not name": func(m *qualificationManifest) {
			d := m.Decisions["181"]
			d.Document = "docs/spell-records.md"
			m.Decisions["181"] = d
		},
		"decision that calls a witnessed item open": func(m *qualificationManifest) {
			d := m.Decisions["272"]
			d.Later = append(slices.Clone(d.Later), 2066)
			m.Decisions["272"] = d
		},
		"gate without every record": func(m *qualificationManifest) {
			i := slices.IndexFunc(m.Gates, func(g qualificationGate) bool { return g.Issue == 279 })
			m.Gates[i].Consumers--
		},
		"gate with a record that isn't supported": func(m *qualificationManifest) {
			i := slices.IndexFunc(m.Gates, func(g qualificationGate) bool { return g.Issue == 279 })
			m.Gates[i].Records, m.Gates[i].Consumers = "docs/investigations/issue-278-item-reconciliation.json", 513
		},
		"decision and input": func(m *qualificationManifest) {
			m.Decisions["65"] = m.Decisions["181"]
		},
		"missing client": func(m *qualificationManifest) {
			in := m.Inputs["66"]
			in.Clients = []string{"frontend/tests/NoSuch.test.tsx"}
			m.Inputs["66"] = in
		},
		"unknown input": func(m *qualificationManifest) { m.Gates[0].Inputs = append(m.Gates[0].Inputs, 99999) },
		"repeated gate": func(m *qualificationManifest) { m.Gates = append(m.Gates, m.Gates[0]) },
		"skip without missing outputs": func(m *qualificationManifest) {
			m.Skipped[0].Missing = nil
		},
		"skipped and qualified": func(m *qualificationManifest) {
			m.Skipped = append(m.Skipped, qualificationSkip{Issue: m.Gates[0].Issue, Tracker: 1, Title: "x", Missing: []string{"x"}})
		},
		"source pin": func(m *qualificationManifest) { m.SourceSHA256 = "0" },
		"required gate not qualified": func(m *qualificationManifest) {
			cohort(m).Requires = []int{630}
		},
		"gate requires itself": func(m *qualificationManifest) {
			g := cohort(m)
			g.Requires = []int{g.Issue}
		},
		"unknown scope": func(m *qualificationManifest) {
			cohort(m).Scope = "docs/investigations/no-such-scope.json"
		},
		"roster in the wrong scope": func(m *qualificationManifest) {
			cohort(m).Scope = wizardScopePath
		},
		"roster title":             func(m *qualificationManifest) { cohort(m).Title += " x" },
		"roster count":             func(m *qualificationManifest) { cohort(m).Consumers++ },
		"shared row without tests": func(m *qualificationManifest) { m.Shared[0].Tests = nil },
		"shared row without issues": func(m *qualificationManifest) {
			m.Shared[0].Issues = nil
		},
		"issue in two shared rows": func(m *qualificationManifest) {
			m.Shared[1].Issues = append(m.Shared[1].Issues, m.Shared[0].Issues[0])
		},
		"spell issue in an input": func(m *qualificationManifest) {
			m.Spells["fireball"] = append(m.Spells["fireball"], 65)
		},
		"issue of another spell": func(m *qualificationManifest) {
			m.Spells["fireball"], m.Spells["fly"] = m.Spells["fly"], m.Spells["fireball"]
		},
		"unknown spell":        func(m *qualificationManifest) { m.Spells["no-such-spell"] = []int{99999} },
		"spell without issues": func(m *qualificationManifest) { m.Spells["fireball"] = nil },
		"unknown roster":       func(m *qualificationManifest) { cohort(m).Roster = "execution-consumers-9" },
	} {
		bad := loadQualificationManifest(t)
		mutate(&bad)
		if err := checkQualificationManifest(repo, bad); err == nil {
			t.Errorf("%s accepted", name)
		}
	}

	// A gate that leaves out one of its published blockers, or adds an issue
	// that its scope does not name, is rejected.
	for _, change := range []func(*qualificationGate){
		func(g *qualificationGate) { g.Inputs = g.Inputs[1:] },
		func(g *qualificationGate) { g.Inputs = append(g.Inputs, 65) },
		func(g *qualificationGate) { g.Title += " x" },
		func(g *qualificationGate) { g.Issue = 99999 },
	} {
		g := gate(1459)
		g.Inputs = slices.Clone(g.Inputs)
		change(&g)
		if err := matchesScope(g, m.Gates, published); err == nil {
			t.Errorf("gate #%d %q with %v accepted", g.Issue, g.Title, g.Inputs)
		}
	}
}
