package arcade

import (
	"fmt"
	"strings"
	"testing"
)

func TestHarborScenePreviewExecuteContract(t *testing.T) {
	base := harborPlayer{Job: "灯师", Theme: "详细", Step: 0, Oil: 8, Cargo: 1, Bank: 2, Rank: 1, Seed: 2027}
	state := harborState{Light: 2, Relay: 2}
	for step := 0; step < harborSceneSteps; step++ {
		p := base
		p.Step = step
		preview, od0, cd0 := harborScene(p, state, 0)
		again, od0b, cd0b := harborScene(p, state, 0)
		if preview != again || od0 != 0 || cd0 != 0 || od0b != 0 || cd0b != 0 {
			t.Fatalf("step %d preview is not pure zero-delta result", step)
		}
		for _, want := range []string{
			harborRegions[step].Name, fmt.Sprintf("第 %d/6 程", step+1),
			"选项 1｜", "选项 2｜", "消耗：", "收益：", "风险：", "发送 1 或 2",
		} {
			if !strings.Contains(preview, want) {
				t.Fatalf("step %d preview missing %q:\n%s", step, want, preview)
			}
		}
		if len([]byte(preview)) > 2048 {
			t.Fatalf("step %d preview exceeds engine budget: %d bytes", step, len([]byte(preview)))
		}
		out1, od1, cd1 := harborScene(p, state, 1)
		out2, od2, cd2 := harborScene(p, state, 2)
		for choice, result := range []struct {
			text       string
			oil, cargo int
		}{{out1, od1, cd1}, {out2, od2, cd2}} {
			consumed := 0
			if result.oil < 0 {
				consumed -= result.oil
			}
			if result.cargo < 0 {
				consumed -= result.cargo
			}
			if result.oil < -2 || result.oil > 2 || result.cargo < -2 || result.cargo > 2 || consumed > 2 {
				t.Fatalf("step %d choice %d delta out of range: oil=%d cargo=%d", step, choice+1, result.oil, result.cargo)
			}
			if !strings.Contains(result.text, fmt.Sprintf("灯油 %s，货舱 %s", harborSceneSigned(result.oil), harborSceneSigned(result.cargo))) {
				t.Fatalf("step %d choice %d settlement mismatch:\n%s", step, choice+1, result.text)
			}
			if len([]byte(result.text)) > 2048 {
				t.Fatalf("step %d choice %d execution exceeds engine budget", step, choice+1)
			}
		}
		if out1 == out2 {
			t.Fatalf("step %d choices produced identical execution", step)
		}
	}
}

func TestHarborSceneSixRegionsJobThemeBrief(t *testing.T) {
	previewByRegion := map[string]bool{}
	for _, job := range []string{"灯师", "信使", "潜客"} {
		for _, theme := range []string{"夜蓝", "琥珀", "极简", "详细"} {
			for _, brief := range []bool{false, true} {
				for step := 0; step < harborSceneSteps; step++ {
					p := harborPlayer{Job: job, Theme: theme, Brief: brief, Step: step, Oil: 8, Cargo: 1, Rank: 1, Seed: 91}
					s := harborState{Light: 2, Relay: 2}
					text, od, cd := harborScene(p, s, 0)
					if od != 0 || cd != 0 || len([]byte(text)) > 2048 {
						t.Fatalf("preview failed for %s/%s/brief=%v step=%d bytes=%d", job, theme, brief, step, len([]byte(text)))
					}
					if brief && !strings.Contains(text, "·简") {
						t.Fatalf("brief marker missing:\n%s", text)
					}
					previewByRegion[harborRegions[step].Name] = true
				}
			}
		}
	}
	if len(previewByRegion) != 6 {
		t.Fatalf("expected six regions, got %v", previewByRegion)
	}
	p := harborPlayer{Job: "信使", Theme: "详细", Step: 2, Oil: 8, Cargo: 2, Seed: 7}
	s := harborState{Light: 2, Relay: 2}
	full, _, _ := harborScene(p, s, 0)
	p.Theme = "极简"
	lean, _, _ := harborScene(p, s, 0)
	if full == lean || len([]byte(lean)) >= len([]byte(full)) {
		t.Fatalf("extreme theme/brief should shorten output: full=%d lean=%d", len([]byte(full)), len([]byte(lean)))
	}
}

func TestHarborSceneHiddenRoutesAndTuning(t *testing.T) {
	cases := []struct {
		job, want string
		p         harborPlayer
		s         harborState
	}{
		{"灯师", "暗灯密约", harborPlayer{Job: "灯师", Rank: 2, Oil: 4, Seed: 3}, harborState{Light: 2, Relay: 1}},
		{"信使", "旧邮路捷径", harborPlayer{Job: "信使", Rank: 2, Oil: 4, Seed: 3}, harborState{Light: 1, Relay: 2}},
		{"潜客", "潮下暗渠", harborPlayer{Job: "潜客", Rank: 2, Cargo: 2, Oil: 4, Seed: 3}, harborState{Light: 1, Relay: 2}},
		{"灯师", "暗灯密约", harborPlayer{Job: "灯师", Runs: 1, Theme: "详细", Log: []string{"此前记下无灯海门的灯语"}, Seed: 5}, harborState{Light: 1, Relay: 1}},
	}
	for _, tc := range cases {
		text, od, cd := harborScene(tc.p, tc.s, 0)
		if !strings.Contains(text, tc.want) || od != 0 || cd != 0 {
			t.Fatalf("%s hidden route missing, od=%d cd=%d:\n%s", tc.job, od, cd, text)
		}
		plain := tc.p
		plain.Rank, plain.Runs, plain.Cargo, plain.Log = 0, 0, 0, nil
		normal, _, _ := harborScene(plain, harborState{}, 0)
		if strings.Contains(normal, tc.want) {
			t.Fatalf("hidden route leaked without prerequisites:\n%s", normal)
		}
	}
	low := harborPlayer{Job: "灯师", Step: 0, Oil: 1, Cargo: 2, Rank: 1, Seed: 11}
	high := low
	high.Oil = 6
	lowText, _, _ := harborScene(low, harborState{Light: 1}, 0)
	highText, _, _ := harborScene(high, harborState{Light: 1}, 0)
	if lowText == highText || !strings.Contains(lowText, "油舱告急") {
		t.Fatalf("low supply should alter strategy:\n%s", lowText)
	}
	loaded := harborPlayer{Job: "信使", Theme: "详细", Step: 0, Oil: 6, Cargo: 4, Rank: 1, Seed: 12}
	loadedText, _, _ := harborScene(loaded, harborState{Light: 1}, 0)
	if !strings.Contains(loadedText, "重货清关") && !strings.Contains(loadedText, "满载易遭港务抽检") {
		t.Fatalf("cargo load should alter choices:\n%s", loadedText)
	}
}

func TestHarborEndingBranchesAndBudget(t *testing.T) {
	cases := []struct {
		name string
		want string
		p    harborPlayer
		s    harborState
	}{
		{"diver", "潮下王冠", harborPlayer{Job: "潜客", Theme: "夜蓝", Step: 6, Oil: 2, Cargo: 4, Bank: 3, Rank: 2, Runs: 1, Log: []string{"你沿潮下暗渠归来"}}, harborState{Light: 2, Relay: 3}},
		{"all-lights", "万灯归港", harborPlayer{Job: "信使", Theme: "详细", Step: 6, Oil: 3, Cargo: 3, Bank: 4, Rank: 2, Runs: 1}, harborState{Light: 4, Relay: 3}},
		{"post-road", "旧邮路黎明", harborPlayer{Job: "信使", Theme: "琥珀", Step: 6, Oil: 2, Cargo: 2, Rank: 2, Runs: 1, Log: []string{"旧邮路回执"}}, harborState{Light: 2, Relay: 3}},
		{"keeper", "守炬人", harborPlayer{Job: "灯师", Theme: "夜蓝", Step: 6, Oil: 2, Cargo: 1, Bank: 1, Rank: 2, Runs: 1}, harborState{Light: 3, Relay: 1}},
		{"ember", "余烬归航", harborPlayer{Job: "", Theme: "夜蓝", Step: 6, Oil: 1, Cargo: 1, Rank: 1, Runs: 1}, harborState{Light: 1, Relay: 1}},
		{"pending", "航程未竟", harborPlayer{Job: "灯师", Step: 3, Oil: 4}, harborState{}},
	}
	seen := map[string]bool{}
	for _, tc := range cases {
		got := harborEnding(tc.p, tc.s)
		if !strings.Contains(got, tc.want) {
			t.Fatalf("%s: expected %q:\n%s", tc.name, tc.want, got)
		}
		if tc.want != "航程未竟" {
			if len([]byte(got)) > 2048 {
				t.Fatalf("%s ending exceeds budget: %d bytes", tc.name, len([]byte(got)))
			}
			seen[tc.want] = true
		}
		if strings.Contains(got, "  ") || strings.Contains(got, "\n\n") {
			t.Fatalf("%s ending formatting is loose:\n%s", tc.name, got)
		}
	}
	if len(seen) < 5 {
		t.Fatalf("expected varied endings, got %v", seen)
	}
}

func TestHarborSceneStateGridBudget(t *testing.T) {
	maxBytes := 0
	for _, job := range []string{"灯师", "信使", "潜客"} {
		for _, theme := range []string{"夜蓝", "琥珀", "极简", "详细"} {
			for _, brief := range []bool{false, true} {
				for step := 0; step < harborSceneSteps; step++ {
					for _, oil := range []int{1, 8} {
						for _, cargo := range []int{0, 4} {
							for _, rank := range []int{1, 2} {
								for _, runs := range []int{0, 2} {
									for _, light := range []int{0, 4} {
										for _, relay := range []int{0, 4} {
											p := harborPlayer{Job: job, Theme: theme, Brief: brief, Step: step, Oil: oil, Cargo: cargo, Rank: rank, Runs: runs, Seed: 17}
											s := harborState{Light: light, Relay: relay}
											for choice := 0; choice <= 2; choice++ {
												text, od, cd := harborScene(p, s, choice)
												if size := len([]byte(text)); size > maxBytes {
													maxBytes = size
												}
												if len([]byte(text)) > 1800 {
													t.Fatalf("output exceeds 1800-byte module headroom: job=%s theme=%s brief=%v step=%d oil=%d cargo=%d rank=%d runs=%d light=%d relay=%d choice=%d bytes=%d\n%s",
														job, theme, brief, step, oil, cargo, rank, runs, light, relay, choice, len([]byte(text)), text)
												}
												consumed := 0
												if od < 0 {
													consumed -= od
												}
												if cd < 0 {
													consumed -= cd
												}
												if od < -2 || od > 2 || cd < -2 || cd > 2 || consumed > 2 {
													t.Fatalf("delta exceeds 2: od=%d cd=%d", od, cd)
												}
											}
										}
									}
								}
							}
						}
					}
				}
			}
		}
	}
	if maxBytes == 0 {
		t.Fatal("state grid produced no output")
	}
}
