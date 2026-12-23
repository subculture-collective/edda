// Package prompt provides embedded system prompts for the edda LLM.
package prompt

import _ "embed"

// GameMaster is the system prompt that instructs the LLM how to behave as
// a tabletop RPG game master. It covers narrative voice, tool usage, choice
// presentation, combat, pacing, consistency, and dice-rolling guidelines.
//
//go:embed gamemaster.txt
var GameMaster string

// GameMasterSRD is the storyteller's system prompt for an SRD 5.2.1 campaign.
// There the rules engine owns the character and every roll, so the storyteller
// asks for checks and leaves everything the sheet resolves to the sheet.
//
//go:embed gamemaster_srd.txt
var GameMasterSRD string
