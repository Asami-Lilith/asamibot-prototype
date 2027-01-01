package arcade

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func streetTestInput(t *testing.T, command, args, user string, now time.Time, prev Result) Input {
	t.Helper()
	var raw json.RawMessage
	if prev.State != nil {
		encoded, err := json.Marshal(prev.State)
		if err != nil {
			t.Fatalf("marshal state: %v", err)
		}
		raw = encoded
	}
	return Input{Command: command, Args: args, User: user, Now: now, State: raw}
}

func streetTestState(t *testing.T, res Result) streetState {
	t.Helper()
	if res.State == nil {
		t.Fatal("expected non-nil state")
	}
	encoded, err := json.Marshal(res.State)
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	var state streetState
	if err := json.Unmarshal(encoded, &state); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	if state.Version != streetStateVersion {
		t.Fatalf("state version = %d", state.Version)
	}
	return state
}

func streetTestRawState(t *testing.T, state streetState) json.RawMessage {
	t.Helper()
	encoded, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("marshal raw state: %v", err)
	}
	return encoded
}

func TestStreetCommandsAndDailyReward(t *testing.T) {
	now := time.Date(2026, 2, 14, 10, 0, 0, 0, time.UTC)
	user := "raw-user-alpha"
	help := street(streetTestInput(t, "造街", "", user, now, Result{}))
	if help.State != nil || len(help.PNG) != 0 {
		t.Fatal("help should not mutate state or render")
	}
	if !strings.Contains(help.Text, "#造街 书店") {
		t.Fatalf("help lacks copyable example: %s", help.Text)
	}
	if len(help.Text) >= streetReplyLimit {
		t.Fatalf("help too long: %d bytes", len(help.Text))
	}

	res := street(streetTestInput(t, "造街", "书店", user, now, Result{}))
	if len(res.PNG) != 0 || res.State == nil {
		t.Fatal("build should only update state")
	}
	if strings.Contains(res.Text, user) {
		t.Fatalf("reply leaked user id: %s", res.Text)
	}
	if !strings.Contains(res.Text, alias(user)) || !strings.Contains(res.Text, "#街景") {
		t.Fatalf("reply missing alias or next step: %s", res.Text)
	}
	state := streetTestState(t, res)
	if len(state.Shops) != 1 || state.Shops[0].Kind != 0 || state.Dawn != 1 {
		t.Fatalf("unexpected first shop: %+v", state)
	}
	raw, _ := json.Marshal(res.State)
	if bytes.Contains(raw, []byte(user)) {
		t.Fatal("persisted state contains raw user id")
	}

	tune := street(streetTestInput(t, "造街", "灯光 霓虹", user, now, res))
	state = streetTestState(t, tune)
	if state.Shops[0].Light != 3 || state.Dawn != 1 {
		t.Fatalf("same-day tune should change light without duplicate reward: %+v", state)
	}
	res = tune
	res = street(streetTestInput(t, "造街", "招牌 布幡", user, now, res))
	res = street(streetTestInput(t, "造街", "装饰 风铃", user, now, res))
	state = streetTestState(t, res)
	if state.Shops[0].Sign != 1 || state.Shops[0].Decor != 1 {
		t.Fatalf("sign/decor not applied: %+v", state.Shops[0])
	}
	res = street(streetTestInput(t, "造街", "换店 花店", user, now, res))
	state = streetTestState(t, res)
	if state.Shops[0].Kind != 2 {
		t.Fatalf("kind change not applied: %+v", state.Shops[0])
	}

	tomorrow := now.Add(24 * time.Hour)
	res = street(streetTestInput(t, "造街", "灯光 月白", user, tomorrow, res))
	state = streetTestState(t, res)
	if state.Shops[0].Light != 1 || state.Dawn != 2 {
		t.Fatalf("next-day action should reward once: %+v", state)
	}
	sameAgain := street(streetTestInput(t, "造街", "灯光 青绿", user, tomorrow, res))
	state = streetTestState(t, sameAgain)
	if state.Dawn != 2 {
		t.Fatalf("second same-day action awarded again: %d", state.Dawn)
	}

	invalid := street(streetTestInput(t, "造街", "灯光 未知注入内容", user, tomorrow, sameAgain))
	if invalid.State != nil || len(invalid.PNG) != 0 {
		t.Fatal("invalid command should not change state or draw")
	}
	if strings.Contains(invalid.Text, "未知注入内容") {
		t.Fatalf("invalid arg echoed: %s", invalid.Text)
	}

	closed := street(streetTestInput(t, "造街", "退店", user, tomorrow, sameAgain))
	state = streetTestState(t, closed)
	if len(state.Shops) != 0 {
		t.Fatalf("closed shop remained: %+v", state)
	}
}

func TestStreetMultiplePlayersAndNeighborLights(t *testing.T) {
	now := time.Date(2026, 2, 14, 11, 0, 0, 0, time.UTC)
	day := streetDay(streetClock(now))
	res := street(streetTestInput(t, "造街", "书店", "user-a-secret", now, Result{}))
	res = street(streetTestInput(t, "造街", "茶铺", "user-b-secret", now, res))
	res = street(streetTestInput(t, "造街", "花店", "user-c-secret", now, res))
	state := streetTestState(t, res)
	if len(state.Shops) != 3 || state.Shops[1].Kind != 1 {
		t.Fatalf("three player builds failed: %+v", state.Shops)
	}

	// Slot 2 belongs to user-b. Lighting with a numeric slot must not change who owns it.
	lit := street(streetTestInput(t, "造街", "点灯 2", "user-a-secret", now, res))
	state = streetTestState(t, lit)
	if state.Shops[1].Sparks != 1 || state.Shops[0].Sparks != 0 {
		t.Fatalf("neighbor light went to wrong shop: %+v", state.Shops)
	}
	if state.Shops[0].LightDay != day || state.Dawn != 3 {
		t.Fatalf("light actor metadata wrong: %+v dawn=%d", state.Shops[0], state.Dawn)
	}
	again := street(streetTestInput(t, "造街", "点灯 2", "user-a-secret", now, lit))
	if again.State != nil {
		t.Fatal("same player should be rate-limited to one neighbor light per day")
	}
	auto := street(streetTestInput(t, "造街", "点灯", "user-b-secret", now, lit))
	state = streetTestState(t, auto)
	if state.Shops[2].Sparks != 1 {
		t.Fatalf("default neighbor light should target next shop: %+v", state.Shops)
	}
	self := street(streetTestInput(t, "造街", "点灯 2", "user-b-secret", now.Add(24*time.Hour), auto))
	if self.State != nil {
		t.Fatal("self lighting should be rejected")
	}
	empty := street(streetTestInput(t, "造街", "点灯 9", "user-c-secret", now.Add(24*time.Hour), auto))
	if empty.State != nil {
		t.Fatal("empty slot lighting should be rejected")
	}
	for _, result := range []Result{lit, auto, self, empty} {
		for _, secret := range []string{"user-a-secret", "user-b-secret", "user-c-secret"} {
			if strings.Contains(result.Text, secret) {
				t.Fatalf("reply leaked raw id: %s", result.Text)
			}
		}
	}
}

func TestStreetCapacityRecycleAndStateSize(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	res := Result{}
	for i := 0; i < streetMaxShops; i++ {
		kind := streetKindName(i % streetKindCount())
		res = street(streetTestInput(t, "造街", kind, "member-"+string(rune('A'+i))+"-private", now, res))
	}
	state := streetTestState(t, res)
	if len(state.Shops) != streetMaxShops {
		t.Fatalf("street should fill to %d, got %d", streetMaxShops, len(state.Shops))
	}
	fullRaw, err := json.Marshal(res.State)
	if err != nil {
		t.Fatal(err)
	}
	if len(fullRaw) >= streetMaxState {
		t.Fatalf("full state too large: %d", len(fullRaw))
	}

	newcomer := "member-newcomer-private"
	joined := street(streetTestInput(t, "造街", "书店", newcomer, now, res))
	state = streetTestState(t, joined)
	if len(state.Shops) != streetMaxShops {
		t.Fatalf("full street changed size: %d", len(state.Shops))
	}
	if streetFindOwn(state.Shops, streetOwner(Input{User: newcomer})) < 0 {
		t.Fatal("newcomer could not join a full street")
	}
	if !strings.Contains(joined.Text, "让位") {
		t.Fatalf("recycle reply unclear: %s", joined.Text)
	}
	if strings.Contains(joined.Text, newcomer) {
		t.Fatal("recycle reply leaked raw id")
	}

	// A displaced owner can always return; no participant remains permanently locked out.
	reclaimed := street(streetTestInput(t, "造街", "茶铺", "member-B-private", now, joined))
	state = streetTestState(t, reclaimed)
	if streetFindOwn(state.Shops, streetOwner(Input{User: "member-B-private"})) < 0 {
		t.Fatal("displaced member could not reclaim")
	}
	fullView := street(Input{Command: "街景", User: "viewer", Now: now, State: streetTestRawState(t, state)})
	streetTestCheckPNG(t, fullView.PNG)
}

func TestStreetCorruptStateRecovery(t *testing.T) {
	now := time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)
	valid := streetShop{Owner: 777, Kind: 0, Light: 0, Sign: 0, Decor: 0}
	cases := []json.RawMessage{
		json.RawMessage("{bad"),
		json.RawMessage("null"),
		json.RawMessage(`{"v":99,"s":[{"u":1,"k":0}]}`),
		json.RawMessage(bytes.Repeat([]byte("x"), streetMaxState+1)),
	}
	for i, raw := range cases {
		in := Input{Command: "造街", Args: "书店", User: "recover-user", Now: now, State: raw}
		res := street(in)
		state := streetTestState(t, res)
		if len(state.Shops) != 1 {
			t.Fatalf("case %d failed to recover: %+v", i, state)
		}
	}
	mixed, _ := json.Marshal(streetState{
		Version: streetStateVersion,
		Shops: []streetShop{
			valid,
			{Owner: 888, Kind: 99, Light: 0, Sign: 0, Decor: 0},
			{Owner: 777, Kind: 2, Light: 1, Sign: 1, Decor: 1},
		},
		Dawn: 999,
	})
	decoded := streetDecode(mixed)
	if len(decoded.Shops) != 1 || decoded.Shops[0].Owner != 777 || decoded.Dawn != streetMaxDawn {
		t.Fatalf("partially corrupt state not sanitized: %+v", decoded)
	}
}

func TestStreetBriefIsPureAndBounded(t *testing.T) {
	now := time.Date(2026, 3, 3, 14, 0, 0, 0, time.UTC)
	if got := streetBrief(nil, now); got != "" {
		t.Fatalf("empty brief = %q", got)
	}
	for _, raw := range []json.RawMessage{
		json.RawMessage("{bad"),
		json.RawMessage(`{"v":1,"s":[]}`),
		json.RawMessage(`{"v":1,"s":[{}]}`),
		json.RawMessage(`{"v":9,"s":[{"u":1,"k":0,"l":0,"g":0,"e":0}]}`),
	} {
		if got := streetBrief(raw, now); got != "" {
			t.Fatalf("invalid brief = %q", got)
		}
	}
	res := street(streetTestInput(t, "造街", "书店", "brief-user-secret", now, Result{}))
	raw, _ := json.Marshal(res.State)
	before := append(json.RawMessage(nil), raw...)
	brief := streetBrief(raw, now)
	if brief == "" || !strings.Contains(brief, "长明街") || !strings.Contains(brief, "今日1店焕新") {
		t.Fatalf("unexpected brief: %q", brief)
	}
	if utf8.RuneCountInString(brief) > 28 {
		t.Fatalf("brief too long: %d runes %q", utf8.RuneCountInString(brief), brief)
	}
	if bytes.Contains([]byte(brief), []byte("brief-user-secret")) ||
		strings.Contains(brief, alias("brief-user-secret")) {
		t.Fatalf("brief leaked identity: %q", brief)
	}
	if !bytes.Equal(raw, before) {
		t.Fatal("streetBrief mutated raw state")
	}
	if nextDay := streetBrief(raw, now.Add(24*time.Hour)); strings.Contains(nextDay, "今日") {
		t.Fatalf("stale today marker: %q", nextDay)
	}
	report := street(Input{Command: "街报", User: "brief-user-secret", Now: now, State: raw})
	if report.PNG != nil || report.State != nil || strings.Contains(report.Text, "brief-user-secret") {
		t.Fatalf("street report should be read-only and anonymous: %+v", report)
	}
}

func TestStreetRenderDeterminismAndPNG(t *testing.T) {
	day := time.Date(2026, 4, 6, 11, 20, 0, 0, time.UTC)
	night := time.Date(2026, 4, 6, 21, 20, 0, 0, time.UTC)
	empty := Result{}
	emptyIn := streetTestInput(t, "街景", "", "render-user", day, empty)
	first := street(emptyIn)
	second := street(emptyIn)
	if len(first.PNG) == 0 || first.State != nil {
		t.Fatal("street view should render png without saving state")
	}
	if second.State != nil || !bytes.Equal(first.PNG, second.PNG) {
		t.Fatal("empty render is not byte-deterministic")
	}
	streetTestCheckPNG(t, first.PNG)

	one := street(streetTestInput(t, "造街", "书店", "one-shop", day, empty))
	oneRaw, _ := json.Marshal(one.State)
	onePNG := street(Input{Command: "街景", User: "viewer", Now: day, State: oneRaw}).PNG
	two := street(streetTestInput(t, "造街", "茶铺", "two-shop", day, one))
	twoRaw, _ := json.Marshal(two.State)
	twoPNG := street(Input{Command: "街景", User: "viewer", Now: day, State: twoRaw}).PNG
	if bytes.Equal(first.PNG, onePNG) || bytes.Equal(onePNG, twoPNG) {
		t.Fatal("empty, first shop, and second shop should render visibly different scenes")
	}

	res := Result{}
	for i, kind := range []string{"书店", "茶铺", "花店", "面包房", "面馆", "钟表铺", "灯铺", "唱片行", "照相馆", "邮局", "书店", "花店", "茶铺", "灯铺"} {
		user := "render-member-" + string(rune('a'+i))
		res = street(streetTestInput(t, "造街", kind, user, day, res))
		if i%3 == 0 {
			res = street(streetTestInput(t, "造街", "灯光 "+streetLightName(i%streetLightCount()), user, day, res))
		}
		if i%4 == 1 {
			res = street(streetTestInput(t, "造街", "招牌 "+streetSignName(i%streetSignCount()), user, day, res))
		}
		if i%2 == 0 {
			res = street(streetTestInput(t, "造街", "装饰 "+streetDecorName(i%streetDecorCount()), user, day, res))
		}
	}
	stateRaw, err := json.Marshal(res.State)
	if err != nil {
		t.Fatal(err)
	}
	busyDay := Input{Command: "街景", User: "viewer", Now: day, State: stateRaw}
	busyNight := Input{Command: "街景", User: "viewer", Now: night, State: stateRaw}
	dayPNG := street(busyDay).PNG
	nightPNG := street(busyNight).PNG
	sameNight := street(busyNight).PNG
	streetTestCheckPNG(t, dayPNG)
	streetTestCheckPNG(t, nightPNG)
	if !bytes.Equal(nightPNG, sameNight) {
		t.Fatal("same time and state did not reproduce identical png bytes")
	}
	if bytes.Equal(first.PNG, dayPNG) {
		t.Fatal("adding shops did not visibly change empty street")
	}
	if bytes.Equal(dayPNG, nightPNG) {
		t.Fatal("day and night rendered identically")
	}
	for _, cmd := range []string{"造街", "街报", "未知"} {
		out := street(Input{Command: cmd, Args: "书店", User: "x", Now: day, State: stateRaw})
		if len(out.PNG) != 0 {
			t.Fatalf("text command %s rendered an image", cmd)
		}
		if len(out.Text) >= streetReplyLimit {
			t.Fatalf("reply too long: %d", len(out.Text))
		}
	}
	if extra := street(Input{Command: "街景", Args: "不应出图", User: "x", Now: day}); len(extra.PNG) != 0 {
		t.Fatal("street view with extra args should be rejected")
	}
}

func streetTestCheckPNG(t *testing.T, data []byte) {
	t.Helper()
	if len(data) == 0 || len(data) >= 1<<20 {
		t.Fatalf("png size out of bounds: %d", len(data))
	}
	if !bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}) {
		t.Fatal("invalid png signature")
	}
	img, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if img.Width != streetRenderW || img.Height != streetRenderH {
		t.Fatalf("unexpected png dimensions: %dx%d", img.Width, img.Height)
	}
	if binary.BigEndian.Uint32(data[16:20]) > uint32(1<<20) {
		t.Fatal("png ihdr size invalid")
	}
}

func TestStreetSample(t *testing.T) {
	output := os.Getenv("STREET_SAMPLE_OUT")
	emptyOutput := os.Getenv("STREET_EMPTY_OUT")
	weatherOutput := os.Getenv("STREET_WEATHER_OUT")
	if output == "" && emptyOutput == "" && weatherOutput == "" {
		t.Skip("street sample output paths not set")
	}
	if emptyOutput != "" {
		emptyShot := street(Input{
			Command: "街景", User: "empty-viewer",
			Now: time.Date(2026, 2, 14, 11, 0, 0, 0, arcadeShanghai()),
		})
		streetTestCheckPNG(t, emptyShot.PNG)
		if err := os.WriteFile(emptyOutput, emptyShot.PNG, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if weatherOutput != "" {
		for offset := 0; offset < 40; offset++ {
			when := time.Date(2026, 2, 1+offset, 15, 0, 0, 0, arcadeShanghai())
			rawWeather := int(seed("street-weather", fmt.Sprintf("%04d:%03d", when.Year(), when.YearDay())) % 10)
			if rawWeather == 9 {
				rainShot := street(Input{Command: "街景", User: "rain-viewer", Now: when})
				streetTestCheckPNG(t, rainShot.PNG)
				if err := os.WriteFile(weatherOutput, rainShot.PNG, 0o644); err != nil {
					t.Fatal(err)
				}
				break
			}
		}
	}
	if output == "" {
		return
	}
	now := time.Date(2026, 2, 14, 18, 22, 0, 0, arcadeShanghai())
	res := Result{}
	kinds := []string{"书店", "茶铺", "花店", "面包房", "面馆", "钟表铺", "灯铺", "唱片行", "照相馆", "邮局", "书店", "花店", "茶铺", "唱片行"}
	for i := 0; i < 14; i++ {
		user := "sample-member-" + string(rune('a'+i))
		res = street(streetTestInput(t, "造街", kinds[i], user, now, res))
		res = street(streetTestInput(t, "造街", "灯光 "+streetLightName(i%streetLightCount()), user, now, res))
		res = street(streetTestInput(t, "造街", "招牌 "+streetSignName(i%streetSignCount()), user, now, res))
		res = street(streetTestInput(t, "造街", "装饰 "+streetDecorName(i%streetDecorCount()), user, now, res))
	}
	for i := 0; i < 9; i++ {
		user := "sample-member-" + string(rune('a'+i))
		res = street(streetTestInput(t, "造街", "点灯 "+strconv.Itoa((i+1)%14+1), user, now.Add(time.Duration(i)*time.Hour), res))
	}
	// Advance to a later day so daily rewards lift sky lanterns above the street.
	nextDay := now.Add(24 * time.Hour)
	for i := 0; i < 9; i++ {
		user := "sample-member-" + string(rune('a'+i))
		res = street(streetTestInput(t, "造街", "灯光 "+streetLightName((i+1)%streetLightCount()), user, nextDay, res))
	}
	shot := street(streetTestInput(t, "街景", "", "sample-viewer", nextDay, res))
	streetTestCheckPNG(t, shot.PNG)
	if err := os.WriteFile(output, shot.PNG, 0o644); err != nil {
		t.Fatal(err)
	}
}
