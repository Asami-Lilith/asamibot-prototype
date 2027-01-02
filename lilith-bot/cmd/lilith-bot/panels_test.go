package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"lilith-bot/internal/qq"
)

type panelsFakeServer struct {
	t  *testing.T
	mu sync.Mutex

	panels       map[string]qq.PanelRecord
	groupTarget  map[string][]string
	menu         []json.RawMessage
	menuVersion  int64
	menuDefaults bool
	writes       []string
	menuReads    int
	panelReads   int
}

func panelsWriteJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func newPanelsFakeServer(t *testing.T) (*panelsFakeServer, *httptest.Server) {
	t.Helper()
	f := &panelsFakeServer{
		t:           t,
		panels:      map[string]qq.PanelRecord{},
		groupTarget: map[string][]string{},
		menuVersion: 1,
	}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	return f, srv
}

func (f *panelsFakeServer) addPanel(id string, rec qq.PanelRecord, targets []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.panels[id] = rec
	if targets != nil {
		f.groupTarget[id] = append([]string(nil), targets...)
	}
}

func (f *panelsFakeServer) setMenu(items ...json.RawMessage) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.menu = append([]json.RawMessage(nil), items...)
}

func (f *panelsFakeServer) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	_ = r.Body.Close()
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/token" {
		_, _ = io.WriteString(w, `{"access_token":"token_secret_value","expires_in":"7200"}`)
		return
	}
	if !strings.HasPrefix(r.Header.Get("Authorization"), "QQBot ") {
		panelsWriteJSON(w, http.StatusUnauthorized, `{"code":401,"message":"missing token"}`)
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/v2/panels":
		if r.URL.Query().Get("scope") != qq.PanelScopeGroup {
			panelsWriteJSON(w, http.StatusBadRequest, `{"err_code":40030011,"message":"bad scope"}`)
			return
		}
		f.panelReads++
		records := make([]qq.PanelRecord, 0, len(f.panels))
		for _, rec := range f.panels {
			records = append(records, rec)
		}
		panelsWriteJSON(w, http.StatusOK, mustPanelsJSON(f.t, qq.PanelList{Records: records, IsEnd: true}))
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v2/panels/"):
		id := strings.TrimPrefix(r.URL.Path, "/v2/panels/")
		rec, ok := f.panels[id]
		if !ok {
			panelsWriteJSON(w, http.StatusBadRequest, `{"err_code":40030006,"message":"id leaked"}`)
			return
		}
		detail := qq.PanelDetail{PanelRecord: rec, GroupOpenIDs: append([]string(nil), f.groupTarget[id]...)}
		panelsWriteJSON(w, http.StatusOK, mustPanelsJSON(f.t, detail))
	case r.Method == http.MethodPost && r.URL.Path == "/v2/panels":
		var req qq.PanelCreateRequest
		if err := json.Unmarshal(body, &req); err != nil {
			f.t.Errorf("decode create: %v", err)
			panelsWriteJSON(w, http.StatusBadRequest, `{"err_code":40030001}`)
			return
		}
		id := "p_created_secret"
		f.panels[id] = qq.PanelRecord{
			PanelID: id, Scope: req.Scope, TargetType: req.TargetType, Panel: req.Panel,
		}
		if len(req.GroupOpenIDs) > 0 {
			f.groupTarget[id] = append([]string(nil), req.GroupOpenIDs...)
		}
		f.writes = append(f.writes, "POST /v2/panels")
		panelsWriteJSON(w, http.StatusOK, `{"panel_id":"p_created_secret"}`)
	case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/v2/panels/"):
		id := strings.TrimPrefix(r.URL.Path, "/v2/panels/")
		rec, ok := f.panels[id]
		if !ok {
			panelsWriteJSON(w, http.StatusBadRequest, `{"err_code":40030006,"message":"p_legacy_secret"}`)
			return
		}
		var req struct {
			Panel qq.PanelPayload `json:"panel"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			f.t.Errorf("decode update: %v", err)
			panelsWriteJSON(w, http.StatusBadRequest, `{"err_code":40030001}`)
			return
		}
		rec.Panel = req.Panel
		f.panels[id] = rec
		f.writes = append(f.writes, "PUT /v2/panels/"+id)
		panelsWriteJSON(w, http.StatusOK, `{"version":2}`)
	case r.Method == http.MethodGet && r.URL.Path == "/v2/menu":
		f.menuReads++
		resp := qq.MenuResponse{Version: f.menuVersion}
		if f.menu != nil {
			items := append([]json.RawMessage(nil), f.menu...)
			if f.menuDefaults {
				managed := panelGameSet(panelsC2CGames)
				for i, raw := range items {
					if _, ok := menuGameSemantics(raw, managed); ok {
						var item map[string]any
						if json.Unmarshal(raw, &item) == nil {
							item["desc"] = ""
							item["is_admin"] = false
							items[i] = json.RawMessage(mustPanelsJSON(f.t, item))
						}
					}
				}
			}
			resp.Menu = &qq.MenuPayload{Items: items}
		}
		panelsWriteJSON(w, http.StatusOK, mustPanelsJSON(f.t, resp))
	case r.Method == http.MethodPut && r.URL.Path == "/v2/menu":
		var req struct {
			Menu qq.MenuPayload `json:"menu"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			f.t.Errorf("decode menu: %v", err)
			panelsWriteJSON(w, http.StatusBadRequest, `{"err_code":40030001}`)
			return
		}
		f.menu = append([]json.RawMessage(nil), req.Menu.Items...)
		f.menuVersion++
		f.writes = append(f.writes, "PUT /v2/menu")
		panelsWriteJSON(w, http.StatusOK, `{"version":2}`)
	default:
		http.NotFound(w, r)
	}
}

func mustPanelsJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal fake response: %v", err)
	}
	return string(raw)
}

func writePanelsTestConfig(t *testing.T, apiBase string) string {
	t.Helper()
	dir := t.TempDir()
	env := filepath.Join(dir, "empty.env")
	if err := os.WriteFile(env, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := map[string]any{
		"mode": "agent", "dataDir": "data", "envFile": env, "skillsDir": "skills",
		"bots": []any{map[string]any{
			"id": "bot_secret_id", "name": "secret bot name",
			"appId": "app_secret_id", "secret": "client_secret_value",
		}},
		"agent": map[string]any{
			"baseURL": "http://127.0.0.1:1/v1", "model": "panels-test", "apiKey": "agent_key_secret",
		},
		"gateway": map[string]any{
			"apiBase": apiBase, "tokenURL": apiBase + "/token",
			"userAgent": "panels-test/1.0", "sendTimeoutMs": 2000, "tokenTimeoutMs": 2000,
		},
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertPanelsOutputSafe(t *testing.T, output string) {
	t.Helper()
	for _, forbidden := range []string{
		"bot_secret_id", "app_secret_id", "client_secret_value", "token_secret_value",
		"p_created_secret", "p_own_secret", "p_legacy_secret", "p_other_secret",
		"secret_group_one", "secret_group_two", "#rest", "#resume", "外部链接",
	} {
		if strings.Contains(output, forbidden) {
			t.Fatalf("output leaked %q: %s", forbidden, output)
		}
	}
	if strings.Contains(strings.ReplaceAll(output, "#角色卡", ""), "#角色") {
		t.Fatalf("output leaked legacy role command: %s", output)
	}
}

func decodePanelsOutput(t *testing.T, raw []byte) panelsOutput {
	t.Helper()
	var out panelsOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode CLI output %q: %v", raw, err)
	}
	return out
}

func TestCmdPanelsDefaultIsReadOnlyAndRedacted(t *testing.T) {
	fake, srv := newPanelsFakeServer(t)
	fake.addPanel("p_own_secret", qq.PanelRecord{
		PanelID: "p_own_secret", Scope: qq.PanelScopeGroup, TargetType: qq.PanelTargetAll,
		Panel: qq.PanelPayload{Items: []json.RawMessage{json.RawMessage(`{"type":"command","name":"#游乐场","desc":"旧菜单"}`)}, Remark: panelsOwnRemark},
	}, nil)
	fake.addPanel("p_legacy_secret", qq.PanelRecord{
		PanelID: "p_legacy_secret", Scope: qq.PanelScopeGroup, TargetType: qq.PanelTargetSpecific,
		Panel: qq.PanelPayload{Items: []json.RawMessage{
			json.RawMessage(`{"type":"command","name":"#rest","desc":"休眠"}`),
			json.RawMessage(`{"type":"command","name":"#resume","desc":"唤醒"}`),
			json.RawMessage(`{"type":"command","name":"#角色","desc":"角色"}`),
			json.RawMessage(`{"type":"link","name":"外部链接","link":"https://example.com"}`),
		}, Remark: panelsLegacyRemark},
	}, []string{"secret_group_one"})
	fake.setMenu(
		json.RawMessage(`{"type":"send_message","name":"休眠","send_message":"#rest"}`),
		json.RawMessage(`{"type":"send_message","name":"唤醒","send_message":"#resume"}`),
		json.RawMessage(`{"type":"send_message","name":"角色","send_message":"#角色"}`),
		json.RawMessage(`{"type":"link","name":"外部链接","link":"https://example.com"}`),
	)
	cfg := writePanelsTestConfig(t, srv.URL)
	var buf bytes.Buffer
	if err := cmdPanels([]string{"-config", cfg}, &buf); err != nil {
		t.Fatalf("cmdPanels: %v", err)
	}
	text := buf.String()
	assertPanelsOutputSafe(t, text)
	out := decodePanelsOutput(t, buf.Bytes())
	if out.Mode != "read" || out.Status != "ok" || out.BotCount != 1 || len(out.Bots) != 1 {
		t.Fatalf("output = %+v", out)
	}
	grp := out.Bots[0].Group
	if grp == nil || grp.OwnStatus != "present" || grp.OwnItems != 1 || grp.LegacyPanels != 1 ||
		grp.LegacyOtherItems != 4 || grp.LegacyMissing != 17 {
		t.Fatalf("group report = %+v", grp)
	}
	c2c := out.Bots[0].C2C
	if c2c == nil || c2c.MenuItemCount != 4 || c2c.OtherItems != 4 || c2c.RestWakeup != 2 {
		t.Fatalf("c2c report = %+v", c2c)
	}
	if len(out.GroupCommands) != 17 || len(out.C2CCommands) != 15 {
		t.Fatalf("command names = %d/%d", len(out.GroupCommands), len(out.C2CCommands))
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.writes) != 0 {
		t.Fatalf("read-only command wrote: %v", fake.writes)
	}
	if fake.panelReads != 1 || fake.menuReads != 1 {
		t.Fatalf("reads panels=%d menu=%d", fake.panelReads, fake.menuReads)
	}
}

func TestCmdPanelsApplyCreatesOwnAndPreservesLegacyAndMenu(t *testing.T) {
	fake, srv := newPanelsFakeServer(t)
	fake.addPanel("p_legacy_secret", qq.PanelRecord{
		PanelID: "p_legacy_secret", Scope: qq.PanelScopeGroup, TargetType: qq.PanelTargetSpecific,
		Panel: qq.PanelPayload{Items: []json.RawMessage{
			json.RawMessage(`{"type":"command","name":"#rest","desc":"休眠"}`),
			json.RawMessage(`{"type":"command","name":"#resume","desc":"唤醒"}`),
			json.RawMessage(`{"type":"command","name":"#角色","desc":"角色"}`),
		}, Remark: panelsLegacyRemark},
	}, []string{"secret_group_one", "secret_group_two"})
	fake.addPanel("p_other_secret", qq.PanelRecord{
		PanelID: "p_other_secret", Scope: qq.PanelScopeGroup, TargetType: qq.PanelTargetAll,
		Panel: qq.PanelPayload{Items: []json.RawMessage{json.RawMessage(`{"type":"command","name":"#外部","desc":"不要改"}`)}, Remark: "other-project"},
	}, nil)
	fake.setMenu(
		json.RawMessage(`{"type":"send_message","name":"休眠","send_message":"#rest"}`),
		json.RawMessage(`{"type":"send_message","name":"唤醒","send_message":"#resume"}`),
		json.RawMessage(`{"type":"send_message","name":"角色","send_message":"#角色"}`),
		json.RawMessage(`{"type":"link","name":"外部链接","link":"https://example.com","extra":{"keep":true}}`),
	)
	cfg := writePanelsTestConfig(t, srv.URL)
	var buf bytes.Buffer
	if err := cmdPanels([]string{"-config", cfg, "-scope", "all", "-apply"}, &buf); err != nil {
		t.Fatalf("cmdPanels: %v", err)
	}
	text := buf.String()
	assertPanelsOutputSafe(t, text)
	out := decodePanelsOutput(t, buf.Bytes())
	if out.Mode != "apply" || out.Status != "ok" {
		t.Fatalf("output = %+v", out)
	}
	grp := out.Bots[0].Group
	if grp == nil || grp.Status != "ok" || grp.OwnStatus != "created" || grp.OwnItems != 17 ||
		grp.LegacyPanels != 1 || grp.LegacyOtherItems != 3 || grp.LegacyAdded != 17 ||
		grp.LegacyUpdated != 1 || grp.LegacyMissing != 0 || grp.Verified == nil || !*grp.Verified {
		t.Fatalf("group report = %+v", grp)
	}
	c2c := out.Bots[0].C2C
	if c2c == nil || c2c.Status != "ok" || c2c.MenuItemCount != 10 || c2c.GameItems != 6 ||
		c2c.OtherItems != 4 || c2c.RestWakeup != 2 || c2c.Verified == nil || !*c2c.Verified {
		t.Fatalf("c2c report = %+v", c2c)
	}

	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.panels) != 3 {
		t.Fatalf("panel count = %d", len(fake.panels))
	}
	own := fake.panels["p_created_secret"]
	if own.TargetType != qq.PanelTargetAll || own.Scope != qq.PanelScopeGroup ||
		own.Panel.Remark != panelsOwnRemark || len(own.Panel.Items) != 17 {
		t.Fatalf("own panel = %+v", own)
	}
	legacy := fake.panels["p_legacy_secret"]
	if legacy.Panel.Remark != panelsLegacyRemark || len(legacy.Panel.Items) != 20 ||
		!panelsRawItemsEqual(legacy.Panel.Items[:3], []json.RawMessage{
			json.RawMessage(`{"type":"command","name":"#rest","desc":"休眠"}`),
			json.RawMessage(`{"type":"command","name":"#resume","desc":"唤醒"}`),
			json.RawMessage(`{"type":"command","name":"#角色","desc":"角色"}`),
		}) {
		t.Fatalf("legacy panel = %+v", legacy)
	}
	if !sameStringMultiset(fake.groupTarget["p_legacy_secret"], []string{"secret_group_one", "secret_group_two"}) {
		t.Fatal("legacy targets changed")
	}
	other := fake.panels["p_other_secret"]
	if other.Panel.Remark != "other-project" || len(other.Panel.Items) != 1 {
		t.Fatalf("unrelated panel changed: %+v", other)
	}
	if len(fake.menu) != 10 {
		t.Fatalf("menu items = %d", len(fake.menu))
	}
	if countRestWakeup(fake.menu) != 2 || countMenuOther(fake.menu) != 4 {
		t.Fatalf("menu preservation failed: %s", mustPanelsJSON(t, fake.menu))
	}
}

func TestCmdPanelsScopeIsolation(t *testing.T) {
	fake, srv := newPanelsFakeServer(t)
	fake.setMenu(json.RawMessage(`{"type":"send_message","name":"休眠","send_message":"#rest"}`))
	cfg := writePanelsTestConfig(t, srv.URL)
	var buf bytes.Buffer
	if err := cmdPanels([]string{"-config", cfg, "-scope", "c2c", "-apply"}, &buf); err != nil {
		t.Fatalf("cmdPanels c2c: %v", err)
	}
	out := decodePanelsOutput(t, buf.Bytes())
	if out.Bots[0].Group != nil || out.Bots[0].C2C == nil || out.Bots[0].C2C.MenuItemCount != 10 {
		t.Fatalf("c2c-only output = %+v", out)
	}
	fake.mu.Lock()
	if fake.panelReads != 0 || len(fake.writes) != 1 || fake.writes[0] != "PUT /v2/menu" {
		fake.mu.Unlock()
		t.Fatalf("c2c-only unexpectedly touched panels")
	}
	fake.mu.Unlock()

	buf.Reset()
	fake.mu.Lock()
	fake.writes = nil
	fake.mu.Unlock()
	if err := cmdPanels([]string{"-config", cfg, "-scope", "group", "-apply"}, &buf); err != nil {
		t.Fatalf("cmdPanels group: %v", err)
	}
	out = decodePanelsOutput(t, buf.Bytes())
	if out.Bots[0].Group == nil || out.Bots[0].C2C != nil {
		t.Fatalf("group-only output = %+v", out)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.menuReads != 2 || len(fake.writes) != 1 || fake.writes[0] != "POST /v2/panels" {
		t.Fatalf("group-only unexpectedly touched menu: reads=%d writes=%v", fake.menuReads, fake.writes)
	}
}

func TestCmdPanelsC2CSemanticVerifyAndIdempotent(t *testing.T) {
	fake, srv := newPanelsFakeServer(t)
	fake.menuDefaults = true
	fake.setMenu(
		json.RawMessage(`{"type":"send_message","name":"休眠","send_message":"#rest"}`),
		json.RawMessage(`{"type":"send_message","name":"唤醒","send_message":"#resume"}`),
	)
	cfg := writePanelsTestConfig(t, srv.URL)
	var buf bytes.Buffer
	if err := cmdPanels([]string{"-config", cfg, "-scope", "c2c", "-apply"}, &buf); err != nil {
		t.Fatalf("first cmdPanels: %v\n%s", err, buf.String())
	}
	out := decodePanelsOutput(t, buf.Bytes())
	c2c := out.Bots[0].C2C
	if c2c == nil || c2c.Status != "ok" || c2c.Verified == nil || !*c2c.Verified ||
		c2c.MenuItemCount != 10 || c2c.GameItems != 8 || c2c.OtherItems != 2 || c2c.RestWakeup != 2 {
		t.Fatalf("first c2c report = %+v", c2c)
	}
	fake.mu.Lock()
	if len(fake.writes) != 1 || fake.writes[0] != "PUT /v2/menu" {
		fake.mu.Unlock()
		t.Fatalf("first writes = %v", fake.writes)
	}
	fake.mu.Unlock()

	buf.Reset()
	if err := cmdPanels([]string{"-config", cfg, "-scope", "c2c", "-apply"}, &buf); err != nil {
		t.Fatalf("second cmdPanels: %v\n%s", err, buf.String())
	}
	out = decodePanelsOutput(t, buf.Bytes())
	c2c = out.Bots[0].C2C
	if c2c == nil || c2c.Status != "ok" || c2c.Verified == nil || !*c2c.Verified {
		t.Fatalf("second c2c report = %+v", c2c)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.writes) != 1 {
		t.Fatalf("second sync repeated PUT: %v", fake.writes)
	}
	if fake.menuReads != 4 {
		t.Fatalf("menu reads = %d", fake.menuReads)
	}
}

func TestPanelsMenuItemsEqualSemantics(t *testing.T) {
	managed := panelGameSet(panelsC2CGames)
	game := json.RawMessage(`{"type":"send_message","name":"游乐场","send_message":"#游乐场"}`)
	gameDefaults := json.RawMessage(`{"desc":"","is_admin":false,"name":"游乐场","send_message":"#游乐场","type":"send_message"}`)
	gameChanged := json.RawMessage(`{"desc":"","is_admin":false,"name":"改","send_message":"#游乐场","type":"send_message"}`)
	other := json.RawMessage(`{"type":"send_message","name":"休眠","send_message":"#rest"}`)
	otherExtra := json.RawMessage(`{"type":"send_message","name":"休眠","send_message":"#rest","is_admin":false}`)

	if !panelsMenuItemsEqual([]json.RawMessage{other, game}, []json.RawMessage{other, gameDefaults}, managed) {
		t.Fatal("managed game default fields should be ignored")
	}
	if panelsMenuItemsEqual([]json.RawMessage{other, gameChanged}, []json.RawMessage{other, gameDefaults}, managed) {
		t.Fatal("managed game semantic name change should fail")
	}
	if panelsMenuItemsEqual([]json.RawMessage{otherExtra, game}, []json.RawMessage{other, gameDefaults}, managed) {
		t.Fatal("unmanaged item default fields must remain strict")
	}
}

func TestMergeLegacyPanelPreservesRawAndAvoidsDuplicates(t *testing.T) {
	existing := []json.RawMessage{
		json.RawMessage(`{"type":"command","name":"#rest","desc":"休眠"}`),
		json.RawMessage(`{"type":"command","name":"#雾港","desc":"自定义描述","only_admin":true}`),
		json.RawMessage(`{"type":"link","name":"外部链接","link":"https://example.com","extra":{"keep":true}}`),
	}
	merged, stats, err := mergeLegacyPanel(existing, panelsGroupGames, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(merged) != 19 || stats.added != 16 || stats.retained != 2 || stats.remaining != 0 {
		t.Fatalf("len=%d stats=%+v", len(merged), stats)
	}
	var custom qq.PanelItem
	if err := json.Unmarshal(merged[1], &custom); err != nil {
		t.Fatal(err)
	}
	if custom.Name != "雾港" || custom.Desc != "自定义描述" || !custom.OnlyAdmin {
		t.Fatalf("existing managed item was overwritten: %+v", custom)
	}
	if !panelRawJSONEqual(merged[2], existing[2]) {
		t.Fatal("unrelated link payload changed")
	}
}

func TestPanelsDollCatalogAddsOnlyGroupItems(t *testing.T) {
	if len(panelsGroupGames) != 17 || len(panelsC2CGames) != 15 {
		t.Fatalf("catalog sizes = %d/%d", len(panelsGroupGames), len(panelsC2CGames))
	}
	group := panelGameSet(panelsGroupGames)
	for _, name := range []string{"#捏人", "#角色卡"} {
		if _, ok := group[normalizePanelCommand(name)]; !ok {
			t.Fatalf("group catalog missing %s", name)
		}
	}
	c2c := panelCatalogNames(panelsC2CGames)
	for _, name := range c2c {
		if name == "#捏人" || name == "#角色卡" {
			t.Fatalf("C2C catalog changed: %v", c2c)
		}
	}
	if normalizePanelCommand("#角色") == normalizePanelCommand("#角色卡") ||
		normalizePanelCommand("#角色卡") != "#角色卡" {
		t.Fatal("role-card command normalization is not exact")
	}
}

func TestMergeMenuPreservesOtherItemsAndHonorsLimit(t *testing.T) {
	existing := []json.RawMessage{
		json.RawMessage(`{"type":"send_message","name":"休眠","send_message":"#rest"}`),
		json.RawMessage(`{"type":"send_message","name":"唤醒","send_message":"#resume"}`),
		json.RawMessage(`{"type":"send_message","name":"角色","send_message":"#角色"}`),
		json.RawMessage(`{"type":"send_message","name":"旧雾港","send_message":"#雾港"}`),
		json.RawMessage(`{"type":"link","name":"外部链接","link":"https://example.com","extra":true}`),
	}
	merged, stats, err := mergeMenu(existing, panelsC2CGames, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(merged) != 10 || stats.retained != 4 || stats.added != 6 {
		t.Fatalf("len=%d stats=%+v", len(merged), stats)
	}
	if countRestWakeup(merged) != 2 || countMenuOther(merged) != 4 {
		t.Fatalf("merged menu lost non-project items: %s", mustPanelsJSON(t, merged))
	}
	over := make([]json.RawMessage, 11)
	for i := range over {
		over[i] = json.RawMessage(`{"type":"link","name":"x","link":"https://example.com"}`)
	}
	if _, _, err := mergeMenu(over, panelsC2CGames, 10); err == nil {
		t.Fatal("expected menu limit error")
	}
}

func TestPanelsErrorCodeDoesNotLeakAPIDetails(t *testing.T) {
	err := &qq.APIError{
		HTTPStatus: 400, Code: 40030013, Message: "secret group id",
		TraceID: "secret_trace", Body: "secret_body", Err: io.ErrUnexpectedEOF,
	}
	if got := panelsErrorCode(err); got != "qq_40030013" {
		t.Fatalf("code = %q", got)
	}
}

func TestGroupPanelNamesAreBare(t *testing.T) {
	for _, entry := range panelsGroupGames {
		if strings.HasPrefix(entry.Name, "#") || strings.HasPrefix(entry.Name, "/") {
			t.Fatal(entry.Name)
		}
	}
}
