package tools

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"lilith-bot/internal/config"
	"lilith-bot/internal/safefetch"
	"lilith-bot/internal/search"
)

// Services carries the optional extension services. Nil fields mean the
// corresponding tool is not registered. It is filled by the app wiring once
// media/external packages are constructed.
type Services struct {
	Config          config.Config
	Search          *search.Client
	Fetcher         *safefetch.Client
	BotRoots        map[string]string
	BotToolPatterns map[string][]string
	// Extension fields are added in services_ext.go.
	ext extensionServices
}

func (s *Services) botRoot(botID string) (string, error) {
	if s == nil || s.BotRoots == nil {
		return "", errors.New("bot root is not configured")
	}
	r, ok := s.BotRoots[botID]
	if !ok || r == "" {
		return "", fmt.Errorf("bot %q has no root", botID)
	}
	return r, nil
}

// allowedRoots returns realpaths that a local tool may read. It is scoped to
// this bot; other bots' directories are never allowed.
func (s *Services) allowedRoots(botID string) ([]string, error) {
	root, err := s.botRoot(botID)
	if err != nil {
		return nil, err
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		// The root may not exist yet; Dir is still safe to compare against.
		real = filepath.Clean(root)
	}
	roots := []string{real}
	// The read-only aigengtu archive is an operator-configured asset.
	if a := s.Config.Aigengtu.ArchiveRoot; a != "" {
		if ra, err := filepath.EvalSymlinks(a); err == nil {
			roots = append(roots, ra)
		} else {
			roots = append(roots, filepath.Clean(a))
		}
	}
	return roots, nil
}

// resolveAllowed validates that path (absolute or relative to the bot root)
// resolves inside an allowed root and returns its real path.
func (s *Services) resolveAllowed(botID, path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("path is empty")
	}
	root, err := s.botRoot(botID)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	real, err := filepath.EvalSymlinks(filepath.Clean(path))
	if err != nil {
		return "", fmt.Errorf("resolve path: %w", err)
	}
	roots, err := s.allowedRoots(botID)
	if err != nil {
		return "", err
	}
	for _, r := range roots {
		rel, err := filepath.Rel(r, real)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return real, nil
		}
	}
	return "", errors.New("path is outside this bot's allowed workspace")
}
