package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// PersonaLoader caches SKILL.md files by mtime.
type PersonaLoader struct {
	dir      string
	maxChars int
	mu       sync.Mutex
	cache    map[string]personaEntry
}

type personaEntry struct {
	mod  time.Time
	text string
}

func NewPersonaLoader(dir string, maxChars int) *PersonaLoader {
	if maxChars <= 0 {
		maxChars = 60000
	}
	return &PersonaLoader{dir: dir, maxChars: maxChars, cache: map[string]personaEntry{}}
}

// Load returns the skill body without YAML frontmatter.
func (p *PersonaLoader) Load(name string) (string, error) {
	if name == "" {
		name = "lilith-persona"
	}
	if strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("invalid persona name %q", name)
	}
	path := filepath.Join(p.dir, name, "SKILL.md")
	st, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("persona %s: %w", name, err)
	}
	p.mu.Lock()
	if e, ok := p.cache[name]; ok && e.mod.Equal(st.ModTime()) {
		p.mu.Unlock()
		return e.text, nil
	}
	p.mu.Unlock()
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	text := stripFrontmatter(string(data))
	text = strings.TrimSpace(text)
	if r := []rune(text); len(r) > p.maxChars {
		text = string(r[:p.maxChars])
	}
	p.mu.Lock()
	p.cache[name] = personaEntry{mod: st.ModTime(), text: text}
	p.mu.Unlock()
	return text, nil
}

func stripFrontmatter(s string) string {
	s = strings.TrimPrefix(s, "\ufeff")
	if strings.HasPrefix(s, "---") {
		rest := s[3:]
		if idx := strings.Index(rest, "\n---"); idx >= 0 {
			// consume through the closing delimiter line
			after := rest[idx+4:]
			after = strings.TrimPrefix(after, "\r")
			after = strings.TrimPrefix(after, "\n")
			return after
		}
	}
	return s
}
