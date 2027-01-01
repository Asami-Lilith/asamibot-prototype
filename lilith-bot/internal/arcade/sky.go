package arcade

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	skyCommandIsland = "像素岛"
	skyCommandMap    = "星图"
	skyWidth         = 900
	skyHeight        = 1200
	skyMaxRunes      = 80
)

var (
	skyPlaceBank = []string{
		"潮汐灯塔湾", "雾灯玻璃港", "盐雾回声屿", "霜桥月白岬", "晚风珊瑚港",
		"星屑云栖岛", "琥珀远帆港", "青岬松影湾", "黄昏风铃屿", "听澜渡口",
	}
	skyLandmarkBank = []string{
		"风铃灯塔", "海雾观象台", "晚潮钟楼", "云上气象站", "远航信号塔",
		"风车磨坊", "潮蚀遗迹", "跨海旧桥",
	}
	skyConstellationBank = []string{
		"潮汐仪座", "风向标座", "夜航钟座", "银箔帆座", "回声桥座",
		"霜月环座", "玻璃塔座", "远灯座", "琥珀罗盘座", "云梯座",
		"风车座", "观象台座", "遗迹座", "渡桥座",
	}
	skyStarBank     = []string{"远灯七", "潮汐二", "归航四", "霜月一", "琥珀五", "回声三"}
	skyWeatherNames = []string{"晴朗", "薄雾", "细雨", "晚风"}
	skyMoodNames    = []string{"清晨", "白昼", "暮色", "星夜"}
)

type skyWorld struct {
	Base          uint64
	Code          string
	ShareCode     string
	Place         string
	Landmark      string
	Constellation string
	Star          string
	Weather       int
	Mood          int
	Style         uint8
	Recipe        uint8
	Terrain       uint8
	LandmarkKind  uint8
	Crossing      uint8
	Season        uint8
	Wonder        uint8
	RAHour        int
	RAMinute      int
	DecSouth      bool
	DecDegree     int
	DecMinute     int
	Accent        color.NRGBA
}

type skyRNG struct {
	State uint64
}

func (r *skyRNG) skyNext() uint64 {
	r.State += 0x9e3779b97f4a7c15
	z := r.State
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *skyRNG) skyIntn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.skyNext() % uint64(n))
}

func sky(in Input) Result {
	command := strings.TrimSpace(in.Command)
	if command != skyCommandIsland && command != skyCommandMap {
		return Result{Text: "可用指令：#像素岛 或 #星图，后接短语、随机、@世界码或配方1~6。\n风格可加在短语前：夜雨、金昏、雪夜。\n下一步：发送 #像素岛 随机 抽取可分享世界。"}
	}

	plan, planErr := skyPlanInput(in)
	switch planErr {
	case skyPlanTooLong:
		return Result{Text: fmt.Sprintf("种子短语过长，请控制在 %d 字以内。\n下一步：重发 #%s 加简短短语，或留空使用今日种子。", skyMaxRunes, command)}
	case skyPlanBadCode:
		return Result{Text: "世界码无效，应为 @ 加 8 位字母数字。\n下一步：发送 #" + command + " 随机 获取新世界码，或重试对方给出的完整世界码。"}
	case skyPlanNoKey:
		return Result{Text: "这次无法抽取随机世界。\n下一步：稍后重新发送 #" + command + " 随机，或改用普通短语。"}
	case skyPlanBadRecipe:
		return Result{Text: "编号配方仅支持 配方1~6。\n下一步：重发 #" + command + " 配方1，或选择 夜雨、金昏、雪夜。"}
	case skyPlanBadStyle:
		return Result{Text: "一次只能选择一种固定风格：夜雨、金昏、雪夜。\n下一步：重发指令并只保留一个风格词。"}
	}
	world := skyBuildWorld(plan.base)
	skyApplyWorldPlan(&world, plan)
	canvas := image.NewNRGBA(image.Rect(0, 0, skyWidth, skyHeight))
	if command == skyCommandIsland {
		skyDrawIsland(canvas, world)
	} else {
		skyDrawStarMap(canvas, world)
	}

	var output bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.DefaultCompression}
	if err := encoder.Encode(&output, canvas); err != nil {
		return Result{Text: "图像生成暂时失败。\n下一步：稍后重发同一指令。"}
	}
	if command == skyCommandIsland {
		return Result{Text: skyIslandText(world, plan.hasPhrase), PNG: output.Bytes()}
	}
	return Result{Text: skyMapText(world, plan.hasPhrase), PNG: output.Bytes()}
}

func skyBaseSeed(in Input) (uint64, string, bool) {
	if len(in.Args) > skyMaxRunes*4+64 || utf8.RuneCountInString(strings.TrimSpace(in.Args)) > skyMaxRunes {
		return 0, "", false
	}
	fields := strings.Fields(strings.TrimSpace(in.Args))
	phrase := strings.Join(fields, " ")
	if phrase != "" {
		return seed("sky-world-phrase-v1", phrase), phrase, true
	}

	now := in.Now
	if now.IsZero() {
		now = time.Now()
	}
	date := now.In(time.FixedZone("Asia/Shanghai", 8*60*60)).Format("2006-01-02")
	user := in.User
	if user == "" {
		user = "anonymous"
	}
	return seed("sky-world-daily-v1", date, user), "", true
}

func skyBuildWorld(base uint64) skyWorld {
	rng := skyRNG{State: base}
	accentPalette := []color.NRGBA{
		{R: 245, G: 176, B: 98, A: 255},
		{R: 112, G: 214, B: 201, A: 255},
		{R: 244, G: 126, B: 143, A: 255},
		{R: 238, G: 214, B: 127, A: 255},
		{R: 156, G: 184, B: 245, A: 255},
	}
	variants := skyVariantsFor(base)
	world := skyWorld{
		Base:          base,
		Code:          fmt.Sprintf("%04X", (base>>48)&0xffff),
		Place:         skyPlaceBank[rng.skyIntn(len(skyPlaceBank))],
		Landmark:      skyLandmarkBank[rng.skyIntn(len(skyLandmarkBank))],
		Constellation: skyConstellationBank[rng.skyIntn(len(skyConstellationBank))],
		Star:          skyStarBank[rng.skyIntn(len(skyStarBank))],
		Weather:       rng.skyIntn(len(skyWeatherNames)),
		Mood:          rng.skyIntn(len(skyMoodNames)),
		RAHour:        rng.skyIntn(24),
		RAMinute:      rng.skyIntn(60),
		DecSouth:      rng.skyIntn(2) == 0,
		DecDegree:     rng.skyIntn(61),
		DecMinute:     rng.skyIntn(60),
		Accent:        accentPalette[rng.skyIntn(len(accentPalette))],
		Terrain:       variants.Terrain,
		LandmarkKind:  variants.Landmark,
		Crossing:      variants.Crossing,
		Season:        variants.Season,
		Wonder:        variants.Wonder,
	}
	skyVariantLabels(&world)
	return world
}

func skyIslandText(world skyWorld, hasPhrase bool) string {
	next := "下一步：#星图 留空可查看同一世界今日的夜空；发 随机 可得分享码，可加 夜雨/金昏/雪夜 或发 配方1~6。"
	if world.ShareCode != "" {
		next = fmt.Sprintf("下一步：#星图 %s 可跨群查看同一世界夜空；风格 夜雨/金昏/雪夜，配方1~6。", world.ShareCode)
	} else if world.Recipe != 0 {
		next = fmt.Sprintf("下一步：#星图 配方%d 可查看同一世界夜空；风格 夜雨/金昏/雪夜。", world.Recipe)
	} else if hasPhrase && world.Style != 0 {
		next = "下一步：#星图 保留同一短语与风格，可查看同一世界夜空；配方1~6 可换固定组合。"
	} else if hasPhrase {
		next = "下一步：#星图 后接同一短语可看夜空；可加 夜雨/金昏/雪夜，或发 配方1~6。"
	}
	scene := fmt.Sprintf("像素岛「%s」｜世界 %s｜%s·%s｜地形：%s·地标：%s｜%s·过境：%s",
		world.Place, world.Code, skyMoodNames[world.Mood], skyWeatherLabel(world.Weather),
		skyTerrainNames[world.Terrain], world.Landmark, skySeasonNames[world.Season], skyCrossingNames[world.Crossing])
	if world.Style != 0 {
		scene += "｜风格：" + skyStyleNames[world.Style]
	}
	if world.Wonder != 0 {
		scene += "｜稀有：" + skyWonderNames[world.Wonder]
	}
	if world.Recipe != 0 {
		scene += fmt.Sprintf("｜配方%d：%s", world.Recipe, skyRecipes[world.Recipe-1].name)
	}
	if world.ShareCode != "" {
		scene += "｜世界码 " + world.ShareCode + "（跨群可复现）"
	}
	return scene + "\n" + next
}

func skyMapText(world skyWorld, hasPhrase bool) string {
	next := "下一步：#像素岛 留空可回到同一世界今日的岛屿；发 随机 可得分享码，可加 夜雨/金昏/雪夜 或发 配方1~6。"
	if world.ShareCode != "" {
		next = fmt.Sprintf("下一步：#像素岛 %s 可跨群回到同一世界；风格 夜雨/金昏/雪夜，配方1~6。", world.ShareCode)
	} else if world.Recipe != 0 {
		next = fmt.Sprintf("下一步：#像素岛 配方%d 可回到同一世界；风格 夜雨/金昏/雪夜。", world.Recipe)
	} else if hasPhrase && world.Style != 0 {
		next = "下一步：#像素岛 保留同一短语与风格，可回到同一世界；配方1~6 可换固定组合。"
	} else if hasPhrase {
		next = "下一步：#像素岛 后接同一短语可回岛屿；可加 夜雨/金昏/雪夜，或发 配方1~6。"
	}
	hemisphere := "N"
	if world.DecSouth {
		hemisphere = "S"
	}
	scene := fmt.Sprintf("星图「%s」｜世界 %s｜星座：%s·主星：%s｜星象对应：%s｜过境：%s",
		world.Place, world.Code, world.Constellation, world.Star,
		skyLandmarkNames[world.LandmarkKind], skyCrossingNames[world.Crossing])
	if world.Style != 0 {
		scene += "｜风格：" + skyStyleNames[world.Style]
	}
	if world.Wonder != 0 {
		scene += "｜稀有：" + skyWonderNames[world.Wonder]
	}
	if world.Recipe != 0 {
		scene += fmt.Sprintf("｜配方%d：%s", world.Recipe, skyRecipes[world.Recipe-1].name)
	}
	if world.ShareCode != "" {
		scene += "｜世界码 " + world.ShareCode + "（跨群可复现）"
	}
	return fmt.Sprintf("%s。\n天文记录：赤经 %02d时%02d分，赤纬 %s%02d°%02d′，编号 SKY-%s。\n%s",
		scene, world.RAHour, world.RAMinute, hemisphere, world.DecDegree, world.DecMinute, world.Code, next)
}

func skyAbs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func skyClamp(value, low, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func skyMix(a, b color.NRGBA, step, span int) color.NRGBA {
	if span <= 0 {
		return b
	}
	inv := span - step
	return color.NRGBA{
		R: uint8((int(a.R)*inv + int(b.R)*step) / span),
		G: uint8((int(a.G)*inv + int(b.G)*step) / span),
		B: uint8((int(a.B)*inv + int(b.B)*step) / span),
		A: uint8((int(a.A)*inv + int(b.A)*step) / span),
	}
}

func skyOver(img *image.NRGBA, x, y int, src color.NRGBA) {
	if x < 0 || y < 0 || x >= img.Rect.Dx() || y >= img.Rect.Dy() || src.A == 0 {
		return
	}
	offset := img.PixOffset(x, y)
	if src.A == 255 {
		img.Pix[offset] = src.R
		img.Pix[offset+1] = src.G
		img.Pix[offset+2] = src.B
		img.Pix[offset+3] = 255
		return
	}
	alpha := int(src.A)
	inverse := 255 - alpha
	img.Pix[offset] = uint8((int(src.R)*alpha + int(img.Pix[offset])*inverse + 127) / 255)
	img.Pix[offset+1] = uint8((int(src.G)*alpha + int(img.Pix[offset+1])*inverse + 127) / 255)
	img.Pix[offset+2] = uint8((int(src.B)*alpha + int(img.Pix[offset+2])*inverse + 127) / 255)
	img.Pix[offset+3] = 255
}

func skyRect(img *image.NRGBA, x0, y0, x1, y1 int, src color.NRGBA) {
	x0 = skyClamp(x0, 0, img.Rect.Dx())
	x1 = skyClamp(x1, 0, img.Rect.Dx())
	y0 = skyClamp(y0, 0, img.Rect.Dy())
	y1 = skyClamp(y1, 0, img.Rect.Dy())
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			skyOver(img, x, y, src)
		}
	}
}

func skyVerticalGradient(img *image.NRGBA, y0, y1 int, top, bottom color.NRGBA) {
	y0 = skyClamp(y0, 0, img.Rect.Dy())
	y1 = skyClamp(y1, 0, img.Rect.Dy())
	span := y1 - y0
	if span <= 1 {
		skyRect(img, 0, y0, img.Rect.Dx(), y1, top)
		return
	}
	for y := y0; y < y1; y++ {
		row := skyMix(top, bottom, y-y0, span-1)
		for x := 0; x < img.Rect.Dx(); x++ {
			skyOver(img, x, y, row)
		}
	}
}

func skyDisk(img *image.NRGBA, cx, cy, radius int, src color.NRGBA) {
	if radius < 0 {
		return
	}
	rr := radius * radius
	for dy := -radius; dy <= radius; dy++ {
		y := cy + dy
		if y < 0 || y >= img.Rect.Dy() {
			continue
		}
		for dx := -radius; dx <= radius; dx++ {
			if dx*dx+dy*dy <= rr {
				skyOver(img, cx+dx, y, src)
			}
		}
	}
}

func skyEllipse(img *image.NRGBA, cx, cy, rx, ry int, src color.NRGBA) {
	if rx <= 0 || ry <= 0 {
		return
	}
	rx2, ry2 := rx*rx, ry*ry
	limit := rx2 * ry2
	for dy := -ry; dy <= ry; dy++ {
		y := cy + dy
		if y < 0 || y >= img.Rect.Dy() {
			continue
		}
		for dx := -rx; dx <= rx; dx++ {
			if dx*dx*ry2+dy*dy*rx2 <= limit {
				skyOver(img, cx+dx, y, src)
			}
		}
	}
}

func skyLine(img *image.NRGBA, x0, y0, x1, y1, thickness int, src color.NRGBA) {
	dx, dy := x1-x0, y1-y0
	steps := skyAbs(dx)
	if skyAbs(dy) > steps {
		steps = skyAbs(dy)
	}
	if steps == 0 {
		skyRect(img, x0-thickness/2, y0-thickness/2, x0+(thickness+1)/2, y0+(thickness+1)/2, src)
		return
	}
	half := thickness / 2
	for i := 0; i <= steps; i++ {
		x := x0 + dx*i/steps
		y := y0 + dy*i/steps
		skyRect(img, x-half, y-half, x+(thickness+1)/2, y+(thickness+1)/2, src)
	}
}

func skyPolygon(img *image.NRGBA, points []image.Point, src color.NRGBA) {
	if len(points) < 3 {
		return
	}
	minY, maxY := points[0].Y, points[0].Y
	for _, point := range points[1:] {
		if point.Y < minY {
			minY = point.Y
		}
		if point.Y > maxY {
			maxY = point.Y
		}
	}
	minY = skyClamp(minY, 0, img.Rect.Dy())
	maxY = skyClamp(maxY, 0, img.Rect.Dy())
	intersections := make([]float64, 0, len(points))
	for y := minY; y < maxY; y++ {
		scan := float64(y) + 0.5
		intersections = intersections[:0]
		for i := range points {
			p1 := points[i]
			p2 := points[(i+1)%len(points)]
			if (p1.Y <= int(scan) && int(scan) < p2.Y) || (p2.Y <= int(scan) && int(scan) < p1.Y) {
				t := (scan - float64(p1.Y)) / float64(p2.Y-p1.Y)
				intersections = append(intersections, float64(p1.X)+t*float64(p2.X-p1.X))
			}
		}
		for i := 1; i < len(intersections); i++ {
			for j := i; j > 0 && intersections[j] < intersections[j-1]; j-- {
				intersections[j], intersections[j-1] = intersections[j-1], intersections[j]
			}
		}
		for i := 0; i+1 < len(intersections); i += 2 {
			left := int(intersections[i] + 0.5)
			right := int(intersections[i+1] + 0.5)
			if right > left {
				skyRect(img, left, y, right, y+1, src)
			}
		}
	}
}

func skyCircleOutline(img *image.NRGBA, cx, cy, radius, thickness int, src color.NRGBA) {
	outer := radius * radius
	innerRadius := radius - thickness
	inner := innerRadius * innerRadius
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			distance := dx*dx + dy*dy
			if distance <= outer && (innerRadius <= 0 || distance > inner) {
				skyOver(img, cx+dx, cy+dy, src)
			}
		}
	}
}

var skyFont3x5 = map[byte]string{
	' ': "00000", '0': "75557", '1': "26227", '2': "71747", '3': "71717", '4': "55711",
	'5': "74717", '6': "74757", '7': "71222", '8': "75757", '9': "75717",
	'A': "25755", 'B': "65656", 'C': "74447", 'D': "65556", 'E': "74747", 'F': "74744",
	'G': "74557", 'H': "55755", 'I': "72227", 'J': "11157", 'K': "55655", 'L': "44447",
	'M': "77555", 'N': "57755", 'O': "25752", 'P': "65644", 'Q': "25573", 'R': "65655",
	'S': "34216", 'T': "72222", 'U': "55557", 'V': "55552", 'W': "55577", 'X': "55255",
	'Y': "55222", 'Z': "71247", '-': "00700", '.': "00002", ':': "02020", '/': "11244", '#': "57575",
}

func skyTextWidth(text string, scale int) int {
	if len(text) == 0 {
		return 0
	}
	return (len(text)*4 - 1) * scale
}

func skyDrawText(img *image.NRGBA, x, y int, text string, scale int, src color.NRGBA) {
	for index := 0; index < len(text); index++ {
		ch := text[index]
		if ch >= 'a' && ch <= 'z' {
			ch -= 'a' - 'A'
		}
		pattern, ok := skyFont3x5[ch]
		if !ok {
			pattern = skyFont3x5[' ']
		}
		originX := x + index*4*scale
		for row := 0; row < 5; row++ {
			bits := int(pattern[row] - '0')
			for col := 0; col < 3; col++ {
				if bits&(1<<(2-col)) == 0 {
					continue
				}
				skyRect(img,
					originX+col*scale, y+row*scale,
					originX+(col+1)*scale, y+(row+1)*scale,
					src)
			}
		}
	}
}

func skyLabel(img *image.NRGBA, x, y int, text string, scale int, main, shadow color.NRGBA) {
	skyDrawText(img, x+scale, y+scale, text, scale, shadow)
	skyDrawText(img, x, y, text, scale, main)
}

type skyIslandColors struct {
	SkyTop, SkyLow, Celestial, Halo  color.NRGBA
	Cloud, CloudShade                color.NRGBA
	Far, Mid, Near, Land, LandDark   color.NRGBA
	Grass, GrassLight, Trunk         color.NRGBA
	SeaTop, SeaBottom, Foam, Shimmer color.NRGBA
	Tower, TowerShade, Roof, Window  color.NRGBA
	Text, Shadow                     color.NRGBA
}

var skyIslandRidge = []image.Point{
	{54, 944}, {140, 896}, {230, 846}, {340, 822}, {455, 836}, {566, 882}, {676, 940},
}

var skyIslandShore = []image.Point{
	{54, 944}, {140, 896}, {230, 846}, {340, 822}, {455, 836}, {566, 882}, {676, 940},
	{608, 982}, {486, 996}, {346, 990}, {208, 982}, {104, 966},
}

var skyIslandBottom = []image.Point{
	{54, 950}, {104, 966}, {208, 982}, {346, 990}, {486, 996}, {608, 982}, {676, 940},
}

func skyIslandPalette(world skyWorld) skyIslandColors {
	accent := world.Accent
	switch world.Mood {
	case 0:
		return skyIslandColors{
			SkyTop: color.NRGBA{57, 82, 119, 255}, SkyLow: color.NRGBA{242, 183, 151, 255},
			Celestial: color.NRGBA{255, 231, 190, 255}, Halo: color.NRGBA{255, 205, 153, 38},
			Cloud: color.NRGBA{255, 222, 203, 210}, CloudShade: color.NRGBA{148, 154, 181, 190},
			Far: color.NRGBA{125, 137, 164, 255}, Mid: color.NRGBA{86, 108, 136, 255}, Near: color.NRGBA{58, 82, 108, 255},
			Land: color.NRGBA{91, 105, 105, 255}, LandDark: color.NRGBA{55, 70, 78, 255},
			Grass: color.NRGBA{108, 143, 109, 255}, GrassLight: color.NRGBA{168, 186, 117, 255}, Trunk: color.NRGBA{79, 61, 53, 255},
			SeaTop: color.NRGBA{125, 157, 174, 255}, SeaBottom: color.NRGBA{29, 64, 89, 255},
			Foam: color.NRGBA{235, 230, 214, 160}, Shimmer: color.NRGBA{255, 225, 194, 90},
			Tower: color.NRGBA{238, 223, 201, 255}, TowerShade: color.NRGBA{121, 115, 124, 255}, Roof: color.NRGBA{77, 82, 104, 255},
			Window: color.NRGBA{255, 211, 132, 255}, Text: color.NRGBA{255, 240, 215, 255}, Shadow: color.NRGBA{24, 35, 56, 180},
		}
	case 1:
		return skyIslandColors{
			SkyTop: color.NRGBA{52, 131, 190, 255}, SkyLow: color.NRGBA{196, 229, 222, 255},
			Celestial: color.NRGBA{255, 244, 205, 255}, Halo: color.NRGBA{255, 242, 184, 32},
			Cloud: color.NRGBA{250, 251, 243, 226}, CloudShade: color.NRGBA{154, 190, 207, 200},
			Far: color.NRGBA{133, 175, 183, 255}, Mid: color.NRGBA{83, 144, 151, 255}, Near: color.NRGBA{51, 108, 113, 255},
			Land: color.NRGBA{100, 119, 105, 255}, LandDark: color.NRGBA{54, 82, 80, 255},
			Grass: color.NRGBA{103, 157, 106, 255}, GrassLight: color.NRGBA{179, 207, 120, 255}, Trunk: color.NRGBA{89, 65, 49, 255},
			SeaTop: color.NRGBA{75, 173, 186, 255}, SeaBottom: color.NRGBA{16, 76, 112, 255},
			Foam: color.NRGBA{246, 251, 236, 180}, Shimmer: color.NRGBA{224, 250, 230, 100},
			Tower: color.NRGBA{248, 240, 219, 255}, TowerShade: color.NRGBA{126, 133, 137, 255}, Roof: skyMixAccent(accent, color.NRGBA{74, 77, 88, 255}, 35),
			Window: color.NRGBA{250, 201, 112, 200}, Text: color.NRGBA{250, 251, 236, 255}, Shadow: color.NRGBA{20, 52, 72, 170},
		}
	case 2:
		return skyIslandColors{
			SkyTop: color.NRGBA{48, 48, 91, 255}, SkyLow: color.NRGBA{244, 157, 117, 255},
			Celestial: color.NRGBA{255, 203, 128, 255}, Halo: color.NRGBA{255, 147, 97, 45},
			Cloud: color.NRGBA{242, 183, 171, 210}, CloudShade: color.NRGBA{103, 91, 137, 200},
			Far: color.NRGBA{117, 96, 139, 255}, Mid: color.NRGBA{77, 74, 116, 255}, Near: color.NRGBA{52, 59, 91, 255},
			Land: color.NRGBA{88, 78, 93, 255}, LandDark: color.NRGBA{46, 50, 68, 255},
			Grass: color.NRGBA{92, 117, 95, 255}, GrassLight: color.NRGBA{169, 151, 100, 255}, Trunk: color.NRGBA{65, 48, 57, 255},
			SeaTop: color.NRGBA{124, 104, 135, 255}, SeaBottom: color.NRGBA{24, 38, 72, 255},
			Foam: color.NRGBA{249, 213, 181, 160}, Shimmer: color.NRGBA{255, 193, 130, 100},
			Tower: color.NRGBA{231, 207, 190, 255}, TowerShade: color.NRGBA{105, 86, 109, 255}, Roof: skyMixAccent(accent, color.NRGBA{77, 57, 84, 255}, 25),
			Window: color.NRGBA{255, 207, 108, 255}, Text: color.NRGBA{255, 226, 198, 255}, Shadow: color.NRGBA{19, 24, 47, 190},
		}
	default:
		return skyIslandColors{
			SkyTop: color.NRGBA{9, 19, 43, 255}, SkyLow: color.NRGBA{42, 76, 102, 255},
			Celestial: color.NRGBA{219, 235, 238, 255}, Halo: color.NRGBA{156, 208, 223, 32},
			Cloud: color.NRGBA{128, 162, 182, 150}, CloudShade: color.NRGBA{49, 69, 95, 180},
			Far: color.NRGBA{55, 82, 105, 255}, Mid: color.NRGBA{36, 63, 83, 255}, Near: color.NRGBA{20, 43, 60, 255},
			Land: color.NRGBA{45, 62, 71, 255}, LandDark: color.NRGBA{20, 35, 48, 255},
			Grass: color.NRGBA{42, 88, 80, 255}, GrassLight: color.NRGBA{92, 146, 112, 255}, Trunk: color.NRGBA{39, 34, 45, 255},
			SeaTop: color.NRGBA{34, 85, 111, 255}, SeaBottom: color.NRGBA{7, 25, 49, 255},
			Foam: color.NRGBA{186, 224, 222, 130}, Shimmer: color.NRGBA{170, 226, 221, 75},
			Tower: color.NRGBA{208, 205, 196, 255}, TowerShade: color.NRGBA{73, 82, 101, 255}, Roof: skyMixAccent(accent, color.NRGBA{37, 47, 71, 255}, 30),
			Window: color.NRGBA{255, 211, 118, 255}, Text: color.NRGBA{225, 239, 232, 255}, Shadow: color.NRGBA{4, 12, 27, 210},
		}
	}
}

func skyMixAccent(a, b color.NRGBA, percent int) color.NRGBA {
	return color.NRGBA{
		R: uint8((int(a.R)*percent + int(b.R)*(100-percent)) / 100),
		G: uint8((int(a.G)*percent + int(b.G)*(100-percent)) / 100),
		B: uint8((int(a.B)*percent + int(b.B)*(100-percent)) / 100),
		A: 255,
	}
}

func skyContourY(points []image.Point, x int) int {
	for i := 0; i+1 < len(points); i++ {
		a, b := points[i], points[i+1]
		if x >= a.X && x <= b.X {
			if b.X == a.X {
				return a.Y
			}
			return a.Y + (b.Y-a.Y)*(x-a.X)/(b.X-a.X)
		}
	}
	return points[len(points)-1].Y
}

func skyMountainRange(img *image.NRGBA, world skyWorld, baseline, amplitude int, src color.NRGBA, salt string) {
	rng := skyRNG{State: seed("sky-ridge", world.Code, salt)}
	points := make([]image.Point, 0, 14)
	points = append(points, image.Pt(-20, skyHeight))
	for x := -20; x <= skyWidth+20; x += 76 {
		offset := 18 + rng.skyIntn(amplitude)
		points = append(points, image.Pt(x, baseline-offset))
	}
	points = append(points, image.Pt(skyWidth+20, skyHeight))
	skyPolygon(img, points, src)
}

type skyCloudLobe struct {
	cx, cy, rx, ry int
}

func skyCloudSpans(lobes []skyCloudLobe, y int, out [][2]int) [][2]int {
	out = out[:0]
	var raw [8][2]int
	count := 0
	for _, lobe := range lobes {
		dy := y - lobe.cy
		if lobe.rx <= 0 || lobe.ry <= 0 || dy < -lobe.ry || dy > lobe.ry || count >= len(raw) {
			continue
		}
		remain := lobe.ry*lobe.ry - dy*dy
		dx := int(float64(lobe.rx) * math.Sqrt(float64(remain)) / float64(lobe.ry))
		raw[count] = [2]int{lobe.cx - dx, lobe.cx + dx + 1}
		count++
	}
	for i := 1; i < count; i++ {
		for j := i; j > 0 && raw[j][0] < raw[j-1][0]; j-- {
			raw[j], raw[j-1] = raw[j-1], raw[j]
		}
	}
	for i := 0; i < count; i++ {
		span := raw[i]
		if len(out) > 0 && span[0] <= out[len(out)-1][1] {
			if span[1] > out[len(out)-1][1] {
				out[len(out)-1][1] = span[1]
			}
			continue
		}
		out = append(out, span)
	}
	return out
}

func skyCloud(img *image.NRGBA, x, y, scale int, main, shade color.NRGBA) {
	s := scale
	lobes := []skyCloudLobe{
		{x, y - s/2, 4 * s, s},
		{x - 5*s/2, y - 3*s/4, 3 * s / 2, 7 * s / 6},
		{x - 3*s/4, y - 3*s/2, 5 * s / 4, 5 * s / 4},
		{x + 7*s/10, y - 6*s/5, 11 * s / 10, 6 * s / 5},
		{x + 5*s/2, y - s/2, 3 * s / 2, 5 * s / 6},
		{x - s/4, y - 3*s/10, 3 * s, 11 * s / 20},
	}
	minX, maxX := x-4*s, x+4*s
	minY, maxY := y-3*s, y+s/2
	if maxX <= 0 || minX >= img.Rect.Dx() || maxY <= 0 || minY >= img.Rect.Dy() {
		return
	}
	minX = skyClamp(minX, 0, img.Rect.Dx())
	maxX = skyClamp(maxX, 0, img.Rect.Dx())
	minY = skyClamp(minY, 0, img.Rect.Dy())
	maxY = skyClamp(maxY, 0, img.Rect.Dy())
	width := maxX - minX
	if width <= 0 || maxY <= minY {
		return
	}

	body := skyMixAccent(main, shade, 24)
	lower := skyMixAccent(main, shade, 48)
	shadow := skyMixAccent(main, shade, 68)
	highlight := skyMixAccent(main, color.NRGBA{255, 249, 235, 255}, 76)
	top := make([]int, width)
	bottom := make([]int, width)
	for i := range top {
		top[i] = maxY + 1
		bottom[i] = minY - 1
	}
	spans := make([][2]int, 0, len(lobes))
	for row := minY; row < maxY; row++ {
		spans = skyCloudSpans(lobes, row, spans)
		for _, span := range spans {
			left, right := skyClamp(span[0], minX, maxX), skyClamp(span[1], minX, maxX)
			for px := left; px < right; px++ {
				local := px - minX
				if row < top[local] {
					top[local] = row
				}
				bottom[local] = row
			}
		}
	}
	rimLight := 2 + s/9
	rimShade := 3 + s/6
	for row := minY; row < maxY; row++ {
		spans = skyCloudSpans(lobes, row, spans)
		for _, span := range spans {
			left, right := skyClamp(span[0], minX, maxX), skyClamp(span[1], minX, maxX)
			for px := left; px < right; px++ {
				local := px - minX
				pixel := body
				switch {
				case row <= top[local]+rimLight:
					pixel = highlight
				case row >= bottom[local]-rimShade:
					pixel = shadow
				case row >= bottom[local]-rimShade*2:
					pixel = lower
				}
				skyOver(img, px, row, pixel)
			}
		}
	}
}

func skyCloudWisp(img *image.NRGBA, x, y, width int, main, shade color.NRGBA) {
	height := 2 + width/42
	if height < 3 {
		height = 3
	}
	body := skyMixAccent(main, shade, 32)
	highlight := skyMixAccent(main, color.NRGBA{255, 250, 238, 255}, 68)
	shadow := skyMixAccent(main, shade, 58)
	skyRect(img, x+width/5, y, x+width*3/4, y+height, body)
	skyRect(img, x+width/3, y-height/2, x+width*2/3, y+1, highlight)
	skyRect(img, x+width/5, y+height-1, x+width*3/4, y+height, shadow)
	skyRect(img, x, y+height+1, x+width/2, y+height*2+1, body)
	skyRect(img, x+width/6, y+height, x+width*2/5, y+height+1, highlight)
	skyRect(img, x, y+height*2, x+width/2, y+height*2+1, shadow)
	skyRect(img, x+width*3/5, y+2, x+width, y+height+2, body)
	skyRect(img, x+width*3/5, y+2, x+width*9/10, y+3, highlight)
	skyRect(img, x+width*2/3, y+height+1, x+width, y+height+2, shadow)
}

func skyDrawIsland(img *image.NRGBA, world skyWorld) {
	pal := skyStyledIslandPalette(world)
	shape := skyIslandShapeFor(world)
	rng := skyRNG{State: world.Base ^ 0xc0ffee123456789}
	horizon := 650
	skyVerticalGradient(img, 0, horizon, pal.SkyTop, pal.SkyLow)

	if world.Mood == 3 {
		for i := 0; i < 95; i++ {
			x, y := rng.skyIntn(skyWidth), 34+rng.skyIntn(470)
			size := 1 + rng.skyIntn(2)
			bright := color.NRGBA{210, 231, 235, uint8(100 + rng.skyIntn(110))}
			skyRect(img, x, y, x+size, y+size, bright)
		}
	}

	sunX := 170 + rng.skyIntn(560)
	sunY := 180 + rng.skyIntn(190)
	sunRadius := 64
	if world.Mood == 2 {
		sunRadius = 84
		sunY = 300 + rng.skyIntn(70)
	}
	if world.Mood == 3 {
		sunRadius = 52
	}

	cloudRNG := skyRNG{State: world.Base ^ 0xc10d5eed12345678}
	for i := 0; i < 5; i++ {
		cx := 100 + i*174 + cloudRNG.skyIntn(56) - 28
		cy := 165 + cloudRNG.skyIntn(215)
		scale := 18 + cloudRNG.skyIntn(15)
		skyCloud(img, cx, cy, scale, pal.Cloud, pal.CloudShade)
	}
	for i := 0; i < 10; i++ {
		cx := 55 + cloudRNG.skyIntn(740)
		cy := 145 + cloudRNG.skyIntn(395)
		width := 38 + cloudRNG.skyIntn(66)
		skyCloudWisp(img, cx, cy, width, pal.Cloud, pal.CloudShade)
	}
	skyDisk(img, sunX, sunY, sunRadius+58, color.NRGBA{pal.Celestial.R, pal.Celestial.G, pal.Celestial.B, 18})
	skyDisk(img, sunX, sunY, sunRadius+28, color.NRGBA{pal.Celestial.R, pal.Celestial.G, pal.Celestial.B, 34})
	skyDisk(img, sunX, sunY, sunRadius, pal.Celestial)
	skyDisk(img, sunX+18, sunY+16, sunRadius-3, color.NRGBA{255, 255, 255, 22})
	skyDrawIslandWonder(img, world, sunX, sunY)

	skyMountainRange(img, world, horizon-8, 82, pal.Far, "far")
	skyMountainRange(img, world, horizon+16, 56, pal.Mid, "mid")
	skyMountainRange(img, world, horizon+44, 32, pal.Near, "near")

	skyVerticalGradient(img, horizon, skyHeight, pal.SeaTop, pal.SeaBottom)
	for i := 0; i < 170; i++ {
		y := horizon + 24 + rng.skyIntn(skyHeight-horizon-60)
		depth := y - horizon
		length := 24 + rng.skyIntn(65) + depth/12
		x := rng.skyIntn(skyWidth) - length/2
		alpha := uint8(35 + rng.skyIntn(80))
		skyRect(img, x, y, x+length, y+2+depth/420, color.NRGBA{pal.Shimmer.R, pal.Shimmer.G, pal.Shimmer.B, alpha})
	}
	for i := 0; i < 22; i++ {
		y := horizon + 20 + i*14 + rng.skyIntn(6)
		width := 38 + rng.skyIntn(85)
		alpha := uint8(70 - i*2)
		skyRect(img, sunX-width/2+rng.skyIntn(24)-12, y, sunX+width/2+rng.skyIntn(24)-12, y+3,
			color.NRGBA{pal.Celestial.R, pal.Celestial.G, pal.Celestial.B, alpha})
	}
	skyDrawIslandCrossing(img, world, pal, horizon, sunX, sunY)

	baseShadow := make([]image.Point, len(shape.Shore))
	for i, p := range shape.Shore {
		baseShadow[i] = image.Pt(p.X+8, p.Y+12)
	}
	skyPolygon(img, baseShadow, color.NRGBA{2, 12, 25, 100})
	skyPolygon(img, shape.Shore, pal.LandDark)

	cliffBand := make([]image.Point, 0, len(shape.Ridge)*2)
	cliffBand = append(cliffBand, shape.Ridge...)
	for i := len(shape.Ridge) - 1; i >= 0; i-- {
		p := shape.Ridge[i]
		bottomY := skyContourY(shape.Bottom, p.X)
		if bottomY-p.Y < 32 {
			bottomY = p.Y + 32
		}
		cliffBand = append(cliffBand, image.Pt(p.X, bottomY-7))
	}
	skyPolygon(img, cliffBand, pal.Land)
	grassCap := make([]image.Point, 0, 14)
	for _, p := range shape.Ridge {
		grassCap = append(grassCap, image.Pt(p.X, p.Y-8))
	}
	for i := len(shape.Ridge) - 1; i >= 0; i-- {
		p := shape.Ridge[i]
		grassCap = append(grassCap, image.Pt(p.X, p.Y+14))
	}
	skyPolygon(img, grassCap, pal.Grass)
	for i := 0; i+1 < len(shape.Ridge); i++ {
		skyLine(img, shape.Ridge[i].X, shape.Ridge[i].Y-6, shape.Ridge[i+1].X, shape.Ridge[i+1].Y-6, 5, pal.GrassLight)
	}
	minX, maxX := shape.Ridge[0].X, shape.Ridge[len(shape.Ridge)-1].X
	for i := 0; i < 15; i++ {
		x := minX + 28 + rng.skyIntn(maxX-minX-56)
		y := skyContourY(shape.Ridge, x) + 24 + rng.skyIntn(22)
		skyRect(img, x, y, x+18+rng.skyIntn(30), y+3, color.NRGBA{pal.LandDark.R, pal.LandDark.G, pal.LandDark.B, 90})
	}

	anchors := [...]int{430, 350, 560, 356}
	landmarkX := anchors[world.Terrain] + rng.skyIntn(21) - 10
	landmarkX = skyClamp(landmarkX, minX+72, maxX-72)
	waterY := skyContourY(shape.Bottom, landmarkX) + 6
	reflectWidth, reflectHeight := 42, 112
	reflectColor := pal.Tower
	switch world.LandmarkKind {
	case 1:
		reflectWidth, reflectHeight = 58, 104
	case 2:
		reflectWidth, reflectHeight, reflectColor = 74, 68, pal.TowerShade
	case 3:
		reflectWidth, reflectHeight = 132, 48
	}
	skyReflect(img, landmarkX, waterY, reflectWidth, reflectHeight, reflectColor, &rng)

	treeFractions := [...]int{14, 27, 72, 86}
	for _, fraction := range treeFractions {
		treeX := minX + (maxX-minX)*fraction/100 + rng.skyIntn(15) - 7
		clearance := 54
		if world.LandmarkKind == 3 {
			clearance = 112
		}
		if skyAbs(treeX-landmarkX) < clearance {
			if treeX < landmarkX {
				treeX = landmarkX - clearance - rng.skyIntn(18)
			} else {
				treeX = landmarkX + clearance + rng.skyIntn(18)
			}
		}
		treeX = skyClamp(treeX, minX+18, maxX-18)
		treeGround := skyContourY(shape.Ridge, treeX) + 2
		skySeasonTree(img, treeX, treeGround, 80+rng.skyIntn(18), world.Season, pal)
		skyReflect(img, treeX, skyContourY(shape.Bottom, treeX)+6, 30, 84, pal.Grass, &rng)
	}
	skyDrawLandmark(img, world, shape, landmarkX, pal)

	for x := minX + 42; x < maxX-28; x += 34 {
		leftY := skyContourY(shape.Bottom, x) + 2
		rightX := x + 18 + rng.skyIntn(8)
		rightY := skyContourY(shape.Bottom, rightX) + 2
		skyLine(img, x, leftY, rightX, rightY, 2, pal.Foam)
	}

	skyIslandWeather(img, world, pal)
	skyIslandFrame(img, world, pal)
}

func skyReflect(img *image.NRGBA, x, waterY, width, height int, src color.NRGBA, rng *skyRNG) {
	for row := 0; row < height; row += 8 {
		if row > 0 && row%24 == 16 {
			continue
		}
		wobble := (rng.skyIntn(11) - 5) * (1 + row/60)
		bandWidth := width - row*width/4/height + rng.skyIntn(8)
		alpha := int(src.A) * (100 - row*72/height) / 100
		if alpha < 14 {
			alpha = 14
		}
		skyRect(img, x-wobble-bandWidth/2, waterY+row, x-wobble+bandWidth/2, waterY+row+5,
			color.NRGBA{src.R, src.G, src.B, uint8(alpha)})
	}
}

func skyPine(img *image.NRGBA, x, groundY, height int, pal skyIslandColors) {
	trunkWidth := height / 10
	if trunkWidth < 5 {
		trunkWidth = 5
	}
	skyRect(img, x-trunkWidth/2, groundY-height*35/100, x+trunkWidth/2+1, groundY, pal.Trunk)
	layer := 0
	for layer < 3 {
		centerY := groundY - height*22/100 - layer*height*25/100
		half := height * (37 - layer*8) / 100
		if half < 15 {
			half = 15
		}
		bottom := centerY + height*18/100
		top := centerY - height*18/100
		skyPolygon(img, []image.Point{
			{x - half, bottom}, {x + half, bottom}, {x, top},
		}, pal.Grass)
		skyPolygon(img, []image.Point{
			{x - half, bottom}, {x, bottom}, {x, top},
		}, pal.LandDark)
		skyLine(img, x-half/2, bottom-3, x-2, top+7, 2, pal.GrassLight)
		layer++
	}
}

func skyCottage(img *image.NRGBA, x, groundY int, pal skyIslandColors) {
	bodyLeft, bodyRight := x-38, x+38
	bodyTop := groundY - 50
	skyRect(img, bodyLeft-4, groundY-4, bodyRight+4, groundY+2, pal.Shadow)
	skyRect(img, bodyLeft, bodyTop, bodyRight, groundY, pal.Tower)
	skyRect(img, x+10, bodyTop, bodyRight, groundY, color.NRGBA{pal.TowerShade.R, pal.TowerShade.G, pal.TowerShade.B, 72})
	skyPolygon(img, []image.Point{
		{bodyLeft - 10, bodyTop + 2}, {bodyRight + 10, bodyTop + 2}, {x, bodyTop - 38},
	}, pal.Roof)
	skyLine(img, bodyLeft-6, bodyTop+1, x, bodyTop-34, 4, pal.GrassLight)
	skyRect(img, x+20, bodyTop-34, x+31, bodyTop-6, pal.TowerShade)
	skyRect(img, x+18, bodyTop-37, x+33, bodyTop-32, pal.Roof)
	skyRect(img, x-27, bodyTop+18, x-10, bodyTop+35, pal.Window)
	skyRect(img, x+9, bodyTop+18, x+26, bodyTop+35, pal.Window)
	skyRect(img, x-3, bodyTop+22, x+3, groundY, pal.Trunk)
}

func skyTowerHalf(topY, baseY, y int) int {
	if baseY == topY {
		return 18
	}
	return 18 + 11*(y-topY)/(baseY-topY)
}

func skyLighthouse(img *image.NRGBA, x, baseY, mood int, pal skyIslandColors) {
	topY := baseY - 148
	skyRect(img, x-36, baseY-3, x+38, baseY+5, pal.Shadow)
	skyPolygon(img, []image.Point{
		{x - 29, baseY}, {x - 18, topY}, {x + 18, topY}, {x + 29, baseY},
	}, pal.Tower)
	skyPolygon(img, []image.Point{
		{x + 7, baseY}, {x + 5, topY}, {x + 18, topY}, {x + 29, baseY},
	}, color.NRGBA{pal.TowerShade.R, pal.TowerShade.G, pal.TowerShade.B, 90})
	for _, band := range [][2]int{{22, 42}, {70, 90}, {118, 138}} {
		y0, y1 := topY+band[0], topY+band[1]
		skyPolygon(img, []image.Point{
			{x - skyTowerHalf(topY, baseY, y0), y0},
			{x - skyTowerHalf(topY, baseY, y1), y1},
			{x + skyTowerHalf(topY, baseY, y1), y1},
			{x + skyTowerHalf(topY, baseY, y0), y0},
		}, pal.Roof)
	}
	lampY := topY - 24
	glowAlpha := 55
	if mood == 3 {
		glowAlpha = 110
	} else if mood == 1 {
		glowAlpha = 28
	}
	if mood != 1 {
		skyPolygon(img, []image.Point{
			{x - 16, lampY - 8}, {x - 280, lampY + 110}, {x - 260, lampY + 160},
		}, color.NRGBA{pal.Window.R, pal.Window.G, pal.Window.B, 13})
		skyPolygon(img, []image.Point{
			{x + 16, lampY - 6}, {x + 260, lampY + 80}, {x + 280, lampY + 142},
		}, color.NRGBA{pal.Window.R, pal.Window.G, pal.Window.B, 16})
	}
	skyDisk(img, x, lampY, 58, color.NRGBA{pal.Window.R, pal.Window.G, pal.Window.B, uint8(glowAlpha / 4)})
	skyDisk(img, x, lampY, 30, color.NRGBA{pal.Window.R, pal.Window.G, pal.Window.B, uint8(glowAlpha / 2)})
	skyRect(img, x-31, topY-8, x+31, topY+3, pal.TowerShade)
	skyRect(img, x-25, topY-15, x+25, topY-7, pal.Roof)
	for rail := -26; rail <= 26; rail += 8 {
		skyRect(img, x+rail, topY-17, x+rail+2, topY-8, pal.TowerShade)
	}
	skyRect(img, x-17, topY-38, x+17, topY-14, pal.Window)
	skyRect(img, x-17, topY-38, x+17, topY-34, pal.Roof)
	skyRect(img, x-12, topY-38, x-9, topY-14, pal.Roof)
	skyRect(img, x+9, topY-38, x+12, topY-14, pal.Roof)
	skyPolygon(img, []image.Point{{x - 24, topY - 38}, {x + 24, topY - 38}, {x, topY - 62}}, pal.Roof)
	skyRect(img, x-2, topY-72, x+2, topY-58, pal.TowerShade)
	skyDisk(img, x, topY-72, 5, pal.Window)
	skyRect(img, x-4, baseY-74, x+4, baseY-62, pal.Window)
	skyRect(img, x-3, baseY-112, x+3, baseY-101, pal.Window)
}

func skyIslandWeather(img *image.NRGBA, world skyWorld, pal skyIslandColors) {
	rng := skyRNG{State: world.Base ^ 0x515151515151}
	switch world.Weather {
	case 0:
		for i := 0; i < 22; i++ {
			x, y := rng.skyIntn(skyWidth), 400+rng.skyIntn(470)
			skyDisk(img, x, y, 2+rng.skyIntn(2), color.NRGBA{255, 255, 255, 40})
		}
	case 1:
		for i := 0; i < 9; i++ {
			y := 520 + i*28 + rng.skyIntn(14)
			skyRect(img, 0, y, skyWidth, y+4+rng.skyIntn(7),
				color.NRGBA{pal.Cloud.R, pal.Cloud.G, pal.Cloud.B, uint8(20 + rng.skyIntn(24))})
		}
	case 2:
		for i := 0; i < 120; i++ {
			x, y := rng.skyIntn(skyWidth+80), 110+rng.skyIntn(900)
			length := 14 + rng.skyIntn(24)
			skyLine(img, x, y, x-10, y+length, 1,
				color.NRGBA{pal.Foam.R, pal.Foam.G, pal.Foam.B, uint8(50 + rng.skyIntn(65))})
		}
	case 3:
		for i := 0; i < 13; i++ {
			y := 230 + rng.skyIntn(480)
			x := 70 + rng.skyIntn(520)
			span := 70 + rng.skyIntn(130)
			skyLine(img, x, y, x+span/2, y-12, 2, color.NRGBA{255, 246, 225, 58})
			skyLine(img, x+span/2, y-12, x+span, y+3, 2, color.NRGBA{255, 246, 225, 42})
			skyLine(img, x+30, y+34, x+span+46, y+20, 2, color.NRGBA{255, 255, 255, 32})
		}
	case skyWeatherSnow:
		shape := skyIslandShapeFor(world)
		snowCap := color.NRGBA{239, 246, 248, 210}
		for i := 0; i+1 < len(shape.Ridge); i++ {
			a, b := shape.Ridge[i], shape.Ridge[i+1]
			skyLine(img, a.X, a.Y-7, b.X, b.Y-7, 4, color.NRGBA{snowCap.R, snowCap.G, snowCap.B, 150})
		}
		for i := 0; i < 145; i++ {
			x, y := rng.skyIntn(skyWidth), 80+rng.skyIntn(940)
			size := 1 + rng.skyIntn(3)
			skyRect(img, x, y, x+size, y+size, color.NRGBA{244, 249, 250, uint8(90 + rng.skyIntn(110))})
		}
	}
}

func skyIslandFrame(img *image.NRGBA, world skyWorld, pal skyIslandColors) {
	line := color.NRGBA{pal.Text.R, pal.Text.G, pal.Text.B, 80}
	skyRect(img, 24, 24, skyWidth-24, 26, line)
	skyRect(img, 24, skyHeight-26, skyWidth-24, skyHeight-24, line)
	skyRect(img, 24, 24, 26, skyHeight-24, line)
	skyRect(img, skyWidth-26, 24, skyWidth-24, skyHeight-24, line)
	skyLabel(img, 42, 42, "ISLE / WORLD "+world.Code, 3, pal.Text, pal.Shadow)
	moods := []string{"DAWN", "DAY", "DUSK", "NIGHT"}
	weathers := []string{"CLEAR", "MIST", "RAIN", "BREEZE", "SNOW"}
	skyLabel(img, 42, 68, moods[world.Mood]+" / "+weathers[world.Weather], 2, pal.Text, pal.Shadow)
	skyRect(img, 0, 1124, skyWidth, skyHeight, color.NRGBA{5, 12, 24, 155})
	skyRect(img, 36, 1138, skyWidth-36, 1140,
		color.NRGBA{world.Accent.R, world.Accent.G, world.Accent.B, 210})
	bottom := "SKYLINE " + world.Code + " / ISLAND / OMEN " + skyCrossingCodes[world.Crossing]
	if world.Wonder != skyWonderNone {
		bottom += " / RARE"
		skyLabel(img, 620, 42, "RARE "+skyWonderCodes[world.Wonder], 2, pal.Window, pal.Shadow)
	}
	skyLabel(img, 42, 1154, bottom, 3, pal.Text, pal.Shadow)
}

func skyDrawStarMap(img *image.NRGBA, world skyWorld) {
	accent := world.Accent
	rng := skyRNG{State: world.Base ^ 0x57a4c0de12345678}
	top := skyMixAccent(accent, color.NRGBA{R: 7, G: 15, B: 34, A: 255}, 8)
	bottom := skyMixAccent(accent, color.NRGBA{R: 13, G: 31, B: 45, A: 255}, 12)
	skyVerticalGradient(img, 0, skyHeight, top, bottom)

	skyDrawNebulaField(img, world)
	skyDrawStarRare(img, world)

	// Faint celestial grid under the stars.
	grid := color.NRGBA{165, 204, 215, 22}
	for x := 60; x < skyWidth; x += 130 {
		skyRect(img, x, 82, x+1, 1018, grid)
	}
	for y := 110; y < 1020; y += 130 {
		skyRect(img, 34, y, skyWidth-34, y+1, grid)
	}
	skyCircleOutline(img, 450, 520, 352, 1, color.NRGBA{176, 215, 218, 26})

	// Layered star field.
	starColors := []color.NRGBA{
		{245, 241, 221, 255}, {180, 219, 235, 255}, {255, 210, 175, 255}, {224, 226, 246, 255},
	}
	for i := 0; i < 720; i++ {
		x := 34 + rng.skyIntn(skyWidth-68)
		y := 92 + rng.skyIntn(910)
		tint := starColors[rng.skyIntn(len(starColors))]
		size := 1 + rng.skyIntn(3)
		alpha := uint8(70 + rng.skyIntn(165))
		skyRect(img, x, y, x+size, y+size, color.NRGBA{tint.R, tint.G, tint.B, alpha})
	}
	for i := 0; i < 18; i++ {
		x := 54 + rng.skyIntn(skyWidth-108)
		y := 116 + rng.skyIntn(820)
		ray := 5 + rng.skyIntn(8)
		star := color.NRGBA{245, 242, 225, uint8(115 + rng.skyIntn(90))}
		skyRect(img, x-ray, y, x+ray+1, y+1, star)
		skyRect(img, x, y-ray, x+1, y+ray+1, star)
		skyRect(img, x-1, y-1, x+2, y+2, star)
	}

	skyDrawConstellation(img, world, rng)
	skyDrawComet(img, world, rng)
	skyDrawCrossingAsterism(img, world)
	skyStarMapFrame(img, world)
}

func skyNebulaPhase(world skyWorld) float64 {
	return float64((world.Base>>17)&0xffff) / 65535 * 2 * math.Pi
}

func skyNebulaAxis(x, phase float64) float64 {
	return 862 - 0.82*x + 42*math.Sin(x*0.008+phase) + 16*math.Sin(x*0.019-phase*0.6)
}

func skyEdgeFade(value, low, high, feather float64) float64 {
	if value <= low || value >= high {
		return 0
	}
	a := (value - low) / feather
	b := (high - value) / feather
	if a > 1 {
		a = 1
	}
	if b > 1 {
		b = 1
	}
	if b < a {
		a = b
	}
	return a
}

func skyFillTintBlock(img *image.NRGBA, x, y, size int, tint color.NRGBA, alpha uint8) {
	if size <= 0 || x < 0 || y < 0 || x+size > img.Rect.Dx() || y+size > img.Rect.Dy() {
		return
	}
	inv := 255 - int(alpha)
	for py := y; py < y+size; py++ {
		for px := x; px < x+size; px++ {
			offset := img.PixOffset(px, py)
			img.Pix[offset] = uint8((int(tint.R)*int(alpha) + int(img.Pix[offset])*inv + 127) / 255)
			img.Pix[offset+1] = uint8((int(tint.G)*int(alpha) + int(img.Pix[offset+1])*inv + 127) / 255)
			img.Pix[offset+2] = uint8((int(tint.B)*int(alpha) + int(img.Pix[offset+2])*inv + 127) / 255)
			img.Pix[offset+3] = 255
		}
	}
}

func skyDrawNebulaField(img *image.NRGBA, world skyWorld) {
	const block = 4
	phase := skyNebulaPhase(world)
	cool := skyMixAccent(color.NRGBA{30, 148, 184, 255}, world.Accent, 16)
	warm := skyMixAccent(color.NRGBA{236, 108, 84, 255}, world.Accent, 14)
	palette := make([]color.NRGBA, 32)
	for i := range palette {
		palette[i] = skyMix(cool, warm, i, len(palette)-1)
	}
	bayer := [4][4]int{
		{0, 8, 2, 10},
		{12, 4, 14, 6},
		{3, 11, 1, 9},
		{15, 7, 13, 5},
	}
	for y := 92; y < 1020; y += block {
		fy := float64(y + block/2)
		edgeY := skyEdgeFade(fy, 92, 1020, 44)
		rowIndex := (y - 92) / block
		for x := 28; x < 872; x += block {
			fx := float64(x + block/2)
			edge := edgeY * skyEdgeFade(fx, 28, 872, 50)
			if edge <= 0 {
				continue
			}
			axis := skyNebulaAxis(fx, phase)
			d := fy - axis
			sigma := 42 + 16*math.Sin(fx*0.013+phase*0.7)
			band := math.Exp(-(d * d) / (2 * sigma * sigma))
			laneD := fy - (axis + 68 + 24*math.Sin(fx*0.016+phase*0.5))
			lane := math.Exp(-(laneD * laneD) / (2 * 28 * 28))
			core := math.Exp(-(d * d) / (2 * 17 * 17))

			warpX := 30 * math.Sin(fx*0.011+fy*0.007+phase)
			warpY := 25 * math.Cos(fx*0.008-fy*0.012+phase*0.7)
			warmDx, warmDy := (fx+warpX-642)/264, (fy+warpY-316)/196
			warmMass := math.Exp(-(warmDx*warmDx + warmDy*warmDy)) *
				(0.66 + 0.34*math.Sin(fx*0.013+fy*0.011+phase))
			coolDx, coolDy := (fx-warpX*0.8-248)/288, (fy-warpY*0.7-822)/214
			coolMass := math.Exp(-(coolDx*coolDx + coolDy*coolDy)) *
				(0.66 + 0.34*math.Cos(fx*0.013-fy*0.015-phase))

			texture := 0.62 + 0.25*math.Sin(fx*0.017+fy*0.012+phase) +
				0.14*math.Cos(fx*0.029-fy*0.019+phase*0.5)
			if texture < 0 {
				texture = 0
			}
			grain := 0.88 + 0.12*math.Sin(fx*0.053+fy*0.047+phase*1.7)
			streak := 0.5 + 0.5*math.Sin(fx*0.014-fy*0.021+phase)
			density := (band*texture*0.88 + lane*texture*0.42 + core*streak*0.22 +
				warmMass*0.27 + coolMass*0.25) * grain * edge
			if density < 0.012 {
				continue
			}
			if density > 1 {
				density = 1
			}

			heat := 0.32 + 0.56*(fx-60)/780 + 0.10*math.Sin(fy*0.010+phase) +
				0.20*(warmMass-coolMass)
			if heat < 0 {
				heat = 0
			} else if heat > 1 {
				heat = 1
			}
			tint := palette[int(heat*float64(len(palette)-1)+0.5)]
			alpha := int((density-0.012)*104) + (bayer[rowIndex&3][((x-28)/block)&3] - 7)
			if alpha < 1 {
				continue
			}
			if alpha > 104 {
				alpha = 104
			}
			skyFillTintBlock(img, x, y, block, tint, uint8(alpha))
		}
	}
	skyDrawStarDust(img, world, phase)
}

func skyDrawStarDust(img *image.NRGBA, world skyWorld, phase float64) {
	rng := skyRNG{State: world.Base ^ 0x57a4d057c1057e12}
	cool := skyMixAccent(color.NRGBA{68, 176, 202, 255}, world.Accent, 22)
	warm := skyMixAccent(color.NRGBA{244, 172, 122, 255}, world.Accent, 18)
	ivory := color.NRGBA{255, 244, 222, 255}
	colors := []color.NRGBA{cool, warm, ivory, cool, warm}
	centers := make([]image.Point, 0, 8)
	for i := 0; i < 8; i++ {
		cx := 106 + i*100 + rng.skyIntn(42) - 21
		cy := int(skyNebulaAxis(float64(cx), phase)) + rng.skyIntn(51) - 25
		centers = append(centers, image.Pt(cx, cy))
	}
	for index, center := range centers {
		spreadX := 25 + rng.skyIntn(19)
		spreadY := 15 + rng.skyIntn(13)
		points := 16 + rng.skyIntn(8)
		for j := 0; j < points; j++ {
			dx := rng.skyIntn(21) - 10 + rng.skyIntn(21) - 10
			dy := rng.skyIntn(21) - 10 + rng.skyIntn(21) - 10
			x := center.X + dx*spreadX/18
			y := center.Y + dy*spreadY/18
			size := 2 + rng.skyIntn(2)
			if j == 0 && index%2 == 0 {
				size = 4
			}
			if x < 38 || x+size > 862 || y < 98 || y+size > 1000 {
				continue
			}
			tint := colors[rng.skyIntn(len(colors))]
			alpha := uint8(95 + rng.skyIntn(150))
			skyRect(img, x, y, x+size, y+size, color.NRGBA{tint.R, tint.G, tint.B, alpha})
			if j == 0 && size == 4 {
				skyRect(img, x-2, y+1, x+6, y+3, color.NRGBA{tint.R, tint.G, tint.B, 90})
				skyRect(img, x+1, y-2, x+3, y+6, color.NRGBA{tint.R, tint.G, tint.B, 90})
			}
		}
	}
	for i := 0; i < 200; i++ {
		cx := 62 + rng.skyIntn(776)
		offset := rng.skyIntn(41) - 20 + rng.skyIntn(41) - 20
		cy := int(skyNebulaAxis(float64(cx), phase)) + offset*4
		size := 1 + rng.skyIntn(3)
		if cx < 38 || cx+size > 862 || cy < 98 || cy+size > 1000 {
			continue
		}
		tint := colors[rng.skyIntn(len(colors))]
		alpha := uint8(55 + rng.skyIntn(120))
		skyRect(img, cx, cy, cx+size, cy+size, color.NRGBA{tint.R, tint.G, tint.B, alpha})
	}
}

func skyDrawConstellation(img *image.NRGBA, world skyWorld, rng skyRNG) {
	baseNodes, edges, mainIndex := skyConstellationTemplate(world)
	nodes := append([]image.Point(nil), baseNodes...)
	flip := rng.skyIntn(2) == 0
	shiftX, shiftY := rng.skyIntn(45)-22, rng.skyIntn(54)-27
	for i := range nodes {
		if flip {
			nodes[i].X = skyWidth - nodes[i].X
		}
		nodes[i].X += shiftX + rng.skyIntn(21) - 10
		nodes[i].Y += shiftY + rng.skyIntn(21) - 10
	}
	for _, edge := range edges {
		a, b := nodes[edge[0]], nodes[edge[1]]
		skyLine(img, a.X, a.Y, b.X, b.Y, 5, color.NRGBA{world.Accent.R, world.Accent.G, world.Accent.B, 52})
	}
	for _, edge := range edges {
		a, b := nodes[edge[0]], nodes[edge[1]]
		skyLine(img, a.X, a.Y, b.X, b.Y, 1, color.NRGBA{224, 233, 232, 205})
	}

	for index, node := range nodes {
		radius := 20
		core := color.NRGBA{244, 241, 224, 255}
		if index == mainIndex {
			radius = 36
			core = color.NRGBA{255, 246, 222, 255}
			skyDisk(img, node.X, node.Y, 56,
				color.NRGBA{world.Accent.R, world.Accent.G, world.Accent.B, 28})
			skyDisk(img, node.X, node.Y, 36,
				color.NRGBA{world.Accent.R, world.Accent.G, world.Accent.B, 56})
			skyDisk(img, node.X, node.Y, 20, color.NRGBA{255, 227, 183, 130})
			ray := 54
			skyRect(img, node.X-ray, node.Y-1, node.X+ray+1, node.Y+2,
				color.NRGBA{255, 236, 197, 110})
			skyRect(img, node.X-1, node.Y-ray, node.X+2, node.Y+ray+1,
				color.NRGBA{255, 236, 197, 110})
			skyLine(img, node.X-24, node.Y-24, node.X+24, node.Y+24, 2,
				color.NRGBA{255, 236, 202, 70})
			skyLine(img, node.X-24, node.Y+24, node.X+24, node.Y-24, 2,
				color.NRGBA{255, 236, 202, 70})
		} else {
			skyDisk(img, node.X, node.Y, radius,
				color.NRGBA{world.Accent.R, world.Accent.G, world.Accent.B, 34})
			skyDisk(img, node.X, node.Y, radius/2,
				color.NRGBA{224, 233, 240, 72})
			ray := 13 + (index%3)*4
			skyRect(img, node.X-ray, node.Y, node.X+ray+1, node.Y+1,
				color.NRGBA{232, 237, 241, 80})
			skyRect(img, node.X, node.Y-ray, node.X+1, node.Y+ray+1,
				color.NRGBA{232, 237, 241, 80})
		}
		skyDisk(img, node.X, node.Y, 5, core)
		skyDisk(img, node.X-1, node.Y-1, 2, color.NRGBA{255, 255, 255, 255})
	}
}

func skyDrawComet(img *image.NRGBA, world skyWorld, rng skyRNG) {
	x := 640 + rng.skyIntn(150)
	y := 135 + rng.skyIntn(100)
	for segment := 0; segment < 8; segment++ {
		startX := x + segment*14
		startY := y - segment*7
		alpha := uint8(115 - segment*12)
		skyLine(img, startX, startY, startX+22, startY-11, 2,
			color.NRGBA{world.Accent.R, world.Accent.G, world.Accent.B, alpha})
	}
	skyDisk(img, x, y, 9, color.NRGBA{world.Accent.R, world.Accent.G, world.Accent.B, 65})
	skyDisk(img, x, y, 4, color.NRGBA{255, 249, 229, 255})
}

func skyStarMapFrame(img *image.NRGBA, world skyWorld) {
	frame := color.NRGBA{189, 218, 219, 74}
	text := color.NRGBA{231, 240, 235, 255}
	shadow := color.NRGBA{4, 9, 20, 210}
	skyRect(img, 24, 24, skyWidth-24, 26, frame)
	skyRect(img, 24, skyHeight-26, skyWidth-24, skyHeight-24, frame)
	skyRect(img, 24, 24, 26, skyHeight-24, frame)
	skyRect(img, skyWidth-26, 24, skyWidth-24, skyHeight-24, frame)
	skyLabel(img, 42, 42, "STAR MAP / WORLD "+world.Code, 3, text, shadow)
	skyLabel(img, 42, 69, "NEBULA FIELD / NIGHT / OMEN "+skyCrossingCodes[world.Crossing], 2, text, shadow)
	if world.Wonder != skyWonderNone {
		skyLabel(img, 620, 42, "RARE "+skyWonderCodes[world.Wonder], 2,
			color.NRGBA{world.Accent.R, world.Accent.G, world.Accent.B, 255}, shadow)
	}
	skyRect(img, 0, 1052, skyWidth, skyHeight, color.NRGBA{4, 10, 22, 186})
	skyRect(img, 36, 1068, skyWidth-36, 1070,
		color.NRGBA{world.Accent.R, world.Accent.G, world.Accent.B, 215})
	skyLabel(img, 42, 1086, "SKYLINE "+world.Code+" / CELESTIAL ATLAS", 3, text, shadow)
	hemisphere := "N"
	if world.DecSouth {
		hemisphere = "S"
	}
	skyLabel(img, 42, 1124,
		fmt.Sprintf("RA %02dH %02dM / DEC %s%02dD %02dM / SKY-%s",
			world.RAHour, world.RAMinute, hemisphere, world.DecDegree, world.DecMinute, world.Code),
		2, text, shadow)
	skyLabel(img, 42, 1154, "SKY WORLD / CONSTELLATION RECORD / "+skyCrossingCodes[world.Crossing], 2, text, shadow)
}
