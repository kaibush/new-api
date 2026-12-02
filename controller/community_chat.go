package controller

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

var communityConnections = struct {
	sync.Mutex
	users map[int]int
	total int
}{users: make(map[int]int)}
var communityBotSlots = make(chan struct{}, 4)

func communityError(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"success": false, "message": message})
}

func CommunityAccess(c *gin.Context) {
	if _, ok := middleware.GetSessionAuthIdentity(c); !ok {
		communityError(c, 401, "A dashboard login session is required")
		c.Abort()
		return
	}
	config, err := model.GetCommunityConfig()
	if err != nil {
		communityError(c, 500, "Could not load community settings")
		c.Abort()
		return
	}
	if !config.Enabled {
		communityError(c, 403, "Community chat is disabled")
		c.Abort()
		return
	}
	c.Next()
}

func GetCommunityStatus(c *gin.Context) {
	config, err := model.GetCommunityConfig()
	if err != nil {
		communityError(c, 500, "Could not load community settings")
		return
	}
	release, err := model.GetFrontendRelease()
	if err != nil {
		communityError(c, 500, "Could not load frontend release")
		return
	}
	c.JSON(200, gin.H{"success": true, "data": gin.H{
		"frontend_release":             release,
		"enabled":                      config.Enabled,
		"name":                         config.Name,
		"bot_enabled":                  config.BotEnabled,
		"bot_name":                     config.BotName,
		"history_days":                 config.HistoryDays,
		"red_packet_retention_minutes": config.RedPacketRetentionMinutes,
		"max_image_size_mb":            config.MaxImageSizeMB,
		"max_file_size_mb":             config.MaxFileSizeMB,
	}})
}

func GetCommunitySettings(c *gin.Context) {
	config, err := model.GetCommunityConfig()
	if err != nil {
		communityError(c, 500, "Could not load community settings")
		return
	}
	c.JSON(200, gin.H{"success": true, "data": config, "has_secret": config.AppSecret != "", "has_callback_token": config.CallbackToken != ""})
}

func GetCommunityCredentials(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if c.GetInt("role") != common.RoleRootUser {
		communityError(c, http.StatusForbidden, service.ErrVerificationForbidden.Error())
		return
	}
	if middleware.RequireSecurityProof(c, service.VerificationOperation{Scope: service.VerificationScopeCommunityKeyRead}) == nil {
		return
	}
	config, err := model.GetCommunityConfig()
	if err != nil {
		communityError(c, http.StatusInternalServerError, "Could not load community settings")
		return
	}
	recordManageAudit(c, "community.credentials_view", nil)
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{
		"app_secret":     config.AppSecret,
		"callback_token": config.CallbackToken,
	}})
}

func UpdateCommunitySettings(c *gin.Context) {
	markAuditLogged(c)
	var req struct {
		model.CommunityConfig
		Secret         string `json:"app_secret"`
		Token          string `json:"callback_token"`
		HistoryDays    *int   `json:"history_days"`
		MaxImageSizeMB *int   `json:"max_image_size_mb"`
		MaxFileSizeMB  *int   `json:"max_file_size_mb"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 20<<10)
	if common.DecodeJson(c.Request.Body, &req) != nil {
		communityError(c, 400, "Invalid community settings")
		return
	}
	config := req.CommunityConfig
	if config.RedPacketRetentionMinutes != nil && (*config.RedPacketRetentionMinutes < 0 || *config.RedPacketRetentionMinutes > 1440) {
		communityError(c, 400, "Red packet retention must be between 0 and 1440 minutes")
		return
	}
	if req.HistoryDays != nil && (*req.HistoryDays < 1 || *req.HistoryDays > 365) {
		communityError(c, 400, "Chat history must be between 1 and 365 days")
		return
	}
	if req.MaxImageSizeMB != nil && (*req.MaxImageSizeMB < model.MinCommunityMaxImageSizeMB || *req.MaxImageSizeMB > model.MaxCommunityMaxImageSizeMB) {
		communityError(c, 400, fmt.Sprintf("Image size limit must be between %d and %d MiB", model.MinCommunityMaxImageSizeMB, model.MaxCommunityMaxImageSizeMB))
		return
	}
	if req.MaxFileSizeMB != nil && (*req.MaxFileSizeMB < model.MinCommunityMaxFileSizeMB || *req.MaxFileSizeMB > model.MaxCommunityMaxFileSizeMB) {
		communityError(c, 400, fmt.Sprintf("File size limit must be between %d and %d MiB", model.MinCommunityMaxFileSizeMB, model.MaxCommunityMaxFileSizeMB))
		return
	}
	config.Name = strings.TrimSpace(config.Name)
	config.BotReply = strings.TrimSpace(config.BotReply)
	if utf8.RuneCountInString(config.BotReply) > 2000 {
		communityError(c, 400, "Bot reply must contain at most 2000 characters")
		return
	}
	if config.BotReply == "" {
		config.BotReply = model.DefaultCommunityBotReply
	}
	if utf8.RuneCountInString(config.Name) > 80 || strings.ContainsFunc(config.Name, unicode.IsControl) {
		communityError(c, 400, "Invalid community settings")
		return
	}
	validID := regexp.MustCompile(`^[A-Za-z0-9_-]{0,128}$`)
	if utf8.RuneCountInString(config.BotName) < 1 || utf8.RuneCountInString(config.BotName) > 24 || strings.ContainsAny(config.BotName, "@ \t\n\r") || !validID.MatchString(config.AppID) || !validID.MatchString(config.TemplateID) || !validID.MatchString(config.Receiver) || !validID.MatchString(req.Token) || !validID.MatchString(req.Secret) {
		communityError(c, 400, "Invalid community settings")
		return
	}
	old, err := model.GetCommunityConfig()
	if err != nil {
		communityError(c, 500, "Could not load community settings")
		return
	}
	config.AppSecret = old.AppSecret
	config.CallbackToken = old.CallbackToken
	config.HistoryDays = old.HistoryDays
	config.MaxImageSizeMB = old.MaxImageSizeMB
	config.MaxFileSizeMB = old.MaxFileSizeMB
	if config.RedPacketRetentionMinutes == nil {
		config.RedPacketRetentionMinutes = old.RedPacketRetentionMinutes
	}
	if req.HistoryDays != nil {
		config.HistoryDays = *req.HistoryDays
	}
	if req.MaxImageSizeMB != nil {
		config.MaxImageSizeMB = *req.MaxImageSizeMB
	}
	if req.MaxFileSizeMB != nil {
		config.MaxFileSizeMB = *req.MaxFileSizeMB
	}
	if req.Secret != "" {
		config.AppSecret = req.Secret
	}
	if req.Token != "" {
		config.CallbackToken = req.Token
	}
	if err = model.SaveCommunityConfig(config); err != nil {
		communityError(c, 500, "Could not save community settings")
		return
	}
	recordManageAudit(c, "community.settings", map[string]any{"enabled": config.Enabled, "bot_enabled": config.BotEnabled})
	c.JSON(200, gin.H{"success": true})
}

func CommunityWeChatVerify(c *gin.Context) {
	config, err := model.GetCommunityConfig()
	if err != nil || config.CallbackToken == "" {
		c.Status(403)
		return
	}
	stamp, err := strconv.ParseInt(c.Query("timestamp"), 10, 64)
	now := time.Now().Unix()
	if err != nil || stamp < now-300 || stamp > now+300 || len(c.Query("nonce")) > 128 || len(c.Query("echostr")) > 256 {
		c.Status(403)
		return
	}
	parts := []string{config.CallbackToken, c.Query("timestamp"), c.Query("nonce")}
	slices.Sort(parts)
	hash := sha1.Sum([]byte(strings.Join(parts, "")))
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(hash[:])), []byte(c.Query("signature"))) != 1 {
		c.Status(403)
		return
	}
	if c.Request.Method == http.MethodPost {
		if _, err := io.Copy(io.Discard, io.LimitReader(c.Request.Body, (64<<10)+1)); err != nil {
			c.Status(400)
			return
		}
		c.String(200, "success")
		return
	}
	c.String(200, "%s", c.Query("echostr"))
}

func TestCommunityWeChat(c *gin.Context) {
	markAuditLogged(c)
	config, err := model.GetCommunityConfig()
	if err != nil {
		communityError(c, 500, "Could not load community settings")
		return
	}
	err = service.SendCommunityWeChat(c.Request.Context(), config, model.CommunityMessage{Name: "new-api", Text: "WeChat bot test", CreatedAt: time.Now().Unix()})
	recordManageAudit(c, "community.wechat_test", map[string]any{"success": err == nil})
	if err != nil {
		communityError(c, 502, err.Error())
		return
	}
	c.JSON(200, gin.H{"success": true})
}

func SendCommunityMessage(c *gin.Context) {
	var req struct {
		Text      string  `json:"text"`
		ReplyToID *int64  `json:"reply_to_id"`
		ClientID  *string `json:"client_id"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 12<<10)
	if common.DecodeJson(c.Request.Body, &req) != nil || strings.TrimSpace(req.Text) == "" || utf8.RuneCountInString(req.Text) > 2000 {
		communityError(c, 400, "Message must contain 1 to 2000 characters")
		return
	}
	if req.ClientID != nil {
		id, err := uuid.Parse(*req.ClientID)
		if err != nil || id.String() != *req.ClientID {
			communityError(c, 400, "Invalid message identifier")
			return
		}
	}
	message := model.CommunityMessage{Text: strings.TrimSpace(req.Text), Kind: "text", ReplyToID: req.ReplyToID, ClientID: req.ClientID}
	if err := model.CreateCommunityMessage(c.GetInt("id"), &message); err != nil {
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

// Optional external notifications must not delay the persisted chat reply.
func notifyCommunityBot(message model.CommunityMessage) {
	if message.Replayed {
		return
	}
	config, err := model.GetCommunityConfig()
	if err != nil {
		return
	}
	if !config.Enabled || !config.BotEnabled || !model.CommunityMentionsBot(message.Text, config.BotName) || config.AppID == "" || config.AppSecret == "" || config.TemplateID == "" || config.Receiver == "" {
		return
	}
	select {
	case communityBotSlots <- struct{}{}:
	default:
		return
	}
	go func() {
		defer func() { <-communityBotSlots }()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := service.SendCommunityWeChat(ctx, config, message); err != nil {
			common.SysError(fmt.Sprintf("community notification failed: message=%d %s", message.ID, err))
		}
	}()
}

func GetCommunityBotFeedback(c *gin.Context) {
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 || page > 1000000 {
		communityError(c, 400, "Invalid page")
		return
	}
	limit, err := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if err != nil || limit < 1 || limit > 100 {
		communityError(c, 400, "Invalid page size")
		return
	}
	rows, total, err := model.ListCommunityBotFeedback((page-1)*limit, limit)
	if err != nil {
		communityError(c, 500, "Could not load bot feedback")
		return
	}
	c.JSON(200, gin.H{"success": true, "data": gin.H{"items": rows, "total": total}})
}

func GetCommunityHistory(c *gin.Context) {
	getCommunityHistory(c, true)
}

func GetCommunityMessages(c *gin.Context) {
	config, err := model.GetCommunityConfig()
	if err != nil || !config.Enabled {
		communityError(c, 403, "Community chat is disabled")
		return
	}
	getCommunityHistory(c, false)
}

func getCommunityHistory(c *gin.Context, archive bool) {
	before, err := strconv.ParseInt(c.DefaultQuery("before_id", "0"), 10, 64)
	if err != nil || before < 0 {
		communityError(c, 400, "Invalid message identifier")
		return
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if err != nil || limit < 1 || limit > 100 {
		communityError(c, 400, "Invalid page size")
		return
	}
	page, err := model.CommunityMessageHistory(before, limit, archive)
	if err != nil {
		communityError(c, 500, "Could not load chat history")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"success": true, "data": page})
}

func DeleteCommunityMessage(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		communityError(c, 400, "Invalid message")
		return
	}
	var count int64
	if err := model.DB.Model(&model.CommunityMessage{}).Where("id = ?", id).Count(&count).Error; err != nil {
		communityError(c, 500, "Could not delete message")
		return
	}
	if count == 0 {
		communityError(c, 404, "Message not found")
		return
	}
	result := model.DB.Model(&model.CommunityMessage{}).Where("id = ?", id).Update("deleted", true)
	if result.Error != nil {
		communityError(c, 500, "Could not delete message")
		return
	}
	recordManageAudit(c, "community.delete", map[string]any{"message_id": id})
	c.JSON(200, gin.H{"success": true})
}

func ClearCommunityMessages(c *gin.Context) {
	var req struct {
		Confirm bool `json:"confirm"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
	if common.DecodeJson(c.Request.Body, &req) != nil || !req.Confirm {
		communityError(c, 400, "Confirm clearing all conversations")
		return
	}
	throughID, count, err := model.ClearCommunityMessages()
	if err != nil {
		communityError(c, 500, "Could not clear conversations")
		return
	}
	recordManageAudit(c, "community.clear", map[string]any{"cleared_through_id": throughID, "message_count": count})
	c.JSON(200, gin.H{"success": true, "data": gin.H{"cleared_through_id": throughID, "message_count": count}})
}

// Credentials are sent only in the first encrypted frame, never in URLs or subprotocol headers.
func CommunityWebSocket(c *gin.Context) {
	origin, err := url.Parse(c.GetHeader("Origin"))
	if err != nil || origin.Host != c.Request.Host || (common.SessionCookieSecure && origin.Scheme != "https") || (origin.Scheme != "https" && origin.Scheme != "http") || origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" || origin.User != nil {
		communityError(c, 403, "Invalid WebSocket origin")
		return
	}
	communityConnections.Lock()
	if communityConnections.total >= 256 {
		communityConnections.Unlock()
		communityError(c, 429, "Too many chat connections")
		return
	}
	communityConnections.total++
	communityConnections.Unlock()
	defer func() { communityConnections.Lock(); communityConnections.total--; communityConnections.Unlock() }()
	upgrader := websocket.Upgrader{ReadBufferSize: 4096, WriteBufferSize: 4096, CheckOrigin: func(*http.Request) bool { return true }}
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetReadLimit(8192)
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, data, err := conn.ReadMessage()
	if err != nil {
		return
	}
	var auth struct {
		Token        string `json:"token"`
		SystemEvents bool   `json:"system_events"`
	}
	if common.Unmarshal(data, &auth) != nil {
		return
	}
	identity, internal, err := service.ParseDashboardAccessToken(auth.Token)
	if err != nil || !internal {
		_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(1008, "Login required"), time.Now().Add(time.Second))
		return
	}
	if _, _, err = service.ValidateLoginSession(identity); err != nil {
		return
	}
	communityConnections.Lock()
	if communityConnections.users[identity.UserID] >= 3 {
		communityConnections.Unlock()
		return
	}
	communityConnections.users[identity.UserID]++
	communityConnections.Unlock()
	defer func() {
		communityConnections.Lock()
		communityConnections.users[identity.UserID]--
		if communityConnections.users[identity.UserID] == 0 {
			delete(communityConnections.users, identity.UserID)
		}
		communityConnections.Unlock()
	}()
	common.SysLog(fmt.Sprintf("community WebSocket connected: user=%d", identity.UserID))
	defer common.SysLog(fmt.Sprintf("community WebSocket closed: user=%d", identity.UserID))
	done := make(chan struct{})
	conn.SetReadLimit(256)
	_ = conn.SetReadDeadline(time.Now().Add(45 * time.Second))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(45 * time.Second)) })
	go func() {
		defer close(done)
		for {
			_, _, err := conn.ReadMessage()
			if err != nil {
				return
			}
			return
		}
	}()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	var previous []byte
	var previousPresence []byte
	var previousRelease int64 = -1
	var previousBoard int64 = -1
	for {
		// Revalidate all sockets, including notification-only clients, on every tick.
		config, e := model.GetCommunityConfig()
		if e != nil || (!config.Enabled && !auth.SystemEvents) {
			return
		}
		if _, _, e = service.ValidateLoginSession(identity); e != nil {
			return
		}
		if config.Enabled {
			if auth.SystemEvents {
				board, err := model.GetCommunityBoard()
				if err == nil && board.Version != previousBoard {
					payload, err := common.Marshal(gin.H{"type": "board", "version": board.Version})
					if err != nil {
						return
					}
					_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
					if conn.WriteMessage(websocket.TextMessage, payload) != nil {
						return
					}
					previousBoard = board.Version
				}
			}
			page, e := model.CommunityMessageHistory(0, 50, false)
			if e != nil {
				return
			}
			data, e = common.Marshal(gin.H{"type": "history", "messages": page.Items, "has_more": page.HasMore, "day_start": page.DayStart, "day_end": page.DayEnd, "history_days": page.HistoryDays, "deleted_ids": page.DeletedIDs, "cleared_through_id": page.ClearedThroughID})
			if e != nil {
				return
			}
			if !bytes.Equal(previous, data) {
				_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
				if conn.WriteMessage(websocket.TextMessage, data) != nil {
					return
				}
				previous = data
			}
			communityConnections.Lock()
			ids := make([]int, 0, len(communityConnections.users))
			for id := range communityConnections.users {
				ids = append(ids, id)
			}
			communityConnections.Unlock()
			members, e := model.GetCommunityMembers(ids)
			if e != nil {
				return
			}
			presence, e := common.Marshal(gin.H{"type": "presence", "users": members})
			if e != nil {
				return
			}
			if !bytes.Equal(previousPresence, presence) {
				_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
				if conn.WriteMessage(websocket.TextMessage, presence) != nil {
					return
				}
				previousPresence = presence
			}
		} else {
			previous = nil
			previousPresence = nil
		}
		if auth.SystemEvents {
			release, err := model.GetFrontendRelease()
			if err != nil {
				return
			}
			if release.Revision != previousRelease {
				payload, err := common.Marshal(gin.H{"type": "frontend_release", "release": release})
				if err != nil {
					return
				}
				_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
				if conn.WriteMessage(websocket.TextMessage, payload) != nil {
					return
				}
				previousRelease = release.Revision
			}
		}
		if conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)) != nil {
			return
		}
		select {
		case <-done:
			return
		case <-c.Request.Context().Done():
			return
		case <-ticker.C:
		}
	}
}
