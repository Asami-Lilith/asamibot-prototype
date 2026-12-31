package external

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestFakeMCPHelper is a helper mode: the test binary is spawned as the
// plugin command (os.Args[0]) with FAKE_MCP_HELPER=1 in its manifest.env. It
// then behaves as a fake MCP stdio server. In a normal test run it is a no-op.
func TestFakeMCPHelper(t *testing.T) {
	if os.Getenv("FAKE_MCP_HELPER") != "1" {
		return
	}
	runFakeServer(os.Stdin, os.Stdout, os.Stderr)
	os.Exit(0)
}

type fakeRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type fakeResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *fakeRPCError   `json:"error,omitempty"`
}

type fakeNotification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type fakeRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type fakeResource struct {
	URI      string `json:"uri,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
	Text     string `json:"text,omitempty"`
}

type fakeContent struct {
	Type     string        `json:"type"`
	Text     string        `json:"text,omitempty"`
	Data     string        `json:"data,omitempty"`
	MimeType string        `json:"mimeType,omitempty"`
	Resource *fakeResource `json:"resource,omitempty"`
}

type fakeCallResult struct {
	Content           []fakeContent `json:"content"`
	StructuredContent any           `json:"structuredContent,omitempty"`
	IsError           bool          `json:"isError,omitempty"`
}

type fakeListResult struct {
	Tools      []fakeWireTool `json:"tools"`
	NextCursor string         `json:"nextCursor,omitempty"`
}

type fakeWireTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

type fakeTool struct {
	name    string
	desc    string
	handler func(s *fakeServer, args json.RawMessage) (any, *fakeRPCError)
}

type fakeServer struct {
	r           *bufio.Reader
	w           io.Writer
	errOut      io.Writer
	wmu         sync.Mutex
	initialized bool
	pages       int
}

func runFakeServer(in io.Reader, out, errOut io.Writer) {
	if pidFile := os.Getenv("FAKE_PIDFILE"); pidFile != "" {
		_ = os.WriteFile(pidFile, []byte(strconv.Itoa(os.Getpid())), 0o600)
	}
	pages := fakeEnvInt("FAKE_PAGES", 1)
	if pages < 1 {
		pages = 1
	}
	if pages > len(fakeTools) {
		pages = len(fakeTools)
	}
	if pages < 1 {
		pages = 1
	}
	s := &fakeServer{
		r:      bufio.NewReaderSize(in, 64*1024),
		w:      out,
		errOut: errOut,
		pages:  pages,
	}
	for {
		line, err := s.r.ReadBytes('\n')
		line = bytes.TrimSpace(line)
		if len(line) > 0 {
			s.handleLine(line)
		}
		if err != nil {
			return
		}
	}
}

func (s *fakeServer) writeBytes(b []byte) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	_, err := s.w.Write(b)
	return err
}

func (s *fakeServer) writeMessage(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return s.writeBytes(b)
}

func (s *fakeServer) respond(id json.RawMessage, result any) {
	_ = s.writeMessage(fakeResponse{JSONRPC: "2.0", ID: id, Result: result})
}

func (s *fakeServer) respondError(id json.RawMessage, code int, message string) {
	_ = s.writeMessage(fakeResponse{JSONRPC: "2.0", ID: id, Error: &fakeRPCError{Code: code, Message: message}})
}

func (s *fakeServer) handleLine(line []byte) {
	var msg struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(line, &msg); err != nil {
		return
	}
	if msg.Method == "" {
		return // a response to a server-initiated request; awaited separately
	}
	hasID := len(msg.ID) > 0 && !bytes.Equal(bytes.TrimSpace(msg.ID), []byte("null"))
	switch msg.Method {
	case "initialize":
		if !hasID {
			return
		}
		s.handleInitialize(msg.ID, msg.Params)
	case "notifications/initialized":
		if !hasID {
			s.initialized = true
		}
	case "tools/list":
		if !hasID {
			return
		}
		if !s.initialized {
			s.respondError(msg.ID, -32002, "server not initialized")
			return
		}
		s.handleToolsList(msg.ID, msg.Params)
	case "tools/call":
		if !hasID {
			return
		}
		if !s.initialized {
			s.respondError(msg.ID, -32002, "server not initialized")
			return
		}
		s.handleToolsCall(msg.ID, msg.Params)
	default:
		if hasID {
			s.respondError(msg.ID, -32601, "method not found: "+msg.Method)
		}
	}
}

func (s *fakeServer) handleInitialize(id json.RawMessage, rawParams json.RawMessage) {
	var p struct {
		ProtocolVersion string         `json:"protocolVersion"`
		Capabilities    map[string]any `json:"capabilities"`
		ClientInfo      *struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"clientInfo"`
	}
	if err := json.Unmarshal(rawParams, &p); err != nil {
		s.respondError(id, -32602, "bad initialize params: "+err.Error())
		return
	}
	if p.ProtocolVersion != "2025-06-18" {
		s.respondError(id, -32602, "unsupported protocolVersion "+p.ProtocolVersion)
		return
	}
	if p.ClientInfo == nil || p.ClientInfo.Name == "" {
		s.respondError(id, -32602, "missing clientInfo")
		return
	}
	if p.Capabilities == nil {
		s.respondError(id, -32602, "missing capabilities")
		return
	}
	if delay := fakeEnvInt("FAKE_INIT_DELAY_MS", 0); delay > 0 {
		time.Sleep(time.Duration(delay) * time.Millisecond)
	}
	s.respond(id, map[string]any{
		"protocolVersion": "2025-06-18",
		"capabilities":    map[string]any{"tools": map[string]any{}},
		"serverInfo":      map[string]any{"name": "fake-mcp", "version": "0.1.0"},
	})
}

func splitFakeTools(all []fakeTool, pages int) [][]fakeTool {
	if pages <= 1 {
		return [][]fakeTool{all}
	}
	if pages > len(all) {
		pages = len(all)
	}
	out := make([][]fakeTool, 0, pages)
	base, rem := len(all)/pages, len(all)%pages
	idx := 0
	for i := 0; i < pages; i++ {
		n := base
		if i < rem {
			n++
		}
		out = append(out, all[idx:idx+n])
		idx += n
	}
	return out
}

func (s *fakeServer) handleToolsList(id json.RawMessage, rawParams json.RawMessage) {
	var params struct {
		Cursor string `json:"cursor"`
	}
	if len(bytes.TrimSpace(rawParams)) > 0 {
		_ = json.Unmarshal(rawParams, &params)
	}
	pageIdx := 0
	if params.Cursor != "" {
		rest, ok := strings.CutPrefix(params.Cursor, "page-")
		n, err := strconv.Atoi(rest)
		if !ok || err != nil || n < 2 || n > s.pages {
			s.respondError(id, -32602, "bad cursor")
			return
		}
		pageIdx = n - 1
	}
	chunks := splitFakeTools(fakeTools, s.pages)
	res := fakeListResult{Tools: []fakeWireTool{}}
	for _, t := range chunks[pageIdx] {
		res.Tools = append(res.Tools, fakeWireTool{
			Name:        t.name,
			Description: t.desc,
			InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
		})
	}
	if pageIdx+1 < len(chunks) {
		res.NextCursor = "page-" + strconv.Itoa(pageIdx+2)
	}
	s.respond(id, res)
}

func (s *fakeServer) handleToolsCall(id json.RawMessage, rawParams json.RawMessage) {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(rawParams, &params); err != nil {
		s.respondError(id, -32602, "bad tools/call params: "+err.Error())
		return
	}
	var target *fakeTool
	for i := range fakeTools {
		if fakeTools[i].name == params.Name {
			target = &fakeTools[i]
			break
		}
	}
	if target == nil {
		s.respondError(id, -32601, "unknown tool: "+params.Name)
		return
	}
	if len(bytes.TrimSpace(params.Arguments)) == 0 {
		params.Arguments = json.RawMessage(`{}`)
	}
	result, rerr := target.handler(s, params.Arguments)
	if rerr != nil {
		s.respondError(id, rerr.Code, rerr.Message)
		return
	}
	s.respond(id, result)
}

// awaitResponse reads from stdin until the response with wantID arrives. It is
// used by the askclient tool to verify server->client request handling.
func (s *fakeServer) awaitResponse(wantID string) (code int, ok bool) {
	for {
		line, err := s.r.ReadBytes('\n')
		line = bytes.TrimSpace(line)
		if len(line) > 0 {
			var msg struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
				Error  *fakeRPCError   `json:"error"`
			}
			if json.Unmarshal(line, &msg) == nil && msg.Method == "" {
				var id string
				if json.Unmarshal(msg.ID, &id) == nil && id == wantID && msg.Error != nil {
					return msg.Error.Code, true
				}
			}
		}
		if err != nil {
			return 0, false
		}
	}
}

func fakeEnvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func decodeFakeArgs(raw json.RawMessage) map[string]any {
	out := map[string]any{}
	if len(bytes.TrimSpace(raw)) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func fakeArgString(args map[string]any, key, def string) string {
	if v, ok := args[key].(string); ok {
		return v
	}
	return def
}

func fakeArgInt(args map[string]any, key string, def int) int {
	if v, ok := args[key].(float64); ok {
		return int(v)
	}
	return def
}

func fakeTextResult(text string) fakeCallResult {
	return fakeCallResult{Content: []fakeContent{{Type: "text", Text: text}}}
}

func fakeToolEcho(_ *fakeServer, raw json.RawMessage) (any, *fakeRPCError) {
	return fakeTextResult("echo:" + fakeArgString(decodeFakeArgs(raw), "text", "")), nil
}

func fakeToolPid(_ *fakeServer, _ json.RawMessage) (any, *fakeRPCError) {
	return fakeTextResult(strconv.Itoa(os.Getpid())), nil
}

func fakeToolEnv(_ *fakeServer, _ json.RawMessage) (any, *fakeRPCError) {
	env := os.Environ()
	sort.Strings(env)
	return fakeTextResult(strings.Join(env, "\n")), nil
}

func fakeToolFail(_ *fakeServer, _ json.RawMessage) (any, *fakeRPCError) {
	return fakeCallResult{IsError: true, Content: []fakeContent{{Type: "text", Text: "boom"}}}, nil
}

func fakeToolMulti(_ *fakeServer, _ json.RawMessage) (any, *fakeRPCError) {
	return fakeCallResult{
		Content: []fakeContent{
			{Type: "text", Text: "first"},
			{Type: "text", Text: "second"},
			{Type: "image", Data: "aGVsbG8=", MimeType: "image/png"},
			{Type: "image", Data: "data:image/gif;base64,R0lG", MimeType: "image/gif"},
			{Type: "resource", Resource: &fakeResource{URI: "file:///tmp/x.txt", MimeType: "text/plain", Text: "resource-text"}},
		},
		StructuredContent: map[string]any{"answer": 42},
	}, nil
}

func fakeToolBig(_ *fakeServer, raw json.RawMessage) (any, *fakeRPCError) {
	if fakeArgString(decodeFakeArgs(raw), "mode", "") == "utf8" {
		return fakeTextResult(strings.Repeat("é", 200000)), nil
	}
	return fakeTextResult(strings.Repeat("x", 300000)), nil
}

func fakeToolHuge(_ *fakeServer, _ json.RawMessage) (any, *fakeRPCError) {
	return fakeTextResult(strings.Repeat("y", 5*1024*1024)), nil
}

func fakeToolHang(_ *fakeServer, raw json.RawMessage) (any, *fakeRPCError) {
	ms := fakeArgInt(decodeFakeArgs(raw), "ms", 60000)
	time.Sleep(time.Duration(ms) * time.Millisecond)
	return fakeTextResult("late"), nil
}

func fakeToolSleep(_ *fakeServer, raw json.RawMessage) (any, *fakeRPCError) {
	args := decodeFakeArgs(raw)
	start := time.Now().UnixNano()
	time.Sleep(time.Duration(fakeArgInt(args, "ms", 100)) * time.Millisecond)
	end := time.Now().UnixNano()
	body, _ := json.Marshal(map[string]any{
		"id":    fakeArgString(args, "id", ""),
		"start": start,
		"end":   end,
	})
	return fakeTextResult(string(body)), nil
}

func fakeToolCrash(s *fakeServer, raw json.RawMessage) (any, *fakeRPCError) {
	fmt.Fprintln(s.errOut, fakeArgString(decodeFakeArgs(raw), "msg", "fake-crash-stderr"))
	os.Exit(3)
	return nil, nil
}

func fakeToolNotify(s *fakeServer, _ json.RawMessage) (any, *fakeRPCError) {
	_ = s.writeMessage(fakeNotification{JSONRPC: "2.0", Method: "notifications/progress", Params: map[string]any{"progress": 1, "total": 2}})
	_ = s.writeMessage(fakeNotification{JSONRPC: "2.0", Method: "notifications/message", Params: map[string]any{"level": "info", "data": "hello"}})
	return fakeTextResult("notified"), nil
}

func fakeToolAskClient(s *fakeServer, _ json.RawMessage) (any, *fakeRPCError) {
	_ = s.writeMessage(fakeRequest{
		JSONRPC: "2.0",
		ID:      json.RawMessage(`"srv-1"`),
		Method:  "ping",
		Params:  json.RawMessage(`{}`),
	})
	code, ok := s.awaitResponse("srv-1")
	if !ok {
		return fakeTextResult("client-code:missing"), nil
	}
	return fakeTextResult("client-code:" + strconv.Itoa(code)), nil
}

func fakeToolNoise(s *fakeServer, _ json.RawMessage) (any, *fakeRPCError) {
	_ = s.writeBytes([]byte("this is not a JSON-RPC message\n"))
	return fakeTextResult("noise-ok"), nil
}

func fakeToolRPCError(_ *fakeServer, _ json.RawMessage) (any, *fakeRPCError) {
	return nil, &fakeRPCError{Code: -32000, Message: "fake tool failure"}
}

// fakeToolBogus emits a response with an unrelated id before the real
// response. A client routing by id must ignore the first one.
func fakeToolBogus(s *fakeServer, _ json.RawMessage) (any, *fakeRPCError) {
	_ = s.writeMessage(fakeResponse{
		JSONRPC: "2.0",
		ID:      json.RawMessage("999999"),
		Result:  fakeTextResult("wrong-id"),
	})
	return fakeTextResult("right-id"), nil
}

var fakeTools = []fakeTool{
	{name: "echo", desc: "echo text back", handler: fakeToolEcho},
	{name: "pid", desc: "return the plugin process id", handler: fakeToolPid},
	{name: "env", desc: "dump the plugin environment", handler: fakeToolEnv},
	{name: "fail", desc: "return an isError tool result", handler: fakeToolFail},
	{name: "multi", desc: "return mixed content", handler: fakeToolMulti},
	{name: "big", desc: "return more than 256 KiB of text", handler: fakeToolBig},
	{name: "hang", desc: "block for a long time", handler: fakeToolHang},
	{name: "sleep", desc: "sleep and report start/end timestamps", handler: fakeToolSleep},
	{name: "crash", desc: "write stderr and exit non-zero", handler: fakeToolCrash},
	{name: "notify", desc: "send server notifications then respond", handler: fakeToolNotify},
	{name: "askclient", desc: "send a server request and report the client's error code", handler: fakeToolAskClient},
	{name: "noise", desc: "write a non-protocol stdout line then respond", handler: fakeToolNoise},
	{name: "huge", desc: "return a response line larger than 4 MiB", handler: fakeToolHuge},
	{name: "rpcerror", desc: "return a JSON-RPC error", handler: fakeToolRPCError},
	{name: "bogus", desc: "emit a response for an unrelated id first", handler: fakeToolBogus},
}
