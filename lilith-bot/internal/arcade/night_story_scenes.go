package arcade

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

type nightSceneData struct {
	title string
	story string
	a     string
	b     string
	favor int
}

type nightScript struct {
	name    string
	acts    [4]nightSceneData
	reveal  string
	closing string
}

var nightStoryBank = []nightScript{
	{
		name: "蓝盐钟声",
		acts: [4]nightSceneData{
			{"停摆的钟", "午夜未到，雾港钟楼却先敲了十二下。值班簿边缘沾着蓝盐，仓库方向滚来一声闷响。", "查值班簿与蓝盐", "直奔仓库查异响", 1},
			{"守塔人的鞋", "蓝盐只结在受潮的旧灯塔。守塔人说整晚没出门，台阶却留下两行新泥脚印，通向废仓。", "沿泥印追到废仓", "先搜守塔人房间", 1},
			{"倒走的钟槌", "废仓暗格里躺着改装钟槌与潮汐表，图上圈出退潮前十分钟。信使认出纸角印着拍卖行暗记。", "按潮汐表守货栈", "立刻砸毁钟槌", 1},
			{"雾中灯语", "退潮前十分钟，货栈后门亮起三短一长灯语。潜客发现搬运工袖口也沾蓝盐，接应船正靠岸。", "熄主灯诱接应现身", "全灯拦船硬碰硬", 1},
		},
		reveal:  "改装钟槌故意提前报时，拍卖行借蓝盐标记退潮路线，好趁乱搬空货栈。",
		closing: "接应船被灯语引进雾袋，货栈的钟声终于按点响起。",
	},
	{
		name: "换潮黑板",
		acts: [4]nightSceneData{
			{"没响的号角", "雾港的报潮号角连响两声，黑板却写着今晚潮平无风。号角手满脸是汗，手指一直指向外海。", "相信黑板等潮平", "先问号角手再验潮", 2},
			{"假海藻", "外海浮标提前两刻漂回，缆绳上缠着湿透的假海藻。守港人承认收了黑板的钱，只求大家别在仓库卸货。", "当众处罚守港人", "暗查仓库卸货人", 2},
			{"黑市船票", "仓库账本记着满船干粮，货箱里却渗出海水和鱼腥。信使查到黑市船票写着满潮前出发，船主正在擦黑板。", "立刻拦下黑市船", "留票根等船主人齐", 2},
			{"满潮前夕", "船主带着假潮表登船，准备借潮洞脱身。潜客已在缆桩系好红绳，只差引他踏上货舱板。", "点灯封死潮洞口", "佯装撤岗引其入舱", 2},
		},
		reveal:  "船主买通守港人改写潮位，想借满潮前的空档把私货从潮洞送走。",
		closing: "假潮表沉进潮洞，真号角带着满港灯火把货船稳稳拦回。",
	},
	{
		name: "迟到七年的信",
		acts: [4]nightSceneData{
			{"空信箱", "夜班邮差带着七封退信回港，帆布包却滴出淡水。信上说船已沉没，可码头刚靠上一艘挂着同号旗的新船。", "拆开退信核对船号", "跟邮差回邮局查包", 1},
			{"同号旧船", "旧船三年前沉没，船员名册末尾多出一页新墨，写着灯塔补给。邮差袖口沾着灯塔特有的白灰，回港路线也绕去了塔后。", "去灯塔查补给单", "扣下邮差问白灰", 1},
			{"迟到七年的信", "灯塔补给单夹着七封未寄出的求救信，落款都是旧船船员。信使认出字迹与今晚新船船长相同，退信只是试探。", "带信上船当面质问", "先封存信再查日期", 2},
			{"最后一封回信", "新船船长承认自己是旧船唯一生还者，冒用编号运回走私灯油。潜客在底舱找到分装罐，码头雾笛已经响起，众人要决定如何收尾。", "扣船并公开全部信件", "放船但扣下灯油", 1},
		},
		reveal:  "生还船长冒用旧船编号运灯油，七封退信既是对旧案的试探，也是露馅的证物。",
		closing: "七封信贴回公告栏，新船与灯油一起留在了港务灯下。",
	},
	{
		name: "熄灯巷",
		acts: [4]nightSceneData{
			{"多出的影子", "旧街路灯同时熄灭，巡检簿写着线路老化。暗巷墙上却有一排整齐的铜钉，每颗钉都对着仓库的通风口。", "沿墙查铜钉痕迹", "先修路灯复位线路", 1},
			{"会回话的井", "铜钉指向废井，井底传出仓库敲墙声。潜客发现风口藏着滑轮，绳上吊着半袋尚未受潮的夜港烟草。", "顺滑轮摸进仓库", "封死废井再报官", 1},
			{"仓库里的夜班", "仓库值守表全是空白，墙角却摆着六份热饭。灯师辨出窗外灯影按三班轮换，说明里面有人在等雾散后装船。", "立刻冲仓抓现行", "记灯影等换班落网", 2},
			{"天亮前的灯", "换班者推开仓门，撞见按灯影布下的围网。主谋正是管线路的巡检员，他想借修灯掩护偷运；信使手里还握着他签字的假报单。", "收网并公布假单", "先放人再跟去窝点", 1},
		},
		reveal:  "巡检员用铜钉和废井藏烟，假借修线路熄灯，好在换班时把货送入仓库。",
		closing: "天亮前路灯次第重亮，巡检员和假报单一起留在了巷口。",
	},
}

func nightMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func nightScriptFor(seed uint64) nightScript {
	idx := int(nightMix64(seed) % uint64(len(nightStoryBank)))
	return nightStoryBank[idx]
}

// nightScene returns one deterministic scene from a four-act story.
func nightScene(seed uint64, act int) (title, story, a, b string, favored int) {
	if act < 0 {
		act = 0
	}
	if act > 3 {
		act = act % 4
	}
	script := nightScriptFor(seed)
	scene := script.acts[act]
	return scene.title, scene.story, scene.a, scene.b, scene.favor
}

// nightFinal returns the story ending and a stable performance grade.
func nightFinal(seed uint64, score, max int) string {
	script := nightScriptFor(seed)
	if max <= 0 {
		max = 1
	}
	if score < 0 {
		score = 0
	}
	pct := score * 100 / max
	grade := "雾里匆忙散场"
	switch {
	case pct >= 90:
		grade = "灯火通明，完美夜班"
	case pct >= 70:
		grade = "稳住潮头，顺利收工"
	case pct >= 45:
		grade = "磕磕绊绊，险中收尾"
	}
	var tail string
	if pct >= 45 {
		tail = script.closing
	} else {
		tail = "线索只拼出一半，雾港把剩下的秘密留到了明晚。"
	}
	return fmt.Sprintf("《%s》结局：%s（%d/%d）\n真相：%s\n%s",
		script.name, grade, score, max, script.reveal, tail)
}

func nightOptionFits(text string) bool {
	return strings.TrimSpace(text) != "" && utf8.RuneCountInString(text) <= 15
}
