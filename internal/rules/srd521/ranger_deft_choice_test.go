package srd521

import (
	"slices"
	"testing"
)

func TestDeftExplorerAtomicChoiceOwnership(t *testing.T) {
	f := rangerBuild(t, 2)
	sheet := f.sheet()
	entry := "deft-explorer/stealth/language-elvish/language-sylvan"
	for _, bad := range []string{"deft-explorer/history/language-elvish/language-sylvan", "deft-explorer/stealth/language-common/language-sylvan", "deft-explorer/stealth/language-elvish/language-elvish", "deft-explorer/stealth/language-unknown/language-sylvan"} {
		if _, _, err := ResolveRangerDeftChoice(&f.build, sheet, bad); err == nil || len(f.build.Expertise) != 0 || len(f.build.Features.DeftLanguages) != 0 {
			t.Fatal("bad choice", bad)
		}
	}
	receipt, next, err := ResolveRangerDeftChoice(&f.build, sheet, entry)
	if err != nil || !slices.Contains(receipt.SourceIDs, deftExplorerSource) || !slices.Contains(receipt.SourceIDs, languageTableSource) || !slices.Equal(next.Expertise, []string{"stealth"}) || !slices.Equal(next.Features.DeftLanguages, []string{"Elvish", "Sylvan"}) || len(f.build.Expertise) != 0 || len(f.build.Features.DeftLanguages) != 0 {
		t.Fatalf("preview: %+v %+v %v", receipt, next, err)
	}
	f.build = *next
	sheet = f.sheet()
	if len(DeftChoiceOptions(&f.build, sheet)) != 0 {
		t.Fatal("repeat offered")
	}
	terms := sheet.Skills["stealth"].Derivation
	if !slices.ContainsFunc(terms, func(term Term) bool { return term.SourceID == deftExplorerSource && term.Value == 4 }) {
		t.Fatalf("source terms: %v", terms)
	}
	low := rangerBuild(t, 1)
	if len(DeftChoiceOptions(&low.build, low.sheet())) != 0 {
		t.Fatal("level 1 offered")
	}
}
