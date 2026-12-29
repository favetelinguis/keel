package keel

import "embed"

// SkillsFS holds the embedded adapted Matt Pocock skills under skills/.
//
//go:embed skills
var SkillsFS embed.FS

// AgentsSteeringTemplate holds the zero-Markdown AGENTS.md steering template.
//
//go:embed templates/AGENTS-STEERING.md
var AgentsSteeringTemplate string

// NoticeText holds the MIT third-party attribution notice for embedded skills.
//
//go:embed NOTICE
var NoticeText string
