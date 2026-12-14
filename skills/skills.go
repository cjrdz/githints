// Package skills embeds the githints agent skill: skills/githints/SKILL.md,
// in the Agent Skills format (a folder holding SKILL.md with name and
// description front matter). It is the third copy of the agent guidance,
// beside the MCP server's instructions and the AGENTS.md block;
// TestInstructionsAndAgentsBlockNameTheSameTools keeps all three naming
// every tool. `githints setup` installs it for a client the user names, and
// `doctor` and `upgrade` compare an installed copy with this one. The Claude
// Code plugin in plugins/githints carries a byte-identical copy
// (TestPluginCarriesThisSkill).
package skills

import _ "embed"

// Name is the skill's directory name and its front-matter name.
const Name = "githints"

// Githints is the content of skills/githints/SKILL.md.
//
//go:embed githints/SKILL.md
var Githints []byte
