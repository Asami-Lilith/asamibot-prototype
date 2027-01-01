package runtime

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	arcadeBlockTitle   = "title"
	arcadeBlockHeading = "heading"
	arcadeBlockLine    = "line"
	arcadeBlockBullet  = "bullet"
	arcadeBlockCont    = "cont"
	arcadeBlockOption  = "option"
	arcadeBlockNext    = "next"
	arcadeBlockBlank   = "blank"
	arcadeBlockMenu    = "menu"
	arcadeBlockPacked  = "packed"
)

type arcadeLayoutBlock struct {
	kind  string
	label string
	text  string
}

type arcadeOptionMarker struct {
	pos   int
	end   int
	label string
	num   int
	alpha byte
}

// arcadeLayout prepares arcade text for mobile Markdown and plain fallback.
// It changes presentation only. Facts and command strings remain intact.
func arcadeLayout(text string) (md, plain string) {
	clean := arcadeLayoutClean(text)
	if clean == "" {
		return "", ""
	}

	lines := strings.Split(clean, "\n")
	first := 0
	for first < len(lines) && strings.TrimSpace(lines[first]) == "" {
		first++
	}
	if first >= len(lines) {
		return "", ""
	}

	title, rest := arcadeLayoutTitle(lines[first])
	bodyLines := lines[first+1:]
	if title == "游乐场" {
		if blocks, ok := arcadeCompactMenuBlocks(title, rest, bodyLines); ok {
			return arcadeRenderBlocks(arcadeNormalizeBlocks(blocks))
		}
	}
	if title == "游戏帮助" {
		if blocks, ok := arcadeCompactHelpBlocks(title, rest, bodyLines); ok {
			return arcadeRenderBlocks(arcadeNormalizeBlocks(blocks))
		}
	}
	blocks := []arcadeLayoutBlock{{kind: arcadeBlockTitle, text: title}}
	if rest != "" {
		blocks = arcadeAppendLogicalLine(blocks, rest)
	}
	for _, raw := range bodyLines {
		blocks = arcadeAppendLogicalLine(blocks, raw)
	}
	return arcadeRenderBlocks(arcadeNormalizeBlocks(blocks))
}

func arcadeRenderBlocks(blocks []arcadeLayoutBlock) (md, plain string) {
	mdLines := make([]string, 0, len(blocks))
	plainLines := make([]string, 0, len(blocks))
	for _, block := range blocks {
		m, p := arcadeRenderBlock(block)
		mdLines = append(mdLines, m)
		plainLines = append(plainLines, p)
	}
	md = strings.Join(mdLines, "\n")
	plain = strings.Join(plainLines, "\n")
	return md, plain
}

func arcadeLayoutClean(text string) string {
	text = strings.ToValidUTF8(text, "")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		switch {
		case r == '\n':
			b.WriteByte('\n')
		case r == '\t':
			b.WriteByte(' ')
		case r == '\u00a0' || r == '\u3000':
			b.WriteByte(' ')
		case r == '\u200b' || r == '\ufeff':
			continue
		case unicode.IsControl(r):
			continue
		default:
			b.WriteRune(r)
		}
	}
	lines := strings.Split(b.String(), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func arcadeLayoutTitle(line string) (string, string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return "游戏信息", ""
	}
	if strings.HasPrefix(line, "【") {
		if end := strings.Index(line, "】"); end > len("【") {
			inner := strings.TrimSpace(line[len("【"):end])
			rest := strings.TrimSpace(line[end+len("】"):])
			if utf8.RuneCountInString(inner) <= 24 {
				return inner, rest
			}
			return "游戏信息", line
		}
	}

	if label, body, ok := arcadeLayoutLeadLabel(line); ok {
		if body != "" {
			return label, body
		}
		return label, ""
	}
	if title := arcadeLayoutSpecialTitle(line); title != "" {
		return title, line
	}

	runes := []rune(line)
	if len(runes) <= 24 {
		return strings.TrimRight(line, "。！？"), ""
	}
	for i, r := range runes {
		if r == '。' || r == '！' || r == '？' {
			if i > 0 && i <= 24 {
				prefix := strings.TrimSpace(string(runes[:i]))
				rest := strings.TrimSpace(string(runes[i+1:]))
				return prefix, rest
			}
			break
		}
	}
	for _, sep := range []rune{'，', '；', '：', ',', ';', '｜'} {
		if idx := strings.IndexRune(line, sep); idx > 0 {
			prefix := []rune(strings.TrimSpace(line[:idx]))
			if len(prefix) >= 2 && len(prefix) <= 24 {
				rest := strings.TrimSpace(line[idx+utf8.RuneLen(sep):])
				return string(prefix), rest
			}
		}
	}
	for i := len(runes) - 1; i > 0; i-- {
		if i <= 24 && unicode.IsSpace(runes[i]) {
			prefix := strings.TrimSpace(string(runes[:i]))
			rest := strings.TrimSpace(string(runes[i+1:]))
			if prefix != "" {
				return prefix, rest
			}
		}
	}
	return "游戏信息", line
}

func arcadeLayoutLeadLabel(line string) (label, rest string, ok bool) {
	for _, candidate := range []string{
		"下一步", "图注", "状态", "最终得分", "当前得分", "当前", "得分", "结局", "选项",
	} {
		for _, colon := range []string{"：", ":"} {
			prefix := candidate + colon
			if strings.HasPrefix(line, prefix) {
				return candidate, strings.TrimSpace(line[len(prefix):]), true
			}
		}
	}
	return "", "", false
}

func arcadeLayoutSpecialTitle(line string) string {
	switch {
	case strings.HasPrefix(line, "#"):
		return "指令"
	case strings.HasPrefix(line, "/"),
		strings.HasPrefix(line, "./"),
		strings.HasPrefix(line, "../"),
		strings.HasPrefix(line, "~/"),
		strings.HasPrefix(strings.ToLower(line), "http://"),
		strings.HasPrefix(strings.ToLower(line), "https://"):
		return "路径"
	}
	if first, _, found := strings.Cut(line, " "); found {
		lower := strings.ToLower(first)
		if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
			return "链接"
		}
	}
	return ""
}

func arcadeAppendLogicalLine(blocks []arcadeLayoutBlock, raw string) []arcadeLayoutBlock {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return append(blocks, arcadeLayoutBlock{kind: arcadeBlockBlank})
	}
	if arcadeDecorativeLine(raw) {
		return blocks
	}
	for _, part := range arcadeSplitInlineNext(raw) {
		blocks = arcadeAppendLine(blocks, strings.TrimSpace(part))
	}
	return blocks
}

func arcadeSplitInlineNext(line string) []string {
	for _, marker := range []string{"下一步：", "下一步:"} {
		if idx := strings.Index(line, marker); idx > 0 {
			left := strings.TrimSpace(line[:idx])
			right := strings.TrimSpace(line[idx:])
			out := make([]string, 0, 2)
			if left != "" {
				out = append(out, left)
			}
			if right != "" {
				out = append(out, right)
			}
			return out
		}
	}
	return []string{line}
}

func arcadeAppendLine(blocks []arcadeLayoutBlock, line string) []arcadeLayoutBlock {
	if line == "" {
		return append(blocks, arcadeLayoutBlock{kind: arcadeBlockBlank})
	}
	if bullet, body, ok := arcadeCutBullet(line); ok {
		parts := strings.Split(body, "｜")
		first := strings.TrimSpace(parts[0])
		if idx := strings.Index(first, " 例："); idx > 0 &&
			utf8.RuneCountInString(body) > 24 {
			head := strings.TrimSpace(first[:idx])
			if head != "" {
				blocks = append(blocks, arcadeLayoutBlock{kind: arcadeBlockBullet, text: head})
			}
			example := strings.TrimSpace(first[idx:])
			if example != "" {
				blocks = append(blocks, arcadeLayoutBlock{kind: arcadeBlockCont, text: example})
			}
		} else if first != "" || bullet == "" {
			blocks = append(blocks, arcadeLayoutBlock{kind: arcadeBlockBullet, text: first})
		}
		for _, part := range parts[1:] {
			part = strings.TrimSpace(part)
			if part != "" {
				blocks = append(blocks, arcadeLayoutBlock{kind: arcadeBlockCont, text: part})
			}
		}
		return blocks
	}
	if heading, ok := arcadeBracketHeading(line); ok {
		return append(blocks, arcadeLayoutBlock{kind: arcadeBlockHeading, text: heading})
	}
	for _, label := range []string{"选项：", "选项:", "可选："} {
		if strings.HasPrefix(line, label) {
			prefix := strings.TrimSpace(label)
			blocks = append(blocks, arcadeLayoutBlock{kind: arcadeBlockLine, text: prefix})
			line = strings.TrimSpace(line[len(label):])
			break
		}
	}
	if line == "" {
		return blocks
	}
	if prefix, options, ok := arcadeSplitOptions(line); ok {
		if prefix != "" {
			blocks = append(blocks, arcadeLayoutBlock{kind: arcadeBlockLine, text: prefix})
		}
		for _, option := range options {
			blocks = append(blocks, arcadeLayoutBlock{
				kind: arcadeBlockOption, label: option.label, text: option.text,
			})
		}
		return blocks
	}
	for _, marker := range []string{"下一步：", "下一步:"} {
		if strings.HasPrefix(line, marker) {
			return append(blocks, arcadeLayoutBlock{kind: arcadeBlockNext, text: line})
		}
	}
	if arcadeSectionLabel(line) {
		return append(blocks, arcadeLayoutBlock{kind: arcadeBlockHeading, text: line})
	}
	return append(blocks, arcadeLayoutBlock{kind: arcadeBlockLine, text: line})
}

func arcadeCompactMenuBlocks(title, rest string, lines []string) ([]arcadeLayoutBlock, bool) {
	blocks := []arcadeLayoutBlock{{kind: arcadeBlockTitle, text: title}}
	if rest != "" {
		blocks = append(blocks, arcadeLayoutBlock{kind: arcadeBlockLine, text: rest})
	}
	order := make([]string, 0, 4)
	grouped := make(map[string][]string, 4)
	trailing := make([]string, 0, 2)
	category := ""
	totalEntries := 0
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if _, body, ok := arcadeCutBullet(line); ok {
			if category == "" {
				return nil, false
			}
			entry := arcadeCompactMenuEntry(body)
			if entry == "" {
				continue
			}
			grouped[category] = append(grouped[category], entry)
			totalEntries++
			continue
		}
		if arcadeSectionLabel(line) {
			category = line
			if _, seen := grouped[category]; !seen {
				order = append(order, category)
				grouped[category] = nil
			}
			continue
		}
		trailing = append(trailing, raw)
	}
	if totalEntries < 3 || len(order) == 0 {
		return nil, false
	}
	for _, category := range order {
		entries := grouped[category]
		if len(entries) == 0 {
			continue
		}
		lines := arcadePackMenuEntries(entries)
		for i, line := range lines {
			kind := arcadeBlockPacked
			label := ""
			if i == 0 {
				kind = arcadeBlockMenu
				label = category
			}
			blocks = append(blocks, arcadeLayoutBlock{kind: kind, label: label, text: line})
		}
	}
	for _, raw := range trailing {
		blocks = arcadeAppendLogicalLine(blocks, raw)
	}
	return blocks, true
}

func arcadeCompactHelpBlocks(title, rest string, lines []string) ([]arcadeLayoutBlock, bool) {
	entries := make([]string, 0, len(lines))
	trailing := make([]string, 0, 2)
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			if cut := strings.Index(line, "｜"); cut > 0 {
				entries = append(entries, strings.TrimSpace(line[:cut]))
				continue
			}
		}
		trailing = append(trailing, raw)
	}
	if len(entries) < 4 {
		return nil, false
	}
	blocks := []arcadeLayoutBlock{{kind: arcadeBlockTitle, text: title}}
	if rest != "" {
		blocks = append(blocks, arcadeLayoutBlock{kind: arcadeBlockLine, text: rest})
	}
	packed := arcadeBalanceEntries(entries)
	for i, line := range packed {
		kind := arcadeBlockPacked
		if i == 0 {
			kind = arcadeBlockMenu
		}
		blocks = append(blocks, arcadeLayoutBlock{kind: kind, text: line})
	}
	for _, raw := range trailing {
		blocks = arcadeAppendLogicalLine(blocks, raw)
	}
	return blocks, true
}

func arcadeCompactMenuEntry(body string) string {
	if cut := strings.Index(body, "｜"); cut >= 0 {
		body = body[:cut]
	}
	if cut := strings.Index(body, " 例："); cut >= 0 {
		body = body[:cut]
	}
	if cut := strings.Index(body, "例："); cut >= 0 {
		body = body[:cut]
	}
	return strings.TrimSpace(body)
}

func arcadePackMenuEntries(entries []string) []string {
	if len(entries) <= 2 {
		return []string{strings.Join(entries, "｜")}
	}
	return arcadeBalanceEntries(entries)
}

func arcadeBalanceEntries(entries []string) []string {
	if len(entries) == 0 {
		return nil
	}
	if len(entries) == 1 {
		return []string{entries[0]}
	}
	total := 0
	for _, entry := range entries {
		total += utf8.RuneCountInString(entry) + 1
	}
	best := 1
	bestCost := total
	leftLen := 0
	for i := 0; i < len(entries)-1; i++ {
		leftLen += utf8.RuneCountInString(entries[i]) + 1
		rightLen := total - leftLen
		cost := leftLen
		if rightLen > cost {
			cost = rightLen
		}
		if cost < bestCost {
			bestCost = cost
			best = i + 1
		}
	}
	return []string{
		strings.Join(entries[:best], "｜"),
		strings.Join(entries[best:], "｜"),
	}
}

func arcadeDecorativeLine(line string) bool {
	line = strings.ReplaceAll(line, " ", "")
	if utf8.RuneCountInString(line) < 3 {
		return false
	}
	for _, r := range line {
		if !strings.ContainsRune("-=_*~—━─", r) {
			return false
		}
	}
	return true
}

func arcadeCutBullet(line string) (marker, body string, ok bool) {
	for _, prefix := range []string{"•", "・", "·", "- ", "* ", "+ "} {
		if strings.HasPrefix(line, prefix) {
			return prefix, strings.TrimSpace(line[len(prefix):]), true
		}
	}
	return "", "", false
}

func arcadeBracketHeading(line string) (string, bool) {
	if !strings.HasPrefix(line, "【") || !strings.HasSuffix(line, "】") {
		return "", false
	}
	inner := strings.TrimSpace(line[len("【") : len(line)-len("】")])
	if inner == "" || utf8.RuneCountInString(inner) > 24 ||
		strings.ContainsAny(inner, "【】") {
		return "", false
	}
	return inner, true
}

func arcadeSectionLabel(line string) bool {
	switch line {
	case "生活", "连载", "创作", "游戏":
		return true
	default:
		return false
	}
}

func arcadeIsOptionBoundary(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune("；;｜|，,：:", r)
}

func arcadeParseOptionMarker(s string, pos int) (marker arcadeOptionMarker, ok bool) {
	r, _ := utf8.DecodeRuneInString(s[pos:])
	if r == '(' || r == '（' {
		close := ')'
		if r == '（' {
			close = '）'
		}
		i := pos + utf8.RuneLen(r)
		numStart := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' && i-numStart < 2 {
			i++
		}
		digits := s[numStart:i]
		if digits == "" || i >= len(s) {
			return marker, false
		}
		cr, size := utf8.DecodeRuneInString(s[i:])
		if cr != close {
			return marker, false
		}
		num, err := strconv.Atoi(digits)
		if err != nil || num < 1 || num > 99 {
			return marker, false
		}
		return arcadeOptionMarker{
			pos: pos, end: i + size, label: strconv.Itoa(num) + ".", num: num,
		}, true
	}

	switch {
	case s[pos] >= '0' && s[pos] <= '9':
		i := pos
		for i < len(s) && s[i] >= '0' && s[i] <= '9' && i-pos < 2 {
			i++
		}
		digits := s[pos:i]
		if digits == "" || i >= len(s) {
			return marker, false
		}
		sepRune, sepSize := utf8.DecodeRuneInString(s[i:])
		switch sepRune {
		case '.', '、', ')':
		default:
			return marker, false
		}
		if sepRune == '.' && i+sepSize < len(s) && s[i+sepSize] >= '0' && s[i+sepSize] <= '9' {
			return marker, false
		}
		num, err := strconv.Atoi(digits)
		if err != nil || num < 1 || num > 99 {
			return marker, false
		}
		return arcadeOptionMarker{
			pos: pos, end: i + sepSize, label: strconv.Itoa(num) + ".", num: num,
		}, true
	case (s[pos] >= 'A' && s[pos] <= 'D') || (s[pos] >= 'a' && s[pos] <= 'd'):
		if pos+1 >= len(s) {
			return marker, false
		}
		sepRune, sepSize := utf8.DecodeRuneInString(s[pos+1:])
		switch sepRune {
		case '.', '、', ')':
		default:
			return marker, false
		}
		upper := s[pos]
		if upper >= 'a' && upper <= 'd' {
			upper -= 'a' - 'A'
		}
		return arcadeOptionMarker{
			pos: pos, end: pos + 1 + sepSize, label: string(upper) + ".", alpha: upper,
		}, true
	default:
		return marker, false
	}
}

func arcadeScanOptionMarkers(line string) []arcadeOptionMarker {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "/") {
		return nil
	}
	var candidates []arcadeOptionMarker
	prev := rune(0)
	for i := 0; i < len(line); {
		r, size := utf8.DecodeRuneInString(line[i:])
		if i == 0 || arcadeIsOptionBoundary(prev) {
			if marker, ok := arcadeParseOptionMarker(line, i); ok {
				if len(candidates) == 0 && strings.Contains(line[:i], "#") {
					// Keep leading command text intact.
				} else {
					candidates = append(candidates, marker)
				}
				i = marker.end
				prev, _ = utf8.DecodeLastRuneInString(line[:i])
				continue
			}
		}
		prev = r
		i += size
	}
	if len(candidates) == 0 {
		return nil
	}

	start := -1
	for i, marker := range candidates {
		if marker.pos == 0 || marker.label == "1." || marker.label == "A." {
			start = i
			break
		}
	}
	if start < 0 {
		return nil
	}
	out := []arcadeOptionMarker{candidates[start]}
	expectedNum := candidates[start].num + 1
	expectedAlpha := candidates[start].alpha + 1
	for _, marker := range candidates[start+1:] {
		if expectedNum > 0 && marker.num == expectedNum {
			out = append(out, marker)
			expectedNum++
			continue
		}
		if expectedAlpha > 'A' && marker.alpha == expectedAlpha {
			out = append(out, marker)
			expectedAlpha++
			continue
		}
	}
	return out
}

type arcadeLayoutOption struct {
	label string
	text  string
}

func arcadeSplitOptions(line string) (string, []arcadeLayoutOption, bool) {
	markers := arcadeScanOptionMarkers(line)
	if len(markers) == 0 {
		return "", nil, false
	}
	prefix := strings.TrimRight(strings.TrimSpace(line[:markers[0].pos]), " \t；;｜|，,")
	options := make([]arcadeLayoutOption, 0, len(markers))
	for i, marker := range markers {
		end := len(line)
		if i+1 < len(markers) {
			end = markers[i+1].pos
		}
		text := strings.TrimSpace(line[marker.end:end])
		text = strings.TrimRight(text, " \t；;｜|，,")
		if text == "" {
			continue
		}
		options = append(options, arcadeLayoutOption{label: marker.label, text: text})
	}
	if len(options) == 0 {
		return "", nil, false
	}
	return prefix, options, true
}

func arcadeNormalizeBlocks(blocks []arcadeLayoutBlock) []arcadeLayoutBlock {
	out := make([]arcadeLayoutBlock, 0, len(blocks)+1)
	for _, block := range blocks {
		if block.kind == arcadeBlockBlank {
			if len(out) == 0 || out[len(out)-1].kind == arcadeBlockBlank {
				continue
			}
			out = append(out, block)
			continue
		}
		if block.kind == arcadeBlockNext && len(out) > 1 && out[len(out)-1].kind != arcadeBlockBlank {
			out = append(out, arcadeLayoutBlock{kind: arcadeBlockBlank})
		}
		out = append(out, block)
	}
	for len(out) > 0 && out[len(out)-1].kind == arcadeBlockBlank {
		out = out[:len(out)-1]
	}
	if len(out) > 1 && out[1].kind == arcadeBlockBlank {
		out = append(out[:1], out[2:]...)
	}
	return out
}

func arcadeRenderBlock(block arcadeLayoutBlock) (md, plain string) {
	switch block.kind {
	case arcadeBlockTitle:
		return "**" + arcadeEscapeMarkdown(block.text) + "**",
			"【" + block.text + "】"
	case arcadeBlockHeading:
		return "**" + arcadeEscapeMarkdown(block.text) + "**",
			"【" + block.text + "】"
	case arcadeBlockBlank:
		return "", ""
	case arcadeBlockBullet:
		return "  • " + arcadeEscapeMarkdown(block.text),
			"  • " + block.text
	case arcadeBlockCont:
		return "    ｜ " + arcadeEscapeMarkdown(block.text),
			"    ｜ " + block.text
	case arcadeBlockOption:
		return "  **" + block.label + "** " + arcadeEscapeMarkdown(block.text),
			"  " + block.label + " " + block.text
	case arcadeBlockNext:
		prefix, rest := arcadeNextStepParts(block.text)
		spacer := ""
		if strings.TrimSpace(rest) != "" {
			spacer = " "
		}
		return "**" + arcadeEscapeMarkdown(prefix) + "**" + spacer +
				arcadeEscapeMarkdown(strings.TrimSpace(rest)),
			block.text
	case arcadeBlockMenu:
		prefix := ""
		plainPrefix := ""
		if block.label != "" {
			prefix = "**" + arcadeEscapeMarkdown(block.label) + "**  • "
			plainPrefix = "【" + block.label + "】  • "
		} else {
			prefix = "  • "
			plainPrefix = "  • "
		}
		return prefix + arcadeEscapeMarkdown(block.text),
			plainPrefix + block.text
	case arcadeBlockPacked:
		return "  • " + arcadeEscapeMarkdown(block.text),
			"  • " + block.text
	default:
		return arcadeStatusMarkdown(block.text), block.text
	}
}

func arcadeNextStepParts(line string) (prefix, rest string) {
	if strings.HasPrefix(line, "下一步：") {
		return "下一步：", line[len("下一步："):]
	}
	if strings.HasPrefix(line, "下一步:") {
		return "下一步:", line[len("下一步:"):]
	}
	return line, ""
}

func arcadeStatusMarkdown(line string) string {
	line = strings.TrimSpace(line)
	if line == "" {
		return ""
	}
	escaped := arcadeEscapeLineMarkdown(line)
	if arcadeBoldWholeStatus(line) {
		return "**" + escaped + "**"
	}
	for _, prefix := range []string{
		"状态：", "状态:", "当前：", "当前:", "最终得分：", "最终得分:",
		"当前得分：", "当前得分:", "得分：", "得分:", "结局：", "结局:",
		"成员：", "成员:", "主持：", "主持:", "团长：", "团长:",
		"图注：", "图注:", "选项：", "选项:", "可选：",
	} {
		if strings.HasPrefix(line, prefix) {
			return "**" + arcadeEscapeMarkdown(prefix) + "**" +
				arcadeEscapeMarkdown(line[len(prefix):])
		}
	}
	return escaped
}

func arcadeBoldWholeStatus(line string) bool {
	if strings.Contains(line, "#") || utf8.RuneCountInString(line) > 42 {
		return false
	}
	if strings.HasSuffix(line, "。") || strings.HasSuffix(line, "！") || strings.HasSuffix(line, "？") {
		return false
	}
	for _, prefix := range []string{
		"状态：", "状态:", "当前：", "当前:", "最终得分：", "最终得分:",
		"得分：", "得分:", "得分 ", "灯油", "货舱", "塔光", "接力", "限时",
		"已选", "回合", "体力", "能量", "余险", "风险",
	} {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	if strings.Contains(line, "｜") {
		for _, token := range []string{"得分 ", "得分：", "灯油", "货舱", "已选 ", "塔光", "接力", "剩余"} {
			if strings.Contains(line, token) {
				return true
			}
		}
	}
	return false
}

func arcadeEscapeMarkdown(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 8)
	runes := []rune(s)
	for i, r := range runes {
		switch r {
		case '_':
			if arcadeIntraWordUnderscore(runes, i) {
				b.WriteRune(r)
				continue
			}
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\\', '*', '`', '~', '[', ']', '<', '>':
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func arcadeIntraWordUnderscore(runes []rune, at int) bool {
	left := at - 1
	for left >= 0 && runes[left] == '_' {
		left--
	}
	right := at + 1
	for right < len(runes) && runes[right] == '_' {
		right++
	}
	if left < 0 || right >= len(runes) {
		return false
	}
	return (unicode.IsLetter(runes[left]) || unicode.IsDigit(runes[left])) &&
		(unicode.IsLetter(runes[right]) || unicode.IsDigit(runes[right]))
}

func arcadeEscapeLineMarkdown(s string) string {
	escaped := arcadeEscapeMarkdown(s)
	if strings.HasPrefix(s, "#") {
		i := 0
		for i < len(s) && s[i] == '#' {
			i++
		}
		if i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			return `\` + escaped
		}
	}
	if strings.HasPrefix(s, "+ ") {
		return `\` + escaped
	}
	return escaped
}
