package arcade

import (
	"bytes"
	"image"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func skyVariantCodeFromText(text string) string {
	index := strings.IndexByte(text, '@')
	if index < 0 {
		return ""
	}
	end := index + 1
	for end < len(text) && end-index <= skyShareCodeLen {
		if strings.IndexByte(skyShareAlphabet, text[end]) < 0 {
			break
		}
		end++
	}
	return text[index:end]
}

func TestSkyRandomShareCodeReplaysAcrossGroups(t *testing.T) {
	now := skyTestDay(12)
	randomInput := skyTestInput(skyCommandMap, "随机", "group-a", "user-a", now)
	randomInput.Key = "stable-inbound-message-key-a"
	chart := sky(randomInput)
	if len(chart.PNG) == 0 || len(chart.PNG) > arcadeMaxPNGSize {
		t.Fatalf("random chart PNG size = %d", len(chart.PNG))
	}
	skyTestDecode(t, chart.PNG)
	plan, err := skyPlanInput(randomInput)
	if err != skyPlanOK || len(plan.shareCode) != skyShareCodeLen+1 || plan.shareCode[0] != '@' {
		t.Fatalf("random plan = %+v err=%v", plan, err)
	}
	if extracted := skyVariantCodeFromText(chart.Text); extracted != plan.shareCode {
		t.Fatalf("text code = %q, want %q: %s", extracted, plan.shareCode, chart.Text)
	}
	if !strings.Contains(chart.Text, "世界码 "+plan.shareCode) ||
		!strings.Contains(chart.Text, "跨群可复现") ||
		strings.Contains(chart.Text, randomInput.Key) {
		t.Fatalf("random chart text unexpected: %s", chart.Text)
	}

	sameReplayInput := skyTestInput(skyCommandMap, plan.shareCode, "group-b", "user-b", now.Add(48*time.Hour))
	sameReplayInput.Key = "a-completely-different-inbound-key"
	replay := sky(sameReplayInput)
	if !bytes.Equal(chart.PNG, replay.PNG) || chart.Text != replay.Text {
		t.Fatal("shared @ code did not reproduce exact star map across groups and keys")
	}
	replayPlan, replayErr := skyPlanInput(sameReplayInput)
	if replayErr != skyPlanOK || replayPlan.base != plan.base || replayPlan.style != plan.style ||
		replayPlan.shareCode != plan.shareCode {
		t.Fatalf("replay plan mismatch: %+v vs %+v", replayPlan, plan)
	}

	islandRandom := randomInput
	islandRandom.Command = skyCommandIsland
	island := sky(islandRandom)
	islandReplayInput := sameReplayInput
	islandReplayInput.Command = skyCommandIsland
	islandReplay := sky(islandReplayInput)
	if !bytes.Equal(island.PNG, islandReplay.PNG) || island.Text != islandReplay.Text {
		t.Fatal("shared @ code did not reproduce exact island across groups")
	}
	if extracted := skyVariantCodeFromText(island.Text); extracted != plan.shareCode {
		t.Fatalf("island text code = %q, want %q", extracted, plan.shareCode)
	}

	sameKeyOtherGroup := randomInput
	sameKeyOtherGroup.Chat = "group-other"
	sameKeyOtherGroup.User = "user-other"
	sameKeyOtherGroup.Now = now.Add(96 * time.Hour)
	otherKeyResult := sky(sameKeyOtherGroup)
	if !bytes.Equal(chart.PNG, otherKeyResult.PNG) || chart.Text != otherKeyResult.Text {
		t.Fatal("same inbound Key must ignore group, user, and date")
	}

	otherKey := randomInput
	otherKey.Key = "stable-inbound-message-key-b"
	otherChart := sky(otherKey)
	otherPlan, _ := skyPlanInput(otherKey)
	if otherPlan.shareCode == plan.shareCode || otherPlan.base == plan.base ||
		bytes.Equal(chart.PNG, otherChart.PNG) {
		t.Fatal("different inbound Keys must produce different shared worlds")
	}

	sample := sky(skyTestInput(skyCommandMap, "@ABCDEFGH", "group-c", "user-c", now))
	sampleAgain := sky(skyTestInput(skyCommandMap, "@ABCDEFGH", "group-d", "user-d", now.Add(time.Hour)))
	if len(sample.PNG) == 0 || !bytes.Equal(sample.PNG, sampleAgain.PNG) {
		t.Fatal("8-character share code should decode reproducibly")
	}
	skyTestDecode(t, sample.PNG)

	missingKey := randomInput
	missingKey.Key = ""
	missingKeyResult := sky(missingKey)
	if len(missingKeyResult.PNG) != 0 || !strings.Contains(missingKeyResult.Text, "无法抽取随机世界") {
		t.Fatalf("missing Key result unexpected: %s", missingKeyResult.Text)
	}
}

func TestSkyBadShareCodeNeverEchoesInput(t *testing.T) {
	now := skyTestDay(12)
	inputs := []string{"@ABCDE", "@ABC", "@IIII", "@ABCDEFGHI", "@ABCDEFGH 夜雨", "@秘密ABC"}
	want := "世界码无效，应为 @ 加 8 位字母数字。\n下一步：发送 #星图 随机 获取新世界码，或重试对方给出的完整世界码。"
	for _, args := range inputs {
		in := skyTestInput(skyCommandMap, args, "group", "user", now)
		in.Key = "private-inbound-key-must-not-leak"
		result := sky(in)
		if len(result.PNG) != 0 || result.Text != want || strings.Contains(result.Text, in.Key) {
			t.Fatalf("bad code result unexpected: args=%q text=%q", args, result.Text)
		}
	}
}

func TestSkyStyleTokensAndShortGuide(t *testing.T) {
	now := skyTestDay(12)
	plain := sky(skyTestInput(skyCommandIsland, skyTestPhrase, "a", "u", now))
	seen := make(map[string]bool)
	seen[string(plain.PNG)] = true
	for _, tc := range []struct {
		token   string
		mood    int
		weather int
	}{
		{"夜雨", 3, 2},
		{"金昏", 2, 0},
		{"雪夜", 3, skyWeatherSnow},
	} {
		prefix := sky(skyTestInput(skyCommandIsland, tc.token+" "+skyTestPhrase, "a", "u", now))
		suffix := sky(skyTestInput(skyCommandIsland, skyTestPhrase+" "+tc.token, "b", "v", now.Add(time.Hour)))
		if !bytes.Equal(prefix.PNG, suffix.PNG) || prefix.Text != suffix.Text {
			t.Fatalf("style %s prefix/suffix normalization differs", tc.token)
		}
		if seen[string(prefix.PNG)] {
			t.Fatalf("style %s did not change rendering", tc.token)
		}
		seen[string(prefix.PNG)] = true
		if !strings.Contains(prefix.Text, "风格："+tc.token) || len(prefix.Text) > 700 {
			t.Fatalf("style text unexpected (%d bytes): %s", len(prefix.Text), prefix.Text)
		}
		plan, planErr := skyPlanInput(skyTestInput(skyCommandIsland, tc.token+" "+skyTestPhrase, "a", "u", now))
		if planErr != skyPlanOK {
			t.Fatalf("style plan error: %v", planErr)
		}
		world := skyBuildWorld(plan.base)
		skyApplyWorldPlan(&world, plan)
		if world.Mood != tc.mood || world.Weather != tc.weather {
			t.Fatalf("style %s mood/weather = %d/%d", tc.token, world.Mood, world.Weather)
		}
		skyTestDecode(t, prefix.PNG)
	}
	guide := sky(skyTestInput(skyCommandIsland, "", "a", "u", now))
	if len(guide.PNG) == 0 || len(guide.Text) > 700 ||
		!strings.Contains(guide.Text, "随机") || !strings.Contains(guide.Text, "夜雨/金昏/雪夜") {
		t.Fatalf("short guide missing or oversized: %s", guide.Text)
	}
	chartGuide := sky(skyTestInput(skyCommandMap, "", "a", "u", now))
	if len(chartGuide.PNG) == 0 || len(chartGuide.Text) > 700 ||
		!strings.Contains(chartGuide.Text, "随机") || !strings.Contains(chartGuide.Text, "配方1~6") {
		t.Fatalf("short chart guide missing or oversized: %s", chartGuide.Text)
	}
	conflict := sky(skyTestInput(skyCommandIsland, "夜雨 金昏", "a", "u", now))
	if len(conflict.PNG) != 0 || !strings.Contains(conflict.Text, "一种固定风格") {
		t.Fatalf("conflicting styles accepted: %s", conflict.Text)
	}
}

func TestSkyNumberedRecipesRenderReproducibly(t *testing.T) {
	now := skyTestDay(12)
	seen := make(map[string]bool, len(skyRecipes))
	for recipe := 1; recipe <= len(skyRecipes); recipe++ {
		args := "配方" + strconv.Itoa(recipe)
		first := sky(skyTestInput(skyCommandIsland, args, "group-a", "user-a", now))
		again := sky(skyTestInput(skyCommandIsland, args, "group-b", "user-b", now.Add(24*time.Hour)))
		chart := sky(skyTestInput(skyCommandMap, args, "group-c", "user-c", now))
		if len(first.PNG) == 0 || len(first.PNG) > arcadeMaxPNGSize ||
			len(chart.PNG) == 0 || len(chart.PNG) > arcadeMaxPNGSize {
			t.Fatalf("recipe %d PNG size invalid: %d/%d", recipe, len(first.PNG), len(chart.PNG))
		}
		skyTestDecode(t, first.PNG)
		skyTestDecode(t, chart.PNG)
		if !bytes.Equal(first.PNG, again.PNG) || first.Text != again.Text {
			t.Fatalf("recipe %d is not reproducible", recipe)
		}
		if seen[string(first.PNG)] {
			t.Fatalf("recipe %d duplicates another recipe image", recipe)
		}
		seen[string(first.PNG)] = true
		if !strings.Contains(first.Text, "配方"+strconv.Itoa(recipe)+"：") ||
			!strings.Contains(first.Text, skyRecipes[recipe-1].name) {
			t.Fatalf("recipe %d text missing label: %s", recipe, first.Text)
		}
		world := skyBuildWorld(seed("sky-world-recipe-v1", strconv.Itoa(recipe)))
		skyApplyRecipe(&world, uint8(recipe))
		if world.Recipe != uint8(recipe) || world.Landmark != skyLandmarkNames[world.LandmarkKind] {
			t.Fatalf("recipe %d world labels mismatch: %+v", recipe, world)
		}
	}
	bad := sky(skyTestInput(skyCommandIsland, "配方7", "group", "user", now))
	if len(bad.PNG) != 0 || !strings.Contains(bad.Text, "配方1~6") || strings.Contains(bad.Text, "配方7") {
		t.Fatalf("bad recipe response unexpected: %s", bad.Text)
	}
}

func TestSkyVariantsAreIndependentWithSmallRareChance(t *testing.T) {
	const total = 4096
	terrainCounts := make([]int, len(skyTerrainNames))
	landmarkCounts := make([]int, len(skyLandmarkNames))
	crossingCounts := make([]int, len(skyCrossingNames))
	seasonCounts := make([]int, len(skySeasonNames))
	wonderCounts := make([]int, 4)
	pairs := make(map[[2]int]int)
	rare := 0
	for i := 0; i < total; i++ {
		base := seed("sky-variant-distribution-test", strconv.Itoa(i))
		variants := skyVariantsFor(base)
		terrainCounts[variants.Terrain]++
		landmarkCounts[variants.Landmark]++
		crossingCounts[variants.Crossing]++
		seasonCounts[variants.Season]++
		wonderCounts[variants.Wonder]++
		pairs[[2]int{int(variants.Terrain), 4 + int(variants.Landmark)}]++
		pairs[[2]int{int(variants.Crossing), 8 + int(variants.Season)}]++
		if variants.Wonder != skyWonderNone {
			rare++
		}
	}
	for i, count := range terrainCounts {
		if count < total/8 {
			t.Fatalf("terrain %d too rare: %d/%d", i, count, total)
		}
	}
	for i, count := range landmarkCounts {
		if count < total/8 {
			t.Fatalf("landmark %d too rare: %d/%d", i, count, total)
		}
	}
	for i, count := range crossingCounts {
		if count < total/6 {
			t.Fatalf("crossing %d too rare: %d/%d", i, count, total)
		}
	}
	for i, count := range seasonCounts {
		if count < total/8 {
			t.Fatalf("season %d too rare: %d/%d", i, count, total)
		}
	}
	for terrain := 0; terrain < len(skyTerrainNames); terrain++ {
		for landmark := 0; landmark < len(skyLandmarkNames); landmark++ {
			if pairs[[2]int{terrain, 4 + landmark}] == 0 {
				t.Fatalf("terrain %d never combines with landmark %d", terrain, landmark)
			}
		}
	}
	for crossing := 0; crossing < len(skyCrossingNames); crossing++ {
		for season := 0; season < len(skySeasonNames); season++ {
			if pairs[[2]int{crossing, 8 + season}] == 0 {
				t.Fatalf("crossing %d never combines with season %d", crossing, season)
			}
		}
	}
	if rare < total/100 || rare > total*7/100 {
		t.Fatalf("rare rate = %d/%d, want small but visible", rare, total)
	}
	for _, kind := range []uint8{skyWonderAurora, skyWonderMeteors, skyWonderTwinMoon} {
		if wonderCounts[kind] == 0 {
			t.Fatalf("rare wonder %d never rolled", kind)
		}
	}
}

func TestSkySharePayloadIsNotDisplayHash(t *testing.T) {
	seen := make(map[uint16]uint64)
	collided := false
	for payload := uint64(0); payload < 80000 && !collided; payload++ {
		base := skyWorldBaseFromPayload(payload)
		display := uint16((base >> 48) & 0xffff)
		if previous, ok := seen[display]; ok && previous != payload {
			left := skyWorldBaseFromPayload(previous)
			right := skyWorldBaseFromPayload(payload)
			if left == right || skyEncodePayload(previous) == skyEncodePayload(payload) {
				t.Fatal("display hash collision collapsed distinct payloads")
			}
			collided = true
			break
		}
		seen[display] = payload
	}
	if !collided {
		t.Fatal("did not observe an expected 16-bit display hash collision")
	}
	world := skyBuildWorld(skyWorldBaseFromPayload(42))
	payload, canonical, ok := skyDecodeShareCode("@" + skyEncodePayload(42))
	if !ok || payload != 42 || canonical[1:] != skyEncodePayload(42) ||
		len(canonical[1:]) != skyShareCodeLen || canonical[1:] == world.Code {
		t.Fatalf("share code does not retain full payload: %q vs %d", canonical, payload)
	}
}

func TestSkyLegacyPhraseAndDailySeedsStayStable(t *testing.T) {
	now := skyTestDay(12)
	phraseIn := skyTestInput(skyCommandIsland, "  潮汐灯塔的晚风  ", "chat-a", "user-a", now)
	phraseBase, phrase, ok := skyBaseSeed(phraseIn)
	if !ok || phrase != skyTestPhrase || phraseBase != seed("sky-world-phrase-v1", skyTestPhrase) {
		t.Fatalf("legacy phrase seed changed: base=%d phrase=%q ok=%v", phraseBase, phrase, ok)
	}
	plan, planErr := skyPlanInput(phraseIn)
	if planErr != skyPlanOK || plan.base != phraseBase || plan.style != 0 ||
		plan.recipe != 0 || plan.shareCode != "" || !plan.hasPhrase {
		t.Fatalf("phrase plan changed: %+v err=%v", plan, planErr)
	}

	dailyIn := skyTestInput(skyCommandIsland, "", "chat-a", "user-a", now)
	dailyBase, _, ok := skyBaseSeed(dailyIn)
	dailyPlan, dailyErr := skyPlanInput(dailyIn)
	if !ok || dailyErr != skyPlanOK || dailyPlan.base != dailyBase ||
		dailyPlan.base != seed("sky-world-daily-v1", "2026-03-12", "user-a") {
		t.Fatalf("legacy daily seed changed: base=%d plan=%+v err=%v", dailyBase, dailyPlan, dailyErr)
	}
	first := skyBuildWorld(phraseBase)
	second := skyBuildWorld(phraseBase)
	if first != second || len(first.Code) != 4 {
		t.Fatalf("world construction not deterministic: %+v vs %+v", first, second)
	}
}

func skyVariantRenderPixels(world skyWorld, starMap bool) []byte {
	canvas := image.NewNRGBA(image.Rect(0, 0, skyWidth, skyHeight))
	if starMap {
		skyDrawStarMap(canvas, world)
	} else {
		skyDrawIsland(canvas, world)
	}
	return append([]byte(nil), canvas.Pix...)
}

func TestSkyVariantFeaturesVisiblyChangePixels(t *testing.T) {
	base := skyBuildWorld(seed("sky-visual-feature-test", "base"))
	base.Style = skyStyleNone
	base.Wonder = skyWonderNone
	checkDistinct := func(name string, worlds []skyWorld, starMap bool) {
		t.Helper()
		reference := skyVariantRenderPixels(worlds[0], starMap)
		for i := 1; i < len(worlds); i++ {
			if bytes.Equal(reference, skyVariantRenderPixels(worlds[i], starMap)) {
				t.Fatalf("%s variant %d did not change rendered pixels", name, i)
			}
		}
	}
	terrainWorlds := make([]skyWorld, len(skyTerrainNames))
	landmarkWorlds := make([]skyWorld, len(skyLandmarkNames))
	crossingWorlds := make([]skyWorld, len(skyCrossingNames))
	seasonWorlds := make([]skyWorld, len(skySeasonNames))
	wonderWorlds := make([]skyWorld, 4)
	for i := range terrainWorlds {
		terrainWorlds[i] = base
		terrainWorlds[i].Terrain = uint8(i)
		landmarkWorlds[i] = base
		landmarkWorlds[i].LandmarkKind = uint8(i)
		skyVariantLabels(&landmarkWorlds[i])
		seasonWorlds[i] = base
		seasonWorlds[i].Season = uint8(i)
		wonderWorlds[i] = base
		wonderWorlds[i].Wonder = uint8(i)
	}
	for i := range crossingWorlds {
		crossingWorlds[i] = base
		crossingWorlds[i].Crossing = uint8(i)
	}
	checkDistinct("terrain", terrainWorlds, false)
	checkDistinct("landmark island", landmarkWorlds, false)
	checkDistinct("landmark star map", landmarkWorlds, true)
	checkDistinct("crossing island", crossingWorlds, false)
	checkDistinct("crossing star map", crossingWorlds, true)
	checkDistinct("season", seasonWorlds, false)
	checkDistinct("wonder island", wonderWorlds, false)
	checkDistinct("wonder star map", wonderWorlds, true)
}

func TestSkyVariantRenderingAndSharedSamples(t *testing.T) {
	now := skyTestDay(12)
	seen := make(map[string]bool)
	for i := 1; i <= 24; i++ {
		args := "潮汐灯塔的晚风 " + strconv.Itoa(i)
		island := sky(skyTestInput(skyCommandIsland, args, "chat-a", "user-a", now))
		chart := sky(skyTestInput(skyCommandMap, args, "chat-b", "user-b", now))
		if len(island.PNG) == 0 || len(island.PNG) > arcadeMaxPNGSize ||
			len(chart.PNG) == 0 || len(chart.PNG) > arcadeMaxPNGSize {
			t.Fatalf("seed %d PNG exceeds limit: %d/%d", i, len(island.PNG), len(chart.PNG))
		}
		if got := skyTestColorVariety(skyTestDecode(t, island.PNG)); got < 20 {
			t.Fatalf("seed %d island color variety = %d", i, got)
		}
		if got := skyTestColorVariety(skyTestDecode(t, chart.PNG)); got < 20 {
			t.Fatalf("seed %d chart color variety = %d", i, got)
		}
		seen[string(island.PNG)] = true
	}
	if len(seen) < 22 {
		t.Fatalf("variant seeds produced too many identical images: %d/24 unique", len(seen))
	}

	sampleA := sky(skyTestInput(skyCommandIsland, "配方3", "sample-a", "sample-user-a", now))
	sampleB := sky(skyTestInput(skyCommandIsland, "配方2", "sample-b", "sample-user-b", now))
	skyTestDecode(t, sampleA.PNG)
	skyTestDecode(t, sampleB.PNG)
	if bytes.Equal(sampleA.PNG, sampleB.PNG) || len(sampleA.PNG) > arcadeMaxPNGSize || len(sampleB.PNG) > arcadeMaxPNGSize {
		t.Fatal("sample images should differ and stay under PNG limit")
	}
	if os.Getenv("SKY_SAMPLES") == "1" {
		if err := os.WriteFile("/tmp/asami-island2.png", sampleA.PNG, 0o644); err != nil {
			t.Fatalf("write /tmp/asami-island2.png: %v", err)
		}
		if err := os.WriteFile("/tmp/asami-island3.png", sampleB.PNG, 0o644); err != nil {
			t.Fatalf("write /tmp/asami-island3.png: %v", err)
		}
	}
	t.Logf("sample A (%d bytes): %s", len(sampleA.PNG), sampleA.Text)
	t.Logf("sample B (%d bytes): %s", len(sampleB.PNG), sampleB.Text)
}
