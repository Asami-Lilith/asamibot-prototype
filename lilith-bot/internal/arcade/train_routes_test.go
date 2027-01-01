package arcade

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

func routeTestHasDigit(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			return true
		}
	}
	return false
}

func routeTestNoteHasTrait(note string) bool {
	for _, label := range []string{"〔暗〕", "〔记忆〕", "〔雨〕", "〔暗·记忆〕"} {
		if strings.Contains(note, label) {
			return true
		}
	}
	return false
}

func TestTrainRouteCatalog(t *testing.T) {
	if len(trainCatalog) != 12 {
		t.Fatalf("ticket count = %d, want 12", len(trainCatalog))
	}
	wantFirst := [...]string{"煤油灯", "旧相机", "复写纸"}
	names := make(map[string]bool, len(trainCatalog))
	for id, ticket := range trainCatalog {
		if ticket.Name == "" || ticket.Effect == "" {
			t.Fatalf("ticket %d has empty copy", id)
		}
		if names[ticket.Name] {
			t.Fatalf("duplicate ticket name %q", ticket.Name)
		}
		names[ticket.Name] = true
		if strings.Contains(ticket.Effect, "Last") || strings.Contains(ticket.Effect, "last") {
			t.Fatalf("ticket %d leaks protocol field: %q", id, ticket.Effect)
		}
		if id < len(wantFirst) && ticket.Name != wantFirst[id] {
			t.Fatalf("ticket %d name = %q, want %q", id, ticket.Name, wantFirst[id])
		}
	}
	if !strings.Contains(trainCatalog[1].Effect, "上一站收获") {
		t.Fatal("旧相机 effect must use 上一站收获")
	}
	if !strings.Contains(trainCatalog[2].Effect, "上一站收获") {
		t.Fatal("复写纸 effect must mention copied 上一站收获")
	}
}

func TestTrainRouteMapContractAndVariation(t *testing.T) {
	ordered := make([]map[string]bool, trainStations)
	orders := make([]map[string]map[string]bool, trainStations)
	for stop := range ordered {
		ordered[stop] = make(map[string]bool)
		orders[stop] = make(map[string]map[string]bool)
	}
	for seed := uint64(1); seed <= 128; seed++ {
		for stop := 0; stop < trainStations; stop++ {
			run := trainRun{Seed: seed, Stop: stop, Fuel: trainFuelStart}
			routes := trainRoutes(run)
			names := make(map[string]bool, len(routes))
			branches, supplies := 0, 0
			for _, opt := range routes {
				if opt.Name == "" || opt.Note == "" {
					t.Fatalf("seed %d stop %d returned empty option", seed, stop)
				}
				if names[opt.Name] {
					t.Fatalf("seed %d stop %d duplicated %q", seed, stop, opt.Name)
				}
				names[opt.Name] = true
				if opt.Gain < 0 || opt.Bank < 0 {
					t.Fatalf("seed %d stop %d negative reward: %+v", seed, stop, opt)
				}
				if len(opt.Note) > 120 {
					t.Fatalf("seed %d stop %d note is %d bytes: %q", seed, stop, len(opt.Note), opt.Note)
				}
				if routeTestHasDigit(opt.Note) || strings.Contains(opt.Note, "Last") {
					t.Fatalf("note contains raw numbers or protocol field: %q", opt.Note)
				}
				if opt.Cost > 0 {
					branches++
				} else {
					supplies++
				}
				if stop >= 1 && stop <= 5 && !routeTestNoteHasTrait(opt.Note) {
					t.Fatalf("stop %d must expose 暗/雨/记忆: %q", stop+1, opt.Note)
				}
				if stop == trainStations-1 && !strings.Contains(opt.Note, "终局：") {
					t.Fatalf("final stop lacks 终局 copy: %q", opt.Note)
				}
			}
			if branches != 2 || supplies != 1 {
				t.Fatalf("seed %d stop %d branches=%d supplies=%d", seed, stop, branches, supplies)
			}
			orderedNames := []string{routes[0].Name, routes[1].Name, routes[2].Name}
			ordered[stop][strings.Join(orderedNames, "|")] = true
			sort.Strings(orderedNames)
			key := strings.Join(orderedNames, "|")
			if orders[stop][key] == nil {
				orders[stop][key] = make(map[string]bool)
			}
			orders[stop][key][strings.Join([]string{routes[0].Name, routes[1].Name, routes[2].Name}, "|")] = true

			again := trainRoutes(trainRun{Seed: seed, Stop: stop, Fuel: 1, Cargo: 7, Safe: 5, Last: 9})
			if routes != again {
				t.Fatalf("seed %d stop %d changed without tickets", seed, stop)
			}
		}
	}
	for stop := 0; stop < trainStations; stop++ {
		if len(ordered[stop]) < 2 {
			t.Fatalf("stop %d lacks seed variation: %d orders", stop+1, len(ordered[stop]))
		}
	}
	for stop := 1; stop <= 5; stop++ {
		reordered := false
		for _, variants := range orders[stop] {
			if len(variants) >= 2 {
				reordered = true
				break
			}
		}
		if !reordered {
			t.Fatalf("stop %d never reorders the same option set by seed", stop+1)
		}
	}
	if got := trainRoutes(trainRun{Seed: 1, Stop: trainStations}); got != ([3]trainOption{}) {
		t.Fatalf("finished run returned routes: %+v", got)
	}
}

func TestTrainRouteDraftContract(t *testing.T) {
	signatures := make(map[string]bool)
	for seed := uint64(1); seed <= 48; seed++ {
		for stop := 0; stop < trainStations; stop++ {
			base := trainRun{Seed: seed, Stop: stop, Fuel: trainFuelStart}
			draft := trainDraft(base)
			if draft[0] == draft[1] || draft[0] == draft[2] || draft[1] == draft[2] {
				t.Fatalf("seed %d stop %d duplicate draft %v", seed, stop, draft)
			}
			for _, id := range draft {
				if id < 0 || id >= len(trainCatalog) {
					t.Fatalf("seed %d stop %d invalid ticket %d", seed, stop, id)
				}
			}
			moved := base
			moved.Fuel, moved.Cargo, moved.Safe, moved.Last = 1, 9, 8, 7
			if stop != trainStations-1 && trainDraft(moved) != draft {
				t.Fatalf("seed %d stop %d draft depends on non-ticket state", seed, stop)
			}
			held := append([]int(nil), draft[:]...)
			next := trainDraft(trainRun{Seed: seed, Stop: stop, Fuel: trainFuelStart, Tickets: held})
			seen := make(map[int]bool, 5)
			for _, id := range append(held, next[:]...) {
				if seen[id] {
					t.Fatalf("seed %d stop %d redrafted held ticket %d", seed, stop, id)
				}
				seen[id] = true
			}
			if stop == 0 {
				signatures[strings.Join([]string{
					strconv.Itoa(draft[0]), strconv.Itoa(draft[1]), strconv.Itoa(draft[2]),
				}, "|")] = true
			}
		}
	}
	if len(signatures) < 12 {
		t.Fatalf("ticket pools barely vary: %d signatures", len(signatures))
	}
	tenHeld := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}
	last := trainDraft(trainRun{Seed: 7, Stop: 2, Tickets: tenHeld})
	if last[2] != -1 || last[0] < 10 || last[1] < 10 || last[0] == last[1] {
		t.Fatalf("near-empty pool result = %v", last)
	}
}

func routeTestResolve(station int, base trainRouteBase, r trainRun) (trainOption, uint16) {
	stop := trainRouteStops[station]
	held, count := trainRouteHeld(r)
	return trainRouteResolve(base, r, station, stop, held, count)
}

func TestTrainRouteTicketTriggers(t *testing.T) {
	base := trainRouteBase{Name: "试样", Cost: 3, Gain: 4, Bank: 3, Story: "试样故事。"}
	tests := []struct {
		name                         string
		id, station                  int
		base                         trainRouteBase
		run                          trainRun
		wantCost, wantGain, wantBank int
	}{
		{"煤油灯", 0, 3, base, trainRun{Tickets: []int{0}}, 2, 4, 3},
		{"旧相机", 1, 1, base, trainRun{Last: 3, Tickets: []int{1}}, 3, 5, 3},
		{"复写纸基础", 2, 0, base, trainRun{Tickets: []int{2}}, 3, 4, 4},
		{"复写纸终点补给", 2, 6, trainRouteBase{Name: "补给", Cost: 0, Gain: 0, Bank: 1, Story: "补给故事。"}, trainRun{Tickets: []int{2}}, 0, 1, 2},
		{"站台怀表", 3, 0, base, trainRun{Fuel: 3, Tickets: []int{3}}, 2, 4, 3},
		{"检票钳", 4, 0, base, trainRun{Tickets: []int{4}}, 3, 4, 4},
		{"当票", 5, 0, trainRouteBase{Name: "试样", Cost: 2, Gain: 3, Bank: 2, Story: "试样故事。"}, trainRun{Cargo: 4, Tickets: []int{5}}, 2, 3, 3},
		{"雨衣", 6, 2, trainRouteBase{Name: "试样", Cost: 2, Gain: 3, Bank: 2, Story: "试样故事。"}, trainRun{Tickets: []int{6}}, 1, 3, 3},
		{"夜班车铃", 7, 0, trainRouteBase{Name: "试样", Cost: -1, Gain: 0, Bank: 1, Story: "试样故事。"}, trainRun{Tickets: []int{7}}, -1, 1, 1},
		{"旧船票", 8, 6, trainRouteBase{Name: "试样", Cost: 2, Gain: 3, Bank: 2, Story: "试样故事。"}, trainRun{Tickets: []int{8}}, 2, 4, 6},
		{"逆行站牌", 9, 0, trainRouteBase{Name: "试样", Cost: 3, Gain: 4, Bank: 1, Story: "试样故事。"}, trainRun{Tickets: []int{9}}, 4, 6, 1},
		{"缝衣车票", 10, 0, trainRouteBase{Name: "试样", Cost: 2, Gain: 3, Bank: 1, Story: "试样故事。"}, trainRun{Cargo: 6, Tickets: []int{10}}, 2, 4, 3},
		{"零点签章", 11, 0, trainRouteBase{Name: "试样", Cost: 2, Gain: 3, Bank: 1, Story: "试样故事。"}, trainRun{Tickets: []int{0, 11}}, 2, 3, 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, mask := routeTestResolve(tc.station, tc.base, tc.run)
			if got.Cost != tc.wantCost || got.Gain != tc.wantGain || got.Bank != tc.wantBank {
				t.Fatalf("got %+v, want cost=%d gain=%d bank=%d", got, tc.wantCost, tc.wantGain, tc.wantBank)
			}
			if mask != uint16(1<<tc.id) {
				t.Fatalf("trigger mask = %#x, want %#x", mask, uint16(1<<tc.id))
			}
			note := trainRouteNote(trainRouteStops[tc.station], tc.base, mask)
			if len(note) > 120 || !strings.Contains(note, "票效：") || routeTestHasDigit(note) {
				t.Fatalf("bad triggered note: %q", note)
			}
		})
	}

	camera := trainRun{Last: 4, Tickets: []int{1}}
	cameraOpt, _ := routeTestResolve(1, base, camera)
	combo := trainRun{Last: 4, Tickets: []int{1, 2}}
	comboOpt, comboMask := routeTestResolve(1, base, combo)
	if comboMask != (1<<1)|(1<<2) {
		t.Fatalf("camera+copy mask = %#x", comboMask)
	}
	if comboOpt.Gain-cameraOpt.Gain != 2 || comboOpt.Bank-cameraOpt.Bank != 1 {
		t.Fatalf("camera+copy preview = %+v vs camera %+v", comboOpt, cameraOpt)
	}
	withStamp, _ := routeTestResolve(0, base, trainRun{Tickets: []int{0, 1, 2, 3, 11}})
	withoutStamp, _ := routeTestResolve(0, base, trainRun{Tickets: []int{0, 1, 2, 3}})
	if withStamp.Bank-withoutStamp.Bank != 2 {
		t.Fatalf("零点签章 cap failed: bank=%d vs %d", withStamp.Bank, withoutStamp.Bank)
	}

	noTrigger := []struct {
		name        string
		id, station int
		base        trainRouteBase
		run         trainRun
	}{
		{"相机无上一站收获", 1, 1, base, trainRun{Tickets: []int{1}}},
		{"相机上一站收获仅1件", 1, 1, base, trainRun{Last: 1, Tickets: []int{1}}},
		{"怀表油高于3", 3, 0, base, trainRun{Fuel: 4, Tickets: []int{3}}},
		{"钳低保管", 4, 0, trainRouteBase{Name: "低", Cost: 1, Gain: 1, Bank: 2, Story: "故事。"}, trainRun{Tickets: []int{4}}},
		{"当票货不足", 5, 0, trainRouteBase{Name: "低", Cost: 1, Gain: 1, Bank: 2, Story: "故事。"}, trainRun{Cargo: 3, Tickets: []int{5}}},
		{"雨衣非雨站", 6, 0, base, trainRun{Tickets: []int{6}}},
		{"车铃非补给", 7, 0, base, trainRun{Tickets: []int{7}}},
		{"船票非终点", 8, 5, base, trainRun{Tickets: []int{8}}},
		{"站牌非急行", 9, 0, trainRouteBase{Name: "低", Cost: 2, Gain: 1, Bank: 1, Story: "故事。"}, trainRun{Tickets: []int{9}}},
		{"缝票货不足", 10, 0, base, trainRun{Cargo: 5, Tickets: []int{10}}},
		{"签章单票", 11, 0, base, trainRun{Tickets: []int{11}}},
	}
	for _, tc := range noTrigger {
		t.Run(tc.name, func(t *testing.T) {
			got, mask := routeTestResolve(tc.station, tc.base, tc.run)
			if mask != 0 || got.Cost != tc.base.Cost || got.Gain != tc.base.Gain || got.Bank != tc.base.Bank {
				t.Fatalf("unexpected trigger: opt=%+v mask=%#x", got, mask)
			}
		})
	}
}

func TestTrainRouteTicketStacking(t *testing.T) {
	base := trainRouteBase{Name: "试样", Cost: 3, Gain: 4, Bank: 2, Story: "故事。"}
	t.Run("煤油灯与怀表叠加", func(t *testing.T) {
		got, mask := routeTestResolve(4, base, trainRun{Fuel: 3, Tickets: []int{0, 3}})
		if got.Cost != 1 || got.Gain != 4 || got.Bank != 2 || mask != (1<<0)|(1<<3) {
			t.Fatalf("dark discounts = %+v mask=%#x", got, mask)
		}
	})
	t.Run("耗油减免最低为0不补油", func(t *testing.T) {
		cheap := trainRouteBase{Name: "低耗", Cost: 1, Gain: 2, Bank: 3, Story: "故事。"}
		got, mask := routeTestResolve(4, cheap, trainRun{Fuel: 3, Tickets: []int{0, 3}})
		if got.Cost != 0 || got.Gain != 2 || got.Bank != 3 || mask != 1<<0 {
			t.Fatalf("discount floor = %+v mask=%#x", got, mask)
		}
	})
	t.Run("怀表与雨衣叠加", func(t *testing.T) {
		rain := trainRouteBase{Name: "雨路", Cost: 1, Gain: 2, Bank: 2, Story: "故事。"}
		got, mask := routeTestResolve(2, rain, trainRun{Fuel: 3, Tickets: []int{3, 6}})
		if got.Cost != 0 || got.Gain != 2 || got.Bank != 3 || mask != (1<<3)|(1<<6) {
			t.Fatalf("rain discounts = %+v mask=%#x", got, mask)
		}
	})
	t.Run("怀表与逆行站牌叠加", func(t *testing.T) {
		got, mask := routeTestResolve(0, base, trainRun{Fuel: 3, Tickets: []int{3, 9}})
		if got.Cost != 3 || got.Gain != 6 || got.Bank != 2 || mask != (1<<3)|(1<<9) {
			t.Fatalf("watch+sign = %+v mask=%#x", got, mask)
		}
	})
	t.Run("相机复写纸签章叠加", func(t *testing.T) {
		mem := trainRouteBase{Name: "记忆路", Cost: 2, Gain: 3, Bank: 2, Story: "故事。"}
		got, mask := routeTestResolve(1, mem, trainRun{Fuel: 2, Cargo: 7, Last: 4, Tickets: []int{1, 2, 11}})
		if got.Cost != 2 || got.Gain != 7 || got.Bank != 4 || mask != (1<<1)|(1<<2)|(1<<11) {
			t.Fatalf("camera+copy+stamp = %+v mask=%#x", got, mask)
		}
	})
	t.Run("保管类票效叠加", func(t *testing.T) {
		qualified := trainRouteBase{Name: "试样", Cost: 3, Gain: 4, Bank: 3, Story: "故事。"}
		got, mask := routeTestResolve(1, qualified, trainRun{Tickets: []int{2, 4, 11}})
		if got.Cost != 3 || got.Gain != 4 || got.Bank != 6 || mask != (1<<2)|(1<<4)|(1<<11) {
			t.Fatalf("bank stack = %+v mask=%#x", got, mask)
		}
	})
}

func TestTrainRouteNotesStayShortWithAllTickets(t *testing.T) {
	all := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}
	for seed := uint64(1); seed <= 24; seed++ {
		for stop := 0; stop < trainStations; stop++ {
			routes := trainRoutes(trainRun{
				Seed: seed, Stop: stop, Fuel: 1, Cargo: 9, Safe: 8, Last: 9, Tickets: all,
			})
			for _, opt := range routes {
				if len(opt.Note) > 120 {
					t.Fatalf("all-ticket note is %d bytes: %q", len(opt.Note), opt.Note)
				}
				if routeTestHasDigit(opt.Note) || strings.Contains(opt.Note, "Last") {
					t.Fatalf("all-ticket note has raw data: %q", opt.Note)
				}
			}
		}
	}
}

func TestTrainDraftStopSixChangesRealSettlement(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, arcadeShanghai())
	scenarios := []struct {
		fuel, cargo, safe, last int
		tickets                 []int
	}{
		{2, 0, 0, 0, nil},
		{3, 7, 2, 2, []int{0, 2}},
		{6, 4, 3, 1, []int{1, 4, 11}},
		{2, 0, 0, 0, []int{0, 7, 8}},
	}
	for seedValue := uint64(1); seedValue <= 48; seedValue++ {
		for _, sc := range scenarios {
			base := trainState{Version: trainStateVersion, Active: &trainActive{
				Seed: seedValue, Stop: 6, Fuel: sc.fuel, Cargo: sc.cargo, Safe: sc.safe, Last: sc.last,
				Lead: seed("train", "route-sim"), LastAt: now.UnixNano(), Tickets: append([]int(nil), sc.tickets...),
			}}
			noTicket := *base.Active
			noTicket.Stage = 0
			noTicket.Tickets = append([]int(nil), base.Active.Tickets...)
			baseline := make([][2]int, 3)
			for route := 1; route <= 3; route++ {
				st := trainState{Version: trainStateVersion, Active: &noTicket}
				next, _ := routeSimCall(t, st, strconv.Itoa(route), now.Add(time.Duration(route)*time.Second))
				baseline[route-1] = [2]int{next.Profile.Best, next.Profile.Clears}
			}
			draft := trainDraft(trainRunOf(base.Active))
			meaningful := 0
			for slot, id := range draft {
				if id < 0 || trainHasTicket(base.Active, id) {
					t.Fatalf("seed %d invalid draft %v held=%v", seedValue, draft, base.Active.Tickets)
				}
				picked := *base.Active
				picked.Stage = 1
				picked.Tickets = append([]int(nil), base.Active.Tickets...)
				afterTicket, _ := routeSimCall(t, trainState{Version: trainStateVersion, Active: &picked}, strconv.Itoa(slot+1), now)
				if afterTicket.Active == nil || !trainHasTicket(afterTicket.Active, id) {
					t.Fatalf("seed %d slot %d ticket %d not applied", seedValue, slot, id)
				}
				changed := false
				for route := 1; route <= 3 && !changed; route++ {
					next, _ := routeSimCall(t, afterTicket, strconv.Itoa(route), now.Add(time.Duration(route+4)*time.Second))
					if next.Active != nil {
						t.Fatalf("seed %d route %d did not settle at terminal", seedValue, route)
					}
					if next.Profile.Best != baseline[route-1][0] || next.Profile.Clears != baseline[route-1][1] {
						changed = true
					}
				}
				if changed {
					meaningful++
				}
			}
			if meaningful == 0 {
				t.Fatalf("seed %d scenario %+v offers three empty terminal tickets: %v", seedValue, sc, draft)
			}
		}
	}
}

func TestTrainRouteBalanceSimulation(t *testing.T) {
	const runs = 240
	type batch struct {
		runs, arrived, died, left, forced, goal, total, max int
	}
	policies := []struct {
		name string
		pick func(trainRun, [3]trainOption) int
	}{
		{"safe", routeSimSafe},
		{"bank", routeSimBank},
		{"greedy", routeSimGreedy},
		{"rational", routeSimRational},
	}
	ticketPicks := []struct {
		name string
		pick func(trainRun, [3]int) int
	}{
		{"first", routeSimFirstTicket},
		{"rotate", routeSimRotateTicket},
		{"best", routeSimBestTicket},
	}
	aggregate := make(map[string]*batch, len(policies))
	for _, policy := range policies {
		aggregate[policy.name] = &batch{}
	}
	for _, tickets := range ticketPicks {
		for _, starter := range [][]int{nil, {0}, {1}} {
			for _, policy := range policies {
				var stats batch
				for s := uint64(1); s <= runs; s++ {
					out := routeSimPlay(t, s, starter, policy.pick, tickets.pick)
					stats.runs++
					stats.total += out.kept
					if out.kept > stats.max {
						stats.max = out.kept
					}
					if out.arrived && out.kept >= trainGoal {
						stats.goal++
					}
					if out.arrived {
						stats.arrived++
					} else if out.died {
						stats.died++
					} else if out.left {
						stats.left++
					}
					if out.forcedGap {
						stats.forced++
					}
				}
				if stats.arrived+stats.died+stats.left != stats.runs {
					t.Fatalf("%s/%v/%s unsettled runs: %+v", tickets.name, starter, policy.name, stats)
				}
				t.Logf("ticket=%s starter=%v %s: avg=%.2f max=%d arrived=%d died=%d left=%d forced=%d goal=%d/%d",
					tickets.name, starter, policy.name, float64(stats.total)/float64(stats.runs),
					stats.max, stats.arrived, stats.died, stats.left, stats.forced, stats.goal, stats.runs)
				agg := aggregate[policy.name]
				agg.runs += stats.runs
				agg.arrived += stats.arrived
				agg.died += stats.died
				agg.left += stats.left
				agg.forced += stats.forced
				agg.goal += stats.goal
				agg.total += stats.total
				if stats.max > agg.max {
					agg.max = stats.max
				}
			}
		}
	}
	safe, bank, greedy, rational := aggregate["safe"], aggregate["bank"], aggregate["greedy"], aggregate["rational"]
	for name, stats := range aggregate {
		t.Logf("aggregate %s: runs=%d avg=%.2f max=%d arrived=%d left=%d goal=%d",
			name, stats.runs, float64(stats.total)/float64(stats.runs), stats.max, stats.arrived, stats.left, stats.goal)
	}
	if safe.arrived != safe.runs || safe.died != 0 || safe.left != 0 {
		t.Fatalf("safe policy must always arrive: %+v", safe)
	}
	if rational.arrived != rational.runs || rational.died != 0 || rational.left != 0 || rational.forced != 0 {
		t.Fatalf("rational policy must always arrive without terminal stranding: %+v", rational)
	}
	if greedy.arrived == greedy.runs || greedy.forced == 0 {
		t.Fatalf("greedy spend should sometimes hit terminal gate: %+v", greedy)
	}
	if greedy.died > 0 || bank.died > 0 {
		t.Fatalf("affordable policies should not die: greedy=%+v bank=%+v", greedy, bank)
	}
	if bank.arrived == bank.runs {
		t.Fatalf("bank-first still spends into terminal stranding: %+v", bank)
	}
	if rational.goal <= safe.goal {
		t.Fatalf("rational play should convert more goals than safe: rational=%+v safe=%+v", rational, safe)
	}
	if rational.goal <= greedy.goal {
		t.Fatalf("rational reserve should beat greedy on goal badges: rational=%+v greedy=%+v", rational, greedy)
	}
	if rational.goal*100 >= rational.runs*35 {
		t.Fatalf("goal badge is too automatic: %d/%d", rational.goal, rational.runs)
	}
	if safe.goal*100 >= safe.runs*3 {
		t.Fatalf("safe policy reaches goal too often: %d/%d", safe.goal, safe.runs)
	}
	if rational.total <= safe.total {
		t.Fatalf("rational play should beat safe score: rational=%+v safe=%+v", rational, safe)
	}
}

type routeSimOutcome struct {
	kept      int
	arrived   bool
	died      bool
	left      bool
	forcedGap bool
}

func routeSimInitial(seedValue uint64, tickets []int) trainState {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, arcadeShanghai())
	return trainState{
		Version: trainStateVersion,
		Active: &trainActive{
			Seed:    seedValue,
			Fuel:    trainFuelStart,
			Lead:    seed("train", "route-sim"),
			LastAt:  now.UnixNano(),
			Tickets: append([]int(nil), tickets...),
		},
	}
}

func routeSimCall(t *testing.T, st trainState, args string, now time.Time) (trainState, string) {
	t.Helper()
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	res := train(Input{Command: "末班车", Args: args, User: "route-sim", Now: now, State: raw})
	if res.State != nil {
		encoded, err := json.Marshal(res.State)
		if err != nil {
			t.Fatal(err)
		}
		next, _ := trainDecode(encoded)
		return next, res.Text
	}
	return st, res.Text
}

func routeSimPlay(t *testing.T, seedValue uint64, starter []int, routePick func(trainRun, [3]trainOption) int,
	ticketPick func(trainRun, [3]int) int) routeSimOutcome {
	t.Helper()
	st := routeSimInitial(seedValue, starter)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, arcadeShanghai())
	var last trainActive
	for step := 0; step < 32 && st.Active != nil; step++ {
		a := st.Active
		last = *a
		now = now.Add(time.Second)
		if a.Stage == 0 && a.Stop == 6 && a.Fuel < 2 {
			raw, _ := json.Marshal(st)
			blocked := train(Input{Command: "末班车", Args: "1", User: "route-sim", Now: now, State: raw})
			if !strings.Contains(blocked.Text, "至少需要2灯油") || blocked.State != nil {
				t.Fatalf("seed %d terminal gate did not block route: %q", seedValue, blocked.Text)
			}
			next, text := routeSimCall(t, st, "下车", now)
			if next.Active != nil || !strings.Contains(text, "中途下车") {
				t.Fatalf("seed %d terminal leave failed: %q", seedValue, text)
			}
			return routeSimOutcome{kept: next.Profile.Best, left: true, forcedGap: true}
		}
		if a.Stage == 1 {
			draft := trainDraft(trainRunOf(a))
			idx := ticketPick(trainRunOf(a), draft)
			if idx < 0 || idx > 2 || draft[idx] < 0 {
				t.Fatalf("seed %d stop %d invalid ticket pick %d from %v", seedValue, a.Stop, idx, draft)
			}
			next, text := routeSimCall(t, st, strconv.Itoa(idx+1), now)
			if next.Active == nil || !trainHasTicket(next.Active, draft[idx]) {
				t.Fatalf("seed %d ticket pick failed: %q", seedValue, text)
			}
			st = next
			continue
		}
		options := trainRoutes(trainRunOf(a))
		legal := 0
		for _, opt := range options {
			if a.Fuel-opt.Cost > 0 {
				legal++
			}
		}
		if legal == 0 {
			t.Fatalf("seed %d stop %d has no legal route with fuel %d: %+v", seedValue, a.Stop, a.Fuel, options)
		}
		idx := routePick(trainRunOf(a), options)
		if idx < 0 || idx > 2 {
			t.Fatalf("seed %d stop %d invalid route pick %d", seedValue, a.Stop, idx)
		}
		opt := options[idx]
		lethal := a.Fuel-opt.Cost <= 0
		next, text := routeSimCall(t, st, strconv.Itoa(idx+1), now)
		if lethal {
			if next.Active != nil || !strings.Contains(text, "灯灭") {
				t.Fatalf("seed %d lethal route did not settle: %q", seedValue, text)
			}
			return routeSimOutcome{kept: next.Profile.Best, died: true}
		}
		if next.Active == nil {
			if a.Stop != 6 || next.Profile.Clears != 1 || !strings.Contains(text, "平安到达") {
				t.Fatalf("seed %d unexpected ending at stop %d: %q", seedValue, a.Stop, text)
			}
			return routeSimOutcome{kept: next.Profile.Best, arrived: true}
		}
		st = next
	}
	t.Fatalf("seed %d did not settle (stop=%d fuel=%d stage=%d)", seedValue, last.Stop, last.Fuel, last.Stage)
	return routeSimOutcome{}
}

func routeSimSafe(_ trainRun, options [3]trainOption) int {
	best := 0
	for i := 1; i < len(options); i++ {
		if options[i].Cost < options[best].Cost {
			best = i
		}
	}
	return best
}

func routeSimGreedy(r trainRun, options [3]trainOption) int {
	best := -1
	for i, opt := range options {
		if r.Fuel-opt.Cost <= 0 {
			continue
		}
		if best < 0 || opt.Gain > options[best].Gain ||
			(opt.Gain == options[best].Gain && opt.Bank > options[best].Bank) {
			best = i
		}
	}
	if best < 0 {
		return routeSimSafe(r, options)
	}
	return best
}

func routeSimBank(r trainRun, options [3]trainOption) int {
	best := -1
	for i, opt := range options {
		if r.Fuel-opt.Cost <= 0 {
			continue
		}
		if best < 0 || opt.Bank > options[best].Bank ||
			(opt.Bank == options[best].Bank && opt.Gain > options[best].Gain) {
			best = i
		}
	}
	if best < 0 {
		return routeSimSafe(r, options)
	}
	return best
}

func routeSimRational(r trainRun, options [3]trainOption) int {
	best := -1
	bestScore := -1 << 30
	for i, opt := range options {
		fuel := r.Fuel - opt.Cost
		if fuel <= 0 {
			continue
		}
		reserve := 0
		if r.Stop == 6 {
			if fuel < 1 {
				continue
			}
		} else if fuel < 2 {
			reserve = 2 - fuel
		}
		score := opt.Gain*2 + opt.Bank - reserve*40
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	if best < 0 {
		return routeSimSafe(r, options)
	}
	return best
}

func routeSimFirstTicket(_ trainRun, draft [3]int) int {
	return 0
}

func routeSimRotateTicket(r trainRun, draft [3]int) int {
	return int((r.Seed + uint64(r.Stop)) % 3)
}

func routeSimBestTicket(r trainRun, draft [3]int) int {
	best, bestScore := 0, -1<<30
	for slot, id := range draft {
		if id < 0 {
			continue
		}
		trial := r
		trial.Tickets = append(append([]int(nil), r.Tickets...), id)
		routes := trainRoutes(trial)
		score := 0
		for _, opt := range routes {
			if value := opt.Gain*2 + opt.Bank; value > score {
				score = value
			}
		}
		if score > bestScore {
			best, bestScore = slot, score
		}
	}
	return best
}
