package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"time"

	"lilith-bot/internal/external"
	"lilith-bot/internal/media"
	"lilith-bot/internal/model"
	"lilith-bot/internal/outbound"
	"lilith-bot/internal/runtime"
	"lilith-bot/internal/tools"
)

func newListener(listen string) (net.Listener, error) { return net.Listen("tcp", listen) }

// setupExtensions constructs per-bot media services. Optional extensions
// degrade to unavailable instead of blocking the core bot.
func (a *App) setupExtensions(ctx context.Context) error {
	cfg := a.cfg
	for _, id := range a.botOrder {
		root := a.bots[id].root
		cache := media.NewImageCache(root, cfg.Images, a.log)
		images := media.NewImageStore(root, cfg.Images, a.fetcher, a.log)
		ext := tools.BotExtensions{Images: images, Cache: cache}
		if cfg.Stickers.IsEnabled() {
			ext.Stickers = media.NewStickerLibrary(root, cfg.Stickers, a.log)
		}
		if cfg.Aigengtu.IsEnabled() {
			if ag, err := media.NewAigengtu(cfg.Aigengtu, cache, a.log); err != nil {
				a.log.Warn("media.aigengtu.init_failed", "bot", id, "err", err)
			} else {
				ext.Aigengtu = ag
				if !ag.Available() {
					a.log.Info("media.aigengtu.unavailable", "bot", id, "archive_root", cfg.Aigengtu.ArchiveRoot)
				}
			}
		}
		ttsCfg := cfg.BotTTS(a.bots[id].cfg)
		if ttsCfg.IsEnabled() {
			if t, err := media.NewTTS(ttsCfg, cfg.Env.Get, a.log); err != nil {
				a.log.Warn("media.tts.init_failed", "bot", id, "err", err)
			} else {
				ext.TTS = t
				if !t.Available() {
					a.log.Info("media.tts.unavailable", "bot", id, "mode", ttsCfg.Mode)
				}
			}
		}
		if cfg.Bangumi.IsEnabled() {
			if bg, err := media.NewBangumi(cfg.Bangumi, root, cache, a.log); err != nil {
				a.log.Warn("media.bangumi.init_failed", "bot", id, "err", err)
			} else {
				ext.Bangumi = bg
				if !bg.Available() {
					a.log.Info("media.bangumi.unavailable", "bot", id, "db", cfg.Bangumi.DB)
				}
			}
		}
		// Dragon is a per-bot capability (old config: dragon.botId = gm). Only
		// the designated bot gets the generator and the tool.
		if cfg.Dragon.IsEnabled() && (cfg.Dragon.BotID == "" || cfg.Dragon.BotID == id) {
			if d, err := media.NewDragon(cfg.Dragon, root, a.log); err != nil {
				a.log.Warn("media.dragon.init_failed", "bot", id, "err", err)
			} else {
				ext.Dragon = d
				if !d.Available() {
					a.log.Info("media.dragon.unavailable", "bot", id)
				}
			}
		}
		a.extByBot[id] = ext
		a.services.SetBotExtensions(id, ext)
	}
	// External MCP plugin manager is wired by wireExternal when available.
	a.wireExternal(ctx)
	return nil
}

// ingestImages downloads inbound images, persists them in the chat store and
// feeds the group sticker library. Errors per attachment never fail the text
// message; the caller logs and continues.
func (a *App) ingestImages(ctx context.Context, botID string, conv model.Conversation, line int64, msgKey string, in *model.Inbound) ([]model.LocalImage, error) {
	ext, ok := a.extByBot[botID]
	if !ok || ext.Images == nil {
		return nil, nil
	}
	var out []model.LocalImage
	label := strings.TrimSpace(in.Content)
	if r := []rune(label); len(r) > 80 {
		label = string(r[:80])
	}
	if label == "" {
		label = "[图片]"
	}
	for _, att := range in.Attachments {
		if !att.IsImage() {
			continue
		}
		stored, err := ext.Images.Ingest(ctx, conv, line, msgKey, att)
		if err != nil {
			a.log.Warn("media.image.ingest_failed", "bot", botID, "conv", conv.Key(), "err", err)
			continue
		}
		out = append(out, model.LocalImage{Ref: stored.Ref, Path: stored.Path, ContentType: stored.ContentType,
			Width: stored.Width, Height: stored.Height, Bytes: stored.Bytes})
		if ext.Stickers != nil {
			if data, err := ext.Images.Read(conv, stored.Ref); err == nil {
				if err := ext.Stickers.Record(ctx, media.StickerHash(data), data, stored.Ext, stored.ContentType, label, in.AuthorID); err != nil {
					a.log.Warn("media.sticker.record_failed", "bot", botID, "err", err)
				}
			}
		}
	}
	return out, nil
}

// roleCommand handles #角色/#抽卡 without an LLM turn.
func (a *App) roleCommand(ctx context.Context, b *runtime.BotBundle, env *tools.Env, text string) (bool, error) {
	if a.cfg.Mode != "agent" && a.cfg.Mode != "echo" {
		return false, nil
	}
	ext := a.extByBot[b.ID]
	if ext.Bangumi == nil || !ext.Bangumi.Available() {
		return false, nil
	}
	cmd, ok := media.ParseCommand(text)
	if !ok {
		return false, nil
	}
	cooldown := time.Duration(a.cfg.Bangumi.CommandCooldownMs) * time.Millisecond
	if cooldown <= 0 {
		cooldown = 4 * time.Second
	}
	a.roleMu.Lock()
	last := a.roleLast[b.ID]
	allowed := last.IsZero() || time.Since(last) >= cooldown
	if allowed {
		a.roleLast[b.ID] = time.Now()
	}
	a.roleMu.Unlock()
	if !allowed {
		_, err := env.Sender.Send(ctx, env.Conv, outbound.Payload{TurnKey: env.TurnKey, TriggerKey: env.TriggerKey, MsgID: env.MsgID,
			Final: true, Text: "稍等一下，刚刚才抽过一次。", ForceText: true})
		return true, err
	}
	res, err := ext.Bangumi.Draw(ctx, cmd)
	if err != nil {
		_, sendErr := env.Sender.Send(ctx, env.Conv, outbound.Payload{TurnKey: env.TurnKey, TriggerKey: env.TriggerKey, MsgID: env.MsgID,
			Final: true, Text: "这次没抽到合适的角色，换个条件再试试。", ForceText: true})
		a.log.Warn("media.bangumi.draw_failed", "bot", b.ID, "err", err)
		return true, sendErr
	}
	textOut := strings.TrimSpace(res.Text)
	hasImage := len(res.Image) > 0
	if textOut == "" && !hasImage {
		textOut = "这次没抽到合适的角色，换个条件再试试。"
	}
	if hasImage && textOut != "" {
		if _, err := env.Sender.Send(ctx, env.Conv, outbound.Payload{TurnKey: env.TurnKey, TriggerKey: env.TriggerKey, MsgID: env.MsgID,
			Final: false, Text: textOut, ForceText: true}); err != nil {
			return true, err
		}
	}
	if hasImage {
		name := "bangumi." + res.ImageExt
		if res.ImageExt == "" {
			name = "bangumi.png"
		}
		mt := res.ImageContentType
		if mt == "" {
			mt = media.ImageContentType(res.ImageExt)
		}
		_, err = env.Sender.Send(ctx, env.Conv, outbound.Payload{TurnKey: env.TurnKey, TriggerKey: env.TriggerKey, MsgID: env.MsgID,
			Final: true, ImageData: res.Image, ImageName: name, ImageContentType: mt})
		return true, err
	}
	_, err = env.Sender.Send(ctx, env.Conv, outbound.Payload{TurnKey: env.TurnKey, TriggerKey: env.TriggerKey, MsgID: env.MsgID,
		Final: true, Text: textOut, ForceText: true})
	return true, err
}

// maintenanceLoop periodically prunes images/stickers/caches and expired
// dedup/passive rows. Intervals come from config; failures only log.
func (a *App) maintenanceLoop(ctx context.Context) {
	minutes := a.cfg.Images.PruneIntervalMinutes
	if minutes <= 0 {
		minutes = 60
	}
	interval := time.Duration(minutes) * time.Minute
	t := time.NewTicker(interval)
	defer t.Stop()
	// One run shortly after startup to clean old data without delaying boot.
	startTimer := time.NewTimer(20 * time.Second)
	defer startTimer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-startTimer.C:
			a.runMaintenance(ctx)
		case <-t.C:
			a.runMaintenance(ctx)
		}
	}
}

func (a *App) runMaintenance(ctx context.Context) {
	for _, id := range a.botOrder {
		ext := a.extByBot[id]
		if ext.Images != nil {
			if err := ext.Images.PruneAll(ctx); err != nil {
				a.log.Warn("media.image.prune_failed", "bot", id, "err", err)
			}
		}
		if ext.Cache != nil {
			if err := ext.Cache.Prune(); err != nil {
				a.log.Warn("media.cache.prune_failed", "bot", id, "err", err)
			}
		}
		if ext.Stickers != nil {
			if err := ext.Stickers.Prune(ctx); err != nil {
				a.log.Warn("media.sticker.prune_failed", "bot", id, "err", err)
			}
		}
		if b := a.bots[id]; b != nil && b.store != nil {
			if n, err := b.store.PurgeDedup(ctx); err == nil {
				a.log.Debug("store.dedup.purged", "bot", id, "rows", n)
			}
			_, _ = b.store.PurgePassive(ctx)
		}
	}
}

// wireExternal starts the MCP plugin manager. Plugin failures are isolated:
// the core bot keeps running and /healthz still works.
func (a *App) wireExternal(ctx context.Context) {
	if !a.cfg.Plugins.IsEnabled() || strings.TrimSpace(a.cfg.Plugins.Dir) == "" {
		return
	}
	m := external.NewManager(a.cfg.Plugins, a.log)
	if err := m.Start(ctx); err != nil {
		a.log.Warn("external.start_failed", "err", err)
		return
	}
	a.ext = m
	a.extras = append(a.extras, func() {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := m.Close(c); err != nil {
			a.log.Warn("external.close_failed", "err", err)
		}
	})
}

type externalAdapter struct{ m *external.Manager }

func (e externalAdapter) Tools() []tools.ExternalTool {
	var out []tools.ExternalTool
	if e.m == nil {
		return out
	}
	for _, p := range e.m.Plugins() {
		if !p.Available {
			continue
		}
		for _, t := range p.Tools {
			out = append(out, tools.ExternalTool{Name: external.QualifiedName(p.Name, t.Name),
				Description: t.Description, InputSchema: t.InputSchema})
		}
	}
	return out
}

func (e externalAdapter) Call(ctx context.Context, name string, args json.RawMessage) (tools.ExternalResult, error) {
	if e.m == nil {
		return tools.ExternalResult{}, fmt.Errorf("external plugins are disabled")
	}
	res, err := e.m.Call(ctx, name, args)
	if err != nil {
		return tools.ExternalResult{}, err
	}
	return tools.ExternalResult{Text: res.Text, IsError: res.IsError}, nil
}

var _ = fmt.Sprintf
