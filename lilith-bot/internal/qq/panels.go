package qq

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
)

const (
	PanelScopeC2C     = "c2c"
	PanelScopeGroup   = "group"
	PanelScopeChannel = "channel"
	PanelScopeDM      = "dm"

	PanelTargetAll      = "all"
	PanelTargetSpecific = "specific"

	PanelItemCommand = "command"
	PanelItemLink    = "link"
)

const panelListLimit = 50

// PanelItem is the documented QQ panel element shape. Raw panel payloads are
// retained by the list/get types so updates preserve fields this runtime does
// not yet need to understand.
type PanelItem struct {
	Type      string `json:"type,omitempty"`
	Name      string `json:"name,omitempty"`
	Desc      string `json:"desc,omitempty"`
	OnlyAdmin bool   `json:"only_admin,omitempty"`
	Link      string `json:"link,omitempty"`
}

// PanelPayload is both an API response object and the body used for updates.
type PanelPayload struct {
	Items   []json.RawMessage `json:"items,omitempty"`
	Remark  string            `json:"remark,omitempty"`
	Version int64             `json:"version,omitempty"`
}

type PanelRecord struct {
	PanelID    string       `json:"panel_id"`
	Scope      string       `json:"scope"`
	TargetType string       `json:"target_type"`
	Panel      PanelPayload `json:"panel"`
	CreatedAt  string       `json:"created_at,omitempty"`
	UpdatedAt  string       `json:"updated_at,omitempty"`
	Version    int64        `json:"version,omitempty"`
}

type PanelList struct {
	Records    []PanelRecord `json:"records"`
	NextCursor string        `json:"next_cursor"`
	IsEnd      bool          `json:"is_end"`
}

type PanelDetail struct {
	PanelRecord
	UserOpenIDs  []string `json:"user_openids,omitempty"`
	GroupOpenIDs []string `json:"group_openids,omitempty"`
}

type PanelCreateRequest struct {
	Scope        string       `json:"scope"`
	TargetType   string       `json:"target_type"`
	Panel        PanelPayload `json:"panel"`
	UserOpenIDs  []string     `json:"user_openids,omitempty"`
	GroupOpenIDs []string     `json:"group_openids,omitempty"`
}

type MenuPayload struct {
	Items []json.RawMessage `json:"items,omitempty"`
}

type MenuResponse struct {
	Version int64        `json:"version"`
	Menu    *MenuPayload `json:"menu"`
}

func validPanelScope(scope string) bool {
	switch scope {
	case PanelScopeC2C, PanelScopeGroup, PanelScopeChannel, PanelScopeDM:
		return true
	default:
		return false
	}
}

func decodePanelValue(raw json.RawMessage, target any, label string) error {
	if err := json.Unmarshal(raw, target); err != nil {
		return &APIError{Message: "decode " + label + " response", Err: err}
	}
	return nil
}

// ListPanels returns every page for one QQ scope.
func (a *API) ListPanels(ctx context.Context, scope string) (PanelList, error) {
	if !validPanelScope(scope) {
		return PanelList{}, localError("invalid panel scope")
	}
	out := PanelList{Records: make([]PanelRecord, 0)}
	cursor := ""
	seen := make(map[string]struct{}, 2)
	for page := 0; page < 20; page++ {
		q := url.Values{}
		q.Set("scope", scope)
		q.Set("limit", strconv.Itoa(panelListLimit))
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		raw, err := a.Do(ctx, http.MethodGet, "/v2/panels?"+q.Encode(), nil)
		if err != nil {
			return PanelList{}, err
		}
		var chunk PanelList
		if err := decodePanelValue(raw, &chunk, "panel list"); err != nil {
			return PanelList{}, err
		}
		out.Records = append(out.Records, chunk.Records...)
		out.NextCursor = chunk.NextCursor
		out.IsEnd = chunk.IsEnd
		if chunk.IsEnd || chunk.NextCursor == "" {
			break
		}
		if _, duplicate := seen[chunk.NextCursor]; duplicate {
			break
		}
		seen[chunk.NextCursor] = struct{}{}
		cursor = chunk.NextCursor
	}
	return out, nil
}

// GetPanel returns one panel's full content, including its target list.
func (a *API) GetPanel(ctx context.Context, panelID string) (PanelDetail, error) {
	if panelID == "" {
		return PanelDetail{}, localError("panel_id is required")
	}
	raw, err := a.Do(ctx, http.MethodGet, "/v2/panels/"+url.PathEscape(panelID), nil)
	if err != nil {
		return PanelDetail{}, err
	}
	var detail PanelDetail
	if err := decodePanelValue(raw, &detail, "panel detail"); err != nil {
		return PanelDetail{}, err
	}
	return detail, nil
}

// CreatePanel creates one command panel and returns only its opaque ID to the
// caller. CLI code keeps the value in memory and never prints it.
func (a *API) CreatePanel(ctx context.Context, req PanelCreateRequest) (string, error) {
	raw, err := a.Do(ctx, http.MethodPost, "/v2/panels", req)
	if err != nil {
		return "", err
	}
	var out struct {
		PanelID string `json:"panel_id"`
	}
	if err := decodePanelValue(raw, &out, "panel create"); err != nil {
		return "", err
	}
	if out.PanelID == "" {
		return "", localError("panel create response missing panel_id")
	}
	return out.PanelID, nil
}

// UpdatePanel replaces items and remark while leaving targets unchanged.
func (a *API) UpdatePanel(ctx context.Context, panelID string, panel PanelPayload) (int64, error) {
	if panelID == "" {
		return 0, localError("panel_id is required")
	}
	panel.Version = 0
	raw, err := a.Do(ctx, http.MethodPut, "/v2/panels/"+url.PathEscape(panelID), map[string]any{"panel": panel})
	if err != nil {
		return 0, err
	}
	var out struct {
		Version int64 `json:"version"`
	}
	if err := decodePanelValue(raw, &out, "panel update"); err != nil {
		return 0, err
	}
	return out.Version, nil
}

// GetMenu reads the global C2C custom menu.
func (a *API) GetMenu(ctx context.Context) (MenuResponse, error) {
	raw, err := a.Do(ctx, http.MethodGet, "/v2/menu", nil)
	if err != nil {
		return MenuResponse{}, err
	}
	var out MenuResponse
	if err := decodePanelValue(raw, &out, "menu get"); err != nil {
		return MenuResponse{}, err
	}
	return out, nil
}

// UpdateMenu replaces the global C2C custom menu and returns its new version.
func (a *API) UpdateMenu(ctx context.Context, items []json.RawMessage) (int64, error) {
	if items == nil {
		items = []json.RawMessage{}
	}
	raw, err := a.Do(ctx, http.MethodPut, "/v2/menu", map[string]any{
		"menu": MenuPayload{Items: items},
	})
	if err != nil {
		return 0, err
	}
	var out struct {
		Version int64 `json:"version"`
	}
	if err := decodePanelValue(raw, &out, "menu update"); err != nil {
		return 0, err
	}
	return out.Version, nil
}
