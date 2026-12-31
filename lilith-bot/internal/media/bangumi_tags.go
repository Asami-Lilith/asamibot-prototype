package media

import "strings"

var bangumiCharMap = [][2]string{
	{"髪", "发"}, {"髮", "发"}, {"黒", "黑"}, {"銀", "银"}, {"藍", "蓝"},
	{"綠", "绿"}, {"緑", "绿"}, {"紅", "红"}, {"黃", "黄"},
}

var bangumiHairColors = []string{"黑", "白", "金", "红", "银", "棕", "茶", "粉", "蓝", "青", "紫", "绿", "灰", "橙"}
var bangumiEyeColors = bangumiHairColors

var bangumiGenericTags = map[string]string{}

func init() {
	registerBangumiTag := func(canonical string, terms ...string) {
		for _, term := range terms {
			bangumiGenericTags[NormalizeTag(term)] = canonical
		}
	}
	registerBangumiTag("黑发", "黑发", "黑头发", "黑色头发", "黑髪", "黒髪")
	registerBangumiTag("白发", "白发", "白头发", "白色头发", "白髪")
	registerBangumiTag("金发", "金发", "金头发", "金色头发", "金髪", "金色")
	registerBangumiTag("红发", "红发", "红头发", "红色头发", "赤发", "赤髪")
	registerBangumiTag("银发", "银发", "银头发", "银色头发", "銀髪")
	registerBangumiTag("棕发", "棕发", "棕头发", "棕色头发", "茶发", "茶色头发", "棕髪")
	registerBangumiTag("粉发", "粉发", "粉头发", "粉色头发", "粉红头发")
	registerBangumiTag("蓝发", "蓝发", "蓝头发", "蓝色头发", "青发", "藍髪")
	registerBangumiTag("紫发", "紫发", "紫头发", "紫色头发")
	registerBangumiTag("绿发", "绿发", "绿头发", "绿色头发", "緑髪")
	registerBangumiTag("灰发", "灰发", "灰头发", "灰色头发")
	registerBangumiTag("长发", "长发", "长头发", "长髪", "长发色")
	registerBangumiTag("短发", "短发", "短头发", "短髪")
	for _, color := range bangumiEyeColors {
		registerBangumiTag(color+"瞳",
			color+"瞳", color+"眼", color+"眼睛", color+"色眼睛", color+"色瞳")
	}
}

// NormalizeTag lowercases, collapses whitespace and folds Japanese/traditional
// colour variants to the simplified forms used by the old importer.
func NormalizeTag(text string) string {
	value := strings.ToLower(strings.Join(strings.Fields(strings.ToLower(text)), " "))
	for _, pair := range bangumiCharMap {
		value = strings.ReplaceAll(value, pair[0], pair[1])
	}
	return value
}

// CanonicalTag maps generic hair/eye synonyms (and the old "长发"/"短发"
// entries) to their canonical spelling.
func CanonicalTag(text string) string {
	value := NormalizeTag(text)
	if mapped, ok := bangumiGenericTags[value]; ok {
		return mapped
	}
	return value
}

func containsFold(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// CanonicalHairColor maps "黑色"/"黑髪"/"纯白" style inputs to "黑发"/"白发".
func CanonicalHairColor(text string) string {
	value := NormalizeTag(text)
	if mapped, ok := bangumiGenericTags[value]; ok {
		return mapped
	}
	for _, suffix := range []string{"色", "发", "头发", "髪"} {
		if !strings.HasSuffix(value, suffix) {
			continue
		}
		prefix := strings.TrimSuffix(value, suffix)
		if prefix != "" && containsFold(bangumiHairColors, prefix) {
			return prefix + "发"
		}
	}
	for _, r := range value {
		if containsFold(bangumiHairColors, string(r)) {
			return string(r) + "发"
		}
	}
	return value
}

// CanonicalEyeColor maps "绿色"/"绿瞳" to "绿瞳".
func CanonicalEyeColor(text string) string {
	value := NormalizeTag(text)
	if mapped, ok := bangumiGenericTags[value]; ok {
		return mapped
	}
	for _, suffix := range []string{"色", "瞳", "眼", "眼睛"} {
		if !strings.HasSuffix(value, suffix) {
			continue
		}
		prefix := strings.TrimSuffix(value, suffix)
		if prefix != "" && containsFold(bangumiEyeColors, prefix) {
			return prefix + "瞳"
		}
	}
	for _, r := range value {
		if containsFold(bangumiEyeColors, string(r)) {
			return string(r) + "瞳"
		}
	}
	return value
}

func bangumiLevenshtein(a, b []rune) int {
	rows := len(a) + 1
	cols := len(b) + 1
	previous := make([]int, cols)
	for i := range previous {
		previous[i] = i
	}
	for row := 1; row < rows; row++ {
		current := make([]int, cols)
		current[0] = row
		for col := 1; col < cols; col++ {
			cost := 1
			if a[row-1] == b[col-1] {
				cost = 0
			}
			current[col] = min3(current[col-1]+1, previous[col]+1, previous[col-1]+cost)
		}
		previous = current
	}
	return previous[cols-1]
}

func min3(a, b, c int) int {
	if a < b {
		if a < c {
			return a
		}
		return c
	}
	if b < c {
		return b
	}
	return c
}

// TagSimilarity is the legacy 0..1 score: exact 1, substring 0.85, otherwise
// 1 - Levenshtein/maxLength.
func TagSimilarity(a, b string) float64 {
	x := strings.ToLower(a)
	y := strings.ToLower(b)
	if x == "" || y == "" {
		return 0
	}
	if x == y {
		return 1
	}
	if strings.Contains(x, y) || strings.Contains(y, x) {
		return 0.85
	}
	ra, rb := []rune(x), []rune(y)
	maxLen := len(ra)
	if len(rb) > maxLen {
		maxLen = len(rb)
	}
	if maxLen == 0 {
		return 0
	}
	return 1 - float64(bangumiLevenshtein(ra, rb))/float64(maxLen)
}
