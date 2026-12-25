// Package skills holds the instructions for AI agents that ship with birdcp.
package skills

import _ "embed" // for the skill text

// Birdcp is the skill that teaches agents to use this version of birdcp.
//
//go:embed birdcp/SKILL.md
var Birdcp string
