package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lilith-bot/internal/arcade"
	"lilith-bot/internal/store"
)

func arcadeTestPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.SetRGBA(0, 0, color.RGBA{R: 240, G: 170, B: 80, A: 255})
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func arcadeTestConfigFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func arcadeTestDecodeOutput(t *testing.T, output []byte) (arcadePreviewResponse, map[string]json.RawMessage) {
	t.Helper()
	if bytes.Count(output, []byte("\n")) != 1 || !bytes.HasSuffix(output, []byte("\n")) {
		t.Fatalf("stdout must be exactly one JSON line: %q", output)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(output, &fields); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}
	var response arcadePreviewResponse
	if err := json.Unmarshal(output, &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return response, fields
}

func TestArcadePreviewSuccessContract(t *testing.T) {
	fixedNow := time.Date(2026, 5, 1, 9, 8, 7, 0, time.FixedZone("Shanghai", 8*3600))
	missingConfig := filepath.Join(t.TempDir(), "missing.json")
	imageBytes := arcadeTestPNG(t)
	called := 0
	preview := func(
		ctx context.Context,
		db *store.Store,
		disabled []string,
		bot, chat, user, query string,
		now time.Time,
	) (arcade.Result, error) {
		called++
		if ctx == nil || db != nil || len(disabled) != 0 {
			t.Fatalf("unbound contract broken: ctx=%v db=%v disabled=%v", ctx, db, disabled)
		}
		if bot != "dsh-preview" || chat != "dsh-preview" || user != "dsh-preview" {
			t.Fatalf("unexpected preview identity: %q %q %q", bot, chat, user)
		}
		if query != "#街景" || !now.Equal(fixedNow) {
			t.Fatalf("query/time mismatch: %q %v", query, now)
		}
		return arcade.Result{
			Text:  "长明街的街景画好了。",
			PNG:   imageBytes,
			State: map[string]string{"secret": "raw-state-must-not-leak"},
		}, nil
	}
	var stdout bytes.Buffer
	err := runArcadePreview(
		context.Background(),
		strings.NewReader(`{"query":"#街景"}`),
		&stdout,
		missingConfig,
		func() time.Time { return fixedNow },
		preview,
	)
	if err != nil {
		t.Fatal(err)
	}
	if called != 1 {
		t.Fatalf("preview calls = %d", called)
	}
	response, fields := arcadeTestDecodeOutput(t, stdout.Bytes())
	if len(fields) != 2 || fields["text"] == nil || fields["png"] == nil {
		t.Fatalf("unexpected output fields: %v", fields)
	}
	if !strings.Contains(response.Text, "演练") || !strings.Contains(response.Text, "未连接群存档") ||
		!strings.Contains(response.Text, "长明街的街景画好了") {
		t.Fatalf("missing rehearsal banner or text: %q", response.Text)
	}
	if strings.Contains(response.PNG, "data:image") {
		t.Fatal("png must be raw base64")
	}
	decoded, err := base64.StdEncoding.DecodeString(response.PNG)
	if err != nil || !bytes.Equal(decoded, imageBytes) {
		t.Fatalf("png round-trip failed: %v", err)
	}
	if strings.Contains(stdout.String(), "raw-state-must-not-leak") {
		t.Fatal("raw state leaked to stdout")
	}

	noImage := func(context.Context, *store.Store, []string, string, string, string, string, time.Time) (arcade.Result, error) {
		return arcade.Result{Text: "只读结果", State: []byte(`{"v":1,"secret":"state"}`)}, nil
	}
	stdout.Reset()
	err = runArcadePreview(
		context.Background(),
		strings.NewReader(`{"query":"#游乐场"}`),
		&stdout,
		missingConfig,
		func() time.Time { return fixedNow },
		noImage,
	)
	if err != nil {
		t.Fatal(err)
	}
	response, fields = arcadeTestDecodeOutput(t, stdout.Bytes())
	if len(fields) != 1 || fields["png"] != nil {
		t.Fatalf("png should be omitted when empty: %v", fields)
	}
	if !strings.HasPrefix(response.Text, arcadePreviewBanner+"\n") || strings.Contains(stdout.String(), "state") {
		t.Fatalf("unexpected no-image output: %q", stdout.String())
	}
}

func TestArcadePreviewStrictRequest(t *testing.T) {
	tooLong := `{"query":"#` + strings.Repeat("x", 4100) + `"}`
	cases := []string{
		``,
		`{}`,
		`{"query":""}`,
		`{"query":"游乐场"}`,
		`{"query":"/游乐场"}`,
		`{"query":"# "}`,
		`{"query":123}`,
		`{"query":null}`,
		`{"query":["#游乐场"]}`,
		`{"query":"#游乐场","path":"/secret/path"}`,
		`{"query":"#游乐场","user":"private-user"}`,
		`{"query":"#游乐场","query":"#街景"}`,
		`{"query":"#游乐场\n#造街"}`,
		`{"query":"#游乐场"} extra`,
		`[]`,
		`null`,
		`{"query":"#游乐场","target":1}`,
		tooLong,
	}
	for i, input := range cases {
		called := false
		preview := func(context.Context, *store.Store, []string, string, string, string, string, time.Time) (arcade.Result, error) {
			called = true
			return arcade.Result{Text: "unexpected"}, nil
		}
		var stdout bytes.Buffer
		err := runArcadePreview(
			context.Background(),
			strings.NewReader(input),
			&stdout,
			filepath.Join(t.TempDir(), "missing.json"),
			time.Now,
			preview,
		)
		if err == nil || called || stdout.Len() != 0 {
			t.Fatalf("case %d accepted invalid input: err=%v called=%v out=%q", i, err, called, stdout.String())
		}
		for _, secret := range []string{"/secret/path", "private-user", "#游乐场", "extra"} {
			if strings.Contains(err.Error(), secret) {
				t.Fatalf("case %d error echoed input: %q", i, err.Error())
			}
		}
	}

	prefix := `{"query":"#`
	suffix := `"}`
	exact := prefix + strings.Repeat("x", arcadePreviewMaxInput-len(prefix)-len(suffix)) + suffix
	if len(exact) != arcadePreviewMaxInput {
		t.Fatalf("boundary length = %d", len(exact))
	}
	var stdout bytes.Buffer
	err := runArcadePreview(
		context.Background(),
		strings.NewReader(exact),
		&stdout,
		filepath.Join(t.TempDir(), "missing.json"),
		time.Now,
		func(context.Context, *store.Store, []string, string, string, string, string, time.Time) (arcade.Result, error) {
			return arcade.Result{Text: "ok"}, nil
		},
	)
	if err != nil {
		t.Fatalf("exactly 4096 bytes should pass: %v", err)
	}
}

func TestArcadePreviewConfigSwitches(t *testing.T) {
	okCases := []struct {
		name     string
		content  string
		missing  bool
		disabled []string
	}{
		{name: "missing defaults open", missing: true},
		{name: "empty object defaults open", content: `{}`},
		{name: "no commands defaults open", content: `{"agent":{"apiKey":"SECRET-CONFIG-VALUE"}}`},
		{name: "commands null defaults open", content: `{"commands":null}`},
		{name: "disabled list passed", content: `{"commands":{"enabled":true,"arcadeDisabled":["dive","reef"]}}`, disabled: []string{"dive", "reef"}},
		{name: "all disabled", content: `{"commands":{"enabled":false,"arcadeDisabled":["dive"]}}`, disabled: []string{"all"}},
	}
	for _, tc := range okCases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "missing-config.json")
			if !tc.missing {
				path = arcadeTestConfigFile(t, tc.content)
			}
			gotDisabled, err := arcadePreviewLoadConfig(path)
			if err != nil {
				t.Fatalf("load config: %v", err)
			}
			if strings.Join(gotDisabled, ",") != strings.Join(tc.disabled, ",") {
				t.Fatalf("disabled = %v, want %v", gotDisabled, tc.disabled)
			}
			if strings.Contains(strings.Join(gotDisabled, ","), "SECRET") {
				t.Fatal("unrelated config value leaked")
			}
		})
	}

	badCases := []struct {
		name    string
		content string
	}{
		{name: "empty file", content: ``},
		{name: "malformed json", content: `{"commands":`},
		{name: "top level array", content: `[]`},
		{name: "top level null", content: `null`},
		{name: "commands array", content: `{"commands":[]}`},
		{name: "enabled wrong type", content: `{"commands":{"enabled":"false"}}`},
		{name: "disabled wrong type", content: `{"commands":{"arcadeDisabled":"dive"}}`},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			path := arcadeTestConfigFile(t, tc.content)
			_, err := arcadePreviewLoadConfig(path)
			if err == nil || strings.Contains(err.Error(), path) ||
				(tc.content != "" && strings.Contains(err.Error(), tc.content)) {
				t.Fatalf("damaged config accepted or echoed: %v", err)
			}
		})
	}
	folder := filepath.Join(t.TempDir(), "folder")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := arcadePreviewLoadConfig(folder); err == nil {
		t.Fatal("directory config path should fail")
	}

	path := arcadeTestConfigFile(t, `{"commands":{"enabled":false,"arcadeDisabled":["dive"]}}`)
	var gotDisabled []string
	var stdout bytes.Buffer
	err := runArcadePreview(
		context.Background(),
		strings.NewReader(`{"query":"#游乐场"}`),
		&stdout,
		path,
		time.Now,
		func(_ context.Context, _ *store.Store, disabled []string, _, _, _, _ string, _ time.Time) (arcade.Result, error) {
			gotDisabled = append([]string(nil), disabled...)
			return arcade.Result{Text: "暂停开放"}, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotDisabled) != 1 || gotDisabled[0] != "all" {
		t.Fatalf("disabled commands switch not applied: %v", gotDisabled)
	}
}

func TestArcadePreviewFailureAndImageLimits(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.json")
	sensitive := "private-error-/tmp/path-user-123"
	previewErr := func(context.Context, *store.Store, []string, string, string, string, string, time.Time) (arcade.Result, error) {
		return arcade.Result{Text: "partial"}, errors.New(sensitive)
	}
	var stdout bytes.Buffer
	err := runArcadePreview(
		context.Background(), strings.NewReader(`{"query":"#游乐场"}`), &stdout,
		missing, time.Now, previewErr,
	)
	if err == nil || strings.Contains(err.Error(), sensitive) || stdout.Len() != 0 {
		t.Fatalf("unsafe or partial preview error: err=%v out=%q", err, stdout.String())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Millisecond)
	defer cancel()
	blocked := func(inner context.Context, _ *store.Store, _ []string, _, _, _, _ string, _ time.Time) (arcade.Result, error) {
		<-inner.Done()
		return arcade.Result{Text: "late"}, inner.Err()
	}
	stdout.Reset()
	err = runArcadePreview(
		ctx, strings.NewReader(`{"query":"#游乐场"}`), &stdout,
		missing, time.Now, blocked,
	)
	if err == nil || stdout.Len() != 0 || ctx.Err() == nil {
		t.Fatalf("timeout not handled: err=%v out=%q ctx=%v", err, stdout.String(), ctx.Err())
	}

	panicking := func(context.Context, *store.Store, []string, string, string, string, string, time.Time) (arcade.Result, error) {
		panic(sensitive)
	}
	stdout.Reset()
	err = runArcadePreview(
		context.Background(), strings.NewReader(`{"query":"#游乐场"}`), &stdout,
		missing, time.Now, panicking,
	)
	if err == nil || strings.Contains(err.Error(), sensitive) || stdout.Len() != 0 {
		t.Fatalf("panic leaked or wrote output: err=%v out=%q", err, stdout.String())
	}

	signature := []byte(arcadePreviewPNGSignature)
	tooLarge := append(append([]byte(nil), signature...), make([]byte, arcadePreviewMaxPNG-len(signature)+1)...)
	if err := arcadePreviewWrite(io.Discard, arcade.Result{Text: "big", PNG: tooLarge}); err == nil {
		t.Fatal("png over 1 MiB accepted")
	}
	invalidPNG := []byte("not-a-png")
	if err := arcadePreviewWrite(io.Discard, arcade.Result{Text: "bad", PNG: invalidPNG}); err == nil {
		t.Fatal("invalid png signature accepted")
	}
	exact := append(append([]byte(nil), signature...), make([]byte, arcadePreviewMaxPNG-len(signature))...)
	if err := arcadePreviewWrite(io.Discard, arcade.Result{Text: "limit", PNG: exact}); err != nil {
		t.Fatalf("png at exact 1 MiB limit rejected: %v", err)
	}
}

func TestArcadePreviewRealUnboundIntegration(t *testing.T) {
	now := func() time.Time {
		return time.Date(2026, 5, 2, 18, 30, 0, 0, time.UTC)
	}
	missing := filepath.Join(t.TempDir(), "missing.json")

	run := func(input, configPath string) arcadePreviewResponse {
		t.Helper()
		var stdout bytes.Buffer
		err := runArcadePreview(
			context.Background(),
			strings.NewReader(input),
			&stdout,
			configPath,
			now,
			arcade.Preview,
		)
		if err != nil {
			t.Fatalf("preview %s failed: %v", input, err)
		}
		response, fields := arcadeTestDecodeOutput(t, stdout.Bytes())
		for key := range fields {
			if key != "text" && key != "png" {
				t.Fatalf("unexpected output field %q", key)
			}
		}
		if strings.Contains(response.Text, "【排练室】") {
			if strings.Contains(response.Text, arcadePreviewBanner) ||
				!strings.Contains(response.Text, "未连接真实存档") {
				t.Fatalf("duplicate rehearsal marker: %q", response.Text)
			}
		} else if !strings.Contains(response.Text, "演练") || !strings.Contains(response.Text, "未连接群存档") ||
			strings.Count(response.Text, arcadePreviewBanner) != 1 {
			t.Fatalf("missing unbound markers: %q", response.Text)
		}
		return response
	}

	menu := run(`{"query":"#游乐场"}`, missing)
	if menu.PNG != "" || !strings.Contains(menu.Text, "游乐场") || !strings.Contains(menu.Text, "【排练室】") ||
		strings.Contains(menu.Text, arcadePreviewBanner) {
		t.Fatalf("unexpected menu preview: %+v", menu)
	}
	writeAttempt := run(`{"query":"#造街 书店"}`, missing)
	if writeAttempt.PNG != "" || !strings.Contains(writeAttempt.Text, "只读") ||
		!strings.Contains(writeAttempt.Text, "不会执行") {
		t.Fatalf("write query was not refused: %+v", writeAttempt)
	}
	view := run(`{"query":"#街景"}`, missing)
	if !strings.Contains(view.Text, "【排练室】") || strings.Contains(view.Text, arcadePreviewBanner) {
		t.Fatalf("street view missing rehearsal note: %q", view.Text)
	}
	decoded, err := base64.StdEncoding.DecodeString(view.PNG)
	if err != nil || len(decoded) == 0 || len(decoded) > arcadePreviewMaxPNG {
		t.Fatalf("invalid street view base64: len=%d err=%v", len(decoded), err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(decoded))
	if err != nil || cfg.Width != 640 || cfg.Height != 360 {
		t.Fatalf("invalid street png: cfg=%+v err=%v", cfg, err)
	}

	disabledConfig := arcadeTestConfigFile(t, `{"commands":{"arcadeDisabled":["street"]}}`)
	disabled := run(`{"query":"#造街 书店"}`, disabledConfig)
	if disabled.PNG != "" || !strings.Contains(disabled.Text, "暂未开放") {
		t.Fatalf("module disable switch ignored: %+v", disabled)
	}
	allOffConfig := arcadeTestConfigFile(t, `{"commands":{"enabled":false}}`)
	allOff := run(`{"query":"#游乐场"}`, allOffConfig)
	if allOff.PNG != "" || !strings.Contains(allOff.Text, "暂停开放") {
		t.Fatalf("commands enable switch ignored: %+v", allOff)
	}
}

func TestArcadePreviewCommandRejectsArguments(t *testing.T) {
	err := cmdArcadePreview([]string{"--secret-path=/tmp/nope"})
	if err == nil || strings.Contains(err.Error(), "secret-path") || strings.Contains(err.Error(), "/tmp/nope") {
		t.Fatalf("command arguments echoed or accepted: %v", err)
	}
}
