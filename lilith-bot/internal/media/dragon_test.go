package media

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lilith-bot/internal/config"
)

func writeFakePython(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fake-python")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func TestDragonRenderUsesMinimalEnvAndValidatesOutput(t *testing.T) {
	root := t.TempDir()
	scriptPath := filepath.Join(root, "scripts", "dragon-gen.py")
	writeTestFile(t, scriptPath, []byte("# fake script\n"), 0o640)
	pkg := t.TempDir()
	fake := writeFakePython(t, `#!/bin/sh
out=""
prev=""
for a in "$@"; do
  if [ "$prev" = "--out-dir" ]; then out="$a"; fi
  prev="$a"
done
mkdir -p "$out"
printf 'fake-png' > "$out/meme.png"
env > "$out/env.txt"
printf 'noise\n'
printf '{"path":"%s/meme.png"}\n' "$out"
`)
	t.Setenv("SECRET_MUST_NOT_LEAK", "super-secret-value")
	d, err := NewDragon(config.DragonConfig{
		Enabled: boolPtr(true), BotID: "gm", PythonPath: fake, ScriptPath: scriptPath,
		PackageSrc: pkg, TimeoutMs: 2000,
	}, root, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	if !d.Available() {
		t.Fatal("dragon should be available with existing script and fake interpreter")
	}
	path, err := d.Render(context.Background(), "测试龙图")
	if err != nil {
		t.Fatal(err)
	}
	realRoot, _ := filepath.EvalSymlinks(root)
	realPath, _ := filepath.EvalSymlinks(filepath.Join(root, "tmp", "dragon", "meme.png"))
	if path != realPath || !withinDir(realRoot, path) {
		t.Fatalf("render path = %q, want inside %q", path, realRoot)
	}
	if got := string(mustReadFile(t, path)); got != "fake-png" {
		t.Fatalf("generated file = %q", got)
	}
	envText := string(mustReadFile(t, filepath.Join(root, "tmp", "dragon", "env.txt")))
	if strings.Contains(envText, "SECRET_MUST_NOT_LEAK") || strings.Contains(envText, "super-secret-value") {
		t.Fatalf("parent environment leaked into dragon: %s", envText)
	}
	if !strings.Contains(envText, "PYTHONPATH="+pkg) {
		t.Fatalf("PYTHONPATH is not the configured packageSrc: %s", envText)
	}
	if !strings.Contains(envText, "PATH=") || !strings.Contains(envText, "HOME=") || !strings.Contains(envText, "LANG=") {
		t.Fatalf("minimal environment incomplete: %s", envText)
	}
}

func TestDragonFailuresAreErrorsAndPathIsContained(t *testing.T) {
	root := t.TempDir()
	scriptPath := filepath.Join(root, "scripts", "dragon-gen.py")
	writeTestFile(t, scriptPath, []byte("# fake script\n"), 0o640)
	pkg := t.TempDir()

	// Missing interpreter/script yields Available=false and an error from Render.
	missing, err := NewDragon(config.DragonConfig{
		PythonPath: filepath.Join(t.TempDir(), "missing-python"), ScriptPath: scriptPath, PackageSrc: pkg, TimeoutMs: 500,
	}, root, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	if missing.Available() {
		t.Fatal("missing interpreter should be unavailable")
	}
	if _, err := missing.Render(context.Background(), "x"); err == nil {
		t.Fatal("missing interpreter render must fail")
	}
	noScript, _ := NewDragon(config.DragonConfig{
		PythonPath: writeFakePython(t, "#!/bin/sh\nexit 0\n"), ScriptPath: filepath.Join(t.TempDir(), "missing.py"), TimeoutMs: 500,
	}, root, testLogger())
	if noScript.Available() {
		t.Fatal("missing script should be unavailable")
	}
	noPkg, _ := NewDragon(config.DragonConfig{
		PythonPath: writeFakePython(t, "#!/bin/sh\nexit 0\n"), ScriptPath: scriptPath,
		PackageSrc: filepath.Join(t.TempDir(), "missing-pkg"), TimeoutMs: 500,
	}, root, testLogger())
	if noPkg.Available() {
		t.Fatal("missing packageSrc should be unavailable")
	}

	// Script returning an existing file outside botRoot is rejected.
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "outside.png")
	if err := os.WriteFile(outsideFile, []byte("outside"), 0o640); err != nil {
		t.Fatal(err)
	}
	payload := fmt.Sprintf(`{"path":%q}`, outsideFile)
	escape := writeFakePython(t, fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' %s\n", shellQuote(payload)))
	escaping, _ := NewDragon(config.DragonConfig{PythonPath: escape, ScriptPath: scriptPath, TimeoutMs: 5000}, root, testLogger())
	if _, err := escaping.Render(context.Background(), "escape"); err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("outside output error = %v", err)
	}

	// Bad stdout is a contextual error, not a panic.
	bad := writeFakePython(t, "#!/bin/sh\necho not-json\n")
	badD, _ := NewDragon(config.DragonConfig{PythonPath: bad, ScriptPath: scriptPath, TimeoutMs: 5000}, root, testLogger())
	if _, err := badD.Render(context.Background(), "bad"); err == nil || !strings.Contains(err.Error(), "unexpected output") {
		t.Fatalf("bad output error = %v", err)
	}

	// Timeout kills the script and returns an error.
	slow := writeFakePython(t, "#!/bin/sh\nsleep 5\n")
	slowD, _ := NewDragon(config.DragonConfig{PythonPath: slow, ScriptPath: scriptPath, TimeoutMs: 100}, root, testLogger())
	start := time.Now()
	_, err = slowD.Render(context.Background(), "slow")
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("timeout error = %v", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("timeout handling took %s", elapsed)
	}
}

func TestDragonEmbeddedScriptMaterialization(t *testing.T) {
	if len(DragonScript) == 0 || !strings.Contains(string(DragonScript), "TextToDragon") {
		t.Fatal("embedded dragon-gen.py is missing")
	}
	dst := filepath.Join(t.TempDir(), "dragon-gen.py")
	if err := WriteDragonScript(dst); err != nil {
		t.Fatal(err)
	}
	if string(mustReadFile(t, dst)) != string(DragonScript) {
		t.Fatal("materialized dragon script differs")
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&0o111 == 0 {
		t.Fatal("materialized dragon script is not executable")
	}
	onDisk := filepath.Join("data", "dragon-gen.py")
	if string(mustReadFile(t, onDisk)) != string(DragonScript) {
		t.Fatal("embedded copy differs from data/dragon-gen.py")
	}
}
