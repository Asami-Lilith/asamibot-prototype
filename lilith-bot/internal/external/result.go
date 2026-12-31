package external

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

type wireContent struct {
	Type     string `json:"type"`
	Text     string `json:"text"`
	Data     string `json:"data"`
	MimeType string `json:"mimeType"`
	Resource *struct {
		URI      string `json:"uri"`
		MimeType string `json:"mimeType"`
		Text     string `json:"text"`
		Blob     string `json:"blob"`
	} `json:"resource"`
}

type wireCallResult struct {
	Content           []wireContent   `json:"content"`
	StructuredContent json.RawMessage `json:"structuredContent"`
	IsError           bool            `json:"isError"`
}

// parseCallResult maps an MCP tools/call result object to CallResult.
//
//   - type=text: item.text
//   - type=image: item.data (base64) and item.mimeType become a data URI in
//     Images; a data field that already is a data URI is kept as-is.
//   - type=resource: embedded resource.text
//
// Non-empty text fragments are joined with "\n"; the joined text is limited
// to maxCallTextBytes (256 KiB) without splitting a UTF-8 rune.
func parseCallResult(raw json.RawMessage) (CallResult, error) {
	var wire wireCallResult
	if err := json.Unmarshal(raw, &wire); err != nil {
		return CallResult{}, fmt.Errorf("decode tools/call result: %w", err)
	}
	res := CallResult{IsError: wire.IsError}
	var text strings.Builder
	addText := func(s string) {
		if s == "" || text.Len() >= maxCallTextBytes {
			return
		}
		sep := 0
		if text.Len() > 0 {
			sep = 1
		}
		remaining := maxCallTextBytes - text.Len() - sep
		if remaining <= 0 {
			return
		}
		if len(s) > remaining {
			s = truncateUTF8(s, remaining)
		}
		if s == "" {
			return
		}
		if sep == 1 {
			text.WriteByte('\n')
		}
		text.WriteString(s)
	}
	for _, item := range wire.Content {
		switch item.Type {
		case "text":
			addText(item.Text)
		case "image":
			if uri := imageDataURI(item.Data, item.MimeType); uri != "" {
				res.Images = append(res.Images, uri)
			}
		case "resource":
			if item.Resource != nil {
				addText(item.Resource.Text)
			}
		}
	}
	res.Text = text.String()
	if sc := wire.StructuredContent; len(sc) > 0 && string(sc) != "null" {
		res.Structured = append(json.RawMessage(nil), sc...)
	}
	return res, nil
}

func imageDataURI(data, mimeType string) string {
	data = strings.TrimSpace(data)
	if data == "" {
		return ""
	}
	if strings.HasPrefix(data, "data:") {
		return data
	}
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	return "data:" + mimeType + ";base64," + data
}

// truncateUTF8 returns the longest prefix of s that is at most maxBytes long
// and does not cut a multi-byte rune.
func truncateUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// withStderr appends the plugin's stderr tail to a diagnostic message.
func withStderr(reason, stderrTail string) string {
	tail := strings.TrimSpace(stderrTail)
	if tail == "" {
		return reason
	}
	return reason + "; stderr: " + tail
}
