package media

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

//go:embed data/kaomoji.json
var kaomojiJSON []byte

const (
	kaomojiMaxCount = 8
	kaomojiMaxWidth = 20
)

var (
	kaomojiGroupIDRe = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	kaomojiForbidden = regexp.MustCompile(`[\n\r\t\x00-\x1F\x7F\x{200B}-\x{200F}\x{202A}-\x{202E}\x{2060}-\x{206F}\x{FEFF}]`)
	kaomojiEmoji     = regexp.MustCompile(`[\x{1F000}-\x{1FAFF}\x{FE0F}\x{200D}\x{1F3FB}-\x{1F3FF}]`)
	kaomojiRare      = regexp.MustCompile(`[\x{0530}-\x{058F}\x{10A0}-\x{10FF}\x{0B80}-\x{0BFF}\x{0C00}-\x{0C7F}\x{0C80}-\x{0CFF}\x{0D00}-\x{0D7F}\x{0D80}-\x{0DFF}\x{0F00}-\x{0FFF}\x{1000}-\x{109F}\x{1780}-\x{17FF}\x{1800}-\x{18AF}\x{0900}-\x{097F}\x{0980}-\x{09FF}\x{0A00}-\x{0A7F}\x{0A80}-\x{0AFF}\x{0B00}-\x{0B7F}]`)
	kaomojiOrder     = []string{"shy", "tsun", "angry", "sulk", "happy", "sad", "panic", "soft", "smug"}
)

// KaomojiSource preserves the FontVibe attribution embedded in the data.
type KaomojiSource struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	Repo        string `json:"repo"`
	License     string `json:"license"`
	LicenseURL  string `json:"licenseUrl"`
	Attribution string `json:"attribution"`
	Changes     string `json:"changes"`
}

// KaomojiGroup is one emotion group.
type KaomojiGroup struct {
	ID    string   `json:"id"`
	Label string   `json:"label"`
	When  string   `json:"when"`
	Faces []string `json:"faces"`
}

// KaomojiPick is the result of Pick; it deliberately does not send anything.
type KaomojiPick struct {
	Group      string   `json:"group"`
	Label      string   `json:"label"`
	When       string   `json:"when"`
	Candidates []string `json:"candidates"`
}

type kaomojiGroupJSON struct {
	Label string   `json:"label"`
	When  string   `json:"when"`
	Faces []string `json:"faces"`
}

type kaomojiDataJSON struct {
	Version int                         `json:"version"`
	Source  KaomojiSource               `json:"source"`
	Groups  map[string]kaomojiGroupJSON `json:"groups"`
}

// Kaomoji is the immutable embedded dataset.
type Kaomoji struct {
	Version int
	source  KaomojiSource
	groups  map[string]KaomojiGroup
	order   []string
}

// NewKaomoji loads and validates the embedded FontVibe subset. It returns an
// error if the embedded file is malformed; current data is 9 groups x 12 faces.
func NewKaomoji() (*Kaomoji, error) {
	var raw kaomojiDataJSON
	if err := json.Unmarshal(kaomojiJSON, &raw); err != nil {
		return nil, fmt.Errorf("parse embedded kaomoji data: %w", err)
	}
	k := &Kaomoji{Version: raw.Version, source: raw.Source, groups: make(map[string]KaomojiGroup, len(raw.Groups))}
	for id, g := range raw.Groups {
		k.groups[id] = KaomojiGroup{
			ID: id, Label: g.Label, When: g.When,
			Faces: append([]string(nil), g.Faces...),
		}
	}
	seen := make(map[string]bool)
	for _, id := range kaomojiOrder {
		if _, ok := k.groups[id]; ok {
			k.order = append(k.order, id)
			seen[id] = true
		}
	}
	var extra []string
	for id := range k.groups {
		if !seen[id] {
			extra = append(extra, id)
		}
	}
	sort.Strings(extra)
	k.order = append(k.order, extra...)
	if problems := k.Validate(); len(problems) > 0 {
		return nil, fmt.Errorf("invalid embedded kaomoji data:\n%s", strings.Join(problems, "\n"))
	}
	return k, nil
}

// Source returns the embedded attribution metadata.
func (k *Kaomoji) Source() KaomojiSource { return k.source }

// Groups returns all groups in the legacy order (shy, tsun, angry, ...).
func (k *Kaomoji) Groups() []KaomojiGroup {
	out := make([]KaomojiGroup, 0, len(k.order))
	for _, id := range k.order {
		g := k.groups[id]
		g.Faces = append([]string(nil), g.Faces...)
		out = append(out, g)
	}
	return out
}

// Group returns one group by id.
func (k *Kaomoji) Group(id string) (KaomojiGroup, bool) {
	g, ok := k.groups[strings.TrimSpace(id)]
	if !ok {
		return KaomojiGroup{}, false
	}
	g.Faces = append([]string(nil), g.Faces...)
	return g, true
}

// Validate applies the old data rules: ids, labels, at least four faces,
// control/zero-width/emoji/rare-script rejection, width <= 20 and global dedupe.
func (k *Kaomoji) Validate() []string {
	var problems []string
	if k == nil || len(k.groups) == 0 {
		return []string{"groups is missing"}
	}
	seen := make(map[string]string)
	ids := make([]string, 0, len(k.groups))
	for id := range k.groups {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		g := k.groups[id]
		if !kaomojiGroupIDRe.MatchString(id) {
			problems = append(problems, fmt.Sprintf("invalid group id: %s", id))
		}
		if strings.TrimSpace(g.Label) == "" {
			problems = append(problems, fmt.Sprintf("%s: missing label", id))
		}
		if len(g.Faces) < 4 {
			problems = append(problems, fmt.Sprintf("%s: expected at least 4 faces", id))
			continue
		}
		for _, face := range g.Faces {
			if strings.TrimSpace(face) == "" {
				problems = append(problems, fmt.Sprintf("%s: empty face", id))
				continue
			}
			if kaomojiForbidden.MatchString(face) {
				problems = append(problems, fmt.Sprintf("%s: control/zero-width character in %s", id, face))
			}
			if kaomojiEmoji.MatchString(face) {
				problems = append(problems, fmt.Sprintf("%s: emoji in %s", id, face))
			}
			if kaomojiRare.MatchString(face) {
				problems = append(problems, fmt.Sprintf("%s: rare script in %s", id, face))
			}
			if width := DisplayWidth(face); width > kaomojiMaxWidth {
				problems = append(problems, fmt.Sprintf("%s: too wide (%d): %s", id, width, face))
			}
			if previous, ok := seen[face]; ok {
				problems = append(problems, fmt.Sprintf("%s: duplicate %s (also in %s)", id, face, previous))
			} else {
				seen[face] = id
			}
		}
	}
	return problems
}

// DisplayWidth counts CJK/full-width runes as two columns and combining marks
// as zero, matching the legacy validation.
func DisplayWidth(text string) int {
	width := 0
	for _, r := range text {
		if unicode.Is(unicode.M, r) {
			continue
		}
		wide := r >= 0x1100 && (r <= 0x115f ||
			r == 0x2329 || r == 0x232a ||
			(r >= 0x2e80 && r <= 0xa4cf && r != 0x303f) ||
			(r >= 0xac00 && r <= 0xd7a3) ||
			(r >= 0xf900 && r <= 0xfaff) ||
			(r >= 0xfe30 && r <= 0xfe6f) ||
			(r >= 0xff00 && r <= 0xff60) ||
			(r >= 0xffe0 && r <= 0xffe6))
		if wide {
			width += 2
		} else {
			width++
		}
	}
	return width
}

// Pick selects up to count unique random faces from group, excluding faces in
// exclude when possible (if all are excluded it falls back to the full group).
func (k *Kaomoji) Pick(group string, count int, exclude []string) (KaomojiPick, error) {
	if k == nil {
		return KaomojiPick{}, errors.New("kaomoji data is nil")
	}
	g, ok := k.groups[strings.TrimSpace(group)]
	if !ok {
		return KaomojiPick{}, fmt.Errorf("unknown kaomoji group %q; use one of: %s", group, strings.Join(k.order, ", "))
	}
	if count < 1 || count > kaomojiMaxCount {
		return KaomojiPick{}, fmt.Errorf("count must be an integer from 1 to %d", kaomojiMaxCount)
	}
	excluded := make(map[string]bool, len(exclude))
	for _, face := range exclude {
		excluded[strings.TrimSpace(face)] = true
	}
	pool := make([]string, 0, len(g.Faces))
	for _, face := range g.Faces {
		if !excluded[face] {
			pool = append(pool, face)
		}
	}
	if len(pool) == 0 {
		pool = append(pool, g.Faces...)
	}
	limit := count
	if limit > len(pool) {
		limit = len(pool)
	}
	for i := 0; i < limit; i++ {
		j := i + rand.IntN(len(pool)-i)
		pool[i], pool[j] = pool[j], pool[i]
	}
	return KaomojiPick{
		Group: group, Label: g.Label, When: g.When,
		Candidates: append([]string(nil), pool[:limit]...),
	}, nil
}
