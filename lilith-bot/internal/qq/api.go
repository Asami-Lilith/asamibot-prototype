package qq

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"lilith-bot/internal/cache"
	"lilith-bot/internal/config"
	"lilith-bot/internal/model"
)

// Message is one outbound message. Which fields are meaningful depends on
// Kind (and MsgType).
type Message struct {
	Kind          model.ChatKind
	Target        string
	Text          string
	Markdown      string
	MsgType       int
	MsgID         string
	MsgSeq        int
	EventID       string
	MediaFileInfo string
	Card          *Card
	ImageURL      string
	FileImage     []byte
	FileImageName string
}

// Card is the QQ tuwen card payload for msg_type=8.
type Card struct {
	Type    string      `json:"type"`
	Content CardContent `json:"content"`
}

type CardContent struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	URL         string `json:"url"`
	PicURL      string `json:"pic_url"`
}

type SendResult struct {
	MessageID string
	Raw       json.RawMessage
}

type MediaUpload struct {
	FileInfo string
	TTL      int
	FileUUID string
	Raw      json.RawMessage
}

type Self struct {
	ID       string
	Username string
	Avatar   string
}

// API is the REST client for one bot. It owns (or shares) an Auth and never
// retries business/5xx failures; only an invalid token is invalidated and the
// request replayed exactly once.
type API struct {
	cfg    config.GatewayConfig
	auth   *Auth
	log    *slog.Logger
	client *http.Client
	ua     string

	selfMu    sync.Mutex
	self      *Self
	selfGroup cache.Group
}

// NewAPI creates an API with its own Auth.
func NewAPI(cfg config.GatewayConfig, appID, secret string, log *slog.Logger) *API {
	return NewAPIWithAuth(cfg, NewAuth(cfg, appID, secret, log), log)
}

// NewAPIWithAuth shares an existing Auth (normally the one the gateway uses).
func NewAPIWithAuth(cfg config.GatewayConfig, auth *Auth, log *slog.Logger) *API {
	if log == nil {
		log = slog.Default()
	}
	if auth == nil {
		auth = NewAuth(cfg, "", "", log)
	}
	return &API{
		cfg:    cfg,
		auth:   auth,
		log:    log,
		client: newHTTPClient(),
		ua:     userAgent(cfg),
	}
}

// Do performs one authenticated JSON request and returns the raw 2xx body.
// path is relative to cfg.APIBase. It is exported so the app can call admin
// endpoints not otherwise wrapped here. A rejected token is invalidated and
// the call is replayed once; 429/5xx/transport errors are returned as-is.
func (a *API) Do(ctx context.Context, method, path string, body any) (json.RawMessage, error) {
	payload, contentType, err := encodeJSONBody(body)
	if err != nil {
		return nil, &APIError{Message: "encode request", Err: err}
	}
	return a.doBytes(ctx, method, path, payload, contentType)
}

func encodeJSONBody(body any) ([]byte, string, error) {
	switch v := body.(type) {
	case nil:
		return nil, "", nil
	case json.RawMessage:
		if len(v) == 0 {
			return nil, "", nil
		}
		return append([]byte(nil), v...), "application/json", nil
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, "", err
		}
		return b, "application/json", nil
	}
}

func joinAPIURL(cfg config.GatewayConfig, path string) string {
	base := apiBase(cfg)
	if strings.HasPrefix(path, "/") {
		return base + path
	}
	return base + "/" + path
}

// doBytes is the shared request implementation for JSON and multipart bodies.
// The caller's context is combined with cfg.SendTimeoutMs.
func (a *API) doBytes(ctx context.Context, method, path string, payload []byte, contentType string) (json.RawMessage, error) {
	url := joinAPIURL(a.cfg, path)
	for attempt := 0; attempt < 2; attempt++ {
		token, err := a.auth.Token(ctx)
		if err != nil {
			return nil, fmt.Errorf("qq api: get token: %w", err)
		}
		reqCtx, cancel := context.WithTimeout(ctx, sendTimeout(a.cfg))
		var body io.Reader
		if payload != nil {
			body = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(reqCtx, method, url, body)
		if err != nil {
			cancel()
			return nil, &APIError{Message: "build request", Err: err}
		}
		req.Header.Set("Authorization", "QQBot "+token)
		req.Header.Set("User-Agent", a.ua)
		req.Header.Set("Accept", "application/json")
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		} else if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		resp, err := a.client.Do(req)
		if err != nil {
			cancel()
			return nil, &APIError{Message: "request failed", Err: err}
		}
		data, readErr := readLimited(resp.Body, maxResponseBytes)
		resp.Body.Close()
		cancel()
		if readErr != nil {
			return nil, &APIError{HTTPStatus: resp.StatusCode, Message: "read response failed", Body: string(data), Err: readErr}
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			apiErr := parseAPIError(resp.StatusCode, resp.Header, data)
			if attempt == 0 && apiErr.IsTokenInvalid() {
				a.auth.Invalidate(token)
				continue
			}
			return nil, apiErr
		}
		raw, apiErr := inspectSuccess(resp.StatusCode, resp.Header, data)
		if apiErr != nil {
			if attempt == 0 && apiErr.IsTokenInvalid() {
				a.auth.Invalidate(token)
				continue
			}
			return nil, apiErr
		}
		return raw, nil
	}
	return nil, &APIError{Message: "token replay exhausted"}
}

// SendMessage sends one message to a group, C2C chat, guild channel or guild
// DM. Callers choose passive vs active by setting (or leaving empty) MsgID /
// EventID; this method never falls back to an active message on its own.
func (a *API) SendMessage(ctx context.Context, m Message) (SendResult, error) {
	if !m.Kind.Valid() {
		return SendResult{}, localUnsupported(fmt.Sprintf("unknown chat kind %q", m.Kind))
	}
	if strings.TrimSpace(m.Target) == "" {
		return SendResult{}, localError("message target is required")
	}
	if m.MsgID != "" && m.EventID != "" {
		return SendResult{}, localError("msg_id and event_id are mutually exclusive")
	}
	if m.MsgSeq < 0 {
		return SendResult{}, localError("msg_seq must not be negative")
	}

	switch m.Kind {
	case model.KindGroup, model.KindC2C:
		if len(m.FileImage) > 0 {
			return SendResult{}, localUnsupported("file_image is only supported for guild channel and guild DM messages")
		}
		if m.ImageURL != "" {
			return SendResult{}, localUnsupported("image URL is only supported for guild channel and guild DM messages")
		}
		body, err := chatMessageBody(m)
		if err != nil {
			return SendResult{}, err
		}
		raw, err := a.Do(ctx, http.MethodPost, chatMessagesPath(m.Kind, m.Target), body)
		if err != nil {
			return SendResult{}, err
		}
		return parseSendResult(raw)

	case model.KindGuildChannel, model.KindGuildDM:
		if m.Card != nil || m.MediaFileInfo != "" {
			return SendResult{}, localUnsupported("card and media.file_info are only supported for group and C2C messages")
		}
		if m.MsgType != 0 && m.MsgType != 2 {
			return SendResult{}, localUnsupported(fmt.Sprintf("msg_type %d is not supported for guild messages", m.MsgType))
		}
		path := guildMessagesPath(m.Kind, m.Target)
		if len(m.FileImage) > 0 {
			payload, contentType, err := buildGuildMultipart(m)
			if err != nil {
				return SendResult{}, err
			}
			raw, err := a.doBytes(ctx, http.MethodPost, path, payload, contentType)
			if err != nil {
				return SendResult{}, err
			}
			return parseSendResult(raw)
		}
		body := map[string]any{}
		if m.Text != "" {
			body["content"] = m.Text
		}
		if m.Markdown != "" {
			body["markdown"] = map[string]string{"content": m.Markdown}
		}
		if m.ImageURL != "" {
			body["image"] = m.ImageURL
		}
		if len(body) == 0 {
			return SendResult{}, localError("guild message needs content, markdown, image or file_image")
		}
		if m.MsgID != "" {
			body["msg_id"] = m.MsgID
		} else if m.EventID != "" {
			body["event_id"] = m.EventID
		}
		raw, err := a.Do(ctx, http.MethodPost, path, body)
		if err != nil {
			return SendResult{}, err
		}
		return parseSendResult(raw)
	}
	return SendResult{}, localUnsupported(fmt.Sprintf("chat kind %q is not supported", m.Kind))
}

func chatMessagesPath(kind model.ChatKind, target string) string {
	scope := "groups"
	if kind == model.KindC2C {
		scope = "users"
	}
	return "/v2/" + scope + "/" + url.PathEscape(target) + "/messages"
}

func mediaFilesPath(kind model.ChatKind, target string) string {
	scope := "groups"
	if kind == model.KindC2C {
		scope = "users"
	}
	return "/v2/" + scope + "/" + url.PathEscape(target) + "/files"
}

func guildMessagesPath(kind model.ChatKind, target string) string {
	if kind == model.KindGuildDM {
		return "/dms/" + url.PathEscape(target) + "/messages"
	}
	return "/channels/" + url.PathEscape(target) + "/messages"
}

// chatMessageBody builds the v2 group/C2C body. FileImage, ImageURL and other
// guild-only fields are rejected by the caller before this runs.
func chatMessageBody(m Message) (map[string]any, error) {
	msgType := m.MsgType
	if msgType == 0 {
		switch {
		case strings.TrimSpace(m.Markdown) != "" && strings.TrimSpace(m.Text) == "":
			msgType = 2
		case m.MediaFileInfo != "" && strings.TrimSpace(m.Text) == "" && strings.TrimSpace(m.Markdown) == "" && m.Card == nil:
			msgType = 7
		case m.Card != nil && strings.TrimSpace(m.Text) == "" && strings.TrimSpace(m.Markdown) == "" && m.MediaFileInfo == "":
			msgType = 8
		}
	}
	body := map[string]any{"msg_type": msgType}
	switch msgType {
	case 0:
		if strings.TrimSpace(m.Text) == "" {
			return nil, localError("message text is empty")
		}
		body["content"] = m.Text
	case 2:
		if strings.TrimSpace(m.Markdown) == "" {
			return nil, localError("markdown content is empty")
		}
		body["markdown"] = map[string]string{"content": m.Markdown}
	case 7:
		if m.MediaFileInfo == "" {
			return nil, localError("media file_info is empty")
		}
		body["media"] = map[string]string{"file_info": m.MediaFileInfo}
	case 8:
		if m.Card == nil {
			return nil, localError("card is nil")
		}
		if m.Card.Type == "" {
			// The only card shape QQ accepts in group/C2C is tuwen.
			card := *m.Card
			card.Type = "tuwen"
			body["card"] = &card
		} else if m.Card.Type != "tuwen" {
			return nil, localUnsupported(fmt.Sprintf("card type %q is not supported (only tuwen)", m.Card.Type))
		} else {
			body["card"] = m.Card
		}
	default:
		return nil, localUnsupported(fmt.Sprintf("msg_type %d is not supported for group/C2C messages", msgType))
	}

	if m.MsgID != "" {
		body["msg_id"] = m.MsgID
		seq := m.MsgSeq
		if seq == 0 {
			seq = 1
		}
		body["msg_seq"] = seq
	} else if m.EventID != "" {
		body["event_id"] = m.EventID
	}
	return body, nil
}

const guildFormFilename = "image"

func buildGuildMultipart(m Message) ([]byte, string, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	contentType := w.FormDataContentType()

	if m.Text != "" {
		if err := w.WriteField("content", m.Text); err != nil {
			return nil, "", err
		}
	}
	if m.Markdown != "" {
		md, _ := json.Marshal(map[string]string{"content": m.Markdown})
		if err := w.WriteField("markdown", string(md)); err != nil {
			return nil, "", err
		}
	}
	if m.ImageURL != "" {
		if err := w.WriteField("image", m.ImageURL); err != nil {
			return nil, "", err
		}
	}
	filename := m.FileImageName
	if filename == "" {
		filename = guildFormFilename
	}
	if m.FileImageName != "" {
		if err := w.WriteField("file_image_name", m.FileImageName); err != nil {
			return nil, "", err
		}
	}
	if m.MsgID != "" {
		if err := w.WriteField("msg_id", m.MsgID); err != nil {
			return nil, "", err
		}
	} else if m.EventID != "" {
		if err := w.WriteField("event_id", m.EventID); err != nil {
			return nil, "", err
		}
	}
	part, err := w.CreateFormFile("file_image", filename)
	if err != nil {
		return nil, "", err
	}
	if _, err := part.Write(m.FileImage); err != nil {
		return nil, "", err
	}
	if err := w.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), contentType, nil
}

func parseSendResult(raw json.RawMessage) (SendResult, error) {
	res := SendResult{Raw: raw}
	if len(raw) == 0 {
		return res, nil
	}
	var v struct {
		ID   string `json:"id"`
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return res, &APIError{Message: "decode send response", Body: string(raw), Err: err}
	}
	res.MessageID = v.ID
	if res.MessageID == "" {
		res.MessageID = v.Data.ID
	}
	return res, nil
}

// UploadMedia uploads image/video/voice/file bytes to a group or C2C chat and
// returns the opaque file_info used by msg_type=7. Binary uploads are capped
// at 5 MiB by QQ and require a file_name; larger files must use URL or chunked
// upload, which this method deliberately rejects.
func (a *API) UploadMedia(ctx context.Context, kind model.ChatKind, target string, fileType int, filename string, data []byte, srvSend bool) (MediaUpload, error) {
	if kind != model.KindGroup && kind != model.KindC2C {
		return MediaUpload{}, localUnsupported("media upload supports group and C2C only")
	}
	if strings.TrimSpace(target) == "" {
		return MediaUpload{}, localError("media target is required")
	}
	if fileType < 1 || fileType > 4 {
		return MediaUpload{}, localError("file_type must be 1..4")
	}
	if len(data) == 0 {
		return MediaUpload{}, localError("file data is empty")
	}
	if len(data) > defaultBinaryLimit {
		return MediaUpload{}, localError(fmt.Sprintf("binary upload is limited to 5 MiB (got %d bytes); use URL or chunked upload instead", len(data)))
	}
	if strings.TrimSpace(filename) == "" {
		return MediaUpload{}, localError("file_name is required for a binary upload")
	}
	body := map[string]any{
		"file_type":    fileType,
		"file_data":    base64.StdEncoding.EncodeToString(data),
		"file_name":    filename,
		"srv_send_msg": srvSend,
	}
	raw, err := a.Do(ctx, http.MethodPost, mediaFilesPath(kind, target), body)
	if err != nil {
		return MediaUpload{}, err
	}
	return parseMediaUpload(raw)
}

func parseMediaUpload(raw json.RawMessage) (MediaUpload, error) {
	var m MediaUpload
	if len(raw) > 0 {
		m.Raw = make(json.RawMessage, len(raw))
		copy(m.Raw, raw)
	}
	if len(raw) == 0 {
		return m, &APIError{Message: "media upload response is empty"}
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return m, &APIError{Message: "decode media upload response", Body: string(raw), Err: err}
	}
	if v, ok := top["file_info"]; ok {
		// file_info is normally a string, but accept a nested object.
		var s string
		if err := json.Unmarshal(v, &s); err == nil && s != "" {
			m.FileInfo = s
		} else {
			var obj struct {
				FileInfo string    `json:"file_info"`
				TTL      flexInt64 `json:"ttl"`
				FileUUID string    `json:"file_uuid"`
			}
			if err := json.Unmarshal(v, &obj); err == nil {
				if obj.FileInfo != "" {
					m.FileInfo = obj.FileInfo
				}
				if obj.TTL > 0 && m.TTL == 0 {
					m.TTL = int(obj.TTL)
				}
				if obj.FileUUID != "" {
					m.FileUUID = obj.FileUUID
				}
			}
		}
	}
	if m.FileInfo == "" {
		return m, &APIError{Message: "media upload response missing file_info", Body: string(raw)}
	}
	if v, ok := top["ttl"]; ok {
		var ttl flexInt64
		if err := ttl.UnmarshalJSON(v); err == nil && ttl > 0 {
			m.TTL = int(ttl)
		}
	}
	if v, ok := top["file_uuid"]; ok {
		var id string
		if err := json.Unmarshal(v, &id); err == nil {
			m.FileUUID = id
		}
	}
	return m, nil
}

// UploadMarkdownImage uploads an image as reusable Markdown material:
// prepare -> PUT presigned URL -> complete. The returned URL is
// qqbot-media://image/v1/... and can be reused for as long as QQ keeps it.
func (a *API) UploadMarkdownImage(ctx context.Context, filename, contentType string, data []byte) (string, string, error) {
	if strings.TrimSpace(filename) == "" {
		return "", "", localError("material file_name is required")
	}
	if strings.TrimSpace(contentType) == "" {
		return "", "", localError("material content_type is required")
	}
	if len(data) == 0 {
		return "", "", localError("material data is empty")
	}
	if len(data) > defaultMaterialMax {
		return "", "", localError(fmt.Sprintf("markdown material is limited to 10 MiB (got %d bytes)", len(data)))
	}
	md5sum := md5.Sum(data)
	sha1sum := sha1.Sum(data)
	md5hex := hex.EncodeToString(md5sum[:])
	sha1hex := hex.EncodeToString(sha1sum[:])

	prepRaw, err := a.Do(ctx, http.MethodPost, "/v2/media-images/prepare", map[string]any{
		"file_name":    filename,
		"file_size":    len(data),
		"content_type": contentType,
		"md5":          md5hex,
		"sha1":         sha1hex,
	})
	if err != nil {
		return "", "", err
	}
	var prep struct {
		UploadID     string    `json:"upload_id"`
		PresignedURL string    `json:"presigned_url"`
		ExpiresIn    flexInt64 `json:"expires_in"`
	}
	if err := json.Unmarshal(prepRaw, &prep); err != nil {
		return "", "", &APIError{Message: "decode material prepare response", Body: string(prepRaw), Err: err}
	}
	if prep.UploadID == "" || prep.PresignedURL == "" {
		return "", "", &APIError{Message: "material prepare response missing upload_id or presigned_url", Body: string(prepRaw)}
	}

	etag, err := a.putPresigned(ctx, prep.PresignedURL, contentType, data)
	if err != nil {
		return "", "", err
	}
	completeMD5 := strings.Trim(strings.TrimSpace(etag), `"`)
	if completeMD5 == "" {
		completeMD5 = md5hex
	}

	doneRaw, err := a.Do(ctx, http.MethodPost, "/v2/media-images/complete", map[string]string{
		"upload_id": prep.UploadID,
		"md5":       completeMD5,
	})
	if err != nil {
		return "", "", err
	}
	var done struct {
		URL     string `json:"url"`
		ImageID string `json:"image_id"`
	}
	if err := json.Unmarshal(doneRaw, &done); err != nil {
		return "", "", &APIError{Message: "decode material complete response", Body: string(doneRaw), Err: err}
	}
	if done.URL == "" {
		return "", "", &APIError{Message: "material complete response missing url", Body: string(doneRaw)}
	}
	return done.URL, done.ImageID, nil
}

// putPresigned uploads bytes to the COS presigned URL without QQ auth. It
// returns the ETag (still quoted) from the response.
func (a *API) putPresigned(ctx context.Context, presignedURL, contentType string, data []byte) (string, error) {
	reqCtx, cancel := context.WithTimeout(ctx, sendTimeout(a.cfg))
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPut, presignedURL, bytes.NewReader(data))
	if err != nil {
		return "", &APIError{Message: "build presigned upload request", Err: err}
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("User-Agent", a.ua)
	resp, err := a.client.Do(req)
	if err != nil {
		return "", &APIError{Message: "presigned upload failed", Err: err}
	}
	body, readErr := readLimited(resp.Body, maxResponseBytes)
	resp.Body.Close()
	if readErr != nil {
		return "", &APIError{HTTPStatus: resp.StatusCode, Message: "read presigned upload response failed", Body: string(body), Err: readErr}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		e := parseAPIError(resp.StatusCode, resp.Header, body)
		e.Message = "presigned upload failed: " + e.Message
		return "", e
	}
	return resp.Header.Get("ETag"), nil
}

// GetSelf fetches /users/@me. Success is cached for the lifetime of the API;
// failures are not.
func (a *API) GetSelf(ctx context.Context) (Self, error) {
	a.selfMu.Lock()
	if a.self != nil {
		s := *a.self
		a.selfMu.Unlock()
		return s, nil
	}
	a.selfMu.Unlock()

	return cache.DoContext(&a.selfGroup, "self", ctx, func() (Self, error) {
		a.selfMu.Lock()
		if a.self != nil {
			s := *a.self
			a.selfMu.Unlock()
			return s, nil
		}
		a.selfMu.Unlock()

		raw, err := a.Do(ctx, http.MethodGet, "/users/@me", nil)
		if err != nil {
			return Self{}, err
		}
		var self Self
		if err := json.Unmarshal(raw, &self); err != nil {
			return Self{}, &APIError{Message: "decode /users/@me response", Body: string(raw), Err: err}
		}
		if self.ID == "" {
			return Self{}, &APIError{Message: "/users/@me response missing id", Body: string(raw)}
		}
		a.selfMu.Lock()
		a.self = &self
		a.selfMu.Unlock()
		return self, nil
	})
}

// AckInteraction acknowledges an INTERACTION_CREATE event so the client stops
// loading. code=0 means success; a failed acknowledgement is not recoverable.
func (a *API) AckInteraction(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return localError("interaction id is required")
	}
	_, err := a.Do(ctx, http.MethodPut, "/interactions/"+url.PathEscape(id), map[string]int{"code": 0})
	return err
}
