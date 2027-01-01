package qq

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestListPanelsPaginatesAndGetsDetail(t *testing.T) {
	fake := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, _ []byte) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v2/panels":
			q := r.URL.Query()
			if q.Get("scope") != PanelScopeGroup || q.Get("limit") != "50" {
				t.Fatalf("list query = %v", q)
			}
			switch q.Get("cursor") {
			case "":
				writeJSON(w, http.StatusOK, `{"records":[{"panel_id":"p_secret_1","scope":"group","target_type":"all","panel":{"items":[{"type":"command","name":"#游乐场","desc":"菜单"}],"remark":"lilith-bot games"}}],"next_cursor":"next","is_end":false}`)
			case "next":
				writeJSON(w, http.StatusOK, `{"records":[{"panel_id":"p_secret_2","scope":"group","target_type":"specific","panel":{"items":[],"remark":"other"}}],"next_cursor":"","is_end":true}`)
			default:
				t.Fatalf("unexpected cursor %q", q.Get("cursor"))
			}
		case r.Method == http.MethodGet && r.URL.Path == "/v2/panels/p_group":
			writeJSON(w, http.StatusOK, `{"panel_id":"p_group","scope":"group","target_type":"specific","panel":{"items":[],"remark":"dsh-qq commands"},"group_openids":["secret_group"]}`)
		default:
			http.NotFound(w, r)
		}
	})
	api := fake.newAPI()
	list, err := api.ListPanels(context.Background(), PanelScopeGroup)
	if err != nil {
		t.Fatalf("ListPanels: %v", err)
	}
	if len(list.Records) != 2 || list.Records[0].PanelID != "p_secret_1" || list.Records[1].PanelID != "p_secret_2" {
		t.Fatalf("records = %+v", list.Records)
	}
	detail, err := api.GetPanel(context.Background(), "p_group")
	if err != nil {
		t.Fatalf("GetPanel: %v", err)
	}
	if len(detail.GroupOpenIDs) != 1 || detail.GroupOpenIDs[0] != "secret_group" {
		t.Fatalf("group_openids = %v", detail.GroupOpenIDs)
	}
	reqs := fake.apiRequests()
	if len(reqs) != 3 || !headerHasToken(reqs[0]) {
		t.Fatalf("requests = %d", len(reqs))
	}
	if reqs[1].Path != "/v2/panels" || reqs[2].Path != "/v2/panels/p_group" {
		t.Fatalf("unexpected list requests: %+v", reqs[:2])
	}
}

func TestPanelsCreateUpdateAndMenuPreserveRawItems(t *testing.T) {
	rawUnknown := `{"type":"link","name":"外部","link":"https://example.com","extra":{"keep":true}}`
	var createdBody map[string]any
	var updateBody map[string]any
	var menuBody map[string]any
	fake := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v2/panels":
			createdBody = decodeBodyMap(t, body)
			writeJSON(w, http.StatusOK, `{"panel_id":"p_new"}`)
		case r.Method == http.MethodPut && r.URL.Path == "/v2/panels/p_new":
			updateBody = decodeBodyMap(t, body)
			writeJSON(w, http.StatusOK, `{"version":2}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v2/menu":
			writeJSON(w, http.StatusOK, `{"version":1,"menu":{"items":[`+rawUnknown+`]}}`)
		case r.Method == http.MethodPut && r.URL.Path == "/v2/menu":
			menuBody = decodeBodyMap(t, body)
			writeJSON(w, http.StatusOK, `{"version":2}`)
		default:
			http.NotFound(w, r)
		}
	})
	api := fake.newAPI()
	item := json.RawMessage(`{"type":"command","name":"#游乐场","desc":"菜单"}`)
	id, err := api.CreatePanel(context.Background(), PanelCreateRequest{
		Scope: PanelScopeGroup, TargetType: PanelTargetAll,
		Panel: PanelPayload{Items: []json.RawMessage{item}, Remark: "lilith-bot games"},
	})
	if err != nil || id != "p_new" {
		t.Fatalf("CreatePanel id=%q err=%v", id, err)
	}
	if createdBody["scope"] != "group" || createdBody["target_type"] != "all" {
		t.Fatalf("create body = %v", createdBody)
	}
	version, err := api.UpdatePanel(context.Background(), id, PanelPayload{
		Items: []json.RawMessage{item}, Remark: "lilith-bot games", Version: 99,
	})
	if err != nil || version != 2 {
		t.Fatalf("UpdatePanel version=%d err=%v", version, err)
	}
	panel := updateBody["panel"].(map[string]any)
	if _, hasVersion := panel["version"]; hasVersion {
		t.Fatalf("update sent stale version: %v", panel)
	}

	menu, err := api.GetMenu(context.Background())
	if err != nil || menu.Menu == nil || len(menu.Menu.Items) != 1 {
		t.Fatalf("GetMenu = %+v err=%v", menu, err)
	}
	version, err = api.UpdateMenu(context.Background(), append(menu.Menu.Items, json.RawMessage(item)))
	if err != nil || version != 2 {
		t.Fatalf("UpdateMenu version=%d err=%v", version, err)
	}
	items := menuBody["menu"].(map[string]any)["items"].([]any)
	first := items[0].(map[string]any)
	if first["link"] != "https://example.com" || first["extra"].(map[string]any)["keep"] != true {
		t.Fatalf("unknown link fields were dropped: %v", first)
	}
}

func TestListPanelsRejectsInvalidScope(t *testing.T) {
	fake := newFakeQQ(t, nil)
	if _, err := fake.newAPI().ListPanels(context.Background(), "bad"); err == nil {
		t.Fatal("expected invalid scope error")
	}
	if len(fake.apiRequests()) != 0 || fake.tokenCallCount() != 0 {
		t.Fatal("invalid scope reached the network")
	}
}
