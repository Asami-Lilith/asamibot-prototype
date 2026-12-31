// Package external implements an MCP stdio client and a hot-reloading plugin
// manager. Each plugin is a directory containing plugin.json and an executable
// that speaks MCP over newline-delimited JSON-RPC 2.0 on stdin/stdout.
//
// The package depends only on the standard library, internal/config and
// log/slog. It never shells out: plugin commands are executed directly.
package external

import (
	"encoding/json"
	"errors"
)

const (
	// ToolPrefix is the namespace of externally provided tools. A plugin tool
	// is exposed as mcp.<pluginName>.<toolName>.
	ToolPrefix = "mcp."

	maxStdoutLineBytes = 4 * 1024 * 1024
	stderrTailBytes    = 8 * 1024
	maxCallTextBytes   = 256 * 1024

	mcpProtocolVersion = "2025-06-18"
	clientName         = "lilith-bot"
	clientVersion      = "1.0.0"
)

// ErrUnknownTool is wrapped by Call errors for tool names that do not match
// mcp.<plugin>.<tool>, plugins that are not loaded, or tools that are not
// advertised by their plugin.
var ErrUnknownTool = errors.New("unknown tool")

// ToolInfo is one tool advertised by a plugin. Name is the plugin-local tool
// name returned by tools/list; the externally visible name is
// QualifiedName(pluginName, Name).
type ToolInfo struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
}

// CallResult is the mapped result of tools/call.
//
// Text is the joined text of all non-empty type=text and type=resource text
// fragments, truncated to 256 KiB on a UTF-8 boundary. Images holds data URIs
// for type=image content. Structured is the raw structuredContent value, or
// nil when absent. IsError mirrors the MCP tool-level error flag; it is not a
// transport error.
type CallResult struct {
	Text       string          `json:"text,omitempty"`
	IsError    bool            `json:"isError,omitempty"`
	Images     []string        `json:"images,omitempty"`
	Structured json.RawMessage `json:"structured,omitempty"`
}

// PluginInfo is a snapshot of one discovered plugin. Entries with invalid
// manifests or a disabled plugin are included with Available=false and an
// explanatory LastError; consumers should filter on Available and on a known
// plugin name before exposing tools.
type PluginInfo struct {
	Name      string     `json:"name"`
	Version   string     `json:"version,omitempty"`
	Dir       string     `json:"dir,omitempty"`
	LastError string     `json:"lastError,omitempty"`
	Available bool       `json:"available"`
	Tools     []ToolInfo `json:"tools,omitempty"`
}

// QualifiedName returns mcp.<pluginName>.<toolName>.
func QualifiedName(pluginName, toolName string) string {
	return ToolPrefix + pluginName + "." + toolName
}
