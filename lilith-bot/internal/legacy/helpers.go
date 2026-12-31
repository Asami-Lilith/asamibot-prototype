package legacy

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"lilith-bot/internal/model"
	"lilith-bot/internal/store"
)

// copyChatFiles copies a legacy chat directory except history.jsonl (which is
// rebuilt from imported rows so SQLite and JSONL stay consistent).
func copyChatFiles(srcChat, destChat string, stats *Stats) error {
	entries, err := os.ReadDir(srcChat)
	if err != nil {
		return err
	}
	for _, ent := range entries {
		name := ent.Name()
		if name == "history.jsonl" {
			continue
		}
		src := filepath.Join(srcChat, name)
		dst := filepath.Join(destChat, name)
		if ent.IsDir() {
			if err := copyTree(src, dst, stats, name == "images"); err != nil {
				return err
			}
			continue
		}
		if ent.Type().IsRegular() {
			if err := copyFile(src, dst); err != nil {
				return err
			}
		}
	}
	return nil
}

func copyTree(src, dst string, stats *Stats, countImages bool) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil // skip sockets/symlinks from the old tree
		}
		if err := copyFile(path, target); err != nil {
			return err
		}
		if countImages {
			stats.Images++
		}
		return nil
	})
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	sf, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sf.Close()
	tmp := dst + ".tmp-import"
	df, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(df, sf); err != nil {
		df.Close()
		os.Remove(tmp)
		return err
	}
	if err := df.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func copyStickers(src, dest string) (int, error) {
	entries, err := os.ReadDir(src)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return 0, err
	}
	n := 0
	for _, ent := range entries {
		if !ent.Type().IsRegular() {
			continue
		}
		if err := copyFile(filepath.Join(src, ent.Name()), filepath.Join(dest, ent.Name())); err != nil {
			return n, err
		}
		if ent.Name() != "index.json" {
			n++
		}
	}
	return n, nil
}

func parseLegacyTime(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05.000Z"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t
		}
	}
	return time.Time{}
}

// importHistoryFile streams one legacy history.jsonl.
func importHistoryFile(ctx context.Context, st *store.Store, conv model.Conversation, path string) (lines, imported, dup, bad int, err error) {
	f, oerr := os.Open(path)
	if errors.Is(oerr, os.ErrNotExist) {
		return 0, 0, 0, 0, nil
	}
	if oerr != nil {
		return 0, 0, 0, 0, oerr
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	index := 0
	for sc.Scan() {
		index++
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		lines++
		var rec legacyRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			bad++
			continue
		}
		at := parseLegacyTime(rec.At)
		if at.IsZero() {
			at = time.Now()
		}
		outbound := rec.Outbound || strings.EqualFold(rec.Sender, "bot")
		role := "user"
		if outbound {
			role = "assistant"
		}
		content := rec.Content
		if strings.TrimSpace(content) == "" {
			if len(rec.Images) > 0 || rec.ImageRef != "" {
				content = "[图片]"
			} else {
				content = "（空消息）"
			}
		}
		h := sha1.New()
		h.Write([]byte(rec.At + "\x00" + rec.MsgID + "\x00" + rec.Sender + "\x00" + rec.Content + "\x00" + rec.ImageRef))
		for _, im := range rec.Images {
			h.Write([]byte("\x00" + im.Ref))
		}
		msgKey := "legacy:" + conv.Key() + ":" + hex.EncodeToString(h.Sum(nil))[:20]
		msgKind := "text"
		switch {
		case rec.Image:
			msgKind = "image"
		case rec.Voice:
			msgKind = "voice"
		case rec.Card:
			msgKind = "card"
		}
		var meta json.RawMessage
		if rec.ImageRef != "" || len(rec.Images) > 0 {
			m := map[string]any{}
			if rec.ImageRef != "" {
				m["imageRef"] = rec.ImageRef
			}
			if len(rec.Images) > 0 {
				list := make([]map[string]any, 0, len(rec.Images))
				for _, im := range rec.Images {
					list = append(list, map[string]any{"ref": im.Ref, "bytes": im.Bytes, "width": im.Width, "height": im.Height, "contentType": im.ContentType})
				}
				m["images"] = list
			}
			m["imported"] = true
			meta, _ = json.Marshal(m)
		}
		sender := rec.Sender
		senderID := rec.Sender
		if outbound {
			sender = "bot"
			senderID = ""
		}
		_, inserted, aerr := st.AppendHistory(ctx, store.Message{
			ConvKey: conv.Key(), MsgKey: msgKey, Role: role, SenderID: senderID, Sender: sender,
			Content: content, Kind: msgKind, At: at, Meta: meta, Outbound: outbound,
		})
		if aerr != nil {
			return lines, imported, dup, bad, aerr
		}
		if inserted {
			imported++
		} else {
			dup++
		}
	}
	if err := sc.Err(); err != nil {
		return lines, imported, dup, bad, err
	}
	return lines, imported, dup, bad, nil
}
