package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"lilith-bot/internal/arcade"
	"lilith-bot/internal/store"
)

const (
	arcadePreviewBanner       = "【演练·未连接群存档】"
	arcadePreviewMaxInput     = 4096
	arcadePreviewMaxPNG       = 1 << 20
	arcadePreviewMaxConfig    = 1 << 20
	arcadePreviewTimeout      = 15 * time.Second
	arcadePreviewPNGSignature = "\x89PNG\r\n\x1a\n"
)

type arcadePreviewFunc func(context.Context, *store.Store, []string, string, string, string, string, time.Time) (arcade.Result, error)

type arcadePreviewResponse struct {
	Text string `json:"text"`
	PNG  string `json:"png,omitempty"`
}

func cmdArcadePreview(args []string) error {
	if len(args) != 0 {
		return errors.New("arcade-preview: unexpected arguments")
	}
	ctx, cancel := context.WithTimeout(context.Background(), arcadePreviewTimeout)
	defer cancel()
	return runArcadePreview(ctx, os.Stdin, os.Stdout, "config.json", time.Now, arcade.Preview)
}

func runArcadePreview(
	ctx context.Context,
	stdin io.Reader,
	stdout io.Writer,
	configPath string,
	now func() time.Time,
	preview arcadePreviewFunc,
) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("arcade-preview: preview unavailable")
		}
	}()
	if ctx == nil || stdin == nil || stdout == nil || now == nil || preview == nil {
		return errors.New("arcade-preview: invalid invocation")
	}
	if err := ctx.Err(); err != nil {
		return errors.New("arcade-preview: preview unavailable or timed out")
	}
	data, readErr := io.ReadAll(io.LimitReader(stdin, arcadePreviewMaxInput+1))
	if readErr != nil || len(data) > arcadePreviewMaxInput {
		return errors.New("arcade-preview: invalid input")
	}
	query, parseErr := arcadePreviewParseQuery(data)
	if parseErr != nil {
		return parseErr
	}
	disabled, configErr := arcadePreviewLoadConfig(configPath)
	if configErr != nil {
		return configErr
	}
	res, previewErr := preview(ctx, nil, disabled, "dsh-preview", "dsh-preview", "dsh-preview", query, now())
	if previewErr != nil || ctx.Err() != nil {
		return errors.New("arcade-preview: preview unavailable or timed out")
	}
	return arcadePreviewWrite(stdout, res)
}

func arcadePreviewParseQuery(data []byte) (string, error) {
	invalid := errors.New("arcade-preview: invalid input")
	if len(data) == 0 || len(data) > arcadePreviewMaxInput || !utf8.Valid(data) {
		return "", invalid
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	token, err := dec.Token()
	if err != nil {
		return "", invalid
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return "", invalid
	}
	seen := false
	query := ""
	for dec.More() {
		keyToken, keyErr := dec.Token()
		key, ok := keyToken.(string)
		if keyErr != nil || !ok || key != "query" || seen {
			return "", invalid
		}
		valueToken, valueErr := dec.Token()
		value, ok := valueToken.(string)
		if valueErr != nil || !ok {
			return "", invalid
		}
		query = value
		seen = true
	}
	closeToken, closeErr := dec.Token()
	if delim, ok := closeToken.(json.Delim); closeErr != nil || !ok || delim != '}' {
		return "", invalid
	}
	if _, endErr := dec.Token(); !errors.Is(endErr, io.EOF) {
		return "", invalid
	}
	if !seen || query == "" || !strings.HasPrefix(query, "#") || len(strings.TrimSpace(query)) < 2 {
		return "", invalid
	}
	for _, r := range query {
		if unicode.IsControl(r) {
			return "", invalid
		}
	}
	return query, nil
}

func arcadePreviewLoadConfig(path string) ([]string, error) {
	invalid := errors.New("arcade-preview: config unreadable or damaged")
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, invalid
	}
	if len(data) > arcadePreviewMaxConfig {
		return nil, invalid
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, invalid
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &root); err != nil || root == nil {
		return nil, invalid
	}
	raw, ok := root["commands"]
	if !ok || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, nil
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '{' {
		return nil, invalid
	}
	commands := struct {
		Enabled        bool     `json:"enabled"`
		ArcadeDisabled []string `json:"arcadeDisabled"`
	}{Enabled: true}
	if err := json.Unmarshal(raw, &commands); err != nil {
		return nil, invalid
	}
	if !commands.Enabled {
		return []string{"all"}, nil
	}
	if len(commands.ArcadeDisabled) == 0 {
		return nil, nil
	}
	disabled := make([]string, len(commands.ArcadeDisabled))
	copy(disabled, commands.ArcadeDisabled)
	return disabled, nil
}

func arcadePreviewWrite(stdout io.Writer, res arcade.Result) error {
	text := strings.TrimSpace(strings.ToValidUTF8(res.Text, ""))
	if text == "" {
		text = "本次没有返回内容。"
	}
	marked := text
	hasRehearsalNote := strings.Contains(marked, "【排练室】") ||
		strings.HasPrefix(marked, arcadePreviewBanner)
	if !hasRehearsalNote {
		marked = arcadePreviewBanner + "\n" + marked
	}
	response := arcadePreviewResponse{Text: marked}
	if len(res.PNG) > 0 {
		if len(res.PNG) > arcadePreviewMaxPNG || len(res.PNG) < len(arcadePreviewPNGSignature) ||
			string(res.PNG[:len(arcadePreviewPNGSignature)]) != arcadePreviewPNGSignature {
			return errors.New("arcade-preview: invalid image output")
		}
		response.PNG = base64.StdEncoding.EncodeToString(res.PNG)
	}
	var line bytes.Buffer
	enc := json.NewEncoder(&line)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(response); err != nil {
		return errors.New("arcade-preview: write failed")
	}
	if _, err := stdout.Write(line.Bytes()); err != nil {
		return errors.New("arcade-preview: write failed")
	}
	return nil
}
