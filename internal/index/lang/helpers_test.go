package lang

import "sync"

// Helpers only tests use. They lived in the package's own files, exported,
// with no caller outside tests.

// matchesAnyGlob is matchesCompiledGlobs for globs not yet compiled.
func matchesAnyGlob(p string, globs []string) bool {
	return matchesCompiledGlobs(p, compileGlobs(globs))
}

// loadTSPathsConfig reads the paths configuration of the tsconfig.json (or
// jsconfig.json) at root, following relative extends; nil when there is none.
// Scans use the nearest config per directory instead; see tsProject.
func loadTSPathsConfig(root string) *TSPathsConfig {
	return loadTSConfigIn(root, ".")
}

// setActiveTSPathsConfig installs one paths configuration for every file until
// the next call. nil restores per-directory resolution.
func setActiveTSPathsConfig(cfg *TSPathsConfig) {
	activeTS.mu.Lock()
	defer activeTS.mu.Unlock()
	activeTS.cfg = cfg
}

var (
	builtinRegistryOnce sync.Once
	builtinRegistryVal  *Registry
)

// localImportPath resolves against the built-in languages only, with one
// registry for the whole test binary.
func localImportPath(root, file string) (string, error) {
	builtinRegistryOnce.Do(func() { builtinRegistryVal = NewRegistry() })
	return builtinRegistryVal.ImportPath(root, file)
}
