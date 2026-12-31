package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"lilith-bot/internal/config"
	"lilith-bot/internal/media"
	"lilith-bot/internal/model"
	"lilith-bot/internal/outbound"
	"lilith-bot/internal/safefetch"
)

// BotExtensions carries the per-bot media services. Nil fields mean the tool
// is unavailable for that bot even if globally enabled.
type BotExtensions struct {
	Images   *media.ImageStore
	Cache    *media.ImageCache
	Stickers *media.StickerLibrary
	Aigengtu *media.Aigengtu
	TTS      *media.TTS
	Bangumi  *media.BangumiService
	Dragon   *media.Dragon
}

type extensionServices struct {
	images   map[string]*media.ImageStore
	caches   map[string]*media.ImageCache
	stickers map[string]*media.StickerLibrary
	aigengtu map[string]*media.Aigengtu
	tts      map[string]*media.TTS
	bangumi  map[string]*media.BangumiService
	dragon   map[string]*media.Dragon
}

// SetBotExtensions registers a bot's media services before turns start.
func (s *Services) SetBotExtensions(botID string, e BotExtensions) {
	if s.ext.images == nil {
		s.ext = extensionServices{
			images: map[string]*media.ImageStore{}, caches: map[string]*media.ImageCache{},
			stickers: map[string]*media.StickerLibrary{}, aigengtu: map[string]*media.Aigengtu{},
			tts: map[string]*media.TTS{}, bangumi: map[string]*media.BangumiService{},
			dragon: map[string]*media.Dragon{},
		}
	}
	if e.Images != nil {
		s.ext.images[botID] = e.Images
	}
	if e.Cache != nil {
		s.ext.caches[botID] = e.Cache
	}
	if e.Stickers != nil {
		s.ext.stickers[botID] = e.Stickers
	}
	if e.Aigengtu != nil {
		s.ext.aigengtu[botID] = e.Aigengtu
	}
	if e.TTS != nil {
		s.ext.tts[botID] = e.TTS
	}
	if e.Bangumi != nil {
		s.ext.bangumi[botID] = e.Bangumi
	}
	if e.Dragon != nil {
		s.ext.dragon[botID] = e.Dragon
	}
}

func (s *Services) botExtensions(botID string) BotExtensions {
	if s == nil {
		return BotExtensions{}
	}
	return BotExtensions{Images: s.ext.images[botID], Cache: s.ext.caches[botID], Stickers: s.ext.stickers[botID],
		Aigengtu: s.ext.aigengtu[botID], TTS: s.ext.tts[botID], Bangumi: s.ext.bangumi[botID], Dragon: s.ext.dragon[botID]}
}

func (r *Registry) registerExtensions() {
	if r.services == nil {
		return
	}
	cfg := r.services.Config
	if cfg.Kaomoji.IsEnabled() {
		k, err := media.NewKaomoji()
		if err != nil {
			r.log.Warn("tools.kaomoji.unavailable", "err", err)
		} else if problems := k.Validate(); len(problems) == 0 {
			r.register(&funcTool{name: "qq_kaomoji", desc: "按情绪组返回颜文字候选（不发送消息）。情绪真的到位时挑一个，事实/正事/严肃话题不用。", params: schema(`{"type":"object","properties":{"group":{"type":"string","enum":["shy","tsun","angry","sulk","happy","sad","panic","soft","smug"]},"count":{"type":"integer","description":"1-8，默认3"},"exclude":{"type":"array","items":{"type":"string"},"description":"刚用过的颜文字"}},"required":["group"]}`),
				exec: func(ctx context.Context, env *Env, raw json.RawMessage) (Result, error) { return toolKaomoji(k, raw) }})
		}
	}
	if cfg.Stickers.IsEnabled() || (cfg.Aigengtu.IsEnabled() && cfg.Aigengtu.ArchiveRoot != "") {
		r.register(&funcTool{name: "qq_sticker", desc: "搜索表情包候选，不发送。source=archive 按语气/文案检索本地表情包库（可给 tone、query、type、id、exclude；withPaths=true 时返回本地图片路径）；source=group 找群友用过的相似图（query、limit）。拿到 path 后可 view_image 看一眼再用 qq_send_image 发送。", params: schema(`{"type":"object","properties":{"source":{"type":"string","enum":["archive","group"]},"tone":{"type":"string"},"query":{"type":"string"},"id":{"type":"string"},"type":{"type":"string"},"count":{"type":"integer"},"limit":{"type":"integer"},"exclude":{"type":"array","items":{"type":"string"}},"withPaths":{"type":"boolean"}},"required":["source"]}`),
			exec: toolSticker})
	}
	if cfg.TTS.IsEnabled() || anyBotVoiceEnabled(cfg.Bots) {
		r.register(&funcTool{name: "qq_send_voice", desc: "把一段文字用 TTS 读出来并发送到当前会话（需要语音服务可用）。适合对方明确想听声音时；不要用语音刷屏。text 长度受当前机器人的语音配置限制（如 200 或 800 字），超长请先缩短。", params: schema(`{"type":"object","properties":{"text":{"type":"string"},"style":{"type":"string"},"mode":{"type":"string","enum":["clone","design","preset"]},"voice":{"type":"string"},"sing":{"type":"boolean"},"presetVoice":{"type":"string"},"final":{"type":"boolean"}},"required":["text"]}`),
			exec: toolSendVoice})
	}
	if cfg.Bangumi.IsEnabled() {
		r.register(&funcTool{name: "qq_bangumi_random", desc: "从本地 Bangumi 索引随机抽一个 ACGN 角色并返回资料（不发送图片）。可按 role/kind/gender/year/minScore/tags 过滤。", params: schema(`{"type":"object","properties":{"role":{"type":"string"},"kind":{"type":"string"},"gender":{"type":"string"},"year":{"type":"integer"},"minScore":{"type":"number"},"tags":{"type":"array","items":{"type":"string"}}},"required":[]}`), exec: toolBangumiRandom})
		r.register(&funcTool{name: "qq_bangumi_search", desc: "在本地 Bangumi 索引里搜索角色或作品。kind=character 或 subject。", params: schema(`{"type":"object","properties":{"kind":{"type":"string","enum":["character","subject"]},"keywords":{"type":"string"},"limit":{"type":"integer"}},"required":["kind","keywords"]}`), exec: toolBangumiSearch})
		r.register(&funcTool{name: "qq_bangumi_subject", desc: "按 id 查看 Bangumi 作品详情和主要角色。", params: schema(`{"type":"object","properties":{"id":{"type":"integer"}},"required":["id"]}`), exec: toolBangumiSubject})
		r.register(&funcTool{name: "qq_bangumi_character", desc: "按 id 查看 Bangumi 角色详情和出场作品。", params: schema(`{"type":"object","properties":{"id":{"type":"integer"}},"required":["id"]}`), exec: toolBangumiCharacter})
	}
	if cfg.Dragon.IsEnabled() {
		r.register(&funcTool{name: "qq_dragon_image", desc: "把一段文案生成为龙图并发送到当前会话（需要 Dragon 生成器可用）。", params: schema(`{"type":"object","properties":{"text":{"type":"string"},"final":{"type":"boolean"}},"required":["text"]}`), exec: toolDragonImage})
	}
	if r.services.Search != nil && r.services.Search.Available() && r.services.Fetcher != nil {
		r.register(&funcTool{name: "qq_find_images", desc: "用 SearXNG 图片搜索按关键词找网图，下载到本机器人的图片缓存并返回本地路径和来源 URL。想发图时再用 qq_send_image(path=...)。", params: schema(`{"type":"object","properties":{"query":{"type":"string"},"limit":{"type":"integer","description":"1-5，默认3"}},"required":["query"]}`), exec: toolFindImages})
	}
}

// anyBotVoiceEnabled reports whether some bot's per-bot tts override enables
// voice while the global tts block is off.
func anyBotVoiceEnabled(bots []config.BotConfig) bool {
	for _, b := range bots {
		if len(b.TTS) == 0 || string(b.TTS) == "null" {
			continue
		}
		var probe struct {
			Enabled *bool `json:"enabled"`
		}
		if json.Unmarshal(b.TTS, &probe) == nil && probe.Enabled != nil && *probe.Enabled {
			return true
		}
	}
	return false
}

func toolKaomoji(k *media.Kaomoji, raw json.RawMessage) (Result, error) {
	var a struct {
		Group   string   `json:"group"`
		Count   int      `json:"count"`
		Exclude []string `json:"exclude"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return Result{}, err
	}
	if a.Group == "" {
		a.Group = "shy"
	}
	pick, err := k.Pick(a.Group, a.Count, a.Exclude)
	if err != nil {
		return Result{}, err
	}
	b, _ := json.Marshal(pick)
	return Result{Text: "（只返回候选，不发消息；挑一个合适的，不合适就别用）\n" + string(b)}, nil
}

func toolSticker(ctx context.Context, env *Env, raw json.RawMessage) (Result, error) {
	var a struct {
		Source    string   `json:"source"`
		Tone      string   `json:"tone"`
		Query     string   `json:"query"`
		ID        string   `json:"id"`
		Type      string   `json:"type"`
		Count     int      `json:"count"`
		Limit     int      `json:"limit"`
		Exclude   []string `json:"exclude"`
		WithPaths bool     `json:"withPaths"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return Result{}, err
	}
	ext := env.Services.botExtensions(env.BotID)
	excl := map[string]bool{}
	for _, e := range a.Exclude {
		excl[e] = true
	}
	switch a.Source {
	case "archive":
		if ext.Aigengtu == nil || !ext.Aigengtu.Available() {
			return Result{}, errors.New("本地表情包归档未配置或不可用")
		}
		if a.ID != "" {
			c, err := ext.Aigengtu.Lookup(a.ID)
			if err != nil {
				return Result{}, err
			}
			out := map[string]any{"candidate": c}
			if a.WithPaths && ext.Cache != nil {
				if p, err := ext.Aigengtu.Materialize(c.ID, ext.Cache); err == nil {
					out["path"] = p
				} else {
					out["pathError"] = err.Error()
				}
			}
			b, _ := json.Marshal(out)
			return Result{Text: "（只返回候选，不发消息）\n" + string(b)}, nil
		}
		count := a.Count
		if count <= 0 {
			count = 3
		}
		if count > 8 {
			count = 8
		}
		cands, err := ext.Aigengtu.Search(a.Query, a.Tone, count+len(excl))
		if err != nil {
			return Result{}, err
		}
		var out []map[string]any
		for _, c := range cands {
			if excl[c.ID] {
				continue
			}
			if a.Type != "" && !strings.EqualFold(a.Type, c.Type) {
				continue
			}
			m := map[string]any{"id": c.ID, "ref": c.Ref, "caption": c.Caption, "type": c.Type, "tone": c.Tone, "tones": c.Tones, "quote": c.Quote}
			if a.WithPaths {
				if ext.Cache != nil {
					if p, err := ext.Aigengtu.Materialize(c.ID, ext.Cache); err == nil {
						m["path"] = p
					} else {
						m["pathError"] = err.Error()
					}
				}
			}
			out = append(out, m)
			if len(out) >= count {
				break
			}
		}
		b, _ := json.Marshal(map[string]any{"source": "archive", "candidates": out})
		return Result{Text: "（只返回候选，不发消息）\n" + string(b)}, nil
	case "group":
		if ext.Stickers == nil {
			return Result{}, errors.New("群表情包库未启用")
		}
		limit := a.Limit
		if limit <= 0 {
			limit = 5
		}
		if limit > 10 {
			limit = 10
		}
		hits, err := ext.Stickers.Search(a.Query, limit+len(excl))
		if err != nil {
			return Result{}, err
		}
		var out []media.StickerHit
		for _, h := range hits {
			if excl[h.Hash] {
				continue
			}
			out = append(out, h)
			if len(out) >= limit {
				break
			}
		}
		b, _ := json.Marshal(map[string]any{"source": "group", "candidates": out})
		return Result{Text: "（只返回候选，不发消息；Path 可直接给 qq_send_image）\n" + string(b)}, nil
	default:
		return Result{}, errors.New("source 必须是 archive 或 group")
	}
}

func toolSendVoice(ctx context.Context, env *Env, raw json.RawMessage) (Result, error) {
	var a struct {
		Text        string `json:"text"`
		Style       string `json:"style"`
		Mode        string `json:"mode"`
		Voice       string `json:"voice"`
		Sing        bool   `json:"sing"`
		PresetVoice string `json:"presetVoice"`
		Final       bool   `json:"final"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return Result{}, err
	}
	if strings.TrimSpace(a.Text) == "" {
		return Result{}, errors.New("text 不能为空")
	}
	if env.Conv.Kind == model.KindGuildChannel || env.Conv.Kind == model.KindGuildDM {
		return Result{}, errors.New("频道/频道私信不支持直接发送语音；请改用文字回复")
	}
	ext := env.Services.botExtensions(env.BotID)
	if ext.TTS == nil || !ext.TTS.Available() {
		return Result{}, errors.New("语音服务未启用或不可用")
	}
	max := ext.TTS.MaxChars()
	if max <= 0 {
		max = 800
	}
	if utf8.RuneCountInString(a.Text) > max {
		return Result{}, fmt.Errorf("text 超过 %d 字，请缩短后再合成", max)
	}
	data, mt, err := ext.TTS.Synthesize(ctx, a.Text, media.VoiceOptions{Mode: a.Mode, Voice: a.Voice, Style: a.Style, Sing: a.Sing, PresetVoice: a.PresetVoice})
	if err != nil {
		return Result{}, err
	}
	name := "voice.wav"
	if strings.Contains(mt, "mpeg") || strings.Contains(mt, "mp3") {
		name = "voice.mp3"
	}
	sum, err := env.Sender.Send(ctx, env.Conv, outbound.Payload{TurnKey: env.TurnKey, TriggerKey: env.TriggerKey, MsgID: env.MsgID,
		VoiceData: data, VoiceName: name, Text: a.Text, Final: a.Final})
	if err != nil {
		return Result{}, err
	}
	return Result{Text: "语音已发送。", Sent: sum.Sent+sum.Duplicates > 0, EndTurn: a.Final}, nil
}

func bangumiFromEnv(env *Env) (*media.BangumiService, error) {
	ext := env.Services.botExtensions(env.BotID)
	if ext.Bangumi == nil || !ext.Bangumi.Available() {
		return nil, errors.New("Bangumi 索引未配置或不可用")
	}
	return ext.Bangumi, nil
}

func formatCharacter(c media.Character, withSubjects bool) string {
	name := c.Name
	if c.CnName != "" && c.CnName != c.Name {
		name += "（" + c.CnName + "）"
	}
	lines := []string{"角色：" + name}
	if len(c.Aliases) > 0 {
		lines = append(lines, "别名："+strings.Join(c.Aliases, "、"))
	}
	if c.Gender != "" {
		lines = append(lines, "性别："+c.Gender)
	}
	if c.Collects > 0 || c.Comments > 0 {
		lines = append(lines, fmt.Sprintf("收藏 %d / 评论 %d", c.Collects, c.Comments))
	}
	if c.Summary != "" {
		s := []rune(strings.TrimSpace(c.Summary))
		if len(s) > 300 {
			s = append(s[:300], '…')
		}
		lines = append(lines, "简介："+string(s))
	}
	if withSubjects && c.Subjects > 0 {
		lines = append(lines, fmt.Sprintf("出场作品数：%d", c.Subjects))
	}
	return strings.Join(lines, "\n")
}

func formatSubject(s media.Subject, withCharacters bool) string {
	name := s.Name
	if s.NameCn != "" && s.NameCn != s.Name {
		name += "（" + s.NameCn + "）"
	}
	lines := []string{"作品：" + name}
	if s.Kind != "" {
		lines = append(lines, "类型："+s.Kind)
	}
	if s.Date != "" {
		line := "播出/发售：" + s.Date
		if s.Score > 0 {
			line += fmt.Sprintf(" | 评分 %.2f", s.Score)
		}
		if s.Rank > 0 {
			line += fmt.Sprintf(" | 排名 #%d", s.Rank)
		}
		lines = append(lines, line)
	} else if s.Score > 0 {
		lines = append(lines, fmt.Sprintf("评分 %.2f", s.Score))
	}
	if len(s.Tags) > 0 {
		lines = append(lines, "标签："+strings.Join(s.Tags, "、"))
	}
	if s.Summary != "" {
		lines = append(lines, "简介："+s.Summary)
	}
	if withCharacters && s.Characters > 0 {
		lines = append(lines, fmt.Sprintf("角色数：%d", s.Characters))
	}
	return strings.Join(lines, "\n")
}

func toolBangumiRandom(ctx context.Context, env *Env, raw json.RawMessage) (Result, error) {
	var a struct {
		Role     string   `json:"role"`
		Kind     string   `json:"kind"`
		Gender   string   `json:"gender"`
		Year     int      `json:"year"`
		MinScore float64  `json:"minScore"`
		Tags     []string `json:"tags"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return Result{}, err
	}
	svc, err := bangumiFromEnv(env)
	if err != nil {
		return Result{}, err
	}
	res, err := svc.Random(ctx, media.RandomOptions{Role: a.Role, Kind: a.Kind, Gender: a.Gender, Year: a.Year, MinScore: a.MinScore, Tags: a.Tags})
	if err != nil {
		return Result{}, err
	}
	text := formatCharacter(res.Character, false) + "\n\n" + formatSubject(res.Subject, false)
	if len(res.MissingTags) > 0 {
		text += "\n（以下标签没有匹配到，已忽略：" + strings.Join(res.MissingTags, "、") + "）"
	}
	text += fmt.Sprintf("\n（角色 id=%d，作品 id=%d）", res.Character.ID, res.Subject.ID)
	return Result{Text: text}, nil
}

func toolBangumiSearch(ctx context.Context, env *Env, raw json.RawMessage) (Result, error) {
	var a struct {
		Kind     string `json:"kind"`
		Keywords string `json:"keywords"`
		Limit    int    `json:"limit"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return Result{}, err
	}
	svc, err := bangumiFromEnv(env)
	if err != nil {
		return Result{}, err
	}
	if a.Limit <= 0 {
		a.Limit = 5
	}
	if a.Limit > 20 {
		a.Limit = 20
	}
	var b strings.Builder
	switch strings.ToLower(a.Kind) {
	case "character", "char", "角色":
		list, err := svc.SearchCharacters(ctx, a.Keywords, a.Limit)
		if err != nil {
			return Result{}, err
		}
		for _, c := range list {
			fmt.Fprintf(&b, "- [id=%d] %s", c.ID, c.Name)
			if c.CnName != "" && c.CnName != c.Name {
				fmt.Fprintf(&b, "（%s）", c.CnName)
			}
			if c.Gender != "" {
				fmt.Fprintf(&b, " | %s", c.Gender)
			}
			b.WriteString("\n")
		}
		if b.Len() == 0 {
			return Result{Text: "没有找到匹配的角色。"}, nil
		}
		return Result{Text: strings.TrimSpace(b.String())}, nil
	case "subject", "作品", "条目", "anime":
		list, err := svc.SearchSubjects(ctx, a.Keywords, a.Limit)
		if err != nil {
			return Result{}, err
		}
		for _, s := range list {
			fmt.Fprintf(&b, "- [id=%d] %s", s.ID, s.Name)
			if s.NameCn != "" && s.NameCn != s.Name {
				fmt.Fprintf(&b, "（%s）", s.NameCn)
			}
			if s.Score > 0 {
				fmt.Fprintf(&b, " | %.2f", s.Score)
			}
			if s.Date != "" {
				fmt.Fprintf(&b, " | %s", s.Date)
			}
			b.WriteString("\n")
		}
		if b.Len() == 0 {
			return Result{Text: "没有找到匹配的作品。"}, nil
		}
		return Result{Text: strings.TrimSpace(b.String())}, nil
	default:
		return Result{}, errors.New("kind 必须是 character 或 subject")
	}
}

func toolBangumiSubject(ctx context.Context, env *Env, raw json.RawMessage) (Result, error) {
	var a struct {
		ID int64 `json:"id"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return Result{}, err
	}
	svc, err := bangumiFromEnv(env)
	if err != nil {
		return Result{}, err
	}
	sub, err := svc.Subject(ctx, a.ID)
	if err != nil {
		return Result{}, err
	}
	chars, _ := svc.CharactersOf(ctx, a.ID, 12)
	text := formatSubject(sub, false)
	if len(chars) > 0 {
		text += "\n\n角色："
		for _, c := range chars {
			text += fmt.Sprintf("\n- [id=%d] %s", c.ID, c.Name)
			if c.CnName != "" && c.CnName != c.Name {
				text += "（" + c.CnName + "）"
			}
		}
	}
	return Result{Text: text}, nil
}

func toolBangumiCharacter(ctx context.Context, env *Env, raw json.RawMessage) (Result, error) {
	var a struct {
		ID int64 `json:"id"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return Result{}, err
	}
	svc, err := bangumiFromEnv(env)
	if err != nil {
		return Result{}, err
	}
	ch, err := svc.Character(ctx, a.ID)
	if err != nil {
		return Result{}, err
	}
	subs, _ := svc.SubjectsOf(ctx, a.ID, 10)
	text := formatCharacter(ch, false)
	if len(subs) > 0 {
		text += "\n\n出场作品："
		for _, s := range subs {
			text += fmt.Sprintf("\n- [id=%d] %s", s.ID, s.Name)
			if s.NameCn != "" && s.NameCn != s.Name {
				text += "（" + s.NameCn + "）"
			}
		}
	}
	return Result{Text: text}, nil
}

func toolDragonImage(ctx context.Context, env *Env, raw json.RawMessage) (Result, error) {
	var a struct {
		Text  string `json:"text"`
		Final bool   `json:"final"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return Result{}, err
	}
	if strings.TrimSpace(a.Text) == "" {
		return Result{}, errors.New("text 不能为空")
	}
	ext := env.Services.botExtensions(env.BotID)
	if ext.Dragon == nil || !ext.Dragon.Available() {
		return Result{}, errors.New("龙图生成器未配置或不可用")
	}
	path, err := ext.Dragon.Render(ctx, a.Text)
	if err != nil {
		return Result{}, err
	}
	real, err := env.Services.resolveAllowed(env.BotID, path)
	if err != nil {
		return Result{}, err
	}
	data, err := os.ReadFile(real)
	if err != nil {
		return Result{}, err
	}
	meta, ok := media.DetectImage(data)
	if !ok {
		return Result{}, errors.New("生成的文件不是支持的图片")
	}
	if (env.Conv.Kind == model.KindGroup || env.Conv.Kind == model.KindC2C) && len(data) > 5*1024*1024 {
		return Result{}, errors.New("群聊/单聊图片直传上限是 5MB，生成的图太大")
	}
	name := filepath.Base(real)
	sum, err := env.Sender.Send(ctx, env.Conv, outbound.Payload{TurnKey: env.TurnKey, TriggerKey: env.TriggerKey, MsgID: env.MsgID,
		Final: a.Final, ImageData: data, ImageName: name, ImageContentType: meta.ContentType})
	if err != nil {
		return Result{}, err
	}
	return Result{Text: "龙图已发送。", Sent: sum.Sent+sum.Duplicates > 0, EndTurn: a.Final}, nil
}

func toolFindImages(ctx context.Context, env *Env, raw json.RawMessage) (Result, error) {
	var a struct {
		Query string `json:"query"`
		Limit int    `json:"limit"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return Result{}, err
	}
	if strings.TrimSpace(a.Query) == "" {
		return Result{}, errors.New("query 不能为空")
	}
	if a.Limit <= 0 {
		a.Limit = 3
	}
	if a.Limit > 5 {
		a.Limit = 5
	}
	ext := env.Services.botExtensions(env.BotID)
	if ext.Cache == nil {
		return Result{}, errors.New("图片缓存未启用")
	}
	res, err := env.Services.Search.Images(ctx, a.Query, a.Limit*3)
	if err != nil {
		return Result{}, err
	}
	type found struct {
		Path   string `json:"path"`
		URL    string `json:"url"`
		Title  string `json:"title,omitempty"`
		Width  int    `json:"width,omitempty"`
		Height int    `json:"height,omitempty"`
	}
	var out []found
	for _, r := range res {
		if len(out) >= a.Limit {
			break
		}
		src := r.ImgSrc
		if src == "" {
			src = r.Thumbnail
		}
		if src == "" || !strings.HasPrefix(src, "http") {
			continue
		}
		maxBytes := int64(env.Services.Config.Images.MaxBytes)
		if maxBytes <= 0 {
			maxBytes = 20 * 1024 * 1024
		}
		timeout := time.Duration(env.Services.Config.Images.DownloadTimeoutMs) * time.Millisecond
		if timeout <= 0 {
			timeout = 15 * time.Second
		}
		img, err := env.Services.Fetcher.Fetch(ctx, src, safefetch.Options{MaxBytes: maxBytes, Timeout: timeout, AllowHTTP: true})
		if err != nil {
			continue
		}
		meta, ok := media.DetectImage(img.Body)
		if !ok {
			continue
		}
		cached, err := ext.Cache.Put(img.Body, meta.Ext, img.FinalURL, r.URL)
		if err != nil {
			continue
		}
		out = append(out, found{Path: cached.Path, URL: img.FinalURL, Title: r.Title, Width: meta.Width, Height: meta.Height})
	}
	if len(out) == 0 {
		return Result{Text: "没有找到可用的图片。"}, nil
	}
	b, _ := json.Marshal(map[string]any{"query": a.Query, "results": out})
	return Result{Text: string(b)}, nil
}

var _ = model.KindGroup
