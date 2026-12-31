package memory

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// MCPOptions configures the stdio MCP bridge. If ConvKey is non-empty, all
// calls are restricted to that conversation (recommended for a DSH bundle
// attached to one QQ bot); otherwise tools require an explicit conv_key.
type MCPOptions struct {
	ConvKey string
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

var mcpTools = []mcpTool{
	{Name: "memory_search", Description: "在本会话的记忆卡中按关键词搜索长期记忆（群卡+用户卡）。", InputSchema: json.RawMessage(`{"type":"object","properties":{"conv_key":{"type":"string"},"keywords":{"type":"string"},"limit":{"type":"integer"}},"required":["keywords"]}`)},
	{Name: "memory_list_cards", Description: "列出本会话全部记忆卡的 ID、版本和内容。", InputSchema: json.RawMessage(`{"type":"object","properties":{"conv_key":{"type":"string"}}}`)},
	{Name: "memory_get_card", Description: "按 card_id 或 scope(user_id) 读取一张记忆卡；ID 形如 chat:<conv_key> 或 user:<conv_key>:<user_id>。", InputSchema: json.RawMessage(`{"type":"object","properties":{"conv_key":{"type":"string"},"card_id":{"type":"string"},"scope":{"type":"string","enum":["chat","user"]},"user_id":{"type":"string"}}}`)},
	{Name: "memory_update_card", Description: "创建或整卡更新一张记忆卡；content 是完整的新内容，不是增量。用户卡必须给出该会话内的 user_id。不要记录密钥或敏感隐私。", InputSchema: json.RawMessage(`{"type":"object","properties":{"conv_key":{"type":"string"},"scope":{"type":"string","enum":["chat","user"]},"user_id":{"type":"string"},"title":{"type":"string"},"content":{"type":"string"},"tags":{"type":"array","items":{"type":"string"}},"source_msg_ids":{"type":"array","items":{"type":"string"}}},"required":["scope","content"]}`)},
	{Name: "memory_delete_card", Description: "删除（软删除）本会话的一张记忆卡，保留版本历史。", InputSchema: json.RawMessage(`{"type":"object","properties":{"conv_key":{"type":"string"},"card_id":{"type":"string"}},"required":["card_id"]}`)},
}

type toolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// ServeMCP speaks MCP stdio JSON-RPC (one JSON object per line). It is used by
// `lilith-bot memory-mcp` so DSH agents can read/update the same cards as the
// Go runtime.
func ServeMCP(ctx context.Context, svc *Service, opt MCPOptions, in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	write := func(resp rpcResponse) error {
		resp.JSONRPC = "2.0"
		return enc.Encode(resp)
	}
	for sc.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = write(rpcResponse{Error: &rpcError{Code: -32700, Message: "parse error"}})
			continue
		}
		if len(req.ID) == 0 || string(req.ID) == "null" {
			// A notification: initialized, cancelled, progress, ...
			continue
		}
		switch req.Method {
		case "initialize":
			ver := "2025-06-18"
			var p struct {
				ProtocolVersion string `json:"protocolVersion"`
			}
			_ = json.Unmarshal(req.Params, &p)
			if p.ProtocolVersion != "" {
				ver = p.ProtocolVersion
			}
			_ = write(rpcResponse{ID: req.ID, Result: map[string]any{
				"protocolVersion": ver,
				"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
				"serverInfo":      map[string]any{"name": "lilith-memory", "version": "1.0.0"},
			}})
		case "ping":
			_ = write(rpcResponse{ID: req.ID, Result: map[string]any{}})
		case "tools/list":
			_ = write(rpcResponse{ID: req.ID, Result: map[string]any{"tools": mcpTools}})
		case "tools/call":
			var call toolCallParams
			if err := json.Unmarshal(req.Params, &call); err != nil {
				_ = write(rpcResponse{ID: req.ID, Error: &rpcError{Code: -32602, Message: "invalid params"}})
				continue
			}
			text, err := callMCPTool(ctx, svc, opt, call.Name, call.Arguments)
			res := map[string]any{"content": []map[string]any{{"type": "text", "text": text}}}
			if err != nil {
				res["isError"] = true
				res["content"] = []map[string]any{{"type": "text", "text": err.Error()}}
			}
			_ = write(rpcResponse{ID: req.ID, Result: res})
		default:
			_ = write(rpcResponse{ID: req.ID, Error: &rpcError{Code: -32601, Message: "method not found: " + req.Method}})
		}
	}
	return sc.Err()
}

type mcpBaseArgs struct {
	ConvKey string `json:"conv_key"`
}

func resolveConvKey(opt MCPOptions, argKey string) (string, error) {
	if opt.ConvKey != "" {
		if argKey != "" && argKey != opt.ConvKey {
			return "", errors.New("this memory server is restricted to another conversation")
		}
		return opt.ConvKey, nil
	}
	if strings.TrimSpace(argKey) == "" {
		return "", errors.New("conv_key is required (or configure --conv)")
	}
	return argKey, nil
}

func callMCPTool(ctx context.Context, svc *Service, opt MCPOptions, name string, raw json.RawMessage) (string, error) {
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	var base mcpBaseArgs
	_ = json.Unmarshal(raw, &base)
	conv, err := resolveConvKey(opt, base.ConvKey)
	if err != nil {
		return "", err
	}
	pretty := func(v any) string {
		b, _ := json.MarshalIndent(v, "", "  ")
		return string(b)
	}
	switch name {
	case "memory_search":
		var a struct {
			Keywords string `json:"keywords"`
			Limit    int    `json:"limit"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return "", err
		}
		cards, err := svc.Search(ctx, conv, a.Keywords, a.Limit)
		if err != nil {
			return "", err
		}
		return pretty(map[string]any{"conv_key": conv, "cards": cards}), nil
	case "memory_list_cards":
		cards, err := svc.List(ctx, conv, false)
		if err != nil {
			return "", err
		}
		return pretty(map[string]any{"conv_key": conv, "cards": cards}), nil
	case "memory_get_card":
		var a struct {
			CardID string `json:"card_id"`
			Scope  string `json:"scope"`
			UserID string `json:"user_id"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return "", err
		}
		var c Card
		if a.CardID != "" {
			if !strings.HasPrefix(a.CardID, "chat:"+conv) && !strings.HasPrefix(a.CardID, "user:"+conv+":") {
				return "", errors.New("card_id is outside this conversation")
			}
			c, err = svc.Get(ctx, a.CardID)
		} else {
			c, err = svc.GetByScope(ctx, conv, a.Scope, a.UserID)
		}
		if err != nil {
			return "", err
		}
		return pretty(c), nil
	case "memory_update_card":
		var a struct {
			Scope        string   `json:"scope"`
			UserID       string   `json:"user_id"`
			Title        string   `json:"title"`
			Content      string   `json:"content"`
			Tags         []string `json:"tags"`
			SourceMsgIDs []string `json:"source_msg_ids"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return "", err
		}
		c, err := svc.Upsert(ctx, conv, a.Scope, a.UserID, a.Content, UpsertOptions{Title: a.Title, Tags: a.Tags, Source: "mcp", SourceMsgIDs: a.SourceMsgIDs})
		if err != nil {
			return "", err
		}
		return pretty(c), nil
	case "memory_delete_card":
		var a struct {
			CardID string `json:"card_id"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return "", err
		}
		if !strings.HasPrefix(a.CardID, "chat:"+conv) && !strings.HasPrefix(a.CardID, "user:"+conv+":") {
			return "", errors.New("card_id is outside this conversation")
		}
		if err := svc.Delete(ctx, conv, a.CardID, "mcp"); err != nil {
			return "", err
		}
		return "deleted " + a.CardID, nil
	default:
		return "", fmt.Errorf("unknown tool %q", name)
	}
}
