//go:build integration

package game

import "git.subcult.tv/subculture-collective/edda/internal/rules/srd521"

// RegisterTestCraftProcedure adds a test-only procedure until the returned
// function is called. Only integration test builds have it, so it grants no
// production availability.
func RegisterTestCraftProcedure(p srd521.CraftProcedure) (restore func()) {
	before := testCraftProcedures
	testCraftProcedures = append(testCraftProcedures, p)
	return func() { testCraftProcedures = before }
}
