package arcade

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func roamTestAt(year, month, day, hour, minute int) time.Time {
	return time.Date(year, time.Month(month), day, hour, minute, 0, 0, arcadeShanghai())
}

func roamTestState(t *testing.T, res Result) roamState {
	t.Helper()
	s, ok := res.State.(roamState)
	if !ok {
		t.Fatalf("state type = %T, want roamState", res.State)
	}
	return s
}

func roamTestRun(state *roamState, cmd, args, user string, now time.Time) Result {
	in := Input{Command: cmd, Args: args, User: user, Now: now}
	if state != nil {
		raw, _ := json.Marshal(*state)
		in.State = raw
	}
	return roam(in)
}

func TestRoamInitialContentAndChoices(t *testing.T) {
	now := roamTestAt(2026, 2, 3, 9, 0)
	view := roamTestRun(nil, "猫旅", "查看", "甲", now)
	if view.State != nil || !strings.Contains(view.Text, "旅行箱") ||
		!strings.Contains(view.Text, "下一步") {
		t.Fatalf("fresh view = %q state=%#v", view.Text, view.State)
	}
	book := roamTestRun(nil, "旅册", "", "甲", now)
	if book.State != nil || !strings.Contains(book.Text, "0/6") ||
		!strings.Contains(book.Text, "星屑邮局") {
		t.Fatalf("fresh book = %q state=%#v", book.Text, book.State)
	}
	cases := []struct {
		args, dest, item string
	}{
		{"沿河 纸伞", "云鲸观测站", "鲸息玻璃片"},
		{"沿河 糖罐", "倒行车站", "逆时针车票"},
		{"沿河 旧票", "旧磁带港", "潮声磁带"},
		{"登高 糖罐", "雾灯图书馆", "空白借书签"},
		{"登高 2", "雾灯图书馆", "空白借书签"},
		{"登高 旧票", "盐月集市", "月盐糖"},
		{"穿夜 糖罐", "星屑邮局", "未寄星戳"},
	}
	for _, tc := range cases {
		res := roamTestRun(nil, "猫旅", "出发 "+tc.args, "甲", now)
		s := roamTestState(t, res)
		want := roamPlaceAt(s.Dest)
		if want.Name != tc.dest || want.Item != tc.item ||
			!s.Active || s.Owner != roamActor("甲") ||
			!strings.Contains(res.Text, tc.dest) ||
			!strings.Contains(res.Text, "下一步") {
			t.Fatalf("args %q: place=%q item=%q active=%v text=%q", tc.args, want.Name, want.Item, s.Active, res.Text)
		}
		if len(res.Text) >= 1600 {
			t.Fatalf("reply too long: %d bytes", len(res.Text))
		}
	}
	bad := roamTestRun(nil, "猫旅", "出发 飞走 纸伞", "甲", now)
	if bad.State != nil || strings.Contains(bad.Text, "飞走") ||
		!strings.Contains(bad.Text, "下一步") {
		t.Fatalf("bad choice = %q state=%#v", bad.Text, bad.State)
	}
}

func TestRoamProgressOvernightAndCollection(t *testing.T) {
	start := roamTestAt(2026, 2, 3, 23, 30)
	launch := roamTestRun(nil, "猫旅", "出发 沿河 纸伞", "甲", start)
	s := roamTestState(t, launch)
	early := roamTestRun(&s, "猫旅", "查看", "乙", start.Add(2*time.Minute))
	if early.State != nil || !strings.Contains(early.Text, "已行2分") ||
		!strings.Contains(early.Text, roamPlaceAt(0).Early) {
		t.Fatalf("early view = %q", early.Text)
	}
	mid := roamTestRun(&s, "猫旅", "查看", "甲", start.Add(20*time.Minute))
	if !strings.Contains(mid.Text, roamPlaceAt(0).Mid) {
		t.Fatalf("mid view = %q", mid.Text)
	}
	nextMorning := roamTestAt(2026, 2, 4, 7, 30)
	arrived := roamTestRun(&s, "猫旅", "查看", "乙", nextMorning)
	if !strings.Contains(arrived.Text, "归来") || !strings.Contains(arrived.Text, "30分钟") ||
		!strings.Contains(arrived.Text, "同伴") || !strings.Contains(arrived.Text, "接回") {
		t.Fatalf("arrived view = %q", arrived.Text)
	}
	stolen := roamTestRun(&s, "猫旅", "接回", "乙", start.Add(6*time.Hour))
	if stolen.State != nil || !strings.Contains(stolen.Text, "出发者") {
		t.Fatalf("other player collect = %q state=%#v", stolen.Text, stolen.State)
	}
	got := roamTestRun(&s, "猫旅", "接回", "甲", nextMorning)
	after := roamTestState(t, got)
	if after.Active || len(after.Stamps) != 1 || after.Stamps[0].Place != 0 ||
		after.Stamps[0].Count != 1 || after.Last != 1 ||
		!strings.Contains(got.Text, "鲸息玻璃片") {
		t.Fatalf("collection state=%#v text=%q", after, got.Text)
	}
	again := roamTestRun(&after, "猫旅", "出发 沿河 纸伞", "甲", nextMorning.Add(time.Hour))
	if !strings.Contains(again.Text, roamPlaceAt(0).Carry) {
		t.Fatalf("next story lacks previous item: %q", again.Text)
	}
	s2 := roamTestState(t, again)
	repeated := roamTestState(t, roamTestRun(&s2, "猫旅", "接回", "甲", nextMorning.Add(7*time.Hour)))
	if len(repeated.Stamps) != 1 || repeated.Stamps[0].Count != 2 {
		t.Fatalf("repeat stamp state=%#v", repeated)
	}
}

func TestRoamPermanentStampsAndBook(t *testing.T) {
	now := roamTestAt(2026, 4, 1, 8, 0)
	var s roamState
	for _, choices := range []string{"1 1", "1 2", "1 3", "2 2", "2 3", "3 2"} {
		res := roamTestRun(&s, "猫旅", "出发 "+choices, "甲", now)
		s = roamTestState(t, res)
		s = roamTestState(t, roamTestRun(&s, "猫旅", "接回", "甲", now.Add(6*time.Hour)))
		now = now.Add(7 * time.Hour)
	}
	if len(s.Stamps) != 6 || len(s.Stamps) > roamPlaceTotal {
		t.Fatalf("stamps=%#v", s.Stamps)
	}
	book := roamTestRun(&s, "旅册", "", "乙", now)
	if book.State != nil || !strings.Contains(book.Text, "6/6") ||
		!strings.Contains(book.Text, "六枚印章齐全") {
		t.Fatalf("complete book = %q", book.Text)
	}
	for i := 0; i < roamPlaceTotal; i++ {
		p := roamPlaceAt(i)
		if !strings.Contains(book.Text, p.Item) {
			t.Fatalf("book missing %q", p.Item)
		}
	}
}

func TestRoamBriefReadOnlyAndBounded(t *testing.T) {
	now := roamTestAt(2026, 6, 8, 10, 0)
	if got := roamBrief(nil, now); got != "" {
		t.Fatalf("empty brief = %q", got)
	}
	fresh, _ := json.Marshal(roamFresh())
	if got := roamBrief(fresh, now); got != "" {
		t.Fatalf("fresh brief = %q", got)
	}
	active := roamState{
		Version: roamVersion, Active: true, Owner: roamActor("secret-user"),
		Start: now.Unix(), Route: 0, Pack: 0, Dest: 0,
	}
	cases := []struct {
		at   time.Time
		want string
	}{
		{now, "猫旅：云鲸观测站刚启程"},
		{now.Add(3 * time.Minute), "猫旅：云鲸观测站行3分"},
		{now.Add(2 * time.Hour), "猫旅：云鲸观测站行2时"},
		{now.Add(6 * time.Hour), "猫旅：云鲸观测站已归航"},
	}
	for _, tc := range cases {
		raw, _ := json.Marshal(active)
		before := string(raw)
		got := roamBrief(raw, tc.at)
		if got != tc.want || len([]rune(got)) > 28 || string(raw) != before {
			t.Fatalf("brief at %v = %q, want %q", tc.at, got, tc.want)
		}
		if strings.Contains(got, "secret-user") || strings.Contains(got, "甲") {
			t.Fatalf("brief leaked identity: %q", got)
		}
	}
	two := roamState{
		Version: roamVersion, Last: 2,
		Stamps: []roamStamp{{Place: 0, Count: 1}, {Place: 1, Count: 2}},
	}
	raw, _ := json.Marshal(two)
	if got := roamBrief(raw, now); got != "猫旅：已盖2枚章，待再出发" {
		t.Fatalf("two-stamp brief = %q", got)
	}
	full := roamState{Version: roamVersion, Last: 6}
	for i := 0; i < roamPlaceTotal; i++ {
		full.Stamps = append(full.Stamps, roamStamp{Place: i, Count: 1})
	}
	raw, _ = json.Marshal(full)
	if got := roamBrief(raw, now); got != "猫旅：六站印章已集齐" {
		t.Fatalf("full brief = %q", got)
	}
	extra := json.RawMessage(`{"v":1,"a":true,"o":7,"s":1770000000,"r":0,"k":0,"d":0,"name":"Secret","text":"user words"}`)
	got := roamBrief(extra, time.Unix(1770000120, 0))
	if strings.Contains(got, "Secret") || strings.Contains(got, "user words") ||
		strings.Contains(got, `"o"`) {
		t.Fatalf("extra fields leaked: %q", got)
	}
	for _, bad := range []json.RawMessage{
		json.RawMessage(`{bad`),
		json.RawMessage(`{"v":2}`),
		json.RawMessage(`{"v":1,"a":true,"o":1,"s":0,"r":9,"k":0,"d":0}`),
		json.RawMessage(`{"v":1,"m":[{"p":0,"c":1},{"p":0,"c":2}]}`),
		json.RawMessage(make([]byte, arcadeMaxStateBytes+1)),
	} {
		if got := roamBrief(bad, now); got != "" {
			t.Fatalf("invalid brief = %q", got)
		}
	}
}

func TestRoamBadStateTimeoutAndMultiPlayer(t *testing.T) {
	now := roamTestAt(2026, 8, 1, 10, 0)
	badIn := Input{Command: "猫旅", Args: "查看", User: "甲", Now: now, State: json.RawMessage(`{broken`)}
	recovered := roam(badIn)
	rs := roamTestState(t, recovered)
	if !rs.Active && len(rs.Stamps) == 0 && rs.Version != roamVersion {
		t.Fatalf("recovered state = %#v", rs)
	}
	launched := roamTestState(t, roamTestRun(&rs, "猫旅", "出发 沿河 纸伞", "甲", now))
	if !launched.Active {
		t.Fatalf("launch after recovery = %#v", launched)
	}
	busy := roamTestRun(&launched, "猫旅", "出发 登高 糖罐", "乙", now.Add(time.Minute))
	if busy.State != nil || !strings.Contains(busy.Text, "还在路上") {
		t.Fatalf("second player launch = %q state=%#v", busy.Text, busy.State)
	}
	shared := roamTestRun(&launched, "猫旅", "查看", "乙", now.Add(2*time.Minute))
	if shared.State != nil || !strings.Contains(shared.Text, "已行2分") {
		t.Fatalf("shared view = %q", shared.Text)
	}
	late := now.Add(365 * 24 * time.Hour)
	if got := roamTestRun(&launched, "猫旅", "查看", "乙", late); !strings.Contains(got.Text, "归来") {
		t.Fatalf("timeout view = %q", got.Text)
	}
	if got := roamTestRun(&launched, "猫旅", "接回", "乙", now.Add(time.Duration(roamJourneySecond)*time.Second)); got.State != nil {
		t.Fatalf("other player collected: %#v", got.State)
	}
	owned := roamTestRun(&launched, "猫旅", "接回", "甲", late)
	if got := roamTestState(t, owned); len(got.Stamps) != 1 || got.Active {
		t.Fatalf("timeout collect = %#v", got)
	}
	inject := roamTestRun(nil, "猫旅", "出发 <script> 纸伞", "user-987654", now)
	if strings.Contains(inject.Text, "script") || strings.Contains(inject.Text, "user-987654") ||
		!strings.Contains(inject.Text, "下一步") {
		t.Fatalf("injection echoed: %q", inject.Text)
	}
	capped := launched
	capped.Stamps = []roamStamp{{Place: 0, Count: roamMaxCount}}
	capped.Last = 1
	got := roamTestState(t, roamTestRun(&capped, "猫旅", "接回", "甲", late))
	if got.Stamps[0].Count != roamMaxCount {
		t.Fatalf("count not capped: %#v", got.Stamps)
	}
	raw, err := json.Marshal(got)
	if err != nil || len(raw) > arcadeMaxStateBytes {
		t.Fatalf("state bytes=%d err=%v", len(raw), err)
	}
	book := roamTestRun(&got, "旅册", "", "甲", late)
	if len(book.Text) >= 1600 || !strings.Contains(book.Text, "下一步") {
		t.Fatalf("book bytes=%d text=%q", len(book.Text), book.Text)
	}
}

func TestRoamOwnerGraceUnblocksGroup(t *testing.T) {
	start := roamTestAt(2026, 9, 1, 22, 0)
	launched := roamTestState(t, roamTestRun(nil, "猫旅", "出发 沿河 纸伞", "出发者", start))
	justBefore := start.Add(time.Duration(roamJourneySecond+roamOwnerGrace-1) * time.Second)
	denied := roamTestRun(&launched, "猫旅", "接回", "同伴", justBefore)
	if denied.State != nil || !strings.Contains(denied.Text, "30分钟") {
		t.Fatalf("同伴提前接回 = %q state=%#v", denied.Text, denied.State)
	}
	atGrace := start.Add(time.Duration(roamJourneySecond+roamOwnerGrace) * time.Second)
	got := roamTestRun(&launched, "猫旅", "接回", "同伴", atGrace)
	s := roamTestState(t, got)
	if s.Active || len(s.Stamps) != 1 || s.Stamps[0].Place != 0 {
		t.Fatalf("宽限后同伴接回 = %#v text=%q", s, got.Text)
	}
}
