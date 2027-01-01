package arcade

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	skyShareCodeLen = 8
	skyShareMask    = uint64(1<<38) - 1
)

const (
	skyStyleNone uint8 = iota
	skyStyleNightRain
	skyStyleGoldDusk
	skyStyleSnowNight
)

const (
	skyWonderNone uint8 = iota
	skyWonderAurora
	skyWonderMeteors
	skyWonderTwinMoon
)

const skyShareAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
const skyWeatherSnow = 4

var (
	skyTerrainNames       = []string{"新月湾", "双峰岭", "长岬岛", "圆丘礁"}
	skyLandmarkNames      = []string{"风车磨坊", "海雾观象台", "潮蚀遗迹", "跨海旧桥"}
	skyConstellationNames = []string{"风车座", "观象台座", "遗迹座", "渡桥座"}
	skyCrossingNames      = []string{"云海渡鲸", "潮线帆船", "晚霞热气球"}
	skyCrossingCodes      = []string{"WHALE", "BOAT", "BALLOON"}
	skySeasonNames        = []string{"松林", "春樱", "秋枫", "雪松"}
	skyWonderNames        = []string{"", "极光", "流星雨", "双月"}
	skyWonderCodes        = []string{"", "AURORA", "METEOR SHOWER", "TWIN MOON"}
	skyStyleNames         = []string{"", "夜雨", "金昏", "雪夜"}
)

type skyVariantSet struct {
	Terrain  uint8
	Landmark uint8
	Crossing uint8
	Season   uint8
	Wonder   uint8
}

type skyWorldPlan struct {
	base      uint64
	style     uint8
	recipe    uint8
	shareCode string
	hasPhrase bool
}

type skyPlanError uint8

const (
	skyPlanOK skyPlanError = iota
	skyPlanTooLong
	skyPlanBadCode
	skyPlanNoKey
	skyPlanBadRecipe
	skyPlanBadStyle
)

type skyRecipeSpec struct {
	name     string
	style    uint8
	terrain  uint8
	landmark uint8
	crossing uint8
	season   uint8
	wonder   uint8
	mood     int
	weather  int
	accent   uint32
	place    string
}

var skyRecipes = [...]skyRecipeSpec{
	{name: "夜雨风车", style: skyStyleNightRain, terrain: 0, landmark: 0, crossing: 1, season: 0, wonder: skyWonderNone, mood: 3, weather: 2, accent: 0x72c5dc, place: "雾灯玻璃港"},
	{name: "金昏鲸桥", style: skyStyleGoldDusk, terrain: 1, landmark: 3, crossing: 0, season: 2, wonder: skyWonderNone, mood: 2, weather: 0, accent: 0xf6bd68, place: "盐雾回声屿"},
	{name: "雪夜观象", style: skyStyleSnowNight, terrain: 3, landmark: 1, crossing: 2, season: 3, wonder: skyWonderAurora, mood: 3, weather: skyWeatherSnow, accent: 0xbfe1f5, place: "霜桥月白岬"},
	{name: "雾崖遗迹", style: skyStyleNone, terrain: 1, landmark: 2, crossing: 2, season: 3, wonder: skyWonderMeteors, mood: 3, weather: 1, accent: 0xb7c5dd, place: "星屑云栖岛"},
	{name: "晴湾风车", style: skyStyleNone, terrain: 2, landmark: 0, crossing: 1, season: 1, wonder: skyWonderNone, mood: 1, weather: 3, accent: 0x70d6c9, place: "晚风珊瑚港"},
	{name: "双月远鲸", style: skyStyleGoldDusk, terrain: 2, landmark: 3, crossing: 0, season: 2, wonder: skyWonderTwinMoon, mood: 2, weather: 0, accent: 0xeecc7b, place: "琥珀远帆港"},
}

func skyEncodePayload(payload uint64) string {
	var out [skyShareCodeLen]byte
	for i := len(out) - 1; i >= 0; i-- {
		out[i] = skyShareAlphabet[payload&31]
		payload >>= 5
	}
	return string(out[:])
}

func skyDecodeShareCode(raw string) (uint64, string, bool) {
	if len(raw) != skyShareCodeLen+1 || raw[0] != '@' {
		return 0, "", false
	}
	body := strings.ToUpper(raw[1:])
	var payload uint64
	for i := 0; i < len(body); i++ {
		index := strings.IndexByte(skyShareAlphabet, body[i])
		if index < 0 {
			return 0, "", false
		}
		payload = payload<<5 | uint64(index)
	}
	return payload, "@" + skyEncodePayload(payload), true
}

func skyWorldBaseFromPayload(payload uint64) uint64 {
	return seed("sky-world-code-v1", skyEncodePayload(payload))
}

func skyRandomPayload(key string, style uint8) uint64 {
	payload := seed("sky-world-random-v1", key) & skyShareMask
	return payload | (uint64(style)&3)<<38
}

func skyStyleToken(token string) uint8 {
	switch token {
	case "夜雨":
		return skyStyleNightRain
	case "金昏":
		return skyStyleGoldDusk
	case "雪夜":
		return skyStyleSnowNight
	default:
		return skyStyleNone
	}
}

func skyRecipeToken(token string) (uint8, bool) {
	if len(token) < 3 || !strings.HasPrefix(token, "配方") {
		return 0, false
	}
	number, err := strconv.Atoi(strings.TrimPrefix(token, "配方"))
	if err != nil || number < 1 || number > len(skyRecipes) {
		return 0, false
	}
	return uint8(number), true
}

func skyPlanInput(in Input) (skyWorldPlan, skyPlanError) {
	raw := strings.TrimSpace(in.Args)
	if len(raw) > skyMaxRunes*4+64 || utf8.RuneCountInString(raw) > skyMaxRunes {
		return skyWorldPlan{}, skyPlanTooLong
	}
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		base, _, ok := skyBaseSeed(in)
		if !ok {
			return skyWorldPlan{}, skyPlanTooLong
		}
		return skyWorldPlan{base: base}, skyPlanOK
	}
	if strings.HasPrefix(fields[0], "@") {
		if len(fields) != 1 {
			return skyWorldPlan{}, skyPlanBadCode
		}
		payload, canonical, ok := skyDecodeShareCode(fields[0])
		if !ok {
			return skyWorldPlan{}, skyPlanBadCode
		}
		return skyWorldPlan{
			base: skyWorldBaseFromPayload(payload), style: uint8(payload >> 38), shareCode: canonical,
		}, skyPlanOK
	}
	if len(fields) == 1 {
		if fields[0] == "随机" {
			return skyRandomPlan(in, skyStyleNone)
		}
		if recipe, ok := skyRecipeToken(fields[0]); ok {
			return skyRecipePlan(recipe), skyPlanOK
		}
		if strings.HasPrefix(fields[0], "配方") {
			return skyWorldPlan{}, skyPlanBadRecipe
		}
	}

	style := uint8(0)
	if len(fields) > 1 {
		if candidate := skyStyleToken(fields[0]); candidate != skyStyleNone {
			style = candidate
			fields = fields[1:]
		}
	}
	if len(fields) > 1 {
		if candidate := skyStyleToken(fields[len(fields)-1]); candidate != skyStyleNone {
			if style != skyStyleNone && style != candidate {
				return skyWorldPlan{}, skyPlanBadStyle
			}
			style = candidate
			fields = fields[:len(fields)-1]
		}
	}
	if len(fields) == 1 {
		if candidate := skyStyleToken(fields[0]); candidate != skyStyleNone {
			if style != skyStyleNone {
				return skyWorldPlan{}, skyPlanBadStyle
			}
			style = candidate
			fields = nil
		}
	}
	if len(fields) == 1 && fields[0] == "随机" {
		return skyRandomPlan(in, style)
	}
	if len(fields) == 1 {
		if strings.HasPrefix(fields[0], "@") {
			return skyWorldPlan{}, skyPlanBadCode
		}
		if _, ok := skyRecipeToken(fields[0]); ok || strings.HasPrefix(fields[0], "配方") {
			return skyWorldPlan{}, skyPlanBadRecipe
		}
	}
	if len(fields) == 0 {
		daily := in
		daily.Args = ""
		base, _, ok := skyBaseSeed(daily)
		if !ok {
			return skyWorldPlan{}, skyPlanTooLong
		}
		return skyWorldPlan{base: base, style: style}, skyPlanOK
	}
	phrase := strings.Join(fields, " ")
	return skyWorldPlan{
		base: seed("sky-world-phrase-v1", phrase), style: style, hasPhrase: true,
	}, skyPlanOK
}

func skyRandomPlan(in Input, style uint8) (skyWorldPlan, skyPlanError) {
	if strings.TrimSpace(in.Key) == "" {
		return skyWorldPlan{}, skyPlanNoKey
	}
	payload := skyRandomPayload(in.Key, style)
	return skyWorldPlan{
		base: skyWorldBaseFromPayload(payload), style: style, shareCode: "@" + skyEncodePayload(payload),
	}, skyPlanOK
}

func skyRecipePlan(recipe uint8) skyWorldPlan {
	return skyWorldPlan{
		base: seed("sky-world-recipe-v2", strconv.Itoa(int(recipe)), skyRecipes[recipe-1].name), recipe: recipe,
	}
}

func skyVariantPick(base uint64, salt string, count int) int {
	rng := skyRNG{State: seed("sky-variant-v1", salt, strconv.FormatUint(base, 16))}
	return rng.skyIntn(count)
}

func skyVariantsFor(base uint64) skyVariantSet {
	wonder := skyWonderNone
	roll := skyVariantPick(base, "wonder-roll", 1000)
	switch {
	case roll < 18:
		wonder = skyWonderAurora
	case roll < 30:
		wonder = skyWonderMeteors
	case roll < 36:
		wonder = skyWonderTwinMoon
	}
	return skyVariantSet{
		Terrain:  uint8(skyVariantPick(base, "terrain", len(skyTerrainNames))),
		Landmark: uint8(skyVariantPick(base, "landmark", len(skyLandmarkNames))),
		Crossing: uint8(skyVariantPick(base, "crossing", len(skyCrossingNames))),
		Season:   uint8(skyVariantPick(base, "season", len(skySeasonNames))),
		Wonder:   uint8(wonder),
	}
}

func skyApplyWorldPlan(world *skyWorld, plan skyWorldPlan) {
	world.ShareCode = plan.shareCode
	if plan.recipe != 0 {
		skyApplyRecipe(world, plan.recipe)
		return
	}
	if plan.style != skyStyleNone {
		skyApplyStyle(world, plan.style)
	}
}

func skyVariantLabels(world *skyWorld) {
	world.Landmark = skyLandmarkNames[world.LandmarkKind]
	world.Constellation = skyConstellationNames[world.LandmarkKind]
}

func skyApplyStyle(world *skyWorld, style uint8) {
	world.Style = style
	switch style {
	case skyStyleNightRain:
		world.Mood = 3
		world.Weather = 2
		world.Accent = colorFromHex(0x72c5dc)
	case skyStyleGoldDusk:
		world.Mood = 2
		world.Weather = 0
		world.Accent = colorFromHex(0xf6bd68)
	case skyStyleSnowNight:
		world.Mood = 3
		world.Weather = skyWeatherSnow
		world.Accent = colorFromHex(0xbfe1f5)
	}
}

func skyApplyRecipe(world *skyWorld, recipe uint8) {
	if recipe < 1 || int(recipe) > len(skyRecipes) {
		return
	}
	spec := skyRecipes[recipe-1]
	world.Recipe = recipe
	world.Style = spec.style
	world.Terrain = spec.terrain
	world.LandmarkKind = spec.landmark
	world.Crossing = spec.crossing
	world.Season = spec.season
	world.Wonder = spec.wonder
	world.Mood = spec.mood
	world.Weather = spec.weather
	world.Accent = colorFromHex(spec.accent)
	world.Place = spec.place
	skyVariantLabels(world)
}

func skyWeatherLabel(weather int) string {
	if weather == skyWeatherSnow {
		return "落雪"
	}
	if weather >= 0 && weather < len(skyWeatherNames) {
		return skyWeatherNames[weather]
	}
	return "晴朗"
}

func colorFromHex(value uint32) color.NRGBA {
	return color.NRGBA{
		R: uint8(value >> 16), G: uint8(value >> 8), B: uint8(value), A: 255,
	}
}

type skyIslandShape struct {
	Ridge  []image.Point
	Shore  []image.Point
	Bottom []image.Point
}

func skyIslandShapeFor(world skyWorld) skyIslandShape {
	switch world.Terrain {
	case 1:
		return skyIslandShape{
			Ridge: []image.Point{
				{48, 960}, {124, 914}, {200, 838}, {268, 878}, {328, 802},
				{394, 878}, {470, 826}, {552, 904}, {626, 940}, {684, 962},
			},
			Shore: []image.Point{
				{48, 960}, {124, 914}, {200, 838}, {268, 878}, {328, 802},
				{394, 878}, {470, 826}, {552, 904}, {626, 940}, {684, 962},
				{624, 990}, {520, 1006}, {398, 1012}, {270, 1004}, {150, 984},
			},
			Bottom: []image.Point{
				{48, 960}, {150, 984}, {270, 1004}, {398, 1012}, {520, 1006},
				{624, 990}, {684, 962},
			},
		}
	case 2:
		return skyIslandShape{
			Ridge: []image.Point{
				{36, 950}, {112, 914}, {206, 884}, {308, 868}, {410, 876},
				{522, 858}, {622, 884}, {712, 922}, {760, 954},
			},
			Shore: []image.Point{
				{36, 950}, {112, 914}, {206, 884}, {308, 868}, {410, 876},
				{522, 858}, {622, 884}, {712, 922}, {760, 954},
				{700, 982}, {590, 1004}, {460, 994}, {330, 1008}, {200, 992},
				{90, 974},
			},
			Bottom: []image.Point{
				{36, 950}, {90, 974}, {200, 992}, {330, 1008}, {460, 994},
				{590, 1004}, {700, 982}, {760, 954},
			},
		}
	case 3:
		return skyIslandShape{
			Ridge: []image.Point{
				{70, 950}, {150, 906}, {240, 860}, {350, 834}, {455, 848},
				{555, 886}, {646, 936}, {682, 954},
			},
			Shore: []image.Point{
				{70, 950}, {150, 906}, {240, 860}, {350, 834}, {455, 848},
				{555, 886}, {646, 936}, {682, 954}, {610, 988}, {480, 1006},
				{342, 1010}, {214, 1004}, {118, 978},
			},
			Bottom: []image.Point{
				{70, 950}, {118, 978}, {214, 1004}, {342, 1010}, {480, 1006},
				{610, 988}, {682, 954},
			},
		}
	default:
		return skyIslandShape{
			Ridge:  append([]image.Point(nil), skyIslandRidge...),
			Shore:  append([]image.Point(nil), skyIslandShore...),
			Bottom: append([]image.Point(nil), skyIslandBottom...),
		}
	}
}

func skyStyledIslandPalette(world skyWorld) skyIslandColors {
	pal := skyIslandPalette(world)
	switch world.Season {
	case 1:
		pal.Grass = color.NRGBA{105, 158, 112, 255}
		pal.GrassLight = color.NRGBA{190, 218, 145, 255}
	case 2:
		pal.Grass = color.NRGBA{127, 112, 75, 255}
		pal.GrassLight = color.NRGBA{209, 151, 86, 255}
	case 3:
		pal.Grass = color.NRGBA{117, 145, 157, 255}
		pal.GrassLight = color.NRGBA{218, 235, 239, 255}
	}
	switch world.Style {
	case skyStyleNightRain:
		pal.SkyTop = color.NRGBA{8, 18, 38, 255}
		pal.SkyLow = color.NRGBA{35, 63, 86, 255}
		pal.Celestial = color.NRGBA{192, 218, 230, 255}
		pal.Cloud = color.NRGBA{103, 133, 157, 205}
		pal.CloudShade = color.NRGBA{35, 53, 79, 220}
		pal.SeaTop = color.NRGBA{30, 74, 101, 255}
		pal.SeaBottom = color.NRGBA{5, 22, 45, 255}
		pal.Foam = color.NRGBA{179, 222, 233, 155}
		pal.Window = color.NRGBA{255, 205, 112, 255}
	case skyStyleGoldDusk:
		pal.SkyTop = color.NRGBA{64, 45, 80, 255}
		pal.SkyLow = color.NRGBA{248, 177, 96, 255}
		pal.Celestial = color.NRGBA{255, 225, 151, 255}
		pal.Cloud = color.NRGBA{255, 213, 173, 215}
		pal.CloudShade = color.NRGBA{128, 86, 117, 210}
		pal.SeaTop = color.NRGBA{151, 108, 103, 255}
		pal.SeaBottom = color.NRGBA{37, 37, 71, 255}
		pal.Shimmer = color.NRGBA{255, 207, 119, 112}
		pal.Window = color.NRGBA{255, 221, 132, 255}
	case skyStyleSnowNight:
		pal.SkyTop = color.NRGBA{10, 22, 47, 255}
		pal.SkyLow = color.NRGBA{77, 108, 139, 255}
		pal.Celestial = color.NRGBA{236, 244, 249, 255}
		pal.Cloud = color.NRGBA{191, 207, 222, 185}
		pal.CloudShade = color.NRGBA{76, 98, 128, 210}
		pal.Grass = color.NRGBA{133, 159, 171, 255}
		pal.GrassLight = color.NRGBA{233, 242, 245, 255}
		pal.SeaTop = color.NRGBA{54, 96, 128, 255}
		pal.SeaBottom = color.NRGBA{10, 29, 55, 255}
		pal.Tower = color.NRGBA{234, 238, 234, 255}
		pal.TowerShade = color.NRGBA{103, 118, 137, 255}
		pal.Roof = color.NRGBA{217, 230, 239, 255}
		pal.Window = color.NRGBA{255, 217, 145, 255}
	}
	return pal
}

func skySeasonTree(img *image.NRGBA, x, groundY, height int, season uint8, pal skyIslandColors) {
	if season == 0 {
		skyPine(img, x, groundY, height, pal)
		return
	}
	trunkWidth := height / 11
	if trunkWidth < 5 {
		trunkWidth = 5
	}
	skyRect(img, x-trunkWidth/2, groundY-height*42/100, x+trunkWidth/2+1, groundY, pal.Trunk)
	switch season {
	case 1:
		crown := color.NRGBA{244, 170, 190, 255}
		light := color.NRGBA{255, 222, 226, 255}
		shade := color.NRGBA{172, 103, 133, 255}
		skyDisk(img, x-12, groundY-height/2, height/5, shade)
		skyDisk(img, x+14, groundY-height*44/100, height/5, crown)
		skyDisk(img, x, groundY-height*64/100, height/5, light)
		skyRect(img, x-18, groundY-height/2-3, x+6, groundY-height/2, light)
	case 2:
		crown := color.NRGBA{214, 108, 57, 255}
		light := color.NRGBA{246, 177, 84, 255}
		shade := color.NRGBA{126, 72, 65, 255}
		skyDisk(img, x-14, groundY-height/2, height/5, shade)
		skyDisk(img, x+14, groundY-height*47/100, height/5, crown)
		skyDisk(img, x, groundY-height*64/100, height/6, light)
		skyRect(img, x-10, groundY-height/4, x+12, groundY-height/4+3, crown)
	case 3:
		snow := color.NRGBA{238, 245, 248, 235}
		skyPine(img, x, groundY, height, pal)
		for layer := 0; layer < 3; layer++ {
			y := groundY - height*22/100 - layer*height*25/100 - height*10/100
			half := height * (25 - layer*5) / 100
			skyLine(img, x-half, y, x, y-height*6/100, 5, snow)
			skyLine(img, x, y-height*6/100, x+half, y, 5, snow)
		}
	}
}

func skyDrawWindmill(img *image.NRGBA, x, groundY int, pal skyIslandColors) {
	topY := groundY - 112
	skyRect(img, x-34, groundY-3, x+35, groundY+4, pal.Shadow)
	skyPolygon(img, []image.Point{
		{x - 26, groundY}, {x - 18, topY}, {x + 18, topY}, {x + 26, groundY},
	}, pal.Tower)
	skyPolygon(img, []image.Point{
		{x + 5, groundY}, {x + 4, topY}, {x + 18, topY}, {x + 26, groundY},
	}, color.NRGBA{pal.TowerShade.R, pal.TowerShade.G, pal.TowerShade.B, 95})
	skyRect(img, x-23, topY-8, x+23, topY, pal.Roof)
	skyRect(img, x-9, groundY-35, x+9, groundY, pal.Trunk)
	skyRect(img, x-7, topY+26, x+7, topY+41, pal.Window)
	hubY := topY - 18
	skyDisk(img, x, hubY, 10, pal.Roof)
	skyDisk(img, x, hubY, 4, pal.Window)
	for _, tip := range [][2]int{{x, hubY - 66}, {x + 54, hubY}, {x, hubY + 54}, {x - 54, hubY}} {
		skyLine(img, x, hubY, tip[0], tip[1], 4, pal.TowerShade)
		dx, dy := tip[0]-x, tip[1]-hubY
		skyLine(img, x+dx*58/100-7, hubY+dy*58/100, x+dx*58/100+7, hubY+dy*58/100, 7, pal.Tower)
	}
}

func skyDrawObservatory(img *image.NRGBA, x, groundY int, pal skyIslandColors) {
	skyRect(img, x-44, groundY-3, x+45, groundY+4, pal.Shadow)
	skyRect(img, x-38, groundY-50, x+38, groundY, pal.Tower)
	skyRect(img, x+10, groundY-50, x+38, groundY,
		color.NRGBA{pal.TowerShade.R, pal.TowerShade.G, pal.TowerShade.B, 85})
	skyDisk(img, x, groundY-53, 36, pal.Tower)
	skyDisk(img, x+12, groundY-52, 30, color.NRGBA{pal.TowerShade.R, pal.TowerShade.G, pal.TowerShade.B, 45})
	skyRect(img, x-43, groundY-55, x+43, groundY-47, pal.Roof)
	skyRect(img, x-9, groundY-82, x+1, groundY-42, pal.TowerShade)
	skyLine(img, x-2, groundY-66, x+42, groundY-94, 5, pal.Roof)
	skyLine(img, x+38, groundY-92, x+44, groundY-95, 3, pal.Window)
	skyRect(img, x-24, groundY-33, x-10, groundY-17, pal.Window)
	skyRect(img, x+9, groundY-33, x+23, groundY-17, pal.Window)
	skyRect(img, x-4, groundY-20, x+4, groundY, pal.Trunk)
}

func skyDrawRuin(img *image.NRGBA, x, groundY int, pal skyIslandColors) {
	stone := skyMixAccent(pal.Tower, pal.TowerShade, 28)
	moss := color.NRGBA{pal.Grass.R, pal.Grass.G, pal.Grass.B, 210}
	skyRect(img, x-72, groundY-8, x+72, groundY+3, pal.Shadow)
	skyRect(img, x-62, groundY-16, x+58, groundY, pal.TowerShade)
	columns := [][3]int{{x - 52, 96, 13}, {x - 18, 72, 13}, {x + 27, 82, 13}}
	for _, col := range columns {
		cx, height, width := col[0], col[1], col[2]
		skyRect(img, cx-width/2, groundY-height, cx+width/2, groundY-14, stone)
		skyRect(img, cx-width/2-5, groundY-height-8, cx+width/2+5, groundY-height, pal.Tower)
		skyRect(img, cx-width/2+2, groundY-height+12, cx+width/2-2, groundY-height+16, pal.TowerShade)
		skyRect(img, cx-width/2, groundY-height-18, cx+width/2, groundY-height-10, pal.Tower)
	}
	skyRect(img, x+30, groundY-70, x+58, groundY-42, stone)
	skyRect(img, x+35, groundY-59, x+53, groundY-42, pal.LandDark)
	skyRect(img, x-56, groundY-18, x-36, groundY-15, moss)
	skyRect(img, x+42, groundY-73, x+60, groundY-68, moss)
	skyRect(img, x-62, groundY-108, x+56, groundY-100, pal.TowerShade)
	skyRect(img, x-46, groundY-100, x-16, groundY-92, pal.Tower)
}

func skyDrawBridge(img *image.NRGBA, x int, shape skyIslandShape, pal skyIslandColors) {
	leftX, rightX := x-92, x+92
	leftGround := skyContourY(shape.Ridge, leftX) + 3
	rightGround := skyContourY(shape.Ridge, rightX) + 3
	deckY := leftGround
	if rightGround < deckY {
		deckY = rightGround
	}
	deckY -= 22
	stone := skyMixAccent(pal.Tower, pal.TowerShade, 24)
	skyRect(img, leftX-10, deckY-66, leftX+10, leftGround, pal.TowerShade)
	skyRect(img, rightX-10, deckY-66, rightX+10, rightGround, pal.TowerShade)
	skyRect(img, leftX-14, deckY-72, leftX+14, deckY-64, pal.Roof)
	skyRect(img, rightX-14, deckY-72, rightX+14, deckY-64, pal.Roof)
	skyRect(img, leftX-8, deckY, rightX+8, deckY+10, stone)
	skyRect(img, leftX-12, deckY-4, rightX+12, deckY+2, pal.Tower)
	cable := color.NRGBA{pal.TowerShade.R, pal.TowerShade.G, pal.TowerShade.B, 220}
	skyLine(img, leftX, deckY-66, x, deckY+16, 3, cable)
	skyLine(img, rightX, deckY-66, x, deckY+16, 3, cable)
	skyLine(img, leftX, deckY-66, x-30, deckY+5, 3, cable)
	skyLine(img, rightX, deckY-66, x+30, deckY+5, 3, cable)
	for hanger := -64; hanger <= 64; hanger += 32 {
		skyRect(img, x+hanger-1, deckY+4, x+hanger+1, deckY+26, cable)
	}
	skyRect(img, x-14, leftGround-24, x+14, leftGround+2, pal.LandDark)
	skyRect(img, x+45, rightGround-22, x+68, rightGround+2, pal.LandDark)
}

func skyDrawLandmark(img *image.NRGBA, world skyWorld, shape skyIslandShape, x int, pal skyIslandColors) {
	groundY := skyContourY(shape.Ridge, x) + 4
	switch world.LandmarkKind {
	case 0:
		skyDrawWindmill(img, x, groundY, pal)
	case 1:
		skyDrawObservatory(img, x, groundY, pal)
	case 2:
		skyDrawRuin(img, x, groundY, pal)
	default:
		skyDrawBridge(img, x, shape, pal)
	}
}

func skyDrawIslandWonder(img *image.NRGBA, world skyWorld, sunX, sunY int) {
	if world.Wonder == skyWonderNone {
		return
	}
	rng := skyRNG{State: seed("sky-island-wonder-v1", strconv.FormatUint(world.Base, 16))}
	accent := world.Accent
	switch world.Wonder {
	case skyWonderAurora:
		skyDrawAuroraCurtains(img, world.Base, 186, 210, 118, 450, sunX, sunY, sunRadiusForWorld(world)+14)
	case skyWonderMeteors:
		for i := 0; i < 24; i++ {
			x := 90 + rng.skyIntn(730)
			y := 110 + rng.skyIntn(380)
			length := 34 + rng.skyIntn(58)
			tint := color.NRGBA{accent.R, accent.G, accent.B, uint8(120 + rng.skyIntn(80))}
			skyLine(img, x, y, x-length/2, y+length, 2, tint)
			skyLine(img, x-4, y+3, x-4-length/2, y+3+length, 1, color.NRGBA{255, 249, 230, 165})
		}
	case skyWonderTwinMoon:
		x := 168
		if sunX > 430 {
			x = 728
		}
		x += rng.skyIntn(28) - 14
		y := 158 + rng.skyIntn(42)
		skyDisk(img, x, y, 46, color.NRGBA{accent.R, accent.G, accent.B, 28})
		skyDisk(img, x, y, 34, color.NRGBA{205, 225, 240, 245})
		skyDisk(img, x+8, y-7, 25, color.NRGBA{238, 243, 245, 255})
		skyRect(img, x-15, y-8, x-5, y+1, color.NRGBA{144, 171, 197, 190})
		skyRect(img, x+4, y+11, x+14, y+18, color.NRGBA{144, 171, 197, 180})
		skyRect(img, sunX-8, sunY+10, sunX+12, sunY+20, color.NRGBA{255, 244, 218, 45})
	}
}

func skyDrawAuroraCurtains(img *image.NRGBA, base uint64, yBase, ySpread, topY, bottomY, avoidX, avoidY, avoidR int) {
	phase := float64(base%10007) / 10007 * 2 * math.Pi
	type ribbon struct {
		top, bottom color.NRGBA
		amp1, amp2  float64
		alpha       float64
	}
	bands := []ribbon{
		{top: color.NRGBA{154, 126, 232, 255}, bottom: color.NRGBA{86, 226, 172, 255}, amp1: 52, amp2: 21, alpha: 98},
		{top: color.NRGBA{94, 156, 236, 255}, bottom: color.NRGBA{96, 224, 215, 255}, amp1: 46, amp2: 18, alpha: 84},
		{top: color.NRGBA{126, 108, 218, 255}, bottom: color.NRGBA{156, 224, 167, 255}, amp1: 42, amp2: 16, alpha: 72},
	}
	for index, band := range bands {
		for x := 42; x+3 <= 858; x += 3 {
			fx := float64(x)
			edge := (fx - 42) / 70
			if edge > 1 {
				edge = 1
			}
			rightEdge := (858 - fx) / 70
			if rightEdge < edge {
				edge = rightEdge
			}
			if edge <= 0 {
				continue
			}
			center := float64(yBase+index*ySpread/3) +
				band.amp1*math.Sin(fx*0.0049+phase+float64(index)*0.95) +
				band.amp2*math.Sin(fx*0.0115-phase*0.55+float64(index)*1.17) +
				14*math.Cos(fx*0.0025-phase*0.3+float64(index)*0.6)
			half := 25 + 5*math.Sin(fx*0.014+phase+float64(index)*0.8)
			for dy := -half; dy <= half; dy += 2 {
				ratio := dy / half
				fade := 1 - ratio*ratio
				if fade <= 0.04 {
					continue
				}
				flow := 0.84 + 0.16*math.Sin(fx*0.022+dy*0.075+phase*0.7)
				alpha := band.alpha * fade * edge * flow
				if alpha < 2 {
					continue
				}
				y := int(math.Round(center + dy))
				if y < topY || y+2 > bottomY {
					continue
				}
				if avoidR > 0 {
					dx := float64(x+1) - float64(avoidX)
					dyMoon := float64(y+1) - float64(avoidY)
					if dx*dx+dyMoon*dyMoon <= float64(avoidR*avoidR) {
						continue
					}
				}
				mix := int(ratio*8 + 8)
				tint := skyMix(band.top, band.bottom, mix, 16)
				skyRect(img, x, y, x+3, y+2, color.NRGBA{tint.R, tint.G, tint.B, uint8(alpha)})
			}
		}
	}
}

func sunRadiusForWorld(world skyWorld) int {
	switch world.Mood {
	case 2:
		return 84
	case 3:
		return 52
	default:
		return 64
	}
}

func skyDrawIslandCrossing(img *image.NRGBA, world skyWorld, pal skyIslandColors, horizon, sunX, sunY int) {
	rng := skyRNG{State: seed("sky-island-crossing-v1", strconv.FormatUint(world.Base, 16))}
	switch world.Crossing {
	case 0:
		x := 560 + rng.skyIntn(100)
		if sunX > 450 {
			x = 230 + rng.skyIntn(110)
		}
		y := 278 + rng.skyIntn(66)
		body := color.NRGBA{62, 106, 143, 228}
		shade := color.NRGBA{32, 67, 106, 190}
		belly := color.NRGBA{153, 199, 209, 210}
		skyPolygon(img, []image.Point{
			{x - 46, y - 6}, {x - 88, y - 31}, {x - 72, y - 1}, {x - 88, y + 27}, {x - 44, y + 9},
		}, shade)
		skyEllipse(img, x, y, 59, 25, body)
		skyEllipse(img, x+20, y+12, 34, 10, belly)
		skyPolygon(img, []image.Point{{x - 4, y - 18}, {x - 25, y - 44}, {x + 22, y - 21}}, shade)
		skyDisk(img, x+37, y-6, 4, color.NRGBA{14, 31, 56, 240})
		skyDisk(img, x+38, y-7, 2, color.NRGBA{248, 247, 232, 240})
		spout := color.NRGBA{170, 220, 234, 205}
		skyLine(img, x+8, y-23, x+1, y-47, 3, spout)
		skyLine(img, x+17, y-24, x+21, y-46, 3, spout)
	case 1:
		x := 798
		y := horizon + 88 + rng.skyIntn(12)
		skyReflect(img, x, y+14, 44, 68, pal.Tower, &rng)
		skyPolygon(img, []image.Point{
			{x - 29, y}, {x + 29, y}, {x + 20, y + 18}, {x - 20, y + 18},
		}, pal.Trunk)
		skyRect(img, x-2, y-78, x+2, y, pal.TowerShade)
		skyPolygon(img, []image.Point{{x - 2, y - 75}, {x - 2, y - 12}, {x - 42, y - 12}}, pal.Tower)
		skyPolygon(img, []image.Point{{x + 3, y - 66}, {x + 3, y - 15}, {x + 35, y - 15}},
			color.NRGBA{pal.Window.R, pal.Window.G, pal.Window.B, 220})
		skyLine(img, x-29, y, x+28, y, 3, pal.Roof)
	case 2:
		x := 686 + rng.skyIntn(76)
		if sunX > 450 {
			x = 132 + rng.skyIntn(76)
		}
		y := 232 + rng.skyIntn(48)
		body := skyMixAccent(world.Accent, pal.Tower, 70)
		dark := skyMixAccent(world.Accent, pal.TowerShade, 64)
		skyEllipse(img, x, y, 34, 43, dark)
		skyEllipse(img, x-2, y-4, 29, 37, body)
		skyEllipse(img, x-13, y-5, 9, 34, dark)
		skyEllipse(img, x+12, y-5, 9, 34, dark)
		skyRect(img, x-4, y-43, x+4, y-53, pal.Roof)
		skyLine(img, x-18, y+36, x-10, y+64, 2, pal.TowerShade)
		skyLine(img, x+18, y+36, x+10, y+64, 2, pal.TowerShade)
		skyRect(img, x-11, y+63, x+11, y+80, pal.Trunk)
		skyRect(img, x-13, y+62, x+13, y+66, pal.Roof)
		skyDisk(img, x, y+57, 5, pal.Window)
	}
}

func skyConstellationTemplate(world skyWorld) ([]image.Point, [][2]int, int) {
	switch world.LandmarkKind {
	case 0:
		return []image.Point{
			{450, 500}, {450, 300}, {650, 500}, {450, 700}, {250, 500},
			{590, 360}, {590, 640}, {310, 640}, {310, 360},
		}, [][2]int{
			{0, 1}, {0, 2}, {0, 3}, {0, 4}, {1, 8}, {8, 4}, {4, 7},
			{7, 3}, {3, 6}, {6, 2}, {2, 5}, {5, 1},
		}, 0
	case 1:
		return []image.Point{
			{450, 340}, {300, 470}, {250, 650}, {650, 650}, {600, 470},
			{270, 730}, {630, 730}, {520, 430}, {760, 240},
		}, [][2]int{
			{0, 1}, {1, 2}, {0, 4}, {4, 3}, {2, 3}, {2, 5}, {5, 6},
			{6, 3}, {7, 8},
		}, 0
	case 2:
		return []image.Point{
			{230, 720}, {380, 720}, {550, 720}, {680, 720}, {260, 480},
			{405, 435}, {570, 490}, {270, 425},
		}, [][2]int{
			{0, 4}, {1, 5}, {2, 6}, {3, 2}, {4, 5}, {5, 6}, {7, 4}, {7, 5},
		}, 5
	default:
		return []image.Point{
			{110, 690}, {230, 690}, {450, 690}, {670, 690}, {790, 690},
			{230, 330}, {670, 330}, {450, 470}, {450, 330},
		}, [][2]int{
			{0, 1}, {1, 2}, {2, 3}, {3, 4}, {1, 5}, {3, 6}, {5, 8},
			{8, 7}, {7, 6}, {7, 2},
		}, 7
	}
}

func skyDrawStarRare(img *image.NRGBA, world skyWorld) {
	if world.Wonder == skyWonderNone {
		return
	}
	rng := skyRNG{State: seed("sky-star-wonder-v1", strconv.FormatUint(world.Base, 16))}
	accent := world.Accent
	switch world.Wonder {
	case skyWonderAurora:
		skyDrawAuroraCurtains(img, world.Base, 158, 150, 108, 360, 0, 0, 0)
	case skyWonderMeteors:
		for i := 0; i < 30; i++ {
			x := 80 + rng.skyIntn(730)
			y := 105 + rng.skyIntn(490)
			length := 36 + rng.skyIntn(68)
			tint := color.NRGBA{accent.R, accent.G, accent.B, uint8(120 + rng.skyIntn(80))}
			skyLine(img, x, y, x-length/2, y+length, 2, tint)
			skyLine(img, x-3, y+2, x-3-length/2, y+2+length, 1, color.NRGBA{255, 247, 229, 185})
		}
	case skyWonderTwinMoon:
		leftX, rightX := 210, 700
		leftY := 194 + rng.skyIntn(22)
		rightY := 154 + rng.skyIntn(24)
		skyDisk(img, leftX, leftY, 44, color.NRGBA{accent.R, accent.G, accent.B, 30})
		skyDisk(img, leftX, leftY, 24, color.NRGBA{218, 231, 239, 238})
		skyDisk(img, leftX+5, leftY-4, 15, color.NRGBA{245, 246, 235, 255})
		skyDisk(img, rightX, rightY, 34, color.NRGBA{accent.R, accent.G, accent.B, 36})
		skyDisk(img, rightX, rightY, 16, color.NRGBA{255, 225, 170, 238})
		skyRect(img, leftX-8, leftY-3, leftX-1, leftY+4, color.NRGBA{130, 158, 183, 180})
	}
}

func skyDrawCrossingAsterism(img *image.NRGBA, world skyWorld) {
	accent := color.NRGBA{world.Accent.R, world.Accent.G, world.Accent.B, 165}
	line := color.NRGBA{224, 235, 237, 110}
	star := color.NRGBA{247, 244, 225, 225}
	var nodes []image.Point
	var edges [][2]int
	switch world.Crossing {
	case 0:
		nodes = []image.Point{{136, 886}, {174, 862}, {221, 868}, {258, 894}, {246, 918}, {184, 914}, {124, 924}}
		edges = [][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 4}, {4, 5}, {5, 0}, {0, 6}}
	case 1:
		nodes = []image.Point{{136, 922}, {262, 922}, {202, 862}, {202, 928}, {282, 892}}
		edges = [][2]int{{0, 1}, {0, 2}, {2, 1}, {2, 3}, {2, 4}, {4, 1}}
	default:
		nodes = []image.Point{{194, 852}, {230, 872}, {232, 908}, {194, 928}, {156, 908}, {158, 872}, {194, 944}}
		edges = [][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 4}, {4, 5}, {5, 0}, {3, 6}}
	}
	for _, edge := range edges {
		a, b := nodes[edge[0]], nodes[edge[1]]
		skyLine(img, a.X, a.Y, b.X, b.Y, 3, color.NRGBA{accent.R, accent.G, accent.B, 42})
		skyLine(img, a.X, a.Y, b.X, b.Y, 1, line)
	}
	for i, node := range nodes {
		skyDisk(img, node.X, node.Y, 5, accent)
		skyDisk(img, node.X, node.Y, 2, star)
		if i == 2 {
			skyRect(img, node.X-8, node.Y, node.X+9, node.Y+1, line)
			skyRect(img, node.X, node.Y-8, node.X+1, node.Y+9, line)
		}
	}
}
