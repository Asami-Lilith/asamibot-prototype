package arcade

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

type nightHarness struct {
	t    *testing.T
	now  time.Time
	raw  json.RawMessage
	chat string
}

func newNightHarness(t *testing.T) *nightHarness {
	t.Helper()
	return &nightHarness{
		t:    t,
		now:  time.Date(2027, 1, 2, 22, 0, 0, 0, time.FixedZone("CST", 8*3600)),
		chat: "night-group",
	}
}

func (h *nightHarness) do(command, args, user string) Result {
	h.t.Helper()
	in := Input{
		Command: command, Args: args, Bot: "night-bot", Chat: h.chat,
		User: user, Now: h.now, State: append(json.RawMessage(nil), h.raw...),
	}
	res := night(in)
	if res.Text == "" || len(res.Text) > arcadeMaxOutputBytes ||
		!utf8.ValidString(res.Text) {
		h.t.Fatalf("invalid reply (%d bytes): %q", len(res.Text), res.Text)
	}
	if !strings.Contains(res.Text, "\n下一步：") {
		h.t.Fatalf("reply lacks explicit next step: %q", res.Text)
	}
	if strings.Contains(in.User, "user-") && strings.Contains(res.Text, in.User) {
		h.t.Fatalf("reply leaked raw user id %q: %q", in.User, res.Text)
	}
	if res.State != nil {
		encoded, err := json.Marshal(res.State)
		if err != nil {
			h.t.Fatalf("marshal state: %v", err)
		}
		h.raw = encoded
	}
	return res
}

func (h *nightHarness) state() nightState {
	h.t.Helper()
	var st nightState
	if err := json.Unmarshal(h.raw, &st); err != nil {
		h.t.Fatalf("decode state: %v (%s)", err, h.raw)
	}
	return st
}

func TestNightFullFlowPNGAndReport(t *testing.T) {
	h := newNightHarness(t)
	res := h.do("跑团", "开团 灯师", "user-host")
	if len(res.PNG) != 0 {
		t.Fatalf("开团 should be text only, got %d PNG bytes", len(res.PNG))
	}
	st := h.state()
	if st.Phase != nightPhaseLobby || len(st.Members) != 1 {
		t.Fatalf("unexpected lobby state: %+v", st)
	}

	h.do("跑团", "加入 潜客", "user-diver")
	h.do("跑团", "加入 信使", "user-courier")
	before := h.state()
	dup := h.do("跑团", "加入 灯师", "user-diver")
	if len(h.state().Members) != len(before.Members) ||
		!strings.Contains(dup.Text, "未重复加入") {
		t.Fatalf("duplicate join was not rejected: %q", dup.Text)
	}

	nonHost := h.do("跑团", "出发", "user-diver")
	if h.state().Phase != nightPhaseLobby || !strings.Contains(nonHost.Text, "只有团长") {
		t.Fatalf("non-host start should fail: %q", nonHost.Text)
	}
	start := h.do("跑团", "出发", "user-host")
	if len(start.PNG) == 0 {
		t.Fatal("successful start must attach Result.PNG")
	}
	if !strings.Contains(start.Text, "状态：得分 0/8，已选 0/3") ||
		!strings.Contains(start.Text, "\n  1. ") ||
		!strings.Contains(start.Text, "\n  2. ") {
		t.Fatalf("scene layout is not one-screen/status/indented options: %q", start.Text)
	}
	st = h.state()
	if st.Phase != nightPhasePlay || st.Act != 0 || st.Score != 0 {
		t.Fatalf("unexpected started state: %+v", st)
	}
	users := []string{"user-host", "user-diver", "user-courier"}
	for act := 0; act < nightActs; act++ {
		_, _, _, _, favored := nightScene(st.Seed, act)
		choice := strconvItoa(favored)
		first := h.do("跑团", choice, users[0])
		if len(first.PNG) != 0 {
			t.Fatalf("投票 act %d should be text only", act)
		}
		dupVote := h.do("跑团", choice, users[0])
		if !strings.Contains(dupVote.Text, "未重复计票") {
			t.Fatalf("duplicate vote was not blocked: %q", dupVote.Text)
		}
		second := h.do("跑团", choice, users[1])
		if len(second.PNG) != 0 {
			t.Fatalf("中间投票 act %d should be text only", act)
		}
		last := h.do("跑团", choice, users[2])
		st = h.state()
		if act < nightActs-1 {
			if len(last.PNG) != 0 || st.Act != act+1 ||
				st.Score != (act+1)*2 {
				t.Fatalf("act %d resolution mismatch: png=%d state=%+v",
					act, len(last.PNG), st)
			}
		} else if len(last.PNG) == 0 || st.Phase != nightPhaseDone ||
			st.Score != 8 {
			t.Fatalf("final resolution mismatch: png=%d state=%+v",
				len(last.PNG), st)
		}
	}
	wantFinal := nightFinal(st.Seed, 8, 8)
	if st.FinalText != wantFinal {
		t.Fatalf("final text = %q, want %q", st.FinalText, wantFinal)
	}
	report := h.do("跑团", "战报", "user-diver")
	if len(report.PNG) != 0 || !strings.Contains(report.Text, "雾港夜班·战报") ||
		!strings.Contains(report.Text, "最终得分：8/8") ||
		!strings.Contains(report.Text, wantFinal) {
		t.Fatalf("bad report: %q", report.Text)
	}
	reopen := h.do("跑团", "开团 信使", "user-courier")
	if len(reopen.PNG) != 0 || h.state().Phase != nightPhaseLobby ||
		h.state().Host != "user-courier" {
		t.Fatalf("finished table should reopen: %q %+v", reopen.Text, h.state())
	}
}

func strconvItoa(v int) string {
	if v == 1 {
		return "1"
	}
	return "2"
}

func TestNightPNGNilOnOtherFlows(t *testing.T) {
	h := newNightHarness(t)
	if res := h.do("团况", "", "user-a"); len(res.PNG) != 0 {
		t.Fatalf("#团况 should not render PNG")
	}
	if res := h.do("跑团", "教学", "user-a"); len(res.PNG) != 0 {
		t.Fatalf("教学 should not render PNG")
	}
}

func TestNightSupportTimeoutAndRisk(t *testing.T) {
	h := newNightHarness(t)
	h.do("跑团", "开团 灯师", "user-host")
	h.do("跑团", "加入 潜客", "user-diver")
	if len(h.do("跑团", "出发", "user-host").PNG) == 0 {
		t.Fatal("start must attach PNG")
	}
	st := h.state()
	_, _, _, _, favored := nightScene(st.Seed, 0)

	help := h.do("跑团", "助阵", "user-helper")
	if len(help.PNG) != 0 || len(h.state().Helpers) != 1 ||
		!strings.Contains(help.Text, "仅抵消风险") {
		t.Fatalf("support not recorded correctly: %q %+v", help.Text, h.state())
	}
	dupHelp := h.do("跑团", "助阵", "user-helper")
	if len(h.state().Helpers) != 1 || !strings.Contains(dupHelp.Text, "未重复记录") {
		t.Fatalf("duplicate support not rejected: %q", dupHelp.Text)
	}
	memberHelp := h.do("跑团", "助阵", "user-host")
	if len(h.state().Helpers) != 1 || !strings.Contains(memberHelp.Text, "成员不能助阵") {
		t.Fatalf("member support not rejected: %q", memberHelp.Text)
	}
	early := h.do("跑团", "催场", "user-diver")
	if !strings.Contains(early.Text, "尚未超时") || h.state().Act != 0 {
		t.Fatalf("non-host early hurry should fail: %q", early.Text)
	}
	vote := h.do("跑团", strconvItoa(favored), "user-host")
	if len(vote.PNG) != 0 || !strings.Contains(vote.Text, "1/2") {
		t.Fatalf("first vote mismatch: %q", vote.Text)
	}

	h.now = h.now.Add(nightActTimeout + time.Minute)
	hurry := h.do("跑团", "催场", "user-diver")
	st = h.state()
	if len(hurry.PNG) != 0 || st.Act != 1 || len(st.History) != 1 ||
		st.History[0].Auto != 1 || st.History[0].Help != 1 ||
		st.History[0].Good+st.History[0].Bad != 2 {
		t.Fatalf("timeout auto resolution mismatch: %q %+v", hurry.Text, st)
	}
	if st.History[0].Risk < 0 || st.History[0].Risk > 1 {
		t.Fatalf("support did not bound risk: %+v", st.History[0])
	}

	_, _, _, _, favored = nightScene(st.Seed, 1)
	bad := 3 - favored
	h.do("跑团", strconvItoa(favored), "user-host")
	res := h.do("跑团", strconvItoa(bad), "user-diver")
	st = h.state()
	if len(res.PNG) != 0 || st.Act != 2 || len(st.History) != 2 ||
		st.History[1].Good != 1 || st.History[1].Bad != 1 ||
		st.History[1].Risk != 1 || st.History[1].Points != 0 {
		t.Fatalf("split vote risk mismatch: %q %+v", res.Text, st)
	}
}

func TestNightHostLeaveTransferIdleReopenAndReadOnly(t *testing.T) {
	h := newNightHarness(t)
	h.do("跑团", "开团 灯师", "user-a")
	h.do("跑团", "加入 潜客", "user-b")
	if len(h.do("跑团", "出发", "user-host-missing").PNG) != 0 {
		t.Fatal("non-host command cannot start")
	}
	if len(h.do("跑团", "出发", "user-a").PNG) == 0 {
		t.Fatal("start must attach PNG")
	}
	st := h.state()
	_, _, _, _, favored := nightScene(st.Seed, 0)
	h.do("跑团", strconvItoa(favored), "user-b")
	leave := h.do("跑团", "离队", "user-a")
	st = h.state()
	if len(leave.PNG) != 0 || st.Host != "user-b" ||
		len(st.Members) != 1 || st.Act != 1 ||
		!strings.Contains(leave.Text, "团长已转交") {
		t.Fatalf("host transfer mismatch: %q %+v", leave.Text, st)
	}

	before := string(h.raw)
	status := h.do("团况", "", "user-observer")
	if len(status.PNG) != 0 || string(h.raw) != before ||
		!strings.Contains(status.Text, "状态：得分") {
		t.Fatalf("read-only #团况 changed state: %q", status.Text)
	}
	aliasStatus := h.do("跑团", "状态", "user-observer")
	if len(aliasStatus.PNG) != 0 || string(h.raw) != before {
		t.Fatalf("read-only #跑团 状态 changed state: %q", aliasStatus.Text)
	}
	badStatus := h.do("团况", "多余参数", "user-observer")
	if string(h.raw) != before || !strings.Contains(badStatus.Text, "未改动") {
		t.Fatalf("#团况 with args must stay read-only: %q", badStatus.Text)
	}
	oldSerial := st.Serial
	h.now = h.now.Add(nightIdleTimeout + time.Second)
	reopen := h.do("跑团", "开团 信使", "user-x")
	st = h.state()
	if len(reopen.PNG) != 0 || st.Phase != nightPhaseLobby ||
		st.Host != "user-x" || st.Serial != oldSerial+1 {
		t.Fatalf("idle table did not reopen: %q %+v", reopen.Text, st)
	}
}

func TestNightCloseReportAndLeaveDisband(t *testing.T) {
	h := newNightHarness(t)
	h.do("跑团", "开团 灯师", "user-a")
	one := h.do("跑团", "出发", "user-a")
	if h.state().Phase != nightPhaseLobby || !strings.Contains(one.Text, "至少需要2名") {
		t.Fatalf("single player should not start: %q", one.Text)
	}
	h.do("跑团", "加入 潜客", "user-b")
	if len(h.do("跑团", "出发", "user-a").PNG) == 0 {
		t.Fatal("start must attach PNG")
	}
	h.do("跑团", strconvItoa(1), "user-a")
	earlyReport := h.do("跑团", "战报", "user-b")
	if len(earlyReport.PNG) != 0 || !strings.Contains(earlyReport.Text, "尚未收团") {
		t.Fatalf("active report mismatch: %q", earlyReport.Text)
	}
	nonHostClose := h.do("跑团", "收团", "user-b")
	if h.state().Phase != nightPhasePlay || !strings.Contains(nonHostClose.Text, "只有团长") {
		t.Fatalf("non-host close should fail: %q", nonHostClose.Text)
	}
	closed := h.do("跑团", "收团", "user-a")
	st := h.state()
	if len(closed.PNG) != 0 || st.Phase != nightPhaseDone ||
		!strings.Contains(closed.Text, "已收团") {
		t.Fatalf("close mismatch: %q %+v", closed.Text, st)
	}
	snapshot := string(h.raw)
	dupClose := h.do("跑团", "收团", "user-a")
	if string(h.raw) != snapshot || !strings.Contains(dupClose.Text, "未重复结算") {
		t.Fatalf("duplicate close mismatch: %q", dupClose.Text)
	}
	report := h.do("跑团", "战报", "user-b")
	if !strings.Contains(report.Text, "雾港夜班·战报") ||
		!strings.Contains(report.Text, st.FinalText) || len(report.PNG) != 0 {
		t.Fatalf("closed report mismatch: %q", report.Text)
	}

	other := newNightHarness(t)
	other.do("跑团", "开团 信使", "user-a")
	last := other.do("跑团", "离队", "user-a")
	if !strings.Contains(last.Text, "解散") {
		t.Fatalf("last member leave should disband: %q", last.Text)
	}
	fresh := other.do("跑团", "开团 灯师", "user-c")
	if other.state().Phase != nightPhaseLobby || other.state().Host != "user-c" ||
		!strings.Contains(fresh.Text, "已开桌") {
		t.Fatalf("disbanded table should reopen: %q %+v", fresh.Text, other.state())
	}
}

func TestNightRejectsCorruptState(t *testing.T) {
	now := time.Date(2027, 1, 2, 22, 0, 0, 0, time.UTC)
	cases := []string{
		`{"phase":"play","host":"u1","act":99,"members":[{"u":"u1","r":"灯师"}]}`,
		`{"phase":"play","host":"u1","act":0,"score":99,"members":[{"u":"u1","r":"灯师"}]}`,
		`{"phase":"lobby","host":"u1","members":[{"u":"u1","r":"未知"}]}`,
		`{"phase":"lobby","host":"u2","members":[{"u":"u1","r":"灯师"}]}`,
		`{"phase":"other","host":"u1","members":[{"u":"u1","r":"灯师"}]}`,
	}
	for _, raw := range cases {
		res := night(Input{
			Command: "跑团", Args: "开团 灯师", Bot: "b", Chat: "c",
			User: "u-new", Now: now, State: json.RawMessage(raw),
		})
		if res.State == nil || !strings.Contains(res.Text, "已开桌") {
			t.Fatalf("corrupt state %s was not safely replaced: %q", raw, res.Text)
		}
	}
}
