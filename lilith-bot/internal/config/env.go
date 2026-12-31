package config

import (
	"bufio"
	"os"
	"strings"
)

// ParseEnvFile parses the simple KEY=VALUE .env dialect used by dsh-qq.
// It never expands variables and never executes anything.
func ParseEnvFile(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := make(map[string]string)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 4096), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 {
			if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
				v = v[1 : len(v)-1]
			}
		}
		out[k] = v
	}
	return out, sc.Err()
}

// Env is an environment view: process env wins over the .env file.
type Env struct {
	File map[string]string
}

func (e *Env) Get(key string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	if e != nil {
		return e.File[key]
	}
	return ""
}
