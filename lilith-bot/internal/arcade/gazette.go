package arcade

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"lilith-bot/internal/store"
)

const (
	gazetteCommand = "街报"
	gazetteNext    = "下一步：发送 #游乐场 查看完整玩法。"
)

var (
	gazetteMastPrefix = []string{
		"青梧", "雾港", "云栖", "松烟", "星桥", "槐序", "晚潮", "晴窗",
		"竹里", "月台", "溪声", "风铃", "长街", "远山", "清昼", "微澜",
	}
	gazetteMastSuffix = []string{
		"小报", "晚报", "晨报", "快讯", "手帖", "风物志", "闲话", "简报",
	}
	gazetteNews = []string{
		"城南旧钟今天慢了三分钟，守钟人说它在等一场迟到的雪。",
		"河堤边的长椅悄悄换了个方向，今早第一位路人正好看见日出。",
		"图书馆闭馆后多出一本无编号的册子，第一页只写着今天的天气。",
		"街角面包店把最后一炉的香气装进纸袋，分给了晚归的人。",
		"渡口的小灯比往常早亮了一刻钟，船家说今晚的水面适合慢慢走。",
		"旧唱片行门口贴出一张手写歌单，第一首歌没有名字。",
		"山坡上的邮筒收到一封寄给自己的信，邮戳是明年春天。",
		"雨后的石阶长出几行粉笔字，内容是一份不必兑现的约定。",
		"夜班电车经过空站台时多停了两秒，像在等一位没上车的乘客。",
		"修表铺的橱窗里多了一只倒着走的钟，店主说那是留给午后用的。",
		"北街书店把诗集挪到了窗边，阳光今天多读了其中一页。",
		"早点摊的蒸汽在玻璃上写了个字，没过多久又被风擦掉了。",
		"公园的喷泉今天提前十分钟休息，池边留下半圈细小的彩虹。",
		"码头仓库的墙面上新添一幅粉笔画，画的是一扇没有门的房间。",
		"茶铺老板给每张桌子换了新纸条，上面只印着一句今天宜慢行。",
		"旧书摊最底下压着一张车票，终点站一栏写着尚未命名的地方。",
	}
	gazetteEggs = []string{
		"把茶杯转半圈，今天的等待会短一点。",
		"整点路过窗边，据说能捡到一小片好心情。",
		"今日幸运暗号是「晚风」，在心里默念一遍即可。",
		"如果今天第一次出门向左转，会遇到一句恰好的提示。",
		"把未读完的那页折个小角，明天它会更好读。",
		"看到这里的人，今天适合先喝一口温水。",
		"今日宜把一句没说完的话，留到晚饭后再讲。",
		"窗台上的光今天多停了一分钟，正好够发一次呆。",
		"今日份的小小好运藏在最常用的那支笔里。",
		"把明天的待办少写一件，今晚会睡得更早。",
		"今天的风记得所有没说出口的谢谢。",
		"若听见远处有铃声，就当作今天专门给你的问候。",
		"把屏幕亮度调低一格，夜色会更清楚一点。",
		"今日适合整理一个抽屉，会翻出一件旧日的好事。",
		"在纸上画一个小小的圆，今天的事就容易收尾。",
		"路过便利店时慢一步推门，会听见一句很轻的欢迎。",
	}
	gazetteWeekdays = []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
)

// gazette is the direct module entry used by the registry. Handle supplies
// session state and disabled settings through arcadeGazette.
func gazette(in Input) Result {
	return Result{Text: gazetteText(in.Bot, in.Chat, in.Now, arcadeDisabledSet{}, nil)}
}

func arcadeGazette(ctx context.Context, db *store.Store, blocked arcadeDisabledSet, in Input) (Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if db == nil {
		return Result{Text: arcadeStoreOff}, nil
	}
	now := arcadeNow(in.Now)
	providers := []struct {
		id    string
		brief func(json.RawMessage, time.Time) string
	}{
		{"street", streetBrief},
		{"roam", roamBrief},
		{"stage", stageBrief},
		{"meet", meetBrief},
		{"train", trainBrief},
		{"harbor", harborBrief},
	}
	progress := make([]string, 0, len(providers))
	for _, provider := range providers {
		if arcadeModuleBlocked(blocked, arcadeModule{ID: provider.id}) {
			continue
		}
		env, err := arcadeLoadEnvelope(ctx, db, arcadeStateKey(provider.id, in.Bot, in.Chat))
		if err != nil {
			return Result{}, err
		}
		if len(env.State) == 0 {
			continue
		}
		raw := append(json.RawMessage(nil), env.State...)
		if brief := gazetteCallBrief(provider.brief, raw, now); brief != "" {
			progress = append(progress, brief)
		}
	}
	return Result{Text: gazetteText(in.Bot, in.Chat, now, blocked, progress)}, nil
}

func gazetteCallBrief(fn func(json.RawMessage, time.Time) string, raw json.RawMessage, now time.Time) (brief string) {
	defer func() {
		if recover() != nil {
			brief = ""
		}
	}()
	return strings.TrimSpace(strings.ToValidUTF8(fn(raw, now), ""))
}

func gazetteText(bot, chat string, now time.Time, blocked arcadeDisabledSet, progress []string) string {
	when := arcadeNow(now)
	day := when.Format("2006-01-02")
	n := seed("arcade-gazette-v1", day, bot, chat)
	masthead := gazetteMastPrefix[int((n>>8)%uint64(len(gazetteMastPrefix)))] +
		gazetteMastSuffix[int((n>>16)%uint64(len(gazetteMastSuffix)))]
	issue := 100 + int((n>>24)%900)
	eraYear := 1 + int((n>>36)%120)
	eraMonth := 1 + int((n>>44)%12)
	eraDay := 1 + int((n>>52)%28)

	newsSeed := seed("arcade-gazette-news-v1", day, bot, chat)
	eggSeed := seed("arcade-gazette-egg-v1", day, bot, chat)

	var b strings.Builder
	b.WriteString("【")
	b.WriteString(masthead)
	b.WriteString("】")
	b.WriteString(day)
	b.WriteByte(' ')
	b.WriteString(gazetteWeekdays[when.Weekday()])
	b.WriteString(" · 云历")
	b.WriteString(fmt.Sprintf("%d年%d月%d日", eraYear, eraMonth, eraDay))
	b.WriteString(fmt.Sprintf(" · 第%d期\n", issue))
	b.WriteString("短讯：")
	b.WriteString(gazetteNews[int(newsSeed%uint64(len(gazetteNews)))])
	b.WriteByte('\n')
	b.WriteString("彩蛋：")
	b.WriteString(gazetteEggs[int(eggSeed%uint64(len(gazetteEggs)))])
	b.WriteByte('\n')
	b.WriteString(gazetteRecommend(day, bot, chat, blocked))
	b.WriteByte('\n')

	lines := make([]string, 0, len(progress))
	for _, line := range progress {
		line = strings.TrimSpace(strings.ToValidUTF8(line, ""))
		if line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) > 0 {
		b.WriteString("群进展：\n")
		for _, line := range lines {
			b.WriteString("• ")
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	bodyLimit := arcadeMaxOutputBytes - len(gazetteNext) - 1
	body := arcadeTrimTextBytes(b.String(), bodyLimit)
	return strings.TrimRight(body, "\n") + "\n" + gazetteNext
}

func gazetteRecommend(day, bot, chat string, blocked arcadeDisabledSet) string {
	mods := arcadeEnabledModules(blocked)
	playable := make([]arcadeModule, 0, len(mods))
	for _, mod := range mods {
		if mod.ID == "gazette" {
			continue
		}
		example := strings.TrimSpace(mod.Example)
		if example == "" && len(mod.Commands) > 0 {
			example = "#" + mod.Commands[0]
		}
		if example != "" {
			playable = append(playable, arcadeModule{Example: example})
		}
	}
	if len(playable) == 0 {
		return "今日可玩：暂无开放玩法。"
	}
	n := seed("arcade-gazette-picks-v1", day, bot, chat)
	start := int(n % uint64(len(playable)))
	count := 3
	if count > len(playable) {
		count = len(playable)
	}
	picks := make([]string, 0, count)
	for i := 0; i < count; i++ {
		picks = append(picks, playable[(start+i)%len(playable)].Example)
	}
	return "今日可玩：" + strings.Join(picks, " / ")
}

func harborBrief(raw json.RawMessage, now time.Time) string {
	st := harborEntryDecode(raw, "")
	if len(st.Players) == 0 {
		return ""
	}
	active, runs := 0, 0
	for _, p := range st.Players {
		if p == nil {
			continue
		}
		runs += p.Runs
		if p.Step > 0 && p.Step < harborSceneSteps {
			active++
		}
	}
	if runs > 0 || active > 0 {
		return fmt.Sprintf("雾港：%d位旅人｜%d航在途｜归港%d次｜塔光%d｜接力%d。",
			len(st.Players), active, runs, st.Light, st.Relay)
	}
	return fmt.Sprintf("雾港：%d位旅人｜塔光%d｜接力%d。", len(st.Players), st.Light, st.Relay)
}

func arcadeTrimTextBytes(text string, limit int) string {
	text = strings.ToValidUTF8(text, "")
	if limit <= 0 {
		return ""
	}
	if len(text) <= limit {
		return text
	}
	suffix := "…"
	if limit <= len(suffix) {
		cut := 0
		for cut < len(text) {
			_, size := utf8.DecodeRuneInString(text[cut:])
			if cut+size > limit {
				break
			}
			cut += size
		}
		return text[:cut]
	}
	cut := limit - len(suffix)
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + suffix
}
