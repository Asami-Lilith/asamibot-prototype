package arcade

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

var snowTints = []string{"原色", "墨蓝", "银白", "茶棕", "樱粉", "赤铜", "薰衣草", "海绿", "金黄", "冰蓝", "葡萄"}
var snowChoices = func() [dollFieldCount][]string {
	v := dollOptionNames
	for k, extra := range map[int]string{
		4:  "云髻 侧云髻 双环髻 低双丸 垂瀑 浪尾 双束姬 双螺旋 羽尾 奶油卷 双垂辫 月轮卷 星河长发 蓬松卷 双丝带 夜幕卷",
		8:  "唐风襦裙 明风马面 韩风短褂 维城洋裙 希腊披衣 沙海舞衣 宫廷礼服 南亚纱丽 星术师 凤凰祭司 深海歌者 云端天使 蒸汽钟匠 荒野邮差 海岸水手 霓虹巡夜",
		10: "牡丹花环 金叶冠 珍珠链 冰晶冠 礼帽 斗笠 软呢帽 飞行帽 光环 蝶钗 流苏 水晶角 齿轮夹 耳机 大缎带 光学镜",
	} {
		v[k] = append(append([]string{}, v[k]...), strings.Fields(extra)...)
	}
	return v
}()

func snowLegacy(s dollSpec) dollSpec { s.Hair %= 8; s.Jewel %= 8; s.Outfit %= 8; return s }

func snowTheme(in Input, op, arg string, st dollStoreState, key string, u dollUserState) Result {
	day := arcadeNow(in.Now).UTC().Add(8 * time.Hour).Format("2006-01-02")
	index := int(seed("atelier", day, in.Bot, in.Chat) % 24)
	if op == "搭配" {
		d := dollDraft(u)
		var b strings.Builder
		fmt.Fprintf(&b, "绵雪 · 今日搭配 %s\n主题：%s\n", day, []string{"港口假期", "星灯晚宴", "春日花会", "旧城巡游", "秘境来客", "机械纪元"}[index/4])
		score := 0
		for j, f := range []int{4, 8, 10} {
			base := index / 4 * 4
			if j == 0 {
				base = int(seed(day, in.Chat, "hair")%6) * 4
			}
			if j == 2 {
				base = int(seed(day, in.Chat, "jewel")%6) * 4
			}
			flag := "待选"
			if dollRaw(d)[f]/4 == base/4 {
				flag = "达成"
				score++
			}
			fmt.Fprintf(&b, "%s · %s：%s\n", dollFieldNames[f], flag, strings.Join(snowChoices[f][base:base+4], " / "))
		}
		won := score == 3 && u.LastWin != day
		if won {
			u.LastWin = day
			u.Wins++
			u.Draft = dollEncode(d)
			if !dollSetUser(&st, key, u) {
				return dollFullResult()
			}
		}
		fmt.Fprintf(&b, "完成 %d/3 · 累计 %d 枚印章\n每栏任选一件，颜色自由。每天首次完成得一枚印章。\n#捏人 %s %s 试搭后再发 #捏人 搭配", score, u.Wins, snowChoices[8][index], snowChoices[4][int(seed(day, in.Chat, "hair")%6)*4])
		res := Result{Text: b.String()}
		if won {
			res.State = st
		}
		return res
	}
	if arg != "" {
		index = dollValueIndex(8, arg)
	}
	if index < 0 || index >= 24 {
		return Result{Text: "发送 #捏人 套装 0–23 或服装名，如 #捏人 套装 星术师。"}
	}
	d := dollDraft(u)
	d.Hair = index
	d.Outfit = index
	d.Jewel = index
	d.Dye = []int{0, 1, 3, 4, 7, 5, 3, 2}[index%8]
	u.Draft = dollEncode(d)
	if !dollSetUser(&st, key, u) {
		return dollFullResult()
	}
	return dollCardResult(d, st, "绵雪 · 试穿 "+strconv.Itoa(index)+" "+snowChoices[8][index])
}
