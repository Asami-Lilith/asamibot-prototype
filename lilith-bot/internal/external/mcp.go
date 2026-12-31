package external

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// RPCError is a JSON-RPC error object returned by an MCP server.
type RPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *RPCError) Error() string {
	msg := fmt.Sprintf("json-rpc error %d: %s", e.Code, e.Message)
	if len(e.Data) > 0 {
		data := string(e.Data)
		if len(data) > 512 {
			data = data[:512] + "..."
		}
		msg += ": " + data
	}
	return msg
}

// rpcMessage is used for every JSON-RPC 2.0 line in both directions.
// Params, Result, Data and ID stay raw so nothing is re-encoded on the wire.
type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

type rpcReply struct {
	result json.RawMessage
	err    error
}

type wireTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

type wireListTools struct {
	Tools      []wireTool `json:"tools"`
	NextCursor string     `json:"nextCursor"`
}

// tailBuffer keeps the last max bytes written to it.
type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
	max int
}

func (b *tailBuffer) Write(p []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.max <= 0 {
		return
	}
	if len(p) >= b.max {
		b.buf = append(b.buf[:0], p[len(p)-b.max:]...)
		return
	}
	b.buf = append(b.buf, p...)
	if len(b.buf) > b.max {
		excess := len(b.buf) - b.max
		copy(b.buf, b.buf[excess:])
		b.buf = b.buf[:b.max]
	}
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}

// readBoundedLine reads one newline-terminated line. Lines longer than max
// bytes are consumed and reported as oversized rather than buffered; the
// reader remains usable for following lines.
func readBoundedLine(r *bufio.Reader, max int) (line []byte, oversized bool, err error) {
	var buf []byte
	for {
		frag, e := r.ReadSlice('\n')
		if len(frag) > 0 {
			if !oversized {
				if len(buf)+len(frag) > max+1 {
					oversized = true
					buf = nil
				} else {
					buf = append(buf, frag...)
				}
			}
		}
		if e == nil {
			if oversized {
				return nil, true, nil
			}
			return bytes.TrimRight(buf, "\r\n"), false, nil
		}
		if errors.Is(e, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(e, io.EOF) {
			if oversized {
				return nil, true, nil
			}
			if len(buf) == 0 {
				return nil, false, io.EOF
			}
			return bytes.TrimRight(buf, "\r\n"), false, nil
		}
		return nil, false, e
	}
}

// mcpClient owns one plugin child process and its stdio JSON-RPC session.
type mcpClient struct {
	pluginName string
	log        *slog.Logger

	cmd    *exec.Cmd
	stdin  *os.File
	stdout *os.File
	stderr *os.File

	writeMu sync.Mutex

	mu      sync.Mutex
	pending map[int64]chan rpcReply
	closed  bool
	waitErr error

	nextID atomic.Int64

	stderrBuf *tailBuffer

	done       chan struct{} // closed when the stdout reader stops
	waitDone   chan struct{} // closed when the process has been reaped
	stderrDone chan struct{} // closed when the stderr reader stops
	termOnce   sync.Once
}

// startMCPClient launches the plugin binary. Pipes are created explicitly so
// cmd.Wait never races with outstanding reads. The child receives the exact
// environment in spec and runs with spec.cwd; no shell is involved.
func startMCPClient(pluginName string, spec launchSpec, log *slog.Logger) (*mcpClient, error) {
	if log == nil {
		log = slog.Default()
	}
	inR, inW, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("create stdin pipe: %w", err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		_ = inR.Close()
		_ = inW.Close()
		return nil, fmt.Errorf("create stdout pipe: %w", err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		_ = inR.Close()
		_ = inW.Close()
		_ = outR.Close()
		_ = outW.Close()
		return nil, fmt.Errorf("create stderr pipe: %w", err)
	}
	closeAll := func() {
		_ = inR.Close()
		_ = inW.Close()
		_ = outR.Close()
		_ = outW.Close()
		_ = errR.Close()
		_ = errW.Close()
	}
	cmd := exec.Command(spec.path, spec.args...)
	cmd.Dir = spec.cwd
	cmd.Env = spec.env
	cmd.Stdin = inR
	cmd.Stdout = outW
	cmd.Stderr = errW
	if err := cmd.Start(); err != nil {
		closeAll()
		return nil, fmt.Errorf("start plugin %s: %w", pluginName, err)
	}
	// The child holds its own copies; close the child-side ends in the parent.
	_ = inR.Close()
	_ = outW.Close()
	_ = errW.Close()

	c := &mcpClient{
		pluginName: pluginName,
		log:        log,
		cmd:        cmd,
		stdin:      inW,
		stdout:     outR,
		stderr:     errR,
		pending:    make(map[int64]chan rpcReply),
		stderrBuf:  &tailBuffer{max: stderrTailBytes},
		done:       make(chan struct{}),
		waitDone:   make(chan struct{}),
		stderrDone: make(chan struct{}),
	}
	go c.waitLoop()
	go c.stderrLoop()
	go c.readLoop()
	return c, nil
}

func (c *mcpClient) waitLoop() {
	err := c.cmd.Wait()
	c.mu.Lock()
	c.waitErr = err
	c.mu.Unlock()
	close(c.waitDone)
}

func (c *mcpClient) stderrLoop() {
	defer close(c.stderrDone)
	buf := make([]byte, 32*1024)
	for {
		n, err := c.stderr.Read(buf)
		if n > 0 {
			c.stderrBuf.Write(buf[:n])
		}
		if err != nil {
			return
		}
	}
}

func (c *mcpClient) readLoop() {
	defer close(c.done)
	r := bufio.NewReaderSize(c.stdout, 64*1024)
	for {
		line, oversized, err := readBoundedLine(r, maxStdoutLineBytes)
		if err != nil {
			if !errors.Is(err, io.EOF) {
				c.log.Debug("external.mcp.stdout_read_error", "plugin", c.pluginName, "err", err)
			}
			// Give the reaper a moment so the exit status can be reported.
			select {
			case <-c.waitDone:
			case <-time.After(50 * time.Millisecond):
			}
			c.failPending()
			return
		}
		if oversized {
			c.log.Warn("external.mcp.stdout_line_too_large", "plugin", c.pluginName, "limit", maxStdoutLineBytes)
			continue
		}
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		c.handleLine(line)
	}
}

// failPending marks the session dead and wakes every waiting request. It is
// only called from the stdout reader, so no new request can register after the
// pending map is cleared (request checks closed under the same mutex).
func (c *mcpClient) failPending() {
	c.mu.Lock()
	c.closed = true
	pending := c.pending
	c.pending = nil
	c.mu.Unlock()
	err := c.deathError()
	for _, ch := range pending {
		ch <- rpcReply{err: err}
	}
}

func (c *mcpClient) deathError() error {
	c.mu.Lock()
	werr := c.waitErr
	c.mu.Unlock()
	if werr != nil {
		return fmt.Errorf("plugin process exited: %v", werr)
	}
	return errors.New("plugin process exited")
}

func (c *mcpClient) send(msg rpcMessage) error {
	b, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("encode json-rpc message: %w", err)
	}
	b = append(b, '\n')
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return errors.New("plugin process is not running")
	}
	if _, err := c.stdin.Write(b); err != nil {
		return fmt.Errorf("write to plugin: %w", err)
	}
	return nil
}

// request sends one JSON-RPC request and waits for the response with its id.
func (c *mcpClient) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	var rawParams json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return nil, fmt.Errorf("encode %s params: %w", method, err)
		}
		rawParams = b
	}
	id := c.nextID.Add(1)
	ch := make(chan rpcReply, 1)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, errors.New("plugin process is not running")
	}
	c.pending[id] = ch
	c.mu.Unlock()
	defer c.removePending(id)

	msg := rpcMessage{
		JSONRPC: "2.0",
		ID:      json.RawMessage(strconv.FormatInt(id, 10)),
		Method:  method,
		Params:  rawParams,
	}
	if err := c.send(msg); err != nil {
		return nil, err
	}
	take := func() (json.RawMessage, error, bool) {
		select {
		case rep := <-ch:
			return rep.result, rep.err, true
		default:
			return nil, nil, false
		}
	}
	select {
	case rep := <-ch:
		return rep.result, rep.err
	case <-c.done:
		if res, err, ok := take(); ok {
			return res, err
		}
		return nil, c.deathError()
	case <-ctx.Done():
		if res, err, ok := take(); ok {
			return res, err
		}
		return nil, ctx.Err()
	}
}

func (c *mcpClient) removePending(id int64) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}

func (c *mcpClient) notify(method string, params any) error {
	var rawParams json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return fmt.Errorf("encode %s params: %w", method, err)
		}
		rawParams = b
	}
	return c.send(rpcMessage{JSONRPC: "2.0", Method: method, Params: rawParams})
}

// handleLine dispatches one protocol line from the plugin's stdout.
func (c *mcpClient) handleLine(line []byte) {
	var msg rpcMessage
	if err := json.Unmarshal(line, &msg); err != nil {
		c.log.Warn("external.mcp.invalid_stdout_line", "plugin", c.pluginName)
		return
	}
	hasID := len(msg.ID) > 0 && !bytes.Equal(bytes.TrimSpace(msg.ID), []byte("null"))
	switch {
	case msg.Method != "" && hasID:
		// Server-initiated request. This client advertises no capabilities
		// (no sampling, roots or elicitation), so every method is refused.
		resp := rpcMessage{
			JSONRPC: "2.0",
			ID:      msg.ID,
			Error:   &RPCError{Code: -32601, Message: "Method not found: " + msg.Method},
		}
		if err := c.send(resp); err != nil {
			c.log.Debug("external.mcp.reply_failed", "plugin", c.pluginName, "err", err)
		}
	case msg.Method != "":
		// Server notification; parameters are deliberately not logged.
		c.log.Debug("external.mcp.notification", "plugin", c.pluginName, "method", msg.Method)
	case hasID:
		id, err := strconv.ParseInt(string(bytes.TrimSpace(msg.ID)), 10, 64)
		if err != nil {
			c.log.Warn("external.mcp.unknown_response_id", "plugin", c.pluginName)
			return
		}
		c.mu.Lock()
		ch, ok := c.pending[id]
		if ok {
			delete(c.pending, id)
		}
		c.mu.Unlock()
		if !ok {
			c.log.Debug("external.mcp.late_response_dropped", "plugin", c.pluginName, "id", id)
			return
		}
		rep := rpcReply{result: msg.Result}
		if msg.Error != nil {
			rep = rpcReply{err: msg.Error}
		}
		ch <- rep
	default:
		c.log.Debug("external.mcp.unrecognized_message", "plugin", c.pluginName)
	}
}

func (c *mcpClient) isAlive() bool {
	select {
	case <-c.done:
		return false
	default:
		return true
	}
}

func (c *mcpClient) stderrTail() string {
	return c.stderrBuf.String()
}

// terminate closes stdin, kills the process, reaps it and drains the readers.
// It is idempotent and safe to call after the process already exited.
func (c *mcpClient) terminate() {
	c.termOnce.Do(func() {
		_ = c.stdin.Close()
		if c.cmd.Process != nil {
			_ = c.cmd.Process.Kill()
		}
		<-c.waitDone
		// Unblock the readers even if a grandchild inherited the pipe ends.
		_ = c.stdout.Close()
		_ = c.stderr.Close()
		<-c.done
		<-c.stderrDone
	})
}

// handshake performs initialize, notifications/initialized and tools/list
// (following nextCursor pages).
func (c *mcpClient) handshake(ctx context.Context) ([]ToolInfo, error) {
	params := map[string]any{
		"protocolVersion": mcpProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo": map[string]any{
			"name":    clientName,
			"version": clientVersion,
		},
	}
	if _, err := c.request(ctx, "initialize", params); err != nil {
		return nil, fmt.Errorf("initialize: %w", err)
	}
	if err := c.notify("notifications/initialized", nil); err != nil {
		return nil, fmt.Errorf("notifications/initialized: %w", err)
	}
	tools, err := c.listTools(ctx)
	if err != nil {
		return nil, err
	}
	return tools, nil
}

func (c *mcpClient) listTools(ctx context.Context) ([]ToolInfo, error) {
	var out []ToolInfo
	seenTools := make(map[string]bool)
	seenCursors := make(map[string]bool)
	cursor := ""
	for {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		raw, err := c.request(ctx, "tools/list", params)
		if err != nil {
			return nil, fmt.Errorf("tools/list: %w", err)
		}
		var page wireListTools
		if err := json.Unmarshal(raw, &page); err != nil {
			return nil, fmt.Errorf("tools/list: decode result: %w", err)
		}
		for _, t := range page.Tools {
			if t.Name == "" || seenTools[t.Name] {
				continue
			}
			seenTools[t.Name] = true
			out = append(out, ToolInfo{
				Name:        t.Name,
				Description: t.Description,
				InputSchema: cloneRaw(t.InputSchema),
			})
		}
		if page.NextCursor == "" {
			break
		}
		if seenCursors[page.NextCursor] {
			return nil, fmt.Errorf("tools/list: cursor %q repeated", page.NextCursor)
		}
		seenCursors[page.NextCursor] = true
		cursor = page.NextCursor
	}
	return out, nil
}

func cloneRaw(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	return append(json.RawMessage(nil), raw...)
}
