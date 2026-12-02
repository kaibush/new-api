package controller

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/helpcenter"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CommunityGIFBudget checks frame dimensions before gif.DecodeAll allocates image buffers.
func CommunityGIFBudget(data []byte) bool {
	if len(data) < 13 {
		return false
	}
	pos := 13
	if data[10]&128 != 0 {
		pos += 3 * (1 << ((data[10] & 7) + 1))
	}
	pixels, frames := 0, 0
	for pos < len(data) {
		marker := data[pos]
		pos++
		switch marker {
		case 0x3b:
			return frames > 0
		case 0x21:
			if pos >= len(data) {
				return false
			}
			pos++
		case 0x2c:
			if pos+9 > len(data) {
				return false
			}
			pixels += int(binary.LittleEndian.Uint16(data[pos+4:])) * int(binary.LittleEndian.Uint16(data[pos+6:]))
			frames++
			if pixels > 16_000_000 || frames > 100 {
				return false
			}
			flags := data[pos+8]
			pos += 9
			if flags&128 != 0 {
				pos += 3 * (1 << ((flags & 7) + 1))
			}
			pos++ // LZW minimum code size
		default:
			return false
		}
		for {
			if pos >= len(data) {
				return false
			}
			size := int(data[pos])
			pos++
			if size == 0 {
				break
			}
			pos += size
		}
	}
	return false
}

func sanitizeCommunityUpload(data []byte, extension string, visual bool, maxBytes int64) ([]byte, string, string, error) {
	invalid := errors.New("Unsupported or invalid file")
	if len(data) == 0 || int64(len(data)) > maxBytes {
		return nil, "", "", invalid
	}
	if !visual {
		return data, "application/octet-stream", extension, nil
	}
	formats := map[string]string{".png": "png", ".jpg": "jpeg", ".jpeg": "jpeg", ".webp": "webp", ".gif": "gif"}
	expected := formats[extension]
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || expected == "" || format != expected || config.Width < 1 || config.Height < 1 || config.Width > 4096 || config.Height > 4096 || config.Width*config.Height > 16_000_000 {
		return nil, "", "", invalid
	}
	var clean bytes.Buffer
	if format == "gif" {
		if !CommunityGIFBudget(data) {
			return nil, "", "", invalid
		}
		frames, e := gif.DecodeAll(bytes.NewReader(data))
		if e != nil {
			return nil, "", "", invalid
		}
		err = gif.EncodeAll(&clean, frames)
	} else {
		decoded, _, e := image.Decode(bytes.NewReader(data))
		if e != nil {
			return nil, "", "", invalid
		}
		if format == "jpeg" {
			err = jpeg.Encode(&clean, decoded, &jpeg.Options{Quality: 90})
		} else {
			format = "png"
			err = png.Encode(&clean, decoded)
		}
	}
	if err != nil || int64(clean.Len()) > maxBytes {
		return nil, "", "", invalid
	}
	return clean.Bytes(), "image/" + format, "." + format, nil
}

const maxCommunityImageAttachments = 9

func UploadCommunityAttachment(c *gin.Context) {
	store, err := helpcenter.ImageStoreFromEnv()
	if err != nil {
		communityError(c, 503, "Help center image storage is not configured")
		return
	}
	public, _ := url.Parse(store.PublicURL)
	requestURL, _ := url.Parse("https://" + c.Request.Host)
	requestHost := requestURL.Hostname()
	if strings.EqualFold(public.Hostname(), requestHost) {
		communityError(c, 503, "Chat files require a separate storage domain")
		return
	}
	config, err := model.GetCommunityConfig()
	if err != nil {
		communityError(c, 500, "Could not load community settings")
		return
	}
	if !config.Enabled {
		communityError(c, 403, "Community chat is disabled")
		return
	}
	maxImageBytes := config.MaxImageSizeBytes()
	maxFileBytes := config.MaxFileSizeBytes()
	maxBodyBytes := max(int64(maxCommunityImageAttachments)*maxImageBytes, maxFileBytes) + (256 << 10)
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	if c.Request.ParseMultipartForm(1<<20) != nil {
		communityError(c, 400, "Attachment exceeds the size limit")
		return
	}
	defer c.Request.MultipartForm.RemoveAll()
	files := c.Request.MultipartForm.File["file"]
	kind := c.PostForm("kind")
	if len(files) == 0 || (kind != "image" && kind != "sticker" && kind != "file" && kind != "avatar") {
		communityError(c, 400, "Select one supported file")
		return
	}
	if kind == "image" {
		if len(files) > maxCommunityImageAttachments {
			communityError(c, 400, "You can attach up to 9 images per message")
			return
		}
	} else if len(files) != 1 {
		communityError(c, 400, "Select one supported file")
		return
	}
	text := strings.TrimSpace(c.PostForm("text"))
	var clientID *string
	if raw := c.PostForm("client_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id.String() != raw {
			communityError(c, 400, "Invalid message identifier")
			return
		}
		clientID = &raw
	}
	if utf8.RuneCountInString(text) > 2000 {
		communityError(c, 400, "Message must contain 1 to 2000 characters")
		return
	}
	var replyToID *int64
	if raw := c.PostForm("reply_to_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			communityError(c, 400, "Invalid reply target")
			return
		}
		replyToID = &id
	}
	if err := model.ValidateCommunityReply(replyToID); err != nil {
		communityError(c, 400, "Reply target is unavailable")
		return
	}
	type preparedUpload struct {
		data        []byte
		contentType string
		ext         string
		name        string
		disposition string
	}
	prepared := make([]preparedUpload, 0, len(files))
	maxItemBytes := maxImageBytes
	if kind == "file" {
		maxItemBytes = maxFileBytes
	}
	readLimit := maxItemBytes + 1
	for _, header := range files {
		name := filepath.Base(header.Filename)
		if !utf8.ValidString(name) || len(name) > 180 || strings.ContainsAny(name, "\x00\r\n\\:") {
			communityError(c, 400, "Invalid filename")
			return
		}
		file, err := header.Open()
		if err != nil {
			communityError(c, 400, "Could not read file")
			return
		}
		data, err := io.ReadAll(io.LimitReader(file, readLimit))
		file.Close()
		if err != nil {
			communityError(c, 400, "Could not read file")
			return
		}
		if int64(len(data)) > maxItemBytes {
			if kind == "file" {
				communityError(c, 400, fmt.Sprintf("File exceeds %d MiB", config.MaxFileSizeMB))
			} else {
				communityError(c, 400, fmt.Sprintf("Image exceeds %d MiB", config.MaxImageSizeMB))
			}
			return
		}
		data, contentType, ext, err := sanitizeCommunityUpload(data, strings.ToLower(filepath.Ext(header.Filename)), kind != "file", maxItemBytes)
		if err != nil {
			communityError(c, 400, err.Error())
			return
		}
		disposition := "inline"
		if kind == "file" {
			disposition = mime.FormatMediaType("attachment", map[string]string{"filename": name})
		}
		prepared = append(prepared, preparedUpload{
			data:        data,
			contentType: contentType,
			ext:         ext,
			name:        name,
			disposition: disposition,
		})
	}
	attachments := make(model.CommunityAttachmentList, 0, len(prepared))
	for _, item := range prepared {
		link, err := store.PutObject(c.Request.Context(), "community/"+uuid.NewString()+item.ext, item.data, item.contentType, item.disposition)
		if err != nil {
			communityError(c, 502, "File storage is unavailable")
			return
		}
		attachments = append(attachments, model.CommunityAttachment{
			URL:      link,
			Filename: item.name,
			Size:     int64(len(item.data)),
		})
	}
	identity, ok := middleware.GetSessionAuthIdentity(c)
	if !ok {
		communityError(c, 401, "A dashboard login session is required")
		return
	}
	if _, _, err := service.ValidateLoginSession(identity); err != nil {
		communityError(c, 401, "A dashboard login session is required")
		return
	}
	config, err = model.GetCommunityConfig()
	if err != nil || !config.Enabled {
		communityError(c, 403, "Community chat is disabled")
		return
	}
	primary := attachments[0]
	if kind == "avatar" {
		profile := model.CommunityProfile{UserID: c.GetInt("id"), Avatar: primary.URL}
		if err = model.DB.Clauses(clause.OnConflict{UpdateAll: true}).Create(&profile).Error; err != nil {
			communityError(c, 500, "Could not save avatar")
			return
		}
		c.JSON(200, gin.H{"success": true, "data": gin.H{"url": primary.URL}})
		return
	}

	message := model.CommunityMessage{
		ClientID:  clientID,
		ReplyToID: replyToID,
		Text:      text,
		Kind:      kind,
		URL:       primary.URL,
		Filename:  primary.Filename,
		Size:      primary.Size,
	}
	if len(attachments) > 1 {
		message.Attachments = attachments
	}
	if err = model.CreateCommunityMessage(c.GetInt("id"), &message); err != nil {
		if errors.Is(err, model.ErrCommunityReplyUnavailable) {
			communityError(c, 400, "Reply target is unavailable")
			return
		}
		communityError(c, 500, "Could not send message")
		return
	}
	notifyCommunityBot(message)
	message.RedactDeletedContent()
	c.JSON(200, gin.H{"success": true, "data": message})
}

const maxCommunityPreviewBytes = int64(model.MaxCommunityMaxFileSizeMB) << 20

// PreviewCommunityAttachment streams a stored chat file attachment to authenticated
// community members as opaque bytes so the frontend can safely render video, audio,
// PDF, code, Markdown, SVG, or sandboxed HTML previews without CORS or same-origin XSS.
func PreviewCommunityAttachment(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		communityError(c, 400, "Invalid message")
		return
	}
	var message model.CommunityMessage
	if err := model.DB.First(&message, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			communityError(c, 404, "Attachment not found")
			return
		}
		communityError(c, 500, "Could not load attachment")
		return
	}
	if message.Kind != "file" || message.URL == "" {
		communityError(c, 404, "Attachment not found")
		return
	}
	if c.GetInt("role") < common.RoleAdminUser {
		config, err := model.GetCommunityConfig()
		if err != nil {
			communityError(c, 500, "Could not load community settings")
			return
		}
		start, end := config.HistoryBounds(time.Now())
		if message.Deleted || message.ID <= config.ClearedThroughID || message.CreatedAt < start.Unix() || message.CreatedAt >= end.Unix() {
			communityError(c, 404, "Attachment not found")
			return
		}
	}
	store, err := helpcenter.ImageStoreFromEnv()
	if err != nil {
		communityError(c, 503, "Help center image storage is not configured")
		return
	}
	key, ok := store.ExtractCommunityKey(message.URL)
	if !ok {
		communityError(c, 404, "Attachment not found")
		return
	}
	body, contentLength, err := store.OpenObject(c.Request.Context(), key)
	if err != nil {
		if errors.Is(err, helpcenter.ErrObjectNotFound) {
			communityError(c, 404, "Attachment not found")
			return
		}
		communityError(c, 502, "File storage is unavailable")
		return
	}
	defer body.Close()

	c.Header("Content-Type", "application/octet-stream")
	c.Header("Content-Disposition", "attachment")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	c.Header("Cache-Control", "private, max-age=300")
	if contentLength > 0 && contentLength <= maxCommunityPreviewBytes {
		c.Header("Content-Length", strconv.FormatInt(contentLength, 10))
	}
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, io.LimitReader(body, maxCommunityPreviewBytes))
}
