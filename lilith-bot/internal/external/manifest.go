package external

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// manifest is the on-disk plugin.json description of one MCP stdio plugin.
// Unknown JSON fields are ignored.
type manifest struct {
	Name       string            `json:"name"`
	Version    string            `json:"version,omitempty"`
	Command    string            `json:"command"`
	Args       []string          `json:"args,omitempty"`
	Env        map[string]string `json:"env,omitempty"`
	Cwd        string            `json:"cwd,omitempty"`
	InheritEnv bool              `json:"inheritEnv,omitempty"`
	Enabled    *bool             `json:"enabled,omitempty"`
}

func (m manifest) isEnabled() bool { return m.Enabled == nil || *m.Enabled }

// validPluginName reports whether name is non-empty and matches [a-z0-9_-]+.
func validPluginName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '_', c == '-':
		default:
			return false
		}
	}
	return true
}

func parseManifest(raw []byte) (manifest, error) {
	var man manifest
	if err := json.Unmarshal(raw, &man); err != nil {
		return manifest{}, fmt.Errorf("parse plugin.json: %w", err)
	}
	if err := validateManifest(man); err != nil {
		return man, err
	}
	return man, nil
}

func validateManifest(man manifest) error {
	if !validPluginName(man.Name) {
		return fmt.Errorf("name %q must be non-empty and contain only [a-z0-9_-]", man.Name)
	}
	if err := validateCommand(man.Command); err != nil {
		return err
	}
	for i, a := range man.Args {
		if strings.IndexByte(a, 0) >= 0 {
			return fmt.Errorf("args[%d] contains a NUL byte", i)
		}
	}
	for k, v := range man.Env {
		if k == "" || strings.ContainsAny(k, "=\x00") {
			return fmt.Errorf("env key %q is invalid", k)
		}
		if strings.IndexByte(v, 0) >= 0 {
			return fmt.Errorf("env value for %q contains a NUL byte", k)
		}
	}
	if strings.IndexByte(man.Cwd, 0) >= 0 {
		return errors.New("cwd contains a NUL byte")
	}
	return nil
}

func validateCommand(command string) error {
	if strings.TrimSpace(command) == "" {
		return errors.New("command is required")
	}
	if strings.IndexByte(command, 0) >= 0 {
		return errors.New("command contains a NUL byte")
	}
	if filepath.IsAbs(command) {
		return nil
	}
	clean := filepath.Clean(command)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("command %q must name an executable relative to the plugin directory or an absolute path", command)
	}
	return nil
}

func resolveCommand(dir, command string) (string, error) {
	if filepath.IsAbs(command) {
		return filepath.Clean(command), nil
	}
	clean := filepath.Clean(command)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("command %q must stay inside the plugin directory or be absolute", command)
	}
	return filepath.Join(dir, clean), nil
}

func checkExecutable(path string) error {
	st, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("command: %w", err)
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("command %s is not a regular file", path)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm()&0o111 == 0 {
		return fmt.Errorf("command %s is not executable", path)
	}
	return nil
}

// minimalEnvKeys are always present in a child environment. inheritEnv=false
// passes only these keys plus manifest.env.
var minimalEnvKeys = []string{"PATH", "HOME", "LANG", "TMPDIR"}

// sensitiveEnvFragments are matched case-insensitively against inherited
// variable names: KEY/SECRET/TOKEN/PASSWORD/COOKIE.
var sensitiveEnvFragments = []string{"KEY", "SECRET", "TOKEN", "PASSWORD", "COOKIE"}

func isSensitiveEnvKey(key string) bool {
	up := strings.ToUpper(key)
	for _, frag := range sensitiveEnvFragments {
		if strings.Contains(up, frag) {
			return true
		}
	}
	return false
}

// buildEnv constructs the plugin environment.
//
//   - inheritEnv=false: only PATH, HOME, LANG, TMPDIR (parent values, with
//     defaults when unset) plus manifest.env.
//   - inheritEnv=true: the parent environment minus any variable whose name
//     contains KEY, SECRET, TOKEN, PASSWORD or COOKIE (case-insensitive), with
//     the minimal keys guaranteed and manifest.env applied last.
//
// Values are never logged.
func buildEnv(man manifest) []string {
	env := make(map[string]string, 32)
	if man.InheritEnv {
		for _, kv := range os.Environ() {
			k, v, ok := strings.Cut(kv, "=")
			if !ok || k == "" || isSensitiveEnvKey(k) {
				continue
			}
			env[k] = v
		}
	}
	defaults := map[string]string{
		"PATH": "/usr/local/bin:/usr/bin:/bin",
		"LANG": "C.UTF-8",
	}
	if home, err := os.UserHomeDir(); err == nil {
		defaults["HOME"] = home
	} else {
		defaults["HOME"] = os.Getenv("HOME")
	}
	defaults["TMPDIR"] = os.TempDir()
	for _, k := range minimalEnvKeys {
		if v, ok := env[k]; ok && v != "" {
			continue
		}
		if v := os.Getenv(k); v != "" {
			env[k] = v
			continue
		}
		if v := defaults[k]; v != "" {
			env[k] = v
		}
	}
	for k, v := range man.Env {
		env[k] = v
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+env[k])
	}
	return out
}

type launchSpec struct {
	path string
	args []string
	env  []string
	cwd  string
}

// buildLaunchSpec validates the executable and cwd and builds everything
// exec.Command needs. The command is resolved to an absolute path so it is
// executed directly, never through a shell or PATH lookup.
func buildLaunchSpec(dir string, man manifest) (launchSpec, error) {
	cmdPath, err := resolveCommand(dir, man.Command)
	if err != nil {
		return launchSpec{}, err
	}
	if err := checkExecutable(cmdPath); err != nil {
		return launchSpec{}, err
	}
	cwd := dir
	if man.Cwd != "" {
		if filepath.IsAbs(man.Cwd) {
			cwd = filepath.Clean(man.Cwd)
		} else {
			cwd = filepath.Clean(filepath.Join(dir, man.Cwd))
		}
	}
	st, err := os.Stat(cwd)
	if err != nil {
		return launchSpec{}, fmt.Errorf("cwd: %w", err)
	}
	if !st.IsDir() {
		return launchSpec{}, fmt.Errorf("cwd %s is not a directory", cwd)
	}
	return launchSpec{
		path: cmdPath,
		args: append([]string(nil), man.Args...),
		env:  buildEnv(man),
		cwd:  cwd,
	}, nil
}

// candidate is the scan-time view of one <plugins>/<dir>/plugin.json.
type candidate struct {
	dir         string
	name        string
	version     string
	manifest    manifest
	valid       bool
	errText     string
	rawHash     string
	fingerprint string
}

func buildCandidate(dir string, raw []byte) candidate {
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	c := candidate{dir: dir, name: filepath.Base(dir), rawHash: hash}
	man, err := parseManifest(raw)
	if err != nil {
		c.manifest = man
		c.version = man.Version
		if validPluginName(man.Name) {
			c.name = man.Name
		}
		c.errText = err.Error()
		c.fingerprint = hash + "\x00invalid:" + c.errText
		return c
	}
	c.name = man.Name
	c.version = man.Version
	c.manifest = man
	c.valid = true
	c.fingerprint = hash + "\x00ok"
	return c
}

func invalidCandidate(dir, displayName, errText string) candidate {
	return candidate{
		dir:         dir,
		name:        displayName,
		errText:     errText,
		fingerprint: "invalid:" + errText,
	}
}
