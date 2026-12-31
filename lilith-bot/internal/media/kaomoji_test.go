package media

import (
	"strings"
	"testing"
)

func TestKaomojiEmbeddedDataAndPick(t *testing.T) {
	k, err := NewKaomoji()
	if err != nil {
		t.Fatalf("load embedded kaomoji: %v", err)
	}
	if problems := k.Validate(); len(problems) != 0 {
		t.Fatalf("embedded data validation: %v", problems)
	}
	groups := k.Groups()
	if len(groups) != 9 {
		t.Fatalf("groups = %d, want 9", len(groups))
	}
	wantOrder := []string{"shy", "tsun", "angry", "sulk", "happy", "sad", "panic", "soft", "smug"}
	for i, group := range groups {
		if group.ID != wantOrder[i] || len(group.Faces) != 12 {
			t.Fatalf("group[%d] = id %q, faces %d", i, group.ID, len(group.Faces))
		}
		if group.Label == "" || group.When == "" {
			t.Fatalf("group %s missing label/when", group.ID)
		}
	}
	source := k.Source()
	if !strings.Contains(source.Attribution, "FontVibe") || source.License != "CC BY 4.0" {
		t.Fatalf("attribution not retained: %+v", source)
	}

	shy, _ := k.Group("shy")
	pick, err := k.Pick("shy", 4, nil)
	if err != nil {
		t.Fatal(err)
	}
	if pick.Group != "shy" || pick.Label != shy.Label || pick.When != shy.When || len(pick.Candidates) != 4 {
		t.Fatalf("pick = %+v", pick)
	}
	seen := map[string]bool{}
	for _, face := range pick.Candidates {
		if seen[face] {
			t.Fatalf("duplicate candidate %q", face)
		}
		seen[face] = true
		if !containsString(shy.Faces, face) {
			t.Fatalf("candidate %q not in shy group", face)
		}
	}
	allButOne := shy.Faces[:11]
	pick, err = k.Pick("shy", 1, allButOne)
	if err != nil || len(pick.Candidates) != 1 || pick.Candidates[0] != shy.Faces[11] {
		t.Fatalf("exclude-all-but-one = %+v, %v", pick, err)
	}
	pick, err = k.Pick("shy", 2, shy.Faces)
	if err != nil || len(pick.Candidates) != 2 {
		t.Fatalf("all-excluded fallback = %+v, %v", pick, err)
	}
	if pick, err = k.Pick("shy", 8, nil); err != nil || len(pick.Candidates) != 8 {
		t.Fatalf("max count pick = %v, %v", len(pick.Candidates), err)
	}
	if _, err := k.Pick("nope", 1, nil); err == nil {
		t.Fatal("unknown group should fail")
	}
	if _, err := k.Pick("shy", 0, nil); err == nil {
		t.Fatal("count 0 should fail")
	}
	if _, err := k.Pick("shy", 9, nil); err == nil {
		t.Fatal("count 9 should fail")
	}
	if got := DisplayWidth("(*/ω＼*)"); got != 8 {
		t.Fatalf("DisplayWidth = %d, want 8", got)
	}
}

func TestKaomojiValidateRejectsBadData(t *testing.T) {
	k, err := NewKaomoji()
	if err != nil {
		t.Fatal(err)
	}
	bad := *k
	bad.groups = map[string]KaomojiGroup{}
	for id, g := range k.groups {
		g.Faces = append([]string(nil), g.Faces...)
		bad.groups[id] = g
	}
	g := bad.groups["shy"]
	g.Faces = append(g.Faces, "😀", "(bad\u200b)")
	bad.groups["shy"] = g
	g = bad.groups["tsun"]
	g.Faces = append(g.Faces, g.Faces[0])
	bad.groups["tsun"] = g
	problems := bad.Validate()
	joined := strings.Join(problems, "\n")
	if !strings.Contains(joined, "emoji") || !strings.Contains(joined, "control/zero-width") ||
		!strings.Contains(joined, "duplicate") {
		t.Fatalf("validation problems = %v", problems)
	}
	if got := DisplayWidth("(个_个)"); got != 7 {
		t.Fatalf("DisplayWidth = %d, want 7", got)
	}
}
