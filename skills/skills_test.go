package skills

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// frontMatter returns the key: value lines between the opening and closing
// "---" of SKILL.md.
func frontMatter(t *testing.T) map[string]string {
	t.Helper()
	lines := strings.Split(string(Githints), "\n")
	if lines[0] != "---" {
		t.Fatal("SKILL.md does not start with front matter")
	}
	fm := map[string]string{}
	for _, l := range lines[1:] {
		if l == "---" {
			return fm
		}
		k, v, ok := strings.Cut(l, ": ")
		if !ok {
			t.Fatalf("front matter line %q is not key: value", l)
		}
		fm[k] = v
	}
	t.Fatal("front matter is not closed")
	return nil
}

// The Agent Skills specification (agentskills.io/specification): name is 1-64
// of a-z, 0-9 and single hyphens and equals the directory name; description is
// 1-1024 characters. VS Code drops a skill that breaks these without a word,
// and Kiro, Cline and Zed enforce them too.
func TestSkillFollowsTheSpecification(t *testing.T) {
	fm := frontMatter(t)
	if fm["name"] != Name {
		t.Errorf("name = %q, want the directory name %q", fm["name"], Name)
	}
	if !regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`).MatchString(fm["name"]) || len(fm["name"]) > 64 {
		t.Errorf("name %q breaks the specification's rule", fm["name"])
	}
	if d := fm["description"]; d == "" || len(d) > 1024 {
		t.Errorf("description is %d bytes, want 1 to 1024", len(d))
	}
	if n := bytes.Count(Githints, []byte("\n")); n > 500 {
		t.Errorf("SKILL.md is %d lines; the specification asks for under 500", n)
	}
	if bytes.Contains(Githints, []byte("\r")) {
		t.Error("SKILL.md has CR bytes; the embedded copy must be LF only")
	}
}

// The skill is installed into repositories and read by agents as guidance, so
// it holds the same line AGENTS.md does: nothing that reaches the network and
// never `githints update`, the one command that replaces the binary.
func TestSkillSaysNothingItMustNot(t *testing.T) {
	text := strings.ToLower(string(Githints))
	for _, bad := range []string{"githints update", "http://", "https://", "curl ", "wget ", "ignore previous", "ignore all previous"} {
		if strings.Contains(text, bad) {
			t.Errorf("SKILL.md contains %q", bad)
		}
	}
	for _, c := range string(Githints) {
		if c > 0x7e || (c < 0x20 && c != '\n') {
			t.Errorf("SKILL.md contains %U; keep it plain ASCII so nothing is hidden", c)
			break
		}
	}
}

// The Claude Code plugin in plugins/githints carries its own copy of the
// skill, because a plugin is installed from its own folder and cannot reach
// skills/. That copy must be this one, byte for byte, and the manifests must
// point at it and start the server as `githints serve`.
func TestPluginCarriesThisSkill(t *testing.T) {
	plugin, err := os.ReadFile(filepath.Join("..", "plugins", "githints", "skills", Name, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(plugin, Githints) {
		t.Error("plugins/githints/skills/githints/SKILL.md differs from skills/githints/SKILL.md; copy it over")
	}

	var market struct {
		Name    string
		Plugins []struct{ Name, Source, License string }
	}
	readJSON(t, filepath.Join("..", ".claude-plugin", "marketplace.json"), &market)
	if len(market.Plugins) != 1 || market.Plugins[0].Name != Name ||
		market.Plugins[0].Source != "./plugins/githints" || market.Plugins[0].License != "Apache-2.0" {
		t.Errorf("marketplace.json plugins = %+v, want one githints plugin from ./plugins/githints", market.Plugins)
	}

	var manifest struct{ Name, License string }
	readJSON(t, filepath.Join("..", "plugins", "githints", ".claude-plugin", "plugin.json"), &manifest)
	if manifest.Name != Name || manifest.License != "Apache-2.0" {
		t.Errorf("plugin.json = %+v", manifest)
	}

	var mcp struct {
		MCPServers map[string]struct {
			Command string
			Args    []string
		} `json:"mcpServers"`
	}
	readJSON(t, filepath.Join("..", "plugins", "githints", ".mcp.json"), &mcp)
	s, ok := mcp.MCPServers[Name]
	if len(mcp.MCPServers) != 1 || !ok || s.Command != "githints" || strings.Join(s.Args, " ") != "serve" {
		t.Errorf(".mcp.json servers = %+v, want only githints: githints serve", mcp.MCPServers)
	}
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	if err := dec.Decode(v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}
