package arcade

import (
	"fmt"
	"strings"
)

type harborEndingStory struct {
	Title    string
	Body     string
	Epilogue string
}

func harborEnding(p harborPlayer, s harborState) string {
	if p.Step < harborSceneSteps {
		remaining := harborSceneSteps - p.Step
		return fmt.Sprintf(
			"【雾港·航程未竟｜%s】\n尚余 %d 程。当前灯油 %d，货舱 %d，等级 %d，塔光 %d，接力 %d。\n下一步：完成第 6 程后再归航结算结局。",
			harborSceneHeader(p), remaining, p.Oil, p.Cargo, p.Rank, s.Light, s.Relay,
		)
	}
	story := harborEndingChoose(p, s)
	compact := harborSceneCompact(p)
	var b strings.Builder
	fmt.Fprintf(&b, "【雾港结局·%s｜%s】\n", story.Title, harborSceneHeader(p))
	if lead := harborEndingLead(p); lead != "" {
		b.WriteString(lead)
		b.WriteByte('\n')
	}
	b.WriteString(story.Body)
	if !compact && story.Epilogue != "" {
		b.WriteByte('\n')
		b.WriteString(story.Epilogue)
	}
	b.WriteByte('\n')
	if compact {
		fmt.Fprintf(&b, "归航账：油 %d，货 %d，库 %d，阶 %d，塔 %d，接 %d，航 %d 次。",
			p.Oil, p.Cargo, p.Bank, p.Rank, s.Light, s.Relay, p.Runs)
	} else {
		fmt.Fprintf(&b, "归航账：灯油 %d，货舱 %d，港银 %d，等级 %d，塔光 %d，接力 %d，累计 %d 航。",
			p.Oil, p.Cargo, p.Bank, p.Rank, s.Light, s.Relay, p.Runs)
	}
	b.WriteString("\n下一步：发送 #回顾 重温航程，或再次 启程 改写灯下的雾港。")
	return b.String()
}

func harborEndingChoose(p harborPlayer, s harborState) harborEndingStory {
	has := func(words ...string) bool { return harborSceneLogHas(p, words...) }
	switch {
	case p.Job == "潜客" && p.Cargo >= 4 && p.Rank >= 2 && (s.Relay >= 3 || has("暗渠", "潮下")):
		return harborEndingStory{
			Title:    "潮下王冠",
			Body:     "暗渠的石门在你身后合拢，四箱封货垒成一座水下的王座。港口仍照常点灯，只有潮汐知道今夜真正掌舵的是谁，接力船也悄悄换上了你的暗号。",
			Epilogue: "从此每逢退潮，旧码头都会多出一枚无人见过的封蜡，蜡面压着王冠般的细浪。",
		}
	case s.Light >= 4 && s.Relay >= 3 && p.Oil >= 2:
		return harborEndingStory{
			Title:    "万灯归港",
			Body:     "六程灯号首尾相接，盐雾被万盏归灯照成一条金色河道。你带着充足的灯油与满舱封货驶入内港，港务钟第一次为归航者连响九声。",
			Epilogue: "此后雾港的航图添了一条新线，线旁写着你的船名，也写着每一个后来者都能点亮的泊位。",
		}
	case p.Job == "信使" && s.Relay >= 3 && p.Cargo >= 2 && (p.Rank >= 2 || has("旧邮路", "断代航图")):
		return harborEndingStory{
			Title:    "旧邮路黎明",
			Body:     "你在黎明前打通了旧邮路，湿信沿着接力船网飞向六处泊位。积压多年的回执在一夜之间送达，铜邮筒吐出第一口不带雾气的晨风。",
			Epilogue: "从今往后，雾港最远的码头也能在日落前收到消息，信封上总留着一枚快船印。",
		}
	case p.Job == "灯师" && s.Light >= 3 && p.Oil >= 1 && (p.Rank >= 2 || has("无灯海门", "暗灯", "铜钟")):
		return harborEndingStory{
			Title:    "守炬人",
			Body:     "你把最后一段无灯航道接进长明灯网，铜钟在潮下与塔顶同声而鸣。无灯海门从此有了归航坐标，后来者只需认准你留下的三短一长。",
			Epilogue: "值守簿上你的名字不再褪色，每逢大雾，塔顶总有一盏灯替夜航人先亮。",
		}
	case p.Cargo >= 4 && p.Oil >= 2 && p.Bank >= 4:
		return harborEndingStory{
			Title:    "琥珀潮商",
			Body:     "封货、港银与补给在你舱中恰到好处，沉船鱼市的旧秤为你敲出满价。你把一箱灯芯捐给外港，也把余下货箱送进最体面的商栈。",
			Epilogue: "雾港的商人开始用你的航线丈量水位，连问价人的双灯也为你留出一盏。",
		}
	case p.Job == "灯师" && (has("无灯海门", "暗灯") || s.Light >= 2) && p.Cargo <= 1:
		return harborEndingStory{
			Title:    "无灯海门之后",
			Body:     "你几乎散尽舱货，只带回一盏照过海门的灯。黑石门后的潮声被记进塔图，无名航路终于有了第一枚标灯。",
			Epilogue: "人们说不清门后有什么，只记得你归港那夜，没有灯的航道亮了一整晚。",
		}
	case has("潮汐", "残页", "断代航图") && s.Light >= 2 && s.Relay >= 2 && p.Rank >= 2:
		return harborEndingStory{
			Title:    "潮汐史官",
			Body:     "你带回了书库缺失的潮汐残页，把沉钟、邮路与暗渠逐一写回航图。六处泊位的旧事终于连成完整一页，潮位也第一次听命于人的笔尖。",
			Epilogue: "新航图被收进书库最深处，封面只题一行小字：下一潮由后来者续写。",
		}
	case p.Oil <= 0 && (s.Light >= 2 || p.Cargo >= 2 || p.Rank >= 2):
		return harborEndingStory{
			Title:    "静夜燃灯",
			Body:     "返航时油舱见底，你把最后一点火留在无人航道。船借潮势滑回泊位，身后多出一盏不记名的小灯，替下一班夜舟照过暗礁。",
			Epilogue: "那盏灯无人值守，却从未熄灭，港人把它叫作归航者的余温。",
		}
	case p.Runs >= 2 && p.Rank >= 1:
		return harborEndingStory{
			Title:    "盐雾行者",
			Body:     "你已数度穿过同一片盐雾，却每次都在新潮纹里找到不同的路。旧停靠点记住了你的吃水线，新航线也学会为你的船灯让路。",
			Epilogue: "港务吏把历次船票钉成一本薄册，册页间仍有潮声翻动。",
		}
	case p.Bank >= 6 && p.Cargo >= 2:
		return harborEndingStory{
			Title:    "雾港富商",
			Body:     "你以稳妥的买卖攒下丰厚港银，又带足封货平安靠岸。问价人收起双灯，第一次不再试探，只把最平整的泊位让给你的船。",
			Epilogue: "码头的新账簿换了厚纸，第一页记着你的船名与一个仍在增长的数目。",
		}
	case has("沉钟", "潮歌") && p.Cargo >= 2:
		return harborEndingStory{
			Title:    "沉钟拾遗",
			Body:     "你把沉钟潮歌带回内港，封货里夹着旧时代留下的钟片。每当潮水漫过鱼市，钟片便轻轻应和，替雾港补上一句失传的旧史。",
			Epilogue: "史官将钟片嵌进港钟内壁，往后的钟声便多了一息海底的回响。",
		}
	case p.Job == "信使" && p.Rank >= 2:
		return harborEndingStory{
			Title:    "潮信使者",
			Body:     "湿信尽数送达，回执在你掌中叠成一小摞。你没有惊动整片雾海，却让每一座码头都按时知道了潮汐与归期。",
			Epilogue: "港人后来听见急促的钟点，总会先望向旧邮路尽头。",
		}
	case s.Relay >= 3 && p.Oil >= 3:
		return harborEndingStory{
			Title:    "轻舱快航",
			Body:     "你以轻舱换得最快的潮势，补给线在你身后连成一座浮桥。晨雾尚未散尽，货已封存，船灯也余下足够照亮下一程的光。",
			Epilogue: "外港的接力号从此多出一组快捷灯语，专门留给不恋重货的归舟。",
		}
	case s.Light <= 1 && s.Relay <= 2 && p.Oil <= 2:
		return harborEndingStory{
			Title:    "余烬归航",
			Body:     "灯塔昏沉，补给断续，你仍凭一小盏余火摸回泊位。没有盛大的欢迎，只有栈桥尽头一点未熄的红光，证明这一程确实抵达。",
			Epilogue: "港务簿记下你的归期，墨迹很淡，却比满纸颂词更经得起潮气。",
		}
	default:
		if p.Job == "灯师" {
			return harborEndingStory{
				Title:    "初灯归客",
				Body:     "你把一路收集的灯号带回灯塔，替旧透镜添上一道新光。雾港没有因此彻底放晴，夜航的船却已能看清第一处泊位。",
				Epilogue: "新光只照亮短短一段水面，往后的路仍等下一班船亲自走完。",
			}
		}
		if p.Job == "信使" {
			return harborEndingStory{
				Title:    "风灯信归",
				Body:     "你带着几封未寄出的旧信回到泊位，把一路听到的潮声逐一封好。雾仍漫着，邮路却从你的船票起笔，慢慢有了新方向。",
				Epilogue: "最旧的那封信没有拆，信封上的收件人栏只写着雾港。",
			}
		}
		return harborEndingStory{
			Title:    "潮纹归舟",
			Body:     "你带着几件封货与半卷潮图靠岸，暗渠的水声留在舱底。雾港照旧潮起潮落，你的船票却已多出一道只有夜航者认得的纹路。",
			Epilogue: "下一潮来时，那道纹路会指向一处尚未被点亮的泊位。",
		}
	}
}

func harborEndingLead(p harborPlayer) string {
	if harborSceneCompact(p) {
		return ""
	}
	switch p.Theme {
	case "琥珀":
		return "琥珀晨光落在湿码头，每一盏归灯都像一枚封好的旧信。"
	case "详细":
		return "晨雾被钟声分成薄层，水线退去后，石阶上留下灯油、盐粒与一路抉择的痕迹。"
	default:
		return "夜蓝退成一线，港口的灯在雾里重新排开。"
	}
}
