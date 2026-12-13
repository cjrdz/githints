// Package doctor implements the doctor CLI command.
package doctor

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/cjrdz/githints/internal/cli/core"
	"github.com/cjrdz/githints/internal/cli/mcpcfg"
	"github.com/cjrdz/githints/internal/config"
	"github.com/cjrdz/githints/internal/gitutil"
	"github.com/cjrdz/githints/internal/index"
	"github.com/cjrdz/githints/internal/index/lang"
	"github.com/cjrdz/githints/internal/integrity"
	"github.com/cjrdz/githints/internal/managed"
	"github.com/cjrdz/githints/internal/risk"
	"github.com/cjrdz/githints/internal/safefs"
	"github.com/cjrdz/githints/internal/store"
	"github.com/cjrdz/githints/internal/textsafe"
)

// Level orders doctor results; Fail makes doctor exit non-zero.
type Level int

const (
	LevelOK Level = iota
	LevelWarn
	LevelFail
)

func (l Level) String() string {
	return [...]string{"ok  ", "warn", "FAIL"}[l]
}

// Result is one doctor check.
type Result struct {
	Level  Level
	Name   string
	Detail string
	Fix    string
}

// Run checks everything githints depends on and says how to fix what is wrong.
func Run() error {
	results := runChecks()
	failed := 0
	for _, r := range results {
		fmt.Printf("%s  %-10s %s\n", r.Level, r.Name, r.Detail)
		if r.Fix != "" && r.Level != LevelOK {
			fmt.Printf("            fix: %s\n", r.Fix)
		}
		if r.Level == LevelFail {
			failed++
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d check(s) failed", failed)
	}
	return nil
}

func runChecks() []Result {
	var out []Result
	add := func(level Level, name, detail, fix string) {
		out = append(out, Result{level, name, detail, fix})
	}

	gitPath, err := exec.LookPath("git")
	if err != nil {
		add(LevelFail, "git", "git is not on PATH", "install git; githints shells out to it for everything")
		return out
	}
	gitVersion, _ := exec.Command(gitPath, "--version").Output()
	add(LevelOK, "git", strings.TrimSpace(string(gitVersion)), "")

	root, err := gitutil.RepoRoot()
	if err != nil {
		add(LevelFail, "repo", "not inside a git repository", "cd into the repository, or run `git init`")
		return out
	}
	add(LevelOK, "repo", root, "")

	dbPath := filepath.Join(root, ".githints", "store.db")
	if _, err := os.Stat(dbPath); err != nil {
		add(LevelFail, "init", "githints is not set up here", "githints init")
		return out
	}

	out = append(out, CheckHooks(root)...)
	out = append(out, checkBlocks(root)...)
	out = append(out, checkSkills(root)...)

	cfg, cfgErr := config.Load(root)
	if cfgErr != nil {
		add(LevelFail, "config", cfgErr.Error(), "fix or delete .githints/config.json")
	} else {
		add(LevelOK, "config", "parsed", "")
		// Strict here; the commit path skips a bad rule with a warning instead.
		for i, r := range cfg.Review.Rules {
			if err := risk.CheckRule(r); err != nil {
				add(LevelWarn, "review", fmt.Sprintf("review.rules[%d] is ignored: %v", i, err), "fix it in .githints/config.json")
			}
		}
		switch cfg.Review.Gate {
		case "", "warn", "block":
		default:
			add(LevelWarn, "review", fmt.Sprintf("review.gate %q is not off, warn or block; it is ignored", cfg.Review.Gate), `set "gate" to "warn" or "block", or remove it`)
		}
	}

	st, err := store.Open(dbPath)
	if err != nil {
		add(LevelFail, "store", err.Error(), "see the message above; the store can be moved aside and re-created with `githints init`")
		return out
	}
	defer st.Close()
	if problems, err := st.IntegrityCheck(); err != nil || len(problems) > 0 {
		detail := fmt.Sprintf("integrity_check: %v %s", err, strings.Join(problems, "; "))
		add(LevelFail, "store", detail, "restore .githints/store.db from a backup; the rendered markdown is regenerated from it")
	} else {
		add(LevelOK, "store", "integrity_check ok", "")
	}

	out = append(out, checkIntegrity(root, st)...)
	out = append(out, checkRecording(st))

	if cfgErr == nil && cfg.Index.Enabled {
		out = append(out, checkIndex(root, cfg.Index.Languages))
	}

	out = append(out, checkMCP(root)...)
	return out
}

// recordingWindow is how many recorded commits the recording line looks back
// over: enough to smooth out one odd commit, recent enough to show a change
// of client or setup.
const recordingWindow = 20

// recordingShownAgents caps the per-agent list; the rest are summed.
const recordingShownAgents = 5

// checkRecording reports how many files changed in recent commits an agent
// described, and which agents did. It is information, never a warning: a
// repository where people commit by hand would otherwise warn forever.
func checkRecording(st *store.Store) Result {
	cov, err := st.RecordingCoverage(recordingWindow)
	if err != nil {
		return Result{LevelWarn, "recording", err.Error(), ""}
	}
	return Result{LevelOK, "recording", recordingDetail(cov), ""}
}

// recordingDetail renders Coverage on one line. Agent names are recorded
// text and go through textsafe like every other recorded string.
func recordingDetail(cov store.Coverage) string {
	if cov.Files == 0 {
		return "no recorded commits yet"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "last %d commit(s): %d of %d changed file(s) described by an agent (%d%%)",
		cov.Commits, cov.Described, cov.Files, cov.Described*100/cov.Files)
	if hookOnly := cov.Files - cov.Described; hookOnly > 0 {
		fmt.Fprintf(&b, ", %d by the hook only", hookOnly)
	}
	if len(cov.ByAgent) > 0 {
		b.WriteString("; ")
		others := 0
		for i, a := range cov.ByAgent {
			if i >= recordingShownAgents {
				others += a.Files
				continue
			}
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "%s %d", textsafe.OneLine(a.Agent), a.Files)
		}
		if others > 0 {
			fmt.Fprintf(&b, ", %d other(s) %d", len(cov.ByAgent)-recordingShownAgents, others)
		}
	}
	return b.String()
}

// CheckHooks reports whether the post-commit and pre-commit hooks are
// installed and executable. It wraps managed.CheckHooks into doctor Results.
func CheckHooks(root string) []Result {
	statuses, err := managed.CheckHooks(root)
	if err != nil {
		return []Result{{LevelFail, "hooks", err.Error(), "githints init"}}
	}
	var out []Result
	for _, s := range statuses {
		var level Level
		switch s.Level {
		case managed.HookOK:
			level = LevelOK
		case managed.HookWarn:
			level = LevelWarn
		case managed.HookFail:
			level = LevelFail
		}
		// Group per-hook statuses under the "hooks" check name; the detail
		// still names the specific hook.
		out = append(out, Result{level, "hooks", s.Detail, s.Fix})
	}
	return out
}

// checkBlocks compares the managed blocks with what this binary's init would
// write. A missing block in AGENTS.md or CLAUDE.md is left alone, since a
// repository may write its own instructions; a missing .gitignore block is
// not, because it keeps the salt and the databases out of commits.
func checkBlocks(root string) []Result {
	var out []Result
	for _, b := range managed.Blocks(root) {
		name := filepath.Base(b.Path)
		state, err := b.State()
		switch {
		case err != nil:
			out = append(out, Result{LevelWarn, "blocks", err.Error(), ""})
		case state == managed.BlockStale:
			out = append(out, Result{LevelWarn, "blocks", "the githints block in " + name + " differs from what this githints writes", "githints upgrade"})
		case state == managed.BlockMissing && name == ".gitignore":
			out = append(out, Result{LevelWarn, "blocks", ".gitignore has no githints block, so .githints/ could be committed", "githints upgrade"})
		}
	}
	if len(out) == 0 {
		out = append(out, Result{LevelOK, "blocks", "managed blocks are current", ""})
	}
	return out
}

// checkSkills compares every installed copy of the githints skill with the
// one this binary embeds, as checkBlocks does for the managed blocks. A skill
// is opt-in (`setup -skill`), so a missing copy is not reported, and a file
// githints did not write is not its business.
func checkSkills(root string) []Result {
	copies, err := mcpcfg.InstalledSkills(root)
	if err != nil {
		return []Result{{LevelWarn, "skill", err.Error(), ""}}
	}
	var out []Result
	for _, c := range copies {
		if c.State == managed.SkillStale {
			out = append(out, Result{LevelWarn, "skill", filepath.ToSlash(c.Rel) + " differs from the skill this githints carries", "githints upgrade"})
		}
	}
	if len(out) == 0 && len(copies) > 0 {
		out = append(out, Result{LevelOK, "skill", "installed copies are current", ""})
	}
	return out
}

func checkIntegrity(root string, st *store.Store) []Result {
	rows, err := st.AllChanges()
	if err != nil {
		return []Result{{LevelFail, "chain", err.Error(), ""}}
	}
	// ExistingKey, not KeyFromRepo: a diagnostic must not create, adopt or
	// move a salt as a side effect.
	key, saltPath, err := integrity.ExistingKey(root)
	if errors.Is(err, integrity.ErrSaltMissing) {
		level := LevelFail
		if len(rows) == 0 {
			level = LevelWarn // created on first record
		}
		return []Result{{level, "salt", err.Error(), "githints salt import <file>  (from `githints salt export` where it still exists)"}}
	}
	if err != nil {
		return []Result{{LevelFail, "salt", err.Error(), ""}}
	}
	out := []Result{{LevelOK, "salt", saltPath, ""}}

	errs := integrity.VerifyChain(key, rows)
	switch {
	case len(rows) == 0:
		out = append(out, Result{LevelOK, "chain", "no rows yet", ""})
	case len(errs) == 0:
		out = append(out, Result{LevelOK, "chain", fmt.Sprintf("%d row(s) verify", len(rows)), ""})
	case core.KeyChangedHint(rows, errs) != "":
		email, _ := gitutil.UserEmail()
		out = append(out, Result{LevelFail, "chain", fmt.Sprintf("every row fails: the key changed (user.email is now %q, or the salt was replaced)", email),
			"restore the old user.email or salt; otherwise `githints salt rotate -force`"})
	default:
		out = append(out, Result{LevelFail, "chain", fmt.Sprintf("%d problem(s) in %d row(s)", len(errs), len(rows)), "githints verify (shows each one)"})
	}
	if total, err := st.Count(); err == nil {
		pending, _ := st.UncommittedCount() // 0 on error: the count above already read the table
		detail := fmt.Sprintf("%d change(s), %d not yet committed", total, pending)
		if last, _ := st.MetaGet("last_recorded_at"); last != "" { // a missing stamp is not a problem
			if ts, err := strconv.ParseInt(last, 10, 64); err == nil {
				detail += ", last recorded " + time.Unix(ts, 0).Format(time.RFC3339)
			}
		}
		out = append(out, Result{LevelOK, "log", detail, ""})
	}

	// The anchors are what catches a log that was edited and re-signed with
	// the salt, which the chain check above cannot.
	notes, err := gitutil.ReadNotes("refs/notes/githints")
	if err != nil {
		return append(out, Result{LevelWarn, "anchors", err.Error(), ""})
	}
	rep := integrity.VerifyAnchors(rows, notes)
	switch {
	case len(rep.Problems) > 0:
		out = append(out, Result{LevelFail, "anchors", fmt.Sprintf("%d problem(s): %s", len(rep.Problems), rep.Problems[0]), "githints verify (shows each one)"})
	case rep.Notes == 0 && len(rows) > 0:
		out = append(out, Result{LevelWarn, "anchors", "no Merkle anchors in refs/notes/githints yet", "they are written by the post-commit hook; check the hooks above"})
	case rep.Notes > 0:
		out = append(out, Result{LevelOK, "anchors", fmt.Sprintf("%d note(s) match the log", rep.Checked), ""})
	}
	// Offline on purpose: doctor compares with what `anchors push` last sent
	// rather than asking the remote, which could hang or prompt.
	if local := gitutil.RefHash(gitutil.AnchorsRef); local != "" {
		if remotes, _ := gitutil.Remotes(); len(remotes) > 0 { // no remotes: nothing to push to
			if pushed, _ := st.MetaGet(store.MetaAnchorsPushed); pushed != local {
				out = append(out, Result{LevelWarn, "anchors", "the newest anchors exist only on this machine",
					"githints anchors push (git does not push notes by default)"})
			}
		}
	}
	return out
}

func checkIndex(root string, languages []string) Result {
	dbPath := lang.IndexDBPath(root)
	if _, err := os.Stat(dbPath); err != nil {
		return Result{LevelWarn, "index", "enabled but never built", "githints index"}
	}
	// Read-only: index.Open resets an index from another schema version, and
	// doctor (also run by `upgrade -dry-run`) must change nothing.
	db, err := index.OpenReadOnly(dbPath)
	if err != nil {
		return Result{LevelFail, "index", err.Error(), "delete .githints/index.db and run `githints index`"}
	}
	defer db.Close()
	if why := schemaReason(db); why != "" {
		return Result{LevelWarn, "index", why, "githints upgrade (or githints index)"}
	}
	at, err := db.LastIndexedAt()
	if err != nil || at == 0 {
		return Result{LevelWarn, "index", "enabled but never built", "githints index"}
	}
	age := time.Since(time.Unix(at, 0)).Round(time.Minute)
	if why := rebuildReason(db, root, languages); why != "" {
		return Result{LevelWarn, "index", fmt.Sprintf("last indexed %s ago; %s", age, why), "githints upgrade (or githints index)"}
	}
	return Result{LevelOK, "index", fmt.Sprintf("last indexed %s ago", age), ""}
}

// IndexRebuildReason says why the index needs a full rebuild, or "" when it
// does not (or does not exist yet).
func IndexRebuildReason(root string, languages []string) string {
	path := lang.IndexDBPath(root)
	if _, err := os.Stat(path); err != nil {
		return "" // index.Open would create it; never built is not stale
	}
	db, err := index.OpenReadOnly(path) // read-only: see checkIndex
	if err != nil {
		return ""
	}
	defer db.Close()
	return rebuildReason(db, root, languages)
}

// schemaReason says why an index written by another schema version must be
// rebuilt, or "" when the version matches. index.Open would reset it.
func schemaReason(db *index.Store) string {
	ok, stored, err := db.SchemaCurrent()
	switch {
	case err != nil:
		return "its schema version cannot be read (" + err.Error() + ")"
	case ok:
		return ""
	case stored == "":
		return "it predates versioned index schemas"
	}
	return "it was written in index schema " + stored + ", which this githints does not read"
}

func rebuildReason(db *index.Store, root string, languages []string) string {
	if why := schemaReason(db); why != "" {
		return why
	}
	if v, err := db.IndexResolverVersion(); err == nil && v < index.ResolverVersion {
		// 0 is not an old resolver: the hook's incremental scans never stamp
		// it, so a repository indexed only by commits reads 0.
		if v == 0 {
			return "only commits have indexed it, never a full scan, so files no commit touched are missing"
		}
		return "it was built by an older githints, so import links may be missing"
	}
	// Lenient resolution, as on the hook path: an unknown name is a config
	// problem the scan itself reports, not a reason to hide this check.
	if parsers, _, err := lang.NewRegistryForRoot(root).ResolveKnownLanguages(languages); err == nil {
		if why, err := db.LanguagesStaleness(lang.ParserNames(parsers)); err == nil && why != "" {
			return "the index was " + why
		}
	}
	return ""
}

// checkMCP looks for githints in the project-level config of every client
// setup knows, and for the githints Claude Code plugin enabled in the
// project's Claude settings, then checks the command each one runs. Global
// configs are not checked; that is a warning, not a failure, since the CLI
// works without any.
func checkMCP(root string) []Result {
	var found []string
	claudeConfig := false
	for _, p := range mcpcfg.ProjectConfigFiles(root) {
		data, err := os.ReadFile(p)
		if err == nil && strings.Contains(string(data), "githints") {
			found = append(found, mcpcfg.DisplayPath(root, p))
			claudeConfig = claudeConfig || filepath.Base(p) == ".mcp.json"
		}
	}
	plugin := pluginSettings(root)
	if plugin != "" {
		found = append(found, "the Claude Code plugin ("+plugin+")")
	}
	if len(found) == 0 {
		return []Result{{LevelWarn, "mcp", "no project MCP config registers githints (global configs are not checked)",
			"githints setup"}}
	}
	out := []Result{{LevelOK, "mcp", "registered in " + strings.Join(found, ", "), ""}}
	if plugin != "" {
		if claudeConfig {
			out = append(out, Result{LevelWarn, "mcp",
				"Claude Code starts githints twice: from .mcp.json and from the plugin",
				"remove the githints entry from .mcp.json (Pi reads it too; keep it if you use Pi), or disable the plugin"})
		}
		if _, err := exec.LookPath("githints"); err != nil {
			out = append(out, Result{LevelWarn, "mcp", "the Claude Code plugin runs githints from PATH, and there is none on PATH",
				"install githints on PATH, then restart Claude Code"})
		}
	}
	running, _ := managed.RunningBinary() // unknown: only "gone" is checked
	for _, c := range mcpcfg.ProjectCommands(root) {
		if r, bad := checkMCPCommand(root, c, running); bad {
			out = append(out, r)
		}
	}
	return out
}

// maxSettingsBytes caps a Claude settings file read by doctor.
const maxSettingsBytes = 1 << 20

// pluginSettings names the project Claude settings file that enables the
// githints plugin (enabledPlugins "githints@<marketplace>": true), or "".
// Only the project's own files count: the plugin's server runs only where it
// is enabled, and doctor does not read global configs. A file that is
// missing, a link, too large or not JSON enables nothing.
func pluginSettings(root string) string {
	for _, rel := range []string{".claude/settings.json", ".claude/settings.local.json"} {
		data, err := safefs.ReadRepoFile(root, filepath.FromSlash(rel), maxSettingsBytes)
		if err != nil {
			continue
		}
		var s struct {
			EnabledPlugins map[string]any `json:"enabledPlugins"`
		}
		if json.Unmarshal(data, &s) != nil {
			continue
		}
		for id, on := range s.EnabledPlugins {
			if name, _, ok := strings.Cut(id, "@"); ok && name == "githints" && on == true {
				return rel
			}
		}
	}
	return ""
}

// checkMCPCommand says when a config's command cannot start this githints:
// an absolute path that is gone, or that is another binary (an older install
// left behind), or a bare "githints" with none on PATH. setup writes the
// absolute path when githints is not on PATH, so a reinstall elsewhere leaves
// the client failing to start the server with no hint why.
func checkMCPCommand(root string, c mcpcfg.ConfiguredCommand, running string) (Result, bool) {
	file := mcpcfg.DisplayPath(root, c.Path)
	const fix = "githints setup -update (rewrites githints' entry, nothing else), then restart the client"
	switch {
	case c.Command == "githints":
		if _, err := exec.LookPath("githints"); err != nil {
			return Result{LevelWarn, "mcp", file + " runs githints from PATH, and there is none on PATH", fix}, true
		}
	case filepath.IsAbs(c.Command):
		if _, err := os.Stat(c.Command); err != nil {
			return Result{LevelWarn, "mcp", file + " runs " + c.Command + ", which is gone", fix}, true
		}
		if running != "" && !managed.SameBinary(c.Command, running) {
			return Result{LevelWarn, "mcp", file + " runs " + c.Command + ", not this githints (" + running + ")",
				fix + "; or leave it if that is the binary you want"}, true
		}
	}
	return Result{}, false
}
