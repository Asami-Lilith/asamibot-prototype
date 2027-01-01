package arcade

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func harborTestPlayer(theme string, step int) harborPlayer {
	return harborPlayer{
		Job: "灯师", Theme: theme, Step: step, Oil: 6, Cargo: 14, Bank: 320,
		Rank: 4, Runs: 12, Seed: 0x9f3ca821,
		Log: []string{"修好东堤最后一盏灯", "雾里收到三封回信", "把货送到旧码头"},
	}
}

func TestHarborCardRenderVariants(t *testing.T) {
	themes := []string{"夜蓝", "琥珀", "极简", "详细", "未知"}
	jobs := []string{"入港", "灯师", "信使", "潜客", "旅人"}
	for _, theme := range themes {
		for _, job := range jobs {
			for step := 0; step <= 6; step++ {
				p := harborTestPlayer(theme, step)
				p.Job = job
				p.Brief = step%2 == 0
				s := harborState{Light: step, Relay: step / 2}
				for _, worldMap := range []bool{false, true} {
					data := harborCard(p, s, worldMap)
					if len(data) == 0 || len(data) > 1<<20 {
						t.Fatalf("invalid png size: theme=%s job=%s step=%d map=%v bytes=%d", theme, job, step, worldMap, len(data))
					}
					cfg, err := png.DecodeConfig(bytes.NewReader(data))
					if err != nil {
						t.Fatalf("decode config: %v", err)
					}
					wantW, wantH := 640, 900
					if worldMap {
						wantW, wantH = 900, 640
					}
					if cfg.Width != wantW || cfg.Height != wantH {
						t.Fatalf("dimensions=%dx%d want %dx%d", cfg.Width, cfg.Height, wantW, wantH)
					}
				}
			}
		}
	}
}

func TestHarborCardDeterministicAndDistinct(t *testing.T) {
	p := harborTestPlayer("夜蓝", 4)
	s := harborState{Light: 3, Relay: 1}
	card1 := harborCard(p, s, false)
	card2 := harborCard(p, s, false)
	if !bytes.Equal(card1, card2) {
		t.Fatal("card render is not deterministic")
	}
	chart := harborCard(p, s, true)
	if bytes.Equal(card1, chart) {
		t.Fatal("passport and route chart returned identical bytes")
	}
	amber := harborCard(harborTestPlayer("琥珀", 4), s, false)
	if bytes.Equal(card1, amber) {
		t.Fatal("theme did not alter output")
	}
}

func TestHarborCardClampsInputsAndWritesPreview(t *testing.T) {
	p := harborPlayer{Job: "潜客", Theme: "极简", Brief: true, Step: 99, Oil: -9, Cargo: 500, Bank: -4, Rank: 500, Runs: -1, Seed: 7}
	s := harborState{Light: 120, Relay: -2}
	if got := harborCard(p, s, false); len(got) == 0 {
		t.Fatal("clamped passport render failed")
	}
	if got := harborCard(p, s, true); len(got) == 0 {
		t.Fatal("clamped map render failed")
	}

	if os.Getenv("HARBOR_PREVIEW") == "" {
		return
	}
	preview := harborTestPlayer("夜蓝", 4)
	preview.Job = "灯师"
	preview.Brief = false
	state := harborState{Light: 3, Relay: 2}
	files := map[string][]byte{
		"harbor-card.png": harborCard(preview, state, false),
		"harbor-map.png":  harborCard(preview, state, true),
	}
	for name, data := range files {
		path := filepath.Join("/tmp", name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
}
