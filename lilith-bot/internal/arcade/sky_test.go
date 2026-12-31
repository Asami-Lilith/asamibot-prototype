package arcade

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"
)

const skyTestPhrase = "潮汐灯塔的晚风"

func skyTestInput(command, args, chat, user string, now time.Time) Input {
	return Input{
		Command: command,
		Args:    args,
		Bot:     "sky-sample-bot",
		Chat:    chat,
		User:    user,
		Key:     "sky-sample-key",
		Now:     now,
	}
}

func skyTestDay(day int) time.Time {
	return time.Date(2026, 3, day, 10, 0, 0, 0, time.FixedZone("Asia/Shanghai", 8*60*60))
}

func skyTestDecode(t *testing.T, data []byte) image.Image {
	t.Helper()
	if len(data) == 0 {
		t.Fatal("empty PNG")
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode PNG: %v", err)
	}
	if img.Bounds().Dx() != skyWidth || img.Bounds().Dy() != skyHeight {
		t.Fatalf("image size = %dx%d, want %dx%d",
			img.Bounds().Dx(), img.Bounds().Dy(), skyWidth, skyHeight)
	}
	return img
}

func skyTestColorVariety(img image.Image) int {
	seen := make(map[uint32]struct{}, 128)
	for y := 12; y < img.Bounds().Dy(); y += 31 {
		for x := 9; x < img.Bounds().Dx(); x += 29 {
			r, g, b, a := img.At(x, y).RGBA()
			seen[uint32(r>>8)<<24|uint32(g>>8)<<16|uint32(b>>8)<<8|uint32(a>>8)] = struct{}{}
		}
	}
	return len(seen)
}

func TestSkyGeneratesLinkedIslandAndChart(t *testing.T) {
	now := skyTestDay(8)
	island := sky(
		skyTestInput(skyCommandIsland, skyTestPhrase, "sky-chat-a", "sky-user-a", now),
	)
	chart := sky(
		skyTestInput(skyCommandMap, skyTestPhrase, "sky-chat-b", "sky-user-b", now),
	)
	if island.State != nil || chart.State != nil {
		t.Fatalf("sky should be stateless: island=%v chart=%v", island.State, chart.State)
	}
	islandImage := skyTestDecode(t, island.PNG)
	chartImage := skyTestDecode(t, chart.PNG)
	if got := skyTestColorVariety(islandImage); got < 20 {
		t.Fatalf("island color variety = %d, want at least 20", got)
	}
	if got := skyTestColorVariety(chartImage); got < 20 {
		t.Fatalf("chart color variety = %d, want at least 20", got)
	}

	islandWorld := skyBuildWorld(seed("sky-world-phrase-v1", skyTestPhrase))
	code := islandWorld.Code
	if !strings.Contains(island.Text, "世界 "+code) || !strings.Contains(island.Text, "#星图") {
		t.Fatalf("island text missing linked world: %s", island.Text)
	}
	if !strings.Contains(chart.Text, "世界 "+code) || !strings.Contains(chart.Text, "#像素岛") {
		t.Fatalf("chart text missing linked world: %s", chart.Text)
	}
	if !strings.Contains(island.Text, islandWorld.Place) ||
		!strings.Contains(chart.Text, islandWorld.Constellation) ||
		!strings.Contains(chart.Text, "天文记录") {
		t.Fatalf("seeded names or record missing: %s / %s", island.Text, chart.Text)
	}
	for _, private := range []string{skyTestPhrase, "sky-user-a", "sky-user-b", "sky-chat-a", "sky-chat-b"} {
		if strings.Contains(island.Text, private) || strings.Contains(chart.Text, private) {
			t.Fatalf("text leaked %q", private)
		}
	}
	if !strings.Contains(island.Text, "下一步：") || !strings.Contains(chart.Text, "下一步：") {
		t.Fatal("outputs should include next step")
	}
}

func TestSkyPhraseReproducesAcrossGroupsAndPersonalDailyDiffers(t *testing.T) {
	now := skyTestDay(9)
	first := sky(skyTestInput(skyCommandIsland, "  潮汐灯塔的晚风  ", "chat-one", "user-one", now))
	second := sky(skyTestInput(skyCommandIsland, skyTestPhrase, "chat-two", "user-two", now.Add(time.Hour)))
	if !bytes.Equal(first.PNG, second.PNG) {
		t.Fatal("same normalized phrase should reproduce identical PNG across groups")
	}
	if first.Text != second.Text {
		t.Fatalf("same phrase text differs: %s vs %s", first.Text, second.Text)
	}

	userA := sky(skyTestInput(skyCommandIsland, "", "chat-a", "user-a", now))
	userB := sky(skyTestInput(skyCommandIsland, "", "chat-a", "user-b", now))
	nextDay := sky(skyTestInput(skyCommandIsland, "", "chat-a", "user-a", now.Add(24*time.Hour)))
	if bytes.Equal(userA.PNG, userB.PNG) {
		t.Fatal("different users should get different personal daily islands")
	}
	if bytes.Equal(userA.PNG, nextDay.PNG) {
		t.Fatal("same user on different Shanghai days should get different islands")
	}
	for _, result := range []Result{userA, userB, nextDay} {
		skyTestDecode(t, result.PNG)
		for _, private := range []string{"user-a", "user-b", "chat-a"} {
			if strings.Contains(result.Text, private) {
				t.Fatalf("personal daily output leaked %q", private)
			}
		}
	}
}

func TestSkySupportsDayNightPalettes(t *testing.T) {
	dawn := skyIslandPalette(skyWorld{Mood: 0, Accent: skyTestColor()})
	night := skyIslandPalette(skyWorld{Mood: 3, Accent: skyTestColor()})
	if dawn.SkyTop == night.SkyTop || dawn.SkyLow == night.SkyLow {
		t.Fatal("day and night palettes should differ")
	}
	if dawn.Celestial == night.Celestial || dawn.Window == night.Window {
		t.Fatal("celestial and window colors should support both lighting moods")
	}
}

func skyTestColor() color.NRGBA {
	return color.NRGBA{R: 245, G: 176, B: 98, A: 255}
}

func TestSkyCloudUsesOpaqueMergedLayers(t *testing.T) {
	lobes := []skyCloudLobe{
		{cx: 20, cy: 20, rx: 15, ry: 10},
		{cx: 34, cy: 20, rx: 15, ry: 10},
	}
	spans := skyCloudSpans(lobes, 20, nil)
	if len(spans) != 1 || spans[0][0] >= 21 || spans[0][1] <= 34 {
		t.Fatalf("overlapping cloud lobes should merge into one span, got %v", spans)
	}

	img := image.NewNRGBA(image.Rect(0, 0, 180, 120))
	skyCloud(img, 90, 90, 16,
		color.NRGBA{R: 255, G: 222, B: 203, A: 120},
		color.NRGBA{R: 148, G: 154, B: 181, A: 90})
	seen := make(map[color.NRGBA]struct{}, 4)
	opaque := 0
	topY, bottomY := 120, -1
	for y := 0; y < 120; y++ {
		for x := 0; x < 180; x++ {
			pair := img.NRGBAAt(x, y)
			if pair.A == 0 {
				continue
			}
			if pair.A != 255 {
				t.Fatalf("cloud pixel at %d,%d is translucent: alpha=%d", x, y, pair.A)
			}
			opaque++
			seen[pair] = struct{}{}
			if x == 90 {
				if y < topY {
					topY = y
				}
				if y > bottomY {
					bottomY = y
				}
			}
		}
	}
	if opaque < 1800 || len(seen) < 3 || len(seen) > 4 {
		t.Fatalf("cloud opaque=%d layers=%d, want solid 3-4 layer mask", opaque, len(seen))
	}
	if topY < 0 || bottomY < topY {
		t.Fatalf("cloud vertical bounds invalid: top=%d bottom=%d", topY, bottomY)
	}
	top := img.NRGBAAt(90, topY)
	bottom := img.NRGBAAt(90, bottomY)
	if int(top.R)+int(top.G)+int(top.B) <= int(bottom.R)+int(bottom.G)+int(bottom.B) {
		t.Fatalf("cloud top should be brighter than lower shadow: top=%v bottom=%v", top, bottom)
	}
}

func TestSkyNebulaFieldIsSeededPixelArt(t *testing.T) {
	world := skyBuildWorld(seed("sky-world-phrase-v1", skyTestPhrase))
	first := image.NewNRGBA(image.Rect(0, 0, skyWidth, skyHeight))
	second := image.NewNRGBA(image.Rect(0, 0, skyWidth, skyHeight))
	other := image.NewNRGBA(image.Rect(0, 0, skyWidth, skyHeight))
	skyVerticalGradient(first, 0, skyHeight, color.NRGBA{10, 20, 40, 255}, color.NRGBA{22, 40, 56, 255})
	copy(second.Pix, first.Pix)
	copy(other.Pix, first.Pix)
	skyDrawNebulaField(first, world)
	skyDrawNebulaField(second, world)
	if !bytes.Equal(first.Pix, second.Pix) {
		t.Fatal("same world seed should reproduce identical nebula field")
	}
	otherWorld := world
	otherWorld.Base ^= 0x9e3779b97f4a7c15
	skyDrawNebulaField(other, otherWorld)
	if bytes.Equal(first.Pix, other.Pix) {
		t.Fatal("different world seeds should change the nebula field")
	}
	uniformBlocks := 0
	for y := 92; y < 1020; y += 4 {
		for x := 28; x < 872; x += 4 {
			base := first.NRGBAAt(x, y)
			same := true
			for py := y; py < y+4 && same; py++ {
				for px := x; px < x+4; px++ {
					if first.NRGBAAt(px, py) != base {
						same = false
						break
					}
				}
			}
			if same && base.A == 255 {
				uniformBlocks++
			}
		}
	}
	if uniformBlocks < 1000 {
		t.Fatalf("nebula uniform 4px blocks = %d, want at least 1000", uniformBlocks)
	}
}

func TestSkyRejectsBadInputAndOversizedPhrase(t *testing.T) {
	now := skyTestDay(10)
	badCommand := sky(skyTestInput("未知指令", "不可回显的用户内容", "chat", "user", now))
	if len(badCommand.PNG) != 0 || !strings.Contains(badCommand.Text, "#像素岛") ||
		!strings.Contains(badCommand.Text, "下一步：") ||
		strings.Contains(badCommand.Text, "不可回显") {
		t.Fatalf("bad command result unexpected: %s", badCommand.Text)
	}

	longPhrase := strings.Repeat("长", skyMaxRunes+1)
	tooLong := sky(skyTestInput(skyCommandMap, longPhrase, "chat", "user", now))
	if len(tooLong.PNG) != 0 || !strings.Contains(tooLong.Text, "过长") ||
		!strings.Contains(tooLong.Text, "下一步：") || strings.Contains(tooLong.Text, longPhrase) {
		t.Fatalf("oversized phrase result unexpected: %s", tooLong.Text)
	}
}

func TestSkyAcceptanceSamples(t *testing.T) {
	if os.Getenv("SKY_SAMPLES") != "1" {
		t.Skip("set SKY_SAMPLES=1 to write acceptance samples")
	}
	now := time.Date(2026, 12, 31, 20, 30, 0, 0, time.FixedZone("Asia/Shanghai", 8*60*60))
	island := sky(skyTestInput(skyCommandIsland, skyTestPhrase, "sample-chat", "sample-user", now))
	chart := sky(skyTestInput(skyCommandMap, skyTestPhrase, "sample-chat", "sample-user", now))
	skyTestDecode(t, island.PNG)
	skyTestDecode(t, chart.PNG)
	if err := os.WriteFile("/tmp/asami-island.png", island.PNG, 0o644); err != nil {
		t.Fatalf("write island sample: %v", err)
	}
	if err := os.WriteFile("/tmp/asami-sky.png", chart.PNG, 0o644); err != nil {
		t.Fatalf("write sky sample: %v", err)
	}
}
