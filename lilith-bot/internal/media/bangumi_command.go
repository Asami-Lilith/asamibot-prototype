package media

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// ScoreFilter is a score comparison, e.g. {Op: ">=", Value: 8}.
type ScoreFilter struct {
	Op    string  `json:"op"`
	Value float64 `json:"value"`
}

// Command is the parsed result of #角色 / #抽卡.
type Command struct {
	Role   string       `json:"role"`
	Gender string       `json:"gender,omitempty"`
	Kind   string       `json:"kind"`
	Year   int          `json:"year,omitempty"`
	Score  *ScoreFilter `json:"score,omitempty"`
	Tags   []string     `json:"tags"`
	Raw    string       `json:"raw"`
}

var bangumiCmdWords = []string{"抽卡", "角色", "抽角色", "随机角色", "bangumi", "random"}

var bangumiRoles = map[string]string{
	"主角": "主角", "配角": "配角", "客串": "客串",
	"main": "主角", "minor": "配角", "cameo": "客串",
}

var bangumiGenders = map[string]string{
	"男": "男", "男性": "男", "男生": "男", "男角色": "男", "male": "男", "m": "男",
	"女": "女", "女性": "女", "女生": "女", "女角色": "女", "female": "女", "f": "女",
	"无性别": "无", "无性": "无", "不明": "无", "未知": "无", "unknown": "无", "none": "无",
}

var bangumiKinds = map[string]string{
	"动漫": "动漫", "动画": "动漫", "動畫": "动漫", "動漫": "动漫", "番剧": "动漫", "anime": "动漫",
	"漫画": "漫画", "漫畫": "漫画", "manga": "漫画",
	"小说": "小说", "小說": "小说", "轻小说": "小说", "輕小說": "小说", "novel": "小说", "lightnovel": "小说",
	"游戏": "游戏", "遊戲": "游戏", "game": "游戏", "galgame": "游戏", "vn": "游戏",
	"acgn": "acgn", "二次元": "acgn",
}

var (
	bangumiYearRe  = regexp.MustCompile(`^(19|20)\d{2}$`)
	bangumiScoreRe = regexp.MustCompile(`^(>=|<=|==|>|<|=)?\s*(\d+(?:\.\d+)?)\s*分?$`)
)

func bangumiBoundary(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune("，,、:：", r)
}

// ParseCommand parses the old #角色/#抽卡 command. Everything after the
// command word is free text; role, gender, kind, a four-digit year, a 0..10
// score comparison and tag words may appear in any order. Defaults are role
// "any" and kind "动漫".
func ParseCommand(text string) (*Command, bool) {
	raw := strings.TrimSpace(text)
	if raw == "" || (raw[0] != '/' && raw[0] != '#') {
		return nil, false
	}
	i := 0
	for i < len(raw) && (raw[i] == '/' || raw[i] == '#') {
		i++
	}
	rest := strings.TrimSpace(raw[i:])
	if rest == "" {
		return nil, false
	}
	lowerRest := strings.ToLower(rest)
	for _, word := range bangumiCmdWords {
		lowerWord := strings.ToLower(word)
		if !strings.HasPrefix(lowerRest, lowerWord) {
			continue
		}
		after := rest[len(word):]
		newCommand := func() *Command {
			return &Command{Role: "any", Kind: "动漫", Tags: []string{}, Raw: raw}
		}
		if after == "" {
			return newCommand(), true
		}
		first, _ := firstRune(after)
		if bangumiBoundary(first) {
			cmd := newCommand()
			parseBangumiFilters(cmd, strings.TrimSpace(after))
			return cmd, true
		}
		// "#角色主角" (panel button without a space) is accepted only when the
		// glued remainder is exactly one role word.
		if role, ok := bangumiRoles[strings.ToLower(after)]; ok {
			cmd := newCommand()
			cmd.Role = role
			return cmd, true
		}
		return nil, false
	}
	return nil, false
}

func firstRune(s string) (rune, int) {
	for _, r := range s {
		return r, len(string(r))
	}
	return 0, 0
}

func parseBangumiFilters(cmd *Command, rest string) {
	tokens := strings.FieldsFunc(rest, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("，,、:：", r)
	})
	for _, token := range tokens {
		lower := strings.ToLower(token)
		if role := bangumiRoles[lower]; role != "" {
			cmd.Role = role
			continue
		}
		if role := bangumiRoles[token]; role != "" {
			cmd.Role = role
			continue
		}
		if gender := bangumiGenders[lower]; gender != "" {
			cmd.Gender = gender
			continue
		}
		if gender := bangumiGenders[token]; gender != "" {
			cmd.Gender = gender
			continue
		}
		if kind := bangumiKinds[lower]; kind != "" {
			cmd.Kind = kind
			continue
		}
		if kind := bangumiKinds[token]; kind != "" {
			cmd.Kind = kind
			continue
		}
		if bangumiYearRe.MatchString(token) {
			if year, err := strconv.Atoi(token); err == nil {
				cmd.Year = year
				continue
			}
		}
		if match := bangumiScoreRe.FindStringSubmatch(token); match != nil {
			value, err := strconv.ParseFloat(match[2], 64)
			if err == nil && value >= 0 && value <= 10 {
				op := match[1]
				if op == "==" {
					op = "="
				}
				if op == "" {
					op = ">="
				}
				cmd.Score = &ScoreFilter{Op: op, Value: value}
				continue
			}
		}
		cmd.Tags = append(cmd.Tags, token)
	}
}
