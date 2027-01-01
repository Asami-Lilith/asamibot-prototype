package arcade

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func meetTestNow() time.Time {
	loc := time.FixedZone("CST", 8*60*60)
	return time.Date(2026, 1, 1, 10, 0, 0, 0, loc)
}

func meetTestRun(t *testing.T, state json.RawMessage, now time.Time, user, args string) (Result, json.RawMessage) {
	t.Helper()
	res := meet(Input{Command: "凑局", Args: args, User: user, Now: now, State: state})
	if res.Text == "" {
		t.Fatalf("%q returned empty text", args)
	}
	if len(res.Text) >= 1600 {
		t.Fatalf("%q reply too large: %d bytes", args, len(res.Text))
	}
	next := state
	if res.State != nil {
		var err error
		next, err = json.Marshal(res.State)
		if err != nil {
			t.Fatalf("%q state marshal: %v", args, err)
		}
	}
	return res, next
}

func TestMeetFlowAndBrief(t *testing.T) {
	now := meetTestNow()
	res, state := meetTestRun(t, nil, now, "owner", "发起 桌游")
	if !strings.Contains(res.Text, "桌游局已发起") ||
		!strings.Contains(res.Text, "1. 01-02 周五 14:00-16:00") ||
		!strings.Contains(res.Text, "6. 01-04 周日 19:30-21:30") {
		t.Fatalf("unexpected create text: %s", res.Text)
	}
	brief := meetBrief(state, now)
	if !strings.Contains(brief, "桌游") || utf8.RuneCountInString(brief) > 28 {
		t.Fatalf("bad brief: %q", brief)
	}

	res, state = meetTestRun(t, state, now, "u1", "选 1 3 4")
	if !strings.Contains(res.Text, alias("u1")) || strings.Contains(res.Text, "u1") {
		t.Fatalf("select alias or privacy failed: %s", res.Text)
	}
	state = meetTestSave(t, state, now, "u2", "选 3 4")
	state = meetTestSave(t, state, now, "u3", "选 4 6")

	stats, _ := meetTestRun(t, state, now, "owner", "统计")
	if !strings.Contains(stats.Text, "推荐：4号（3人交集）") ||
		!strings.Contains(stats.Text, alias("u1")) ||
		!strings.Contains(stats.Text, alias("u2")) ||
		!strings.Contains(stats.Text, alias("u3")) {
		t.Fatalf("unexpected stats: %s", stats.Text)
	}
	blocked, same := meetTestRun(t, state, now, "u1", "敲定")
	if !strings.Contains(blocked.Text, "只有发起人") || !bytes.Equal(same, state) {
		t.Fatalf("non-owner confirm was not blocked: %s", blocked.Text)
	}
	blocked, same = meetTestRun(t, state, now, "u2", "取消")
	if !strings.Contains(blocked.Text, "只有发起人") || !bytes.Equal(same, state) {
		t.Fatalf("non-owner cancel was not blocked: %s", blocked.Text)
	}

	res, state = meetTestRun(t, state, now, "owner", "敲定")
	if !strings.Contains(res.Text, "桌游局已敲定：01-03 周六 19:30-21:30") {
		t.Fatalf("auto confirm picked wrong slot: %s", res.Text)
	}
	brief = meetBrief(state, now.Add(time.Hour))
	wantBrief := "桌游局已敲定 01-03 19:30，3人已选"
	if brief != wantBrief || utf8.RuneCountInString(brief) > 28 {
		t.Fatalf("confirmed brief = %q, want %q", brief, wantBrief)
	}
	later, _ := meetTestRun(t, state, now.Add(25*time.Hour), "u1", "统计")
	if !strings.Contains(later.Text, "01-03 周六 19:30-21:30") {
		t.Fatalf("confirmed time drifted: %s", later.Text)
	}
	var st meetState
	if err := json.Unmarshal(state, &st); err != nil {
		t.Fatal(err)
	}
	expired, cleared := meetTestRun(t, state, time.Unix(st.ChosenEnd, 0), "u1", "统计")
	if !strings.Contains(expired.Text, "过期") || cleared == nil || meetBrief(cleared, now) != "" {
		t.Fatalf("confirmed slot did not expire cleanly: %s", expired.Text)
	}
}

func meetTestSave(t *testing.T, state json.RawMessage, now time.Time, user, args string) json.RawMessage {
	t.Helper()
	_, next := meetTestRun(t, state, now, user, args)
	return next
}

func TestMeetTieExpiryAndCancel(t *testing.T) {
	now := meetTestNow()
	_, state := meetTestRun(t, nil, now, "owner", "发起 桌游")
	state = meetTestSave(t, state, now, "uA", "选 1 2")
	state = meetTestSave(t, state, now, "uB", "选 1 2")
	stats, _ := meetTestRun(t, state, now, "owner", "统计")
	if !strings.Contains(stats.Text, "推荐：1号（2人交集）") {
		t.Fatalf("tie was not stable: %s", stats.Text)
	}
	_, cleared := meetTestRun(t, state, now, "owner", "取消")
	if meetBrief(cleared, now) != "" {
		t.Fatalf("cancel left brief: %q", meetBrief(cleared, now))
	}

	_, state = meetTestRun(t, nil, now, "owner", "发起 桌游")
	state = meetTestSave(t, state, now, "uA", "选 1 5")
	state = meetTestSave(t, state, now, "uB", "选 5")
	state = meetTestSave(t, state, now, "uC", "选 2")
	stats, _ = meetTestRun(t, state, now, "owner", "统计")
	if !strings.Contains(stats.Text, "推荐：5号") {
		t.Fatalf("cross-day max intersection failed: %s", stats.Text)
	}
	stats, state = meetTestRun(t, state, now.Add(34*time.Hour), "owner", "统计")
	if !strings.Contains(stats.Text, "1. 01-03 周六 14:00-16:00") ||
		strings.Contains(stats.Text, alias("uC")) ||
		!strings.Contains(stats.Text, alias("uA")+"[3]") {
		t.Fatalf("partial expiry renumbering failed: %s", stats.Text)
	}
	expired, cleared := meetTestRun(t, state, now.Add(82*time.Hour), "owner", "统计")
	if !strings.Contains(expired.Text, "过期") || meetBrief(cleared, now) != "" {
		t.Fatalf("open slots did not fully expire: %s", expired.Text)
	}

	_, confirmed := meetTestRun(t, nil, now, "owner", "发起 桌游")
	confirmed = meetTestSave(t, confirmed, now, "owner", "敲定 1")
	var st meetState
	if err := json.Unmarshal(confirmed, &st); err != nil {
		t.Fatal(err)
	}
	inProgress := time.Unix(st.ChosenStart, 0).Add(10 * time.Minute)
	if meetBrief(confirmed, inProgress) == "" {
		t.Fatal("confirmed meetup vanished before its end")
	}
	if brief := meetBrief(confirmed, time.Unix(st.ChosenEnd, 0)); brief != "" {
		t.Fatalf("confirmed brief survived expiry: %q", brief)
	}

	_, ownerState := meetTestRun(t, nil, now, "owner", "发起 桌游")
	ownerState = meetTestSave(t, ownerState, now, "owner", "选 1 2")
	var res Result
	res, ownerState = meetTestRun(t, ownerState, now, "owner", "退出")
	var afterExit meetState
	if err := json.Unmarshal(ownerState, &afterExit); err != nil ||
		!strings.Contains(res.Text, "已退出") || len(afterExit.People) != 0 ||
		afterExit.Owner != seed("meet", "owner") || afterExit.Status != meetOpen {
		t.Fatalf("owner exit damaged meetup: %s", res.Text)
	}
	res, ownerState = meetTestRun(t, ownerState, now, "owner", "取消")
	if !strings.Contains(res.Text, "已取消") || meetBrief(ownerState, now) != "" {
		t.Fatal("owner lost organizer permission after exiting selection")
	}
}

func TestMeetGuardsCapacityAndRecovery(t *testing.T) {
	now := meetTestNow()
	_, state := meetTestRun(t, nil, now, "owner-<secret-123>", "发起 桌游")
	res, same := meetTestRun(t, state, now, "u1", "发起 <script>alert(1)</script>")
	if !strings.Contains(res.Text, "内置词库") || strings.Contains(res.Text, "<script>") ||
		!bytes.Equal(same, state) {
		t.Fatalf("invalid activity handling failed: %s", res.Text)
	}
	res, same = meetTestRun(t, state, now, "u1", "未知指令 \"'><img src=x>")
	if strings.Contains(res.Text, "<img") || !bytes.Equal(same, state) {
		t.Fatalf("unknown command leaked input: %s", res.Text)
	}
	for _, bad := range []string{"选 0", "选 7", "选 abc", "选", "选 1,,x", "敲定 9"} {
		res, same = meetTestRun(t, state, now, "owner-<secret-123>", bad)
		if !strings.Contains(res.Text, "编号无效") && !strings.Contains(res.Text, "无法自动推荐") ||
			!bytes.Equal(same, state) {
			t.Fatalf("invalid args changed state for %q: %s", bad, res.Text)
		}
	}
	state = meetTestSave(t, state, now, "u1", "选 1,3、4，4")
	var st meetState
	if err := json.Unmarshal(state, &st); err != nil || len(st.People) != 1 ||
		len(st.People[0].Choices) != 3 {
		t.Fatalf("separator parsing failed: %+v (%v)", st, err)
	}
	for i := 2; i <= meetMaxPeople; i++ {
		state = meetTestSave(t, state, now, "member"+strconv.Itoa(i), "选 1")
	}
	res, same = meetTestRun(t, state, now, "member21", "选 1")
	if !strings.Contains(res.Text, "已达上限") || !bytes.Equal(same, state) {
		t.Fatalf("capacity limit failed: %s", res.Text)
	}
	state = meetTestSave(t, state, now, "u1", "选 2")
	res, state = meetTestRun(t, state, now, "member2", "退出")
	if !strings.Contains(res.Text, "已退出") {
		t.Fatalf("exit failed: %s", res.Text)
	}
	state = meetTestSave(t, state, now, "member21", "选 1")
	if brief := meetBrief(state, now); !strings.Contains(brief, "20人已选") {
		t.Fatalf("unexpected full brief: %q", brief)
	}
	res, same = meetTestRun(t, state, now, "stranger", "退出")
	if !strings.Contains(res.Text, "还没有选择") || !bytes.Equal(same, state) {
		t.Fatalf("missing selection exit was not clean: %s", res.Text)
	}
	res, same = meetTestRun(t, state, now, "owner-<secret-123>", "取消")
	if strings.Contains(res.Text, "secret") || strings.Contains(res.Text, "owner-") ||
		meetBrief(same, now) != "" {
		t.Fatalf("cancel leaked identity: %s", res.Text)
	}

	for _, raw := range []json.RawMessage{
		json.RawMessage("{broken"),
		json.RawMessage(`{"v":99,"a":"桌游","u":"open","o":1,"l":[{"s":1,"e":2}]}`),
		json.RawMessage(bytes.Repeat([]byte("x"), meetMaxStateBytes+1)),
	} {
		res, cleaned := meetTestRun(t, raw, now, "u1", "统计")
		if !strings.Contains(res.Text, "已重置") || len(cleaned) == 0 ||
			meetBrief(raw, now) != "" || meetBrief(cleaned, now) != "" {
			t.Fatalf("corrupt state was not recovered: %s", res.Text)
		}
	}

	_, valid := meetTestRun(t, nil, now, "u1", "发起 桌游")
	valid = meetTestSave(t, valid, now, "u1", "选 1")
	var fields map[string]any
	if err := json.Unmarshal(valid, &fields); err != nil {
		t.Fatal(err)
	}
	fields["p"].([]any)[0].(map[string]any)["n"] = "恶意姓名<script>"
	malicious, _ := json.Marshal(fields)
	res, cleaned := meetTestRun(t, malicious, now, "u1", "统计")
	if !strings.Contains(res.Text, "已重置") || strings.Contains(res.Text, "恶意") ||
		strings.Contains(res.Text, "<script>") || meetBrief(malicious, now) != "" {
		t.Fatalf("malicious state leaked or survived: %s", res.Text)
	}
	res, recovered := meetTestRun(t, cleaned, now, "u1", "发起 约饭")
	if !strings.Contains(res.Text, "约饭局已发起") || !strings.Contains(meetBrief(recovered, now), "约饭") {
		t.Fatalf("failed to start after recovery: %s", res.Text)
	}
}

func TestMeetActivitiesAndShanghaiTime(t *testing.T) {
	now := meetTestNow()
	for _, activity := range []string{"桌游", "约饭", "开黑", "散步", "读书"} {
		res, state := meetTestRun(t, nil, now, "owner", "发起 "+activity)
		if !strings.Contains(res.Text, activity+"局已发起") ||
			len(bytes.TrimSpace(state)) == 0 {
			t.Fatalf("activity %s failed: %s", activity, res.Text)
		}
	}
	utc := time.Date(2026, 12, 31, 18, 0, 0, 0, time.UTC)
	res, state := meetTestRun(t, nil, utc, "owner", "发起 桌游")
	if !strings.Contains(res.Text, "1. 01-02 周六 14:00-16:00") {
		t.Fatalf("Shanghai date conversion failed: %s", res.Text)
	}
	copyRaw := append(json.RawMessage(nil), state...)
	first := meetBrief(state, utc)
	second := meetBrief(state, utc)
	if first != second || !bytes.Equal(copyRaw, state) || first == "" {
		t.Fatalf("brief mutated input or was unstable: %q %q", first, second)
	}
	if meetBrief(nil, utc) != "" || meetBrief(json.RawMessage("null"), utc) != "" {
		t.Fatal("empty state should have empty brief")
	}
}
