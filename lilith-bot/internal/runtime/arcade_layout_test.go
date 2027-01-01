package runtime

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestArcadeLayoutMobileScene(t *testing.T) {
	input := "【蓝盐钟声】第2/4幕《守塔人的鞋》\n" +
		"状态：得分 1/2，已选 1/2，限时10分钟\n" +
		"守塔人说整晚没出门，台阶却有两行泥印。\n" +
		"1. 沿泥印追到废仓\n" +
		"2. 先搜守塔人房间\n" +
		"下一步：成员发送 #跑团 1 或 #跑团 2。"
	md, plain := arcadeLayout(input)

	if !strings.HasPrefix(md, "**蓝盐钟声**\n第2/4幕《守塔人的鞋》\n") {
		t.Fatalf("markdown title/header mismatch:\n%s", md)
	}
	if !strings.Contains(md, "**状态：得分 1/2，已选 1/2，限时10分钟**") {
		t.Fatalf("key status was not highlighted:\n%s", md)
	}
	if !strings.Contains(md, "\n  **1.** 沿泥印追到废仓\n  **2.** 先搜守塔人房间\n") {
		t.Fatalf("options were not split and indented:\n%s", md)
	}
	if !strings.Contains(md, "\n\n**下一步：** 成员发送 #跑团 1 或 #跑团 2。") {
		t.Fatalf("next step was not separated and highlighted:\n%s", md)
	}
	if !strings.HasPrefix(plain, "【蓝盐钟声】\n第2/4幕《守塔人的鞋》\n") {
		t.Fatalf("plain title mismatch:\n%s", plain)
	}
	if strings.Contains(plain, "**") || strings.Contains(plain, `\*`) {
		t.Fatalf("plain output leaked markdown markers:\n%s", plain)
	}
	if !strings.Contains(plain, "\n  1. 沿泥印追到废仓\n  2. 先搜守塔人房间\n") {
		t.Fatalf("plain options mismatch:\n%s", plain)
	}
	if strings.Contains(md, "\n\n\n") || strings.Contains(plain, "\n\n\n") {
		t.Fatalf("excess blank lines:\nmd=%q\nplain=%q", md, plain)
	}
}

func TestArcadeLayoutInlineOptionsAndDecimals(t *testing.T) {
	input := "选项：1. 熄主灯诱敌；2. 全灯拦船；3. 原地等待\n" +
		"间隔 1.5 秒，得分 2/3，不要拆成选项。\n" +
		"下一步：#跑团 1 或 #跑团 2。"
	md, plain := arcadeLayout(input)

	if !strings.HasPrefix(md, "**选项**\n  **1.** 熄主灯诱敌\n  **2.** 全灯拦船\n  **3.** 原地等待\n") {
		t.Fatalf("inline options were not split:\n%s", md)
	}
	if strings.Contains(md, "**5.**") || !strings.Contains(md, "1.5 秒") ||
		!strings.Contains(md, "2/3") {
		t.Fatalf("decimal text was treated as an option:\n%s", md)
	}
	if !strings.Contains(plain, "  1. 熄主灯诱敌\n  2. 全灯拦船\n  3. 原地等待") {
		t.Fatalf("plain options mismatch:\n%s", plain)
	}
	for _, command := range []string{"#跑团 1", "#跑团 2"} {
		if !strings.Contains(md, command) || !strings.Contains(plain, command) {
			t.Fatalf("command %q missing: md=%q plain=%q", command, md, plain)
		}
	}
}

func TestArcadeLayoutCompactsMenuByCategory(t *testing.T) {
	input := "【游乐场】发指令开局，群内共享进度\n" +
		"生活\n" +
		"• #街报 例：#街报｜今日群内小报与进展\n" +
		"• #凑局 例：#凑局 发起 桌游｜选空闲时间推荐交集\n" +
		"• #冰箱 例：#冰箱 番茄 鸡蛋｜按食材推荐做法\n" +
		"连载\n" +
		"• #猫旅 #旅册 例：#猫旅 出发｜带纪念物旅行\n" +
		"创作\n" +
		"• #星图 #像素岛 例：#星图｜生成星图与像素岛\n" +
		"• #造街 #街景 例：#造街 书店｜共建商店\n" +
		"• #剧场 #片单 例：#剧场 开拍｜群友多幕选择拍电影\n" +
		"游戏\n" +
		"• #深潜 例：#深潜 开始｜分工打捞并返航\n" +
		"• #破译 例：#破译 0123｜猜四位数字解线索\n" +
		"• #钓鱼 #鱼缸 #鱼谱 例：#钓鱼 浅滩｜共享鱼缸按潮汐钓鱼\n" +
		"• #擂台 #碰运气 例：#擂台 发起｜擂台对决\n" +
		"• #灯阵 例：#灯阵 11｜追灯解谜\n" +
		"• #末班车 例：#末班车 发车｜每日选路\n" +
		"• #雾港 #身份卡 #雾港地图 #继续 例：#雾港 入港 灯师｜六程航程\n" +
		"• #跑团 #团况 例：#跑团 开团 灯师｜四幕夜班\n" +
		"下一步：#游戏帮助 模块名 看详细用法。"
	md, plain := arcadeLayout(input)

	commands := []string{
		"#街报", "#凑局", "#冰箱",
		"#猫旅", "#旅册",
		"#星图", "#像素岛", "#造街", "#街景", "#剧场", "#片单",
		"#深潜", "#破译", "#钓鱼", "#鱼缸", "#鱼谱",
		"#擂台", "#碰运气", "#灯阵", "#末班车",
		"#雾港", "#身份卡", "#雾港地图", "#继续",
		"#跑团", "#团况",
		"#游戏帮助 模块名",
	}
	for _, command := range commands {
		if !strings.Contains(md, command) || !strings.Contains(plain, command) {
			t.Fatalf("menu command %q missing:\nmd:\n%s\nplain:\n%s", command, md, plain)
		}
	}
	for _, detail := range []string{"今日群内小报与进展", "选空闲时间推荐交集", "分工打捞并返航"} {
		if strings.Contains(md, detail) || strings.Contains(plain, detail) {
			t.Fatalf("menu kept long detail %q:\n%s", detail, md)
		}
	}
	for _, example := range []string{"→", "#凑局 发起 桌游", "#跑团 开团 灯师", "#深潜 开始"} {
		if strings.Contains(md, example) || strings.Contains(plain, example) {
			t.Fatalf("menu kept example %q:\n%s", example, md)
		}
	}
	for _, category := range []string{"生活", "连载", "创作", "游戏"} {
		lines := arcadeCategoryLines(md, category)
		if len(lines) < 1 || len(lines) > 2 {
			t.Fatalf("category %s uses %d lines, want 1-2:\n%s", category, len(lines), md)
		}
		if !strings.Contains(lines[0], "**"+category+"**") {
			t.Fatalf("category %s first line missing heading: %q", category, lines[0])
		}
	}
	if len(strings.Split(plain, "\n")) > 12 {
		t.Fatalf("compact plain menu is still too tall (%d lines):\n%s",
			len(strings.Split(plain, "\n")), plain)
	}
	if strings.Contains(md, "\n\n\n") || strings.Contains(plain, "\n\n\n") {
		t.Fatalf("compact menu has excess blank lines")
	}
}

func arcadeCategoryLines(text, category string) []string {
	lines := strings.Split(text, "\n")
	start := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "**"+category+"**") {
			start = i
			break
		}
	}
	if start < 0 {
		return nil
	}
	out := []string{lines[start]}
	for i := start + 1; i < len(lines) && strings.HasPrefix(lines[i], "  • "); i++ {
		out = append(out, lines[i])
	}
	return out
}

func TestArcadeLayoutCompactsHelpOverview(t *testing.T) {
	input := "【游戏帮助】\n" +
		"#深潜｜分工打捞并返航，说明很长\n" +
		"#破译｜猜四位数字解线索\n" +
		"#钓鱼 / #鱼缸 / #鱼谱｜共享鱼缸\n" +
		"#擂台 / #碰运气｜擂台与掷骰\n" +
		"#灯阵｜追灯解谜\n" +
		"#跑团 / #团况｜四人夜班\n" +
		"下一步：发送 #游戏帮助 模块名 查看详细用法。"
	md, plain := arcadeLayout(input)

	for _, command := range []string{
		"#深潜", "#破译", "#钓鱼 / #鱼缸 / #鱼谱",
		"#擂台 / #碰运气", "#灯阵", "#跑团 / #团况",
	} {
		if !strings.Contains(md, command) || !strings.Contains(plain, command) {
			t.Fatalf("overview command %q missing:\n%s", command, md)
		}
	}
	for _, detail := range []string{"分工打捞并返航", "说明很长", "共享鱼缸"} {
		if strings.Contains(md, detail) {
			t.Fatalf("overview kept summary %q:\n%s", detail, md)
		}
	}
	if lines := strings.Split(md, "\n"); len(lines) > 7 {
		t.Fatalf("help overview remains too tall (%d lines):\n%s", len(lines), md)
	}
	if !strings.HasPrefix(md, "**游戏帮助**\n") || !strings.HasPrefix(plain, "【游戏帮助】\n") {
		t.Fatalf("help title mismatch:\nmd=%q\nplain=%q", md, plain)
	}
}

func TestArcadeLayoutEscapesInjectionAndKeepsCommands(t *testing.T) {
	input := "【安全测试】\n" +
		"**坏** [点我](https://evil.test) <script>alert(1)</script> _斜_ `code` ~删~\n" +
		"# 标题\n" +
		"路径 /tmp/a_b/c__d 保持完整\n" +
		"下一步：#跑团 开团 灯师|潜客|信使"
	md, plain := arcadeLayout(input)

	for _, raw := range []string{
		"**坏**", "[点我](", "<script>", "`code`", "~删~",
	} {
		if strings.Contains(md, raw) {
			t.Fatalf("markdown injection %q was not escaped:\n%s", raw, md)
		}
	}
	if !strings.Contains(md, `\*\*坏\*\*`) ||
		!strings.Contains(md, `\[点我\]`) ||
		!strings.Contains(md, `\<script\>`) ||
		!strings.Contains(md, `\_斜\_`) {
		t.Fatalf("expected escaped markdown tokens missing:\n%s", md)
	}
	if !strings.Contains(md, `\# 标题`) {
		t.Fatalf("heading injection was not escaped:\n%s", md)
	}
	if strings.Contains(plain, `\*`) || strings.Contains(plain, `\[点我\]`) {
		t.Fatalf("plain should not contain markdown escapes:\n%s", plain)
	}
	if !strings.Contains(plain, "**坏** [点我](https://evil.test)") ||
		!strings.Contains(plain, "# 标题") {
		t.Fatalf("plain did not preserve source facts:\n%s", plain)
	}

	command := "#跑团 开团 灯师|潜客|信使"
	path := "/tmp/a_b/c__d"
	if !strings.Contains(md, command) || !strings.Contains(plain, command) {
		t.Fatalf("copyable command changed:\nmd=%q\nplain=%q", md, plain)
	}
	if !strings.Contains(md, path) || !strings.Contains(plain, path) {
		t.Fatalf("path changed or split:\nmd=%q\nplain=%q", md, plain)
	}
}

func TestArcadeLayoutPreservesUnbrokenPathAndCaption(t *testing.T) {
	path := "/srv/games/very/long/path/without/any/break/1234567890"
	md, plain := arcadeLayout(path + "\n下一步：#跑团 开团")
	if !strings.HasPrefix(md, "**路径**\n"+path+"\n") {
		t.Fatalf("path title handling mismatch:\n%s", md)
	}
	if !strings.HasPrefix(plain, "【路径】\n"+path+"\n") {
		t.Fatalf("plain path mismatch:\n%s", plain)
	}
	for _, line := range strings.Split(md, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" &&
			strings.Contains(path, trimmed) && line != path {
			t.Fatalf("path line was altered: %q", line)
		}
	}

	caption := "图注：雾港灯火照着空栈桥。\n下一步：#游乐场 查看其他玩法。"
	md, plain = arcadeLayout(caption)
	if !strings.HasPrefix(md, "**图注**\n雾港灯火照着空栈桥。\n") {
		t.Fatalf("caption markdown mismatch:\n%s", md)
	}
	if !strings.HasPrefix(plain, "【图注】\n雾港灯火照着空栈桥。\n") {
		t.Fatalf("caption plain mismatch:\n%s", plain)
	}
	if !strings.Contains(md, "#游乐场 查看其他玩法。") ||
		!strings.Contains(plain, "#游乐场 查看其他玩法。") {
		t.Fatalf("caption command missing")
	}
}

func TestArcadeLayoutNormalizesBlankLinesAndControls(t *testing.T) {
	input := "\r\n【状态】\r\n\r\n\r\n━━━━━━\r\n内容\x00正常\r\n***\r\n下一步：#团况\r\n\r\n"
	md, plain := arcadeLayout(input)
	if !strings.HasPrefix(md, "**状态**\n内容正常\n\n**下一步：** #团况") {
		t.Fatalf("markdown normalization mismatch:\n%s", md)
	}
	if !strings.HasPrefix(plain, "【状态】\n内容正常\n\n下一步：#团况") {
		t.Fatalf("plain normalization mismatch:\n%s", plain)
	}
	if strings.Contains(md, "━") || strings.Contains(md, "***") ||
		strings.Contains(md, "\x00") || strings.Contains(md, "\n\n\n") {
		t.Fatalf("markdown kept noise or controls:\n%q", md)
	}
	if strings.Contains(plain, "━") || strings.Contains(plain, "\x00") ||
		strings.Contains(plain, "\n\n\n") {
		t.Fatalf("plain kept noise or controls:\n%q", plain)
	}
	if strings.HasSuffix(md, "\n") || strings.HasSuffix(plain, "\n") {
		t.Fatalf("output has trailing newline")
	}

	if md, plain := arcadeLayout(" \n\x00\n"); md != "" || plain != "" {
		t.Fatalf("empty input should produce empty output, got %q / %q", md, plain)
	}
}

func TestArcadeLayoutTitlesStayShortOnMobile(t *testing.T) {
	long := "这不是一个适合手机直接当标题的超长开场白，它还有更多内容需要说明。后面跟着正文。\n下一步：#团况"
	md, plain := arcadeLayout(long)
	title := strings.Split(md, "\n")[0]
	if !strings.HasPrefix(title, "**") || !strings.HasSuffix(title, "**") {
		t.Fatalf("title was not bold: %q", title)
	}
	if utf8.RuneCountInString(strings.Trim(title, "*")) > 24 {
		t.Fatalf("title exceeds 24 runes: %q", title)
	}
	if !strings.Contains(plain, "后面跟着正文。") {
		t.Fatalf("long first line lost body content:\n%s", plain)
	}
}
