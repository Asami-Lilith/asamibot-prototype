package arcade

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func reefTestTime(hour, minute, second int) time.Time {
	return time.Date(2026, 1, 2, hour, minute, second, 0, reefZone)
}

func reefTestInput(cmd, args, user, key, chat string, now time.Time, st any) Input {
	in := Input{Command: cmd, Args: args, User: user, Key: key, Chat: chat, Now: now}
	if st != nil {
		raw, err := json.Marshal(st)
		if err != nil {
			panic(err)
		}
		in.State = raw
	}
	return in
}

func reefTestResultState(t *testing.T, r Result) reefState {
	t.Helper()
	reefTestLimits(t, r)
	if r.State == nil {
		t.Fatal("expected updated state")
	}
	raw, err := json.Marshal(r.State)
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	var st reefState
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	return st
}

func reefTestLimits(t *testing.T, r Result) {
	t.Helper()
	if len(r.Text) > 2048 {
		t.Errorf("text exceeds 2048 bytes: %d", len(r.Text))
	}
	if len(r.PNG) > 1<<20 {
		t.Errorf("PNG exceeds 1 MiB: %d", len(r.PNG))
	}
}

func TestReefFirstPlayAndGuides(t *testing.T) {
	now := reefTestTime(7, 0, 0)
	res := reef(reefTestInput("钓鱼", "浅滩", "user-secret-123", "k-first", "chat-secret", now, nil))
	reefTestLimits(t, res)
	if res.PNG != nil {
		t.Fatal("fishing should not render PNG")
	}
	if strings.Contains(res.Text, "user-secret-123") || strings.Contains(res.Text, "chat-secret") {
		t.Fatal("raw identifiers leaked")
	}
	for _, want := range []string{"首次出海", "晨汐", "浅滩", "顺势", "1/8", "#鱼缸"} {
		if !strings.Contains(res.Text, want) {
			t.Fatalf("missing %q in %q", want, res.Text)
		}
	}
	st := reefTestResultState(t, res)
	if len(st.Group) == 0 || len(st.Players) != 1 {
		t.Fatalf("unexpected state: %+v", st)
	}
	raw, _ := json.Marshal(st)
	if bytes.Contains(raw, []byte("user-secret-123")) || bytes.Contains(raw, []byte("k-first")) {
		t.Fatal("raw identifiers stored")
	}
	for _, bad := range []string{"不存在<script>", "浅滩 额外参数"} {
		out := reef(reefTestInput("钓鱼", bad, "user-secret-123", "k-bad-"+bad, "chat", now, st))
		reefTestLimits(t, out)
		if out.State != nil || strings.Contains(out.Text, bad) || !strings.Contains(out.Text, "#鱼谱") {
			t.Fatalf("unsafe invalid response: %+v", out)
		}
	}
	if help := reef(reefTestInput("未知指令", "", "u", "k-help", "c", now, nil)); !strings.Contains(help.Text, "#钓鱼") {
		t.Fatalf("help missing guide: %q", help.Text)
	}
}

func TestReefQuotaPaceAndMidnight(t *testing.T) {
	st := any(nil)
	now := reefTestTime(10, 0, 0)
	for i := 1; i <= reefDailyCasts; i++ {
		res := reef(reefTestInput("钓鱼", "浅滩", "u-1", "quota-"+strconv.Itoa(i), "c", now, st))
		reefTestLimits(t, res)
		if !strings.Contains(res.Text, strconv.Itoa(i)+"/8") {
			t.Fatalf("cast %d text %q", i, res.Text)
		}
		st = reefTestResultState(t, res)
		now = now.Add(reefCastCooldown)
	}
	blocked := reef(reefTestInput("钓鱼", "浅滩", "u-1", "quota-next", "c", now, st))
	reefTestLimits(t, blocked)
	if blocked.State != nil || !strings.Contains(blocked.Text, "用完") || blocked.PNG != nil {
		t.Fatalf("quota not enforced: %+v", blocked)
	}
	nextDay := reefTestTime(0, 1, 0).AddDate(0, 0, 1)
	res := reef(reefTestInput("钓鱼", "浅滩", "u-1", "quota-day2", "c", nextDay, st))
	reefTestLimits(t, res)
	if res.State == nil || !strings.Contains(res.Text, "1/8") {
		t.Fatalf("daily reset failed: %+v", res)
	}
	after := reefTestResultState(t, res)
	cool := reef(reefTestInput("钓鱼", "浅滩", "u-1", "quota-cool", "c", nextDay.Add(3*time.Second), after))
	reefTestLimits(t, cool)
	if cool.State != nil || !strings.Contains(cool.Text, "秒后再") {
		t.Fatalf("cooldown failed: %+v", cool)
	}
}

func TestReefKeyIsolationAndBadState(t *testing.T) {
	now := reefTestTime(12, 0, 0)
	in := reefTestInput("钓鱼", "浅滩", "u-replay", "same-key-secret", "chat-r", now, nil)
	first := reef(in)
	reefTestLimits(t, first)
	st := reefTestResultState(t, first)
	raw, _ := json.Marshal(st)
	if bytes.Contains(raw, []byte("same-key-secret")) || bytes.Contains(raw, []byte("u-replay")) {
		t.Fatalf("key or user stored in state: %s", raw)
	}
	cool := reef(Input{Command: "钓鱼", Args: "浅滩", User: "u-replay", Key: "fresh-key", Chat: "chat-r", Now: now.Add(time.Second), State: raw})
	reefTestLimits(t, cool)
	if cool.State != nil || !strings.Contains(cool.Text, "秒后再") || strings.Contains(cool.Text, "same-key-secret") {
		t.Fatalf("cooldown failed: %+v", cool)
	}
	bad := reef(Input{Command: "钓鱼", Args: "浅滩", User: "u-bad", Key: "bad-1", Chat: "c", Now: now, State: json.RawMessage(`{"v":99,"p":`)})
	reefTestLimits(t, bad)
	if bad.State == nil || bad.PNG != nil || strings.Contains(bad.Text, "u-bad") {
		t.Fatalf("bad JSON not repaired: %+v", bad)
	}
	repairedSt := reefTestResultState(t, bad)
	if repairedSt.Version != reefStateVersion || len(repairedSt.Players) != 1 {
		t.Fatalf("unexpected repaired state: %+v", repairedSt)
	}
	big := []byte(`{"v":1,"p":{"a":{"c":99,"p":99,"l":999999999999999,"f":{"99":4,"-1":2}},"bad-key":{"f":{"1":2}}},"g":{"0":500000,"99":5}}`)
	read := reef(Input{Command: "鱼谱", User: "u-bad", Key: "read", Chat: "c", Now: now, State: big})
	reefTestLimits(t, read)
	if read.State == nil || !strings.Contains(read.Text, "鱼谱") {
		t.Fatalf("mangled state not sanitized: %+v", read)
	}
	sanitized := reefTestResultState(t, read)
	if len(sanitized.Players) != 0 || len(sanitized.Group) != 1 || sanitized.Group[0] != reefMaxFishCount {
		t.Fatalf("sanitize mismatch: %+v", sanitized)
	}
}

func TestReefTideLockAndAutoSpot(t *testing.T) {
	now := reefTestTime(6, 0, 0)
	empty := reef(Input{Command: "钓鱼", Args: "深海", User: "u-lock", Key: "k-lock", Chat: "c", Now: now})
	if empty.State != nil || !strings.Contains(empty.Text, "需本群 10 种") {
		t.Fatalf("deep sea should be locked: %+v", empty)
	}
	st := reefState{Version: reefStateVersion, Group: map[int]int{}}
	for id := range 10 {
		st.Group[id] = 1
	}
	for _, tc := range []struct {
		hour int
		tide string
		spot string
	}{
		{6, "晨汐", "浅滩"},
		{12, "日汐", "礁盘"},
		{18, "暮汐", "暗礁"},
		{23, "星汐", "深海"},
	} {
		n := reefTestTime(tc.hour, 0, 0)
		cat := reef(reefTestInput("鱼谱", "", "u-tide", "cat-"+tc.tide, "c", n, st))
		if cat.State != nil || !strings.Contains(cat.Text, tc.tide) || !strings.Contains(cat.Text, tc.spot+" 顺势") {
			t.Fatalf("%s catalog mismatch: %q", tc.tide, cat.Text)
		}
		cast := reef(reefTestInput("钓鱼", "", "u-"+tc.tide, "cast-"+tc.tide, "c", n, st))
		if cast.State == nil || !strings.Contains(cast.Text, tc.tide+"·"+tc.spot+"·顺势") {
			t.Fatalf("%s auto cast mismatch: %q", tc.tide, cast.Text)
		}
	}
}

func TestReefBoundsAndConcurrentReads(t *testing.T) {
	now := reefTestTime(15, 0, 0)
	players := make(map[string]reefUser)
	for i := range 80 {
		key := reefUserHash("user-" + strconv.Itoa(i))
		players[key] = reefUser{Day: "2026-01-02", Casts: 2, Seen: int64(i + 1), Caught: map[int]int{0: 2}}
	}
	rawState := reefState{Version: 1, Players: players, Group: map[int]int{0: 500000, 2: 1, 99: 7}}
	cat := reef(reefTestInput("鱼谱", "", "u-bound", "cat-bound", "chat-b", now, rawState))
	reefTestLimits(t, cat)
	if cat.PNG != nil || cat.State == nil {
		t.Fatalf("catalog should return only repaired state: png=%v state=%v", cat.PNG != nil, cat.State != nil)
	}
	st := reefTestResultState(t, cat)
	if len(st.Players) > reefMaxPlayers || len(st.Group) > len(reefFishTable) {
		t.Fatalf("unbounded state: players=%d group=%d", len(st.Players), len(st.Group))
	}
	if st.Group[0] != reefMaxFishCount {
		t.Fatalf("fish count not clamped: %d", st.Group[0])
	}
	raw, _ := json.Marshal(st)
	if len(raw) > reefStateLimitBytes {
		t.Fatalf("state too large: %d", len(raw))
	}
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			out := reef(reefTestInput("鱼缸", "", "u-"+string(rune('a'+i)), "png-"+string(rune('a'+i)), "c", now, st))
			reefTestLimits(t, out)
			cfg, err := png.DecodeConfig(bytes.NewReader(out.PNG))
			if err != nil || cfg.Width != reefAquariumWidth || cfg.Height != reefAquariumHeight {
				t.Errorf("bad concurrent PNG: %v %dx%d", err, cfg.Width, cfg.Height)
			}
		}(i)
	}
	wg.Wait()
}

func TestReefAquariumPNGAndPreview(t *testing.T) {
	now := reefTestTime(23, 0, 0)
	group := make(map[int]int)
	for id := range reefFishTable {
		group[id] = 1 + id%2
	}
	st := reefState{Version: reefStateVersion, Group: group}
	res := reef(reefTestInput("鱼缸", "", "u-view", "view-1", "chat-view", now, st))
	reefTestLimits(t, res)
	if res.State != nil {
		t.Fatal("valid aquarium read should not write state")
	}
	if len(res.PNG) == 0 || len(res.PNG) >= 1<<20 {
		t.Fatalf("unexpected PNG size: %d", len(res.PNG))
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(res.PNG))
	if err != nil || cfg.Width != 480 || cfg.Height != 300 {
		t.Fatalf("bad PNG config: %+v %v", cfg, err)
	}
	img, err := png.Decode(bytes.NewReader(res.PNG))
	if err != nil {
		t.Fatal(err)
	}
	colors := map[uint32]struct{}{}
	for y := 0; y < img.Bounds().Dy(); y += 3 {
		for x := 0; x < img.Bounds().Dx(); x += 3 {
			r, g, b, _ := img.At(x, y).RGBA()
			colors[(r>>8)<<16|(g>>8)<<8|(b>>8)] = struct{}{}
		}
	}
	if len(colors) < 40 {
		t.Fatalf("aquarium lacks visual variety: %d colors", len(colors))
	}
	if !strings.Contains(res.Text, "16 种") || !strings.Contains(res.Text, "#钓鱼") {
		t.Fatalf("aquarium caption missing guide: %q", res.Text)
	}
	if path := os.Getenv("REEF_PREVIEW"); path != "" {
		if err := os.WriteFile(path, res.PNG, 0o644); err != nil {
			t.Fatalf("write preview: %v", err)
		}
	}
}

func TestReefFishCatalogAndUnlockNotice(t *testing.T) {
	if len(reefFishTable) != 16 || len(reefFishSprites) != len(reefFishTable) {
		t.Fatalf("catalog mismatch: fish=%d sprites=%d", len(reefFishTable), len(reefFishSprites))
	}
	for id, fish := range reefFishTable {
		if fish.Name == "" || len(reefFishSprites[id]) == 0 ||
			fish.Tier < 0 || fish.Tier > 3 || fish.Zone < 0 || fish.Zone > 3 ||
			fish.Scale < 2 || fish.Scale > 3 {
			t.Fatalf("invalid fish definition %d: %+v", id, fish)
		}
		possible := false
		for spot := range reefSpots {
			for tide := range reefTideNames {
				possible = possible || reefFishEligible(id, spot, tide)
			}
		}
		if !possible {
			t.Fatalf("fish %q is unreachable", fish.Name)
		}
	}
	now := reefTestTime(8, 0, 0)
	base := reefState{Version: reefStateVersion, Group: map[int]int{0: 1, 1: 1}}
	var chosenUser, chosenKey string
	for i := 0; i < 500; i++ {
		user, key := "unlock-"+strconv.Itoa(i), "unlock-k-"+strconv.Itoa(i)
		id := reefChooseFish(reefUserHash(user), "chat-unlock", "2026-01-02", reefKeyHash(key), 1, 0, 0, base.Group, 0)
		if id != 0 && id != 1 {
			chosenUser, chosenKey = user, key
			break
		}
	}
	if chosenUser == "" {
		t.Fatal("could not find a new-species deterministic cast")
	}
	res := reef(reefTestInput("钓鱼", "浅滩", chosenUser, chosenKey, "chat-unlock", now, base))
	reefTestLimits(t, res)
	st := reefTestResultState(t, res)
	if len(st.Group) != 3 || !strings.Contains(res.Text, "解锁礁盘") {
		t.Fatalf("third species did not unlock reef: len=%d text=%q", len(st.Group), res.Text)
	}
}
