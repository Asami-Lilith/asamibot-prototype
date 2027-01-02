package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log/slog"
	"strings"
	"time"

	"lilith-bot/internal/config"
	"lilith-bot/internal/qq"
)

const (
	panelsOwnRemark    = "lilith-bot games"
	panelsLegacyRemark = "dsh-qq commands"
	panelsGroupLimit   = 20
	panelsMenuLimit    = 10
	panelsNameLimit    = 14
	panelsDescLimit    = 30
	panelsMenuNameMax  = 10
)

type panelGameEntry struct {
	Name string
	Desc string
}

var panelsGroupGames = []panelGameEntry{
	{Name: "游乐场", Desc: "查看开放玩法与菜单"},
	{Name: "跑团", Desc: "雾港夜班多人桌游"},
	{Name: "团况", Desc: "只读查看当前跑团进度"},
	{Name: "雾港", Desc: "单人六程雾港航程"},
	{Name: "身份卡", Desc: "生成雾港身份卡"},
	{Name: "雾港地图", Desc: "查看雾港共享地图"},
	{Name: "末班车", Desc: "七站选路肉鸽挑战"},
	{Name: "猫旅", Desc: "带纪念物旅行回信"},
	{Name: "钓鱼", Desc: "共享鱼缸按潮汐钓鱼"},
	{Name: "街景", Desc: "生成街区全景图"},
	{Name: "星图", Desc: "生成星图与像素岛"},
	{Name: "像素岛", Desc: "按世界码生成像素岛"},
	{Name: "剧场", Desc: "群友接力四幕短剧"},
	{Name: "街报", Desc: "查看今日群内小报"},
	{Name: "捏人", Desc: "潮汐衣橱角色定制"},
	{Name: "角色卡", Desc: "生成潮汐衣橱角色卡"},
	{Name: "游戏帮助", Desc: "查看全部玩法用法"},
}

// C2C uses the ten-button custom menu budget. Core help and multiplayer
// entries come first; any non-project item already in the menu keeps its slot.
var panelsC2CGames = []panelGameEntry{
	{Name: "#游乐场", Desc: "查看开放玩法与菜单"},
	{Name: "#游戏帮助", Desc: "查看全部玩法用法"},
	{Name: "#跑团", Desc: "雾港夜班多人桌游"},
	{Name: "#团况", Desc: "只读查看当前跑团进度"},
	{Name: "#雾港", Desc: "单人六程雾港航程"},
	{Name: "#身份卡", Desc: "生成雾港身份卡"},
	{Name: "#雾港地图", Desc: "查看雾港共享地图"},
	{Name: "#末班车", Desc: "七站选路肉鸽挑战"},
	{Name: "#猫旅", Desc: "带纪念物旅行回信"},
	{Name: "#钓鱼", Desc: "共享鱼缸按潮汐钓鱼"},
	{Name: "#街景", Desc: "生成街区全景图"},
	{Name: "#星图", Desc: "生成星图与像素岛"},
	{Name: "#像素岛", Desc: "按世界码生成像素岛"},
	{Name: "#剧场", Desc: "群友接力四幕短剧"},
	{Name: "#街报", Desc: "查看今日群内小报"},
}

type panelsAPI interface {
	ListPanels(context.Context, string) (qq.PanelList, error)
	GetPanel(context.Context, string) (qq.PanelDetail, error)
	CreatePanel(context.Context, qq.PanelCreateRequest) (string, error)
	UpdatePanel(context.Context, string, qq.PanelPayload) (int64, error)
	GetMenu(context.Context) (qq.MenuResponse, error)
	UpdateMenu(context.Context, []json.RawMessage) (int64, error)
}

type panelsOutput struct {
	Mode          string            `json:"mode"`
	Scope         string            `json:"scope"`
	Status        string            `json:"status"`
	BotCount      int               `json:"bot_count"`
	GroupCommands []string          `json:"group_commands"`
	C2CCommands   []string          `json:"c2c_commands"`
	Bots          []panelsBotReport `json:"bots"`
}

type panelsBotReport struct {
	Status string             `json:"status"`
	Group  *panelsGroupReport `json:"group,omitempty"`
	C2C    *panelsMenuReport  `json:"c2c,omitempty"`
}

type panelsGroupReport struct {
	Status           string `json:"status"`
	ItemLimit        int    `json:"item_limit"`
	PanelCount       int    `json:"panel_count"`
	OwnStatus        string `json:"own_panel_status"`
	OwnItems         int    `json:"own_items"`
	LegacyPanels     int    `json:"legacy_panels"`
	LegacyOtherItems int    `json:"legacy_other_items"`
	LegacyAdded      int    `json:"legacy_added,omitempty"`
	LegacyMissing    int    `json:"legacy_missing,omitempty"`
	LegacyUpdated    int    `json:"legacy_updated,omitempty"`
	Verified         *bool  `json:"verified,omitempty"`
	Error            string `json:"error,omitempty"`
}

type panelsMenuReport struct {
	Status        string `json:"status"`
	ItemLimit     int    `json:"item_limit"`
	MenuItemCount int    `json:"menu_items"`
	GameItems     int    `json:"game_items"`
	OtherItems    int    `json:"other_items"`
	RestWakeup    int    `json:"rest_wakeup_items"`
	Verified      *bool  `json:"verified,omitempty"`
	Error         string `json:"error,omitempty"`
}

func cmdPanels(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("panels", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	cfgPath := fs.String("config", "config.json", "path to config.json")
	apply := fs.Bool("apply", false, "update QQ panels and C2C menu after reading current state")
	scope := fs.String("scope", "all", "all, group or c2c")
	if err := fs.Parse(args); err != nil {
		return errors.New("panels: invalid_flags")
	}
	if fs.NArg() > 0 {
		return errors.New("panels: unexpected_args")
	}
	scopeValue := strings.ToLower(strings.TrimSpace(*scope))
	if scopeValue != "all" && scopeValue != "group" && scopeValue != "c2c" {
		return errors.New("panels: invalid_scope")
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return errors.New("panels: config_invalid")
	}
	bots := make([]config.BotConfig, 0, len(cfg.Bots))
	for _, bot := range cfg.Bots {
		if bot.IsEnabled() {
			bots = append(bots, bot)
		}
	}
	if len(bots) == 0 {
		return errors.New("panels: no_enabled_bots")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mode := "read"
	if *apply {
		mode = "apply"
	}
	out := panelsOutput{
		Mode:     mode,
		Scope:    scopeValue,
		Status:   "ok",
		BotCount: len(bots),
		Bots:     make([]panelsBotReport, 0, len(bots)),
	}
	if scopeValue == "all" || scopeValue == "group" {
		out.GroupCommands = panelCatalogNames(panelsGroupGames)
	} else {
		out.GroupCommands = []string{}
	}
	if scopeValue == "all" || scopeValue == "c2c" {
		out.C2CCommands = panelCatalogNames(panelsC2CGames)
	} else {
		out.C2CCommands = []string{}
	}
	failed := false
	for _, bot := range bots {
		auth := qq.NewAuth(cfg.Gateway, bot.AppID, cfg.BotSecret(bot), log)
		api := qq.NewAPIWithAuth(cfg.Gateway, auth, log)
		report := syncPanelsBot(ctx, api, *apply, scopeValue)
		if report.Status != "ok" {
			failed = true
		}
		out.Bots = append(out.Bots, report)
	}
	if failed {
		out.Status = "error"
	}
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(out); err != nil {
		return errors.New("panels: output_failed")
	}
	if failed {
		return errors.New("panels: failed")
	}
	return nil
}

func syncPanelsBot(ctx context.Context, api panelsAPI, apply bool, scope string) panelsBotReport {
	report := panelsBotReport{Status: "ok"}
	if scope == "all" || scope == "group" {
		group := syncPanelsGroup(ctx, api, apply)
		report.Group = &group
		if group.Status != "ok" {
			report.Status = "error"
		}
	}
	if scope == "all" || scope == "c2c" {
		menu := syncPanelsMenu(ctx, api, apply)
		report.C2C = &menu
		if menu.Status != "ok" {
			report.Status = "error"
		}
	}
	return report
}

type legacyPanelPlan struct {
	record       qq.PanelRecord
	merged       []json.RawMessage
	added        int
	missing      int
	retained     int
	remaining    int
	update       bool
	beforeGroups []string
	hasTargets   bool
}

func syncPanelsGroup(ctx context.Context, api panelsAPI, apply bool) panelsGroupReport {
	report := panelsGroupReport{
		Status:    "ok",
		ItemLimit: panelsGroupLimit,
	}
	before, err := api.ListPanels(ctx, qq.PanelScopeGroup)
	if err != nil {
		report.Status = "error"
		report.Error = panelsErrorCode(err)
		return report
	}
	report.PanelCount = len(before.Records)
	expected, err := panelsGameItems(panelsGroupGames, panelsGroupLimit)
	if err != nil {
		report.Status = "error"
		report.Error = "encode_failed"
		return report
	}

	ownIndex := -1
	hasWrongOwn := false
	legacyRecords := make([]qq.PanelRecord, 0, 2)
	for i, rec := range before.Records {
		if rec.Panel.Remark == panelsOwnRemark {
			if rec.TargetType == qq.PanelTargetAll && rec.Scope == qq.PanelScopeGroup {
				if ownIndex < 0 {
					ownIndex = i
				}
			} else {
				hasWrongOwn = true
			}
		}
		if rec.Panel.Remark == panelsLegacyRemark && rec.Scope == qq.PanelScopeGroup {
			legacyRecords = append(legacyRecords, rec)
		}
	}

	plans := make([]legacyPanelPlan, 0, len(legacyRecords))
	for _, rec := range legacyRecords {
		merged, stats, mergeErr := mergeLegacyPanel(rec.Panel.Items, panelsGroupGames, panelsGroupLimit)
		if mergeErr != nil {
			report.Status = "error"
			report.Error = "panel_limit"
			return report
		}
		plans = append(plans, legacyPanelPlan{
			record:    rec,
			merged:    merged,
			added:     stats.added,
			missing:   stats.missing,
			retained:  stats.retained,
			remaining: stats.remaining,
			update:    apply && !panelsRawItemsEqual(rec.Panel.Items, merged),
		})
		report.LegacyOtherItems += stats.retained
	}
	report.LegacyPanels = len(plans)

	if ownIndex >= 0 {
		report.OwnStatus = "present"
		report.OwnItems = len(before.Records[ownIndex].Panel.Items)
	} else if hasWrongOwn {
		report.OwnStatus = "mismatch"
	} else {
		report.OwnStatus = "absent"
	}
	if !apply {
		for _, plan := range plans {
			report.LegacyMissing += plan.missing
		}
		return report
	}

	verified := false
	report.Verified = &verified
	report.OwnStatus = "unchanged"
	if hasWrongOwn && ownIndex < 0 {
		report.Status = "error"
		report.Error = "target_type_mismatch"
	}
	if err := ctx.Err(); err != nil {
		report.Status = "error"
		report.Error = panelsErrorCode(err)
		return report
	}

	ownID := ""
	if ownIndex >= 0 {
		rec := before.Records[ownIndex]
		ownID = rec.PanelID
		if !panelsRawItemsEqual(rec.Panel.Items, expected) {
			if _, err := api.UpdatePanel(ctx, ownID, qq.PanelPayload{
				Items: expected, Remark: panelsOwnRemark,
			}); err != nil {
				report.Status = "error"
				report.Error = panelsErrorCode(err)
			} else {
				report.OwnStatus = "updated"
			}
		}
	} else if !hasWrongOwn {
		createdID, err := api.CreatePanel(ctx, qq.PanelCreateRequest{
			Scope:      qq.PanelScopeGroup,
			TargetType: qq.PanelTargetAll,
			Panel: qq.PanelPayload{
				Items: expected, Remark: panelsOwnRemark,
			},
		})
		if err != nil {
			report.Status = "error"
			report.Error = panelsErrorCode(err)
			report.OwnStatus = "error"
		} else {
			ownID = createdID
			report.OwnStatus = "created"
		}
	} else {
		report.OwnStatus = "mismatch"
	}

	for i := range plans {
		plan := &plans[i]
		if plan.record.TargetType == qq.PanelTargetSpecific {
			detail, err := api.GetPanel(ctx, plan.record.PanelID)
			if err != nil {
				report.Status = "error"
				if report.Error == "" {
					report.Error = panelsErrorCode(err)
				}
			} else {
				plan.beforeGroups = append([]string(nil), detail.GroupOpenIDs...)
				plan.hasTargets = true
			}
		}
		if plan.update {
			if _, err := api.UpdatePanel(ctx, plan.record.PanelID, qq.PanelPayload{
				Items: plan.merged, Remark: panelsLegacyRemark,
			}); err != nil {
				report.Status = "error"
				if report.Error == "" {
					report.Error = panelsErrorCode(err)
				}
			} else {
				report.LegacyUpdated++
				report.LegacyAdded += plan.added
			}
		}
		report.LegacyMissing += plan.remaining
	}

	after, err := api.ListPanels(ctx, qq.PanelScopeGroup)
	if err != nil {
		report.Status = "error"
		if report.Error == "" {
			report.Error = "post_read_" + panelsErrorCode(err)
		}
		return report
	}
	report.PanelCount = len(after.Records)
	postByID := make(map[string]qq.PanelRecord, len(after.Records))
	for _, rec := range after.Records {
		postByID[rec.PanelID] = rec
	}
	ok := true
	if ownID != "" {
		rec, found := postByID[ownID]
		if !found || rec.Scope != qq.PanelScopeGroup || rec.TargetType != qq.PanelTargetAll ||
			rec.Panel.Remark != panelsOwnRemark || !panelsRawItemsEqual(rec.Panel.Items, expected) {
			ok = false
			if report.OwnStatus == "present" || report.OwnStatus == "unchanged" {
				report.OwnStatus = "verify_failed"
			}
		} else {
			report.OwnItems = len(rec.Panel.Items)
		}
	} else {
		ok = false
	}
	for _, plan := range plans {
		rec, found := postByID[plan.record.PanelID]
		if !found || rec.Panel.Remark != panelsLegacyRemark || rec.TargetType != plan.record.TargetType ||
			!panelsRawItemsContainAll(rec.Panel.Items, plan.merged) ||
			!panelCatalogPresent(rec.Panel.Items, panelsGroupGames) {
			ok = false
			if report.Error == "" {
				report.Error = "verify_failed"
			}
		}
		if plan.record.TargetType == qq.PanelTargetSpecific {
			detail, err := api.GetPanel(ctx, plan.record.PanelID)
			if err != nil || !plan.hasTargets || !sameStringMultiset(detail.GroupOpenIDs, plan.beforeGroups) {
				ok = false
				if report.Error == "" {
					if err != nil {
						report.Error = panelsErrorCode(err)
					} else {
						report.Error = "targets_changed"
					}
				}
			}
		}
	}
	if report.LegacyMissing > 0 {
		ok = false
		if report.Error == "" || report.Error == "verify_failed" {
			report.Error = "panel_limit"
		}
	}
	verified = ok
	if !ok && report.Status == "ok" {
		report.Status = "error"
		if report.Error == "" {
			report.Error = "verify_failed"
		}
	}
	return report
}

type panelMergeStats struct {
	added     int
	missing   int
	retained  int
	remaining int
}

func mergeLegacyPanel(existing []json.RawMessage, catalog []panelGameEntry, limit int) ([]json.RawMessage, panelMergeStats, error) {
	var stats panelMergeStats
	if len(existing) > limit {
		return nil, stats, errors.New("existing panel exceeds limit")
	}
	ours := panelGameSet(catalog)
	seen := make(map[string]bool, len(catalog))
	merged := make([]json.RawMessage, 0, limit)
	for _, raw := range existing {
		merged = append(merged, append(json.RawMessage(nil), raw...))
		var item qq.PanelItem
		if json.Unmarshal(raw, &item) == nil && item.Type == qq.PanelItemCommand {
			name := normalizePanelCommand(item.Name)
			if _, managed := ours[name]; managed {
				// Keep custom descriptions, permissions and unknown QQ fields.
				if bare := strings.TrimPrefix(name, "#"); item.Name != bare {
					var fields map[string]json.RawMessage
					if err := json.Unmarshal(raw, &fields); err != nil {
						return nil, stats, err
					}
					fields["name"], _ = json.Marshal(bare)
					updated, err := json.Marshal(fields)
					if err != nil {
						return nil, stats, err
					}
					merged[len(merged)-1] = updated
				}
				seen[name] = true
				continue
			}
		}
		stats.retained++
	}
	for _, entry := range catalog {
		name := normalizePanelCommand(entry.Name)
		if seen[name] {
			continue
		}
		stats.missing++
		if len(merged) >= limit {
			stats.remaining++
			continue
		}
		raw, err := encodePanelGameItem(entry, false)
		if err != nil {
			return nil, stats, err
		}
		merged = append(merged, raw)
		seen[name] = true
		stats.added++
	}
	return merged, stats, nil
}

func syncPanelsMenu(ctx context.Context, api panelsAPI, apply bool) panelsMenuReport {
	report := panelsMenuReport{
		Status:    "ok",
		ItemLimit: panelsMenuLimit,
	}
	before, err := api.GetMenu(ctx)
	if err != nil {
		report.Status = "error"
		report.Error = panelsErrorCode(err)
		return report
	}
	existing := []json.RawMessage(nil)
	if before.Menu != nil {
		existing = before.Menu.Items
	}
	merged, stats, err := mergeMenu(existing, panelsC2CGames, panelsMenuLimit)
	if err != nil {
		report.Status = "error"
		report.Error = "menu_limit"
		report.MenuItemCount = len(existing)
		report.OtherItems = countMenuOther(existing)
		report.GameItems = len(existing) - report.OtherItems
		report.RestWakeup = countRestWakeup(existing)
		return report
	}
	if !apply {
		report.MenuItemCount = len(existing)
		report.GameItems = len(existing) - stats.retained
		report.OtherItems = stats.retained
		report.RestWakeup = countRestWakeup(existing)
		return report
	}

	managed := panelGameSet(panelsC2CGames)
	updated := false
	if !panelsMenuItemsEqual(existing, merged, managed) {
		if _, err := api.UpdateMenu(ctx, merged); err != nil {
			report.Status = "error"
			report.Error = panelsErrorCode(err)
		} else {
			updated = true
		}
	}
	after, err := api.GetMenu(ctx)
	if err != nil {
		report.Status = "error"
		if report.Error == "" {
			report.Error = "post_read_" + panelsErrorCode(err)
		}
		return report
	}
	post := []json.RawMessage(nil)
	if after.Menu != nil {
		post = after.Menu.Items
	}
	report.MenuItemCount = len(post)
	report.OtherItems = countMenuOther(post)
	report.GameItems = len(post) - report.OtherItems
	report.RestWakeup = countRestWakeup(post)
	preserved := menuOtherItems(existing, managed)
	ok := len(post) <= panelsMenuLimit &&
		panelsMenuItemsEqual(post, merged, managed) &&
		panelsRawItemsContainAll(post, preserved)
	report.Verified = &ok
	if !ok {
		if report.Status == "ok" {
			report.Status = "error"
		}
		if report.Error == "" {
			report.Error = "verify_failed"
		}
	} else if updated {
		report.Status = "ok"
	}
	return report
}

func mergeMenu(existing []json.RawMessage, catalog []panelGameEntry, limit int) ([]json.RawMessage, panelMergeStats, error) {
	var stats panelMergeStats
	managed := panelGameSet(catalog)
	others := make([]json.RawMessage, 0, len(existing))
	for _, raw := range existing {
		if isManagedMenuGame(raw, managed) {
			continue
		}
		others = append(others, append(json.RawMessage(nil), raw...))
	}
	if len(others) > limit {
		return nil, stats, errors.New("existing menu exceeds limit")
	}
	stats.retained = len(others)
	merged := append(make([]json.RawMessage, 0, limit), others...)
	for _, entry := range catalog {
		stats.missing++
		if len(merged) >= limit {
			stats.remaining++
			continue
		}
		raw, err := encodePanelGameItem(entry, true)
		if err != nil {
			return nil, stats, err
		}
		merged = append(merged, raw)
		stats.added++
	}
	return merged, stats, nil
}

func panelsGameItems(catalog []panelGameEntry, limit int) ([]json.RawMessage, error) {
	out := make([]json.RawMessage, 0, len(catalog))
	for _, entry := range catalog {
		if len(out) >= limit {
			break
		}
		raw, err := encodePanelGameItem(entry, false)
		if err != nil {
			return nil, err
		}
		out = append(out, raw)
	}
	return out, nil
}

func encodePanelGameItem(entry panelGameEntry, menu bool) (json.RawMessage, error) {
	if menu {
		item := struct {
			Type        string `json:"type"`
			Name        string `json:"name"`
			SendMessage string `json:"send_message"`
		}{
			Type:        "send_message",
			Name:        panelClip(strings.TrimPrefix(entry.Name, "#"), panelsMenuNameMax),
			SendMessage: entry.Name,
		}
		return json.Marshal(item)
	}
	return json.Marshal(qq.PanelItem{
		Type: qq.PanelItemCommand,
		Name: panelClip(entry.Name, panelsNameLimit),
		Desc: panelClip(entry.Desc, panelsDescLimit),
	})
}

func panelClip(text string, limit int) string {
	var b strings.Builder
	used := 0
	for _, r := range text {
		cost := 1
		if r > 0x7f {
			cost = 2
		}
		if used+cost > limit {
			break
		}
		b.WriteRune(r)
		used += cost
	}
	return b.String()
}

func panelCatalogNames(catalog []panelGameEntry) []string {
	out := make([]string, 0, len(catalog))
	for _, entry := range catalog {
		out = append(out, entry.Name)
	}
	return out
}

func panelGameSet(catalog []panelGameEntry) map[string]struct{} {
	out := make(map[string]struct{}, len(catalog))
	for _, entry := range catalog {
		out[normalizePanelCommand(entry.Name)] = struct{}{}
	}
	return out
}

func normalizePanelCommand(raw string) string {
	name := strings.TrimSpace(raw)
	for strings.HasPrefix(name, "/") {
		name = strings.TrimPrefix(name, "/")
	}
	if name != "" && !strings.HasPrefix(name, "#") {
		name = "#" + name
	}
	return name
}

func isManagedMenuGame(raw json.RawMessage, managed map[string]struct{}) bool {
	var item struct {
		Type        string `json:"type"`
		SendMessage string `json:"send_message"`
	}
	if json.Unmarshal(raw, &item) != nil || item.Type != "send_message" {
		return false
	}
	_, ok := managed[normalizePanelCommand(item.SendMessage)]
	return ok
}

func countMenuOther(items []json.RawMessage) int {
	return len(menuOtherItems(items, panelGameSet(panelsC2CGames)))
}

func menuOtherItems(items []json.RawMessage, managed map[string]struct{}) []json.RawMessage {
	out := make([]json.RawMessage, 0, len(items))
	for _, raw := range items {
		if !isManagedMenuGame(raw, managed) {
			out = append(out, raw)
		}
	}
	return out
}

func countRestWakeup(items []json.RawMessage) int {
	count := 0
	for _, raw := range items {
		var item struct {
			Type        string `json:"type"`
			SendMessage string `json:"send_message"`
		}
		if json.Unmarshal(raw, &item) != nil || item.Type != "send_message" {
			continue
		}
		switch normalizePanelCommand(item.SendMessage) {
		case "#rest", "#resume":
			count++
		}
	}
	return count
}

func panelCatalogPresent(items []json.RawMessage, catalog []panelGameEntry) bool {
	seen := make(map[string]struct{}, len(items))
	for _, raw := range items {
		var item qq.PanelItem
		if json.Unmarshal(raw, &item) == nil && item.Type == qq.PanelItemCommand {
			seen[normalizePanelCommand(item.Name)] = struct{}{}
		}
	}
	for _, entry := range catalog {
		if _, ok := seen[normalizePanelCommand(entry.Name)]; !ok {
			return false
		}
	}
	return true
}

func panelsRawItemsEqual(a, b []json.RawMessage) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !panelRawJSONEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

func panelsMenuItemsEqual(a, b []json.RawMessage, managed map[string]struct{}) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		ag, aok := menuGameSemantics(a[i], managed)
		bg, bok := menuGameSemantics(b[i], managed)
		if aok || bok {
			if !aok || !bok || ag != bg {
				return false
			}
			continue
		}
		if !panelRawJSONEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

type panelMenuGameSemantics struct {
	Type        string `json:"type"`
	Name        string `json:"name"`
	SendMessage string `json:"send_message"`
}

func menuGameSemantics(raw json.RawMessage, managed map[string]struct{}) (panelMenuGameSemantics, bool) {
	var item panelMenuGameSemantics
	if json.Unmarshal(raw, &item) != nil || item.Type != "send_message" {
		return panelMenuGameSemantics{}, false
	}
	if _, ok := managed[normalizePanelCommand(item.SendMessage)]; !ok {
		return panelMenuGameSemantics{}, false
	}
	return item, true
}

func panelsRawItemsContainAll(haystack, needles []json.RawMessage) bool {
	have := make(map[string]int, len(haystack))
	for _, raw := range haystack {
		if key, ok := canonicalPanelJSON(raw); ok {
			have[key]++
		}
	}
	for _, raw := range needles {
		key, ok := canonicalPanelJSON(raw)
		if !ok || have[key] == 0 {
			return false
		}
		have[key]--
	}
	return true
}

func panelRawJSONEqual(a, b json.RawMessage) bool {
	ak, aok := canonicalPanelJSON(a)
	bk, bok := canonicalPanelJSON(b)
	return aok && bok && ak == bk
}

func canonicalPanelJSON(raw json.RawMessage) (string, bool) {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return "", false
	}
	out, err := json.Marshal(value)
	if err != nil {
		return "", false
	}
	return string(out), true
}

func sameStringMultiset(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	counts := make(map[string]int, len(a))
	for _, v := range a {
		counts[v]++
	}
	for _, v := range b {
		counts[v]--
		if counts[v] < 0 {
			return false
		}
	}
	for _, n := range counts {
		if n != 0 {
			return false
		}
	}
	return true
}

func panelsErrorCode(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if errors.Is(err, context.Canceled) {
		return "canceled"
	}
	var apiErr *qq.APIError
	if errors.As(err, &apiErr) {
		if apiErr.Code != 0 {
			return "qq_" + itoa(apiErr.Code)
		}
		if apiErr.HTTPStatus != 0 {
			return "http_" + itoa(apiErr.HTTPStatus)
		}
		if strings.HasPrefix(apiErr.Message, "decode ") {
			return "qq_decode"
		}
		if apiErr.Err != nil {
			return "network"
		}
		return "qq_api"
	}
	return "local"
}

func itoa(v int) string {
	var buf [20]byte
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
