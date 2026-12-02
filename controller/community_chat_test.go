package controller

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestCommunityEvents(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			if dialect != "sqlite" && os.Getenv("TEST_"+strings.ToUpper(dialect)+"_DSN") == "" {
				t.Skip("database DSN not configured")
			}
			t.Setenv("TEST_SECURITY_DIALECT", dialect)
			for _, upgrade := range []bool{false, true} {
				t.Run(fmt.Sprintf("upgrade=%t", upgrade), func(t *testing.T) {
					user, _ := setupSecurityEnrollmentTest(t)
					// The latest release has no community tables. Also cover a
					// populated installation of this branch before adding events.
					original := model.CommunityMessage{UserID: user.Id, Name: "Original author", Text: "Original conversation", Kind: "text", CreatedAt: time.Now().Unix()}
					requestID := "00000000-0000-4000-8000-000000000001"
					original.ClientID = &requestID
					if upgrade {
						require.NoError(t, model.DB.AutoMigrate(&model.CommunityMessage{}))
						require.NoError(t, model.DB.Create(&original).Error)
					}
					models := []any{&model.CommunityConfig{}, &model.CommunityMessage{}, &model.CommunityProfile{}, &model.CommunityEvent{}}
					for range 2 {
						require.NoError(t, model.DB.AutoMigrate(models...))
					}
					if upgrade {
						var saved model.CommunityMessage
						require.NoError(t, model.DB.First(&saved, original.ID).Error)
						assert.Equal(t, original.Text, saved.Text)
						assert.Equal(t, original.ClientID, saved.ClientID)
						duplicate := original
						duplicate.ID = 0
						assert.Error(t, model.DB.Create(&duplicate).Error)
					}
					require.NoError(t, model.SaveCommunityConfig(model.CommunityConfig{Enabled: true}))
					member, err := service.CreateLoginSession(user.Id, "password", "127.0.0.1", "event-test")
					require.NoError(t, err)
					admin := model.User{Username: "event-admin", AffCode: "evadmin", Role: common.RoleAdminUser, Status: common.UserStatusEnabled, AuthVersion: 1}
					require.NoError(t, model.DB.Create(&admin).Error)
					adminSession, err := service.CreateLoginSession(admin.Id, "password", "127.0.0.1", "event-test")
					require.NoError(t, err)
					router := gin.New()
					routes := router.Group("/api/community", middleware.UserAuth(), middleware.DisableCache(), CommunityAccess)
					routes.GET("/events", ListCommunityEvents)
					routes.GET("/events/:id", GetCommunityEvent)
					routes.POST("/events", middleware.AdminAuth(), CreateCommunityEvent)
					routes.PUT("/events/:id", middleware.AdminAuth(), UpdateCommunityEvent)
					routes.DELETE("/events/:id", middleware.AdminAuth(), CancelCommunityEvent)
					request := func(method, path, token string, body any, status int) *httptest.ResponseRecorder {
						payload, err := common.Marshal(body)
						require.NoError(t, err)
						req := httptest.NewRequest(method, path, bytes.NewReader(payload))
						req.Header.Set("Content-Type", "application/json")
						if token != "" {
							req.Header.Set("Authorization", "Bearer "+token)
						}
						response := httptest.NewRecorder()
						router.ServeHTTP(response, req)
						require.Equal(t, status, response.Code, response.Body.String())
						return response
					}
					now := time.Now().Unix()
					// Publication and edits support multi-year schedules without a horizon limit.
					input := model.CommunityEventInput{Title: "Community evening", Description: "Meet in the chat", Kind: "red_packet", StartsAt: now + 2*365*86400, EndsAt: now + 4*365*86400}
					request("GET", "/api/community/events", "", nil, 401)
					request("POST", "/api/community/events", member.AccessToken, input, 403)
					for _, invalid := range []model.CommunityEventInput{
						{Title: " ", Kind: "event", StartsAt: input.StartsAt, EndsAt: input.EndsAt},
						{Title: "Past", Kind: "event", StartsAt: now - 1, EndsAt: input.EndsAt},
						{Title: "Reverse", Kind: "event", StartsAt: input.EndsAt, EndsAt: input.StartsAt},
						{Title: "Unknown", Kind: "unknown", StartsAt: input.StartsAt, EndsAt: input.EndsAt},
						{Title: strings.Repeat("字", 81), Kind: "event", StartsAt: input.StartsAt, EndsAt: input.EndsAt},
					} {
						request("POST", "/api/community/events", adminSession.AccessToken, invalid, 400)
					}
					var announcementCount int64
					require.NoError(t, model.DB.Model(&model.CommunityMessage{}).Where("kind = ?", "event").Count(&announcementCount).Error)
					assert.Zero(t, announcementCount)
					response := request("POST", "/api/community/events", adminSession.AccessToken, input, 200)
					var result struct {
						Data model.CommunityEvent `json:"data"`
					}
					require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
					event := result.Data
					assert.Equal(t, admin.Id, event.UserID)
					assert.Equal(t, input, event.CommunityEventInput)
					path := fmt.Sprintf("/api/community/events/%d", event.ID)
					request("GET", path, member.AccessToken, nil, 200)
					list := request("GET", "/api/community/events", member.AccessToken, nil, 200)
					assert.Contains(t, list.Body.String(), input.Title)
					assert.Contains(t, list.Header().Get("Cache-Control"), "no-store")
					for range 2 {
						require.NoError(t, model.DB.AutoMigrate(models...))
					}
					history, err := model.RecentCommunityMessages()
					require.NoError(t, err)
					announcement := history[len(history)-1]
					require.NotNil(t, announcement.Event)
					assert.Equal(t, event, *announcement.Event)
					assert.Equal(t, event.ID, announcement.ID)
					t.Run("update", func(t *testing.T) {
						request("PUT", path, "", input, 401)
						request("PUT", path, member.AccessToken, input, 403)
						request("PUT", "/api/community/events/invalid", adminSession.AccessToken, input, 400)
						request("PUT", "/api/community/events/999999", adminSession.AccessToken, input, 404)
						for _, invalid := range []model.CommunityEventInput{
							{Title: " ", Kind: "event", StartsAt: input.StartsAt, EndsAt: input.EndsAt},
							{Title: "Past", Kind: "event", StartsAt: now - 1, EndsAt: input.EndsAt},
							{Title: "Reverse", Kind: "event", StartsAt: input.EndsAt, EndsAt: input.StartsAt},
							{Title: "Unknown", Kind: "unknown", StartsAt: input.StartsAt, EndsAt: input.EndsAt},
							{Title: strings.Repeat("字", 81), Kind: "event", StartsAt: input.StartsAt, EndsAt: input.EndsAt},
							{Title: "Long details", Description: strings.Repeat("字", 2001), Kind: "event", StartsAt: input.StartsAt, EndsAt: input.EndsAt},
						} {
							request("PUT", path, adminSession.AccessToken, invalid, 400)
						}
						saved, err := model.GetCommunityEvent(event.ID)
						require.NoError(t, err)
						assert.Equal(t, event, saved)
						announcementFailure := errors.New("announcement write failed")
						require.NoError(t, model.DB.Callback().Update().Before("gorm:update").Register("event_test_announcement_failure", func(tx *gorm.DB) {
							if _, ok := tx.Statement.Model.(*model.CommunityMessage); ok {
								tx.AddError(announcementFailure)
							}
						}))
						request("PUT", path, adminSession.AccessToken, model.CommunityEventInput{Title: "Failed revision", Kind: input.Kind, StartsAt: input.StartsAt, EndsAt: input.EndsAt}, 500)
						require.NoError(t, model.DB.Callback().Update().Remove("event_test_announcement_failure"))
						saved, err = model.GetCommunityEvent(event.ID)
						require.NoError(t, err)
						assert.Equal(t, event, saved)
						input = model.CommunityEventInput{Title: "Updated evening", Kind: "event", StartsAt: now + 3*365*86400, EndsAt: now + 6*365*86400}
						// Ignore attempts to overwrite immutable identity and state fields.
						body := map[string]any{"title": " Updated evening ", "description": "", "kind": input.Kind, "starts_at": input.StartsAt, "ends_at": input.EndsAt, "id": 1, "user_id": user.Id, "name": "Impersonated", "created_at": 0, "cancelled": true}
						for range 2 {
							response := request("PUT", path, adminSession.AccessToken, body, 200)
							require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
							assert.Equal(t, input, result.Data.CommunityEventInput)
							assert.Equal(t, event.ID, result.Data.ID)
							assert.Equal(t, event.UserID, result.Data.UserID)
							assert.Equal(t, event.Name, result.Data.Name)
							assert.Equal(t, event.CreatedAt, result.Data.CreatedAt)
							assert.False(t, result.Data.Cancelled)
						}
						list := request("GET", "/api/community/events", member.AccessToken, nil, 200)
						assert.Contains(t, list.Body.String(), input.Title)
						assert.NotContains(t, list.Body.String(), event.Title)
						history, err := model.RecentCommunityMessages()
						require.NoError(t, err)
						assert.Equal(t, input.Title, history[len(history)-1].Text)
						assert.Equal(t, input, history[len(history)-1].Event.CommunityEventInput)
						require.NoError(t, model.DB.Model(&model.CommunityMessage{}).Where("kind = ?", "event").Count(&announcementCount).Error)
						assert.EqualValues(t, 1, announcementCount)
						// Ongoing events can change details and their end time, retaining the start.
						require.NoError(t, model.DB.Model(&model.CommunityEvent{}).Where("id = ?", event.ID).Update("starts_at", now-3600).Error)
						request("PUT", path, adminSession.AccessToken, input, 400)
						input.StartsAt = now - 3600
						input.EndsAt = now - 1
						request("PUT", path, adminSession.AccessToken, input, 400)
						input.EndsAt = now + 10*365*86400
						input.Description = "Extended gathering"
						request("PUT", path, adminSession.AccessToken, input, 200)
						saved, err = model.GetCommunityEvent(event.ID)
						require.NoError(t, err)
						assert.Equal(t, input, saved.CommunityEventInput)
					})
					input.StartsAt = now + 7200
					request("DELETE", path, member.AccessToken, nil, 403)
					for range 2 {
						request("DELETE", path, adminSession.AccessToken, nil, 200)
					}
					detail := request("GET", path, member.AccessToken, nil, 200)
					assert.Contains(t, detail.Body.String(), `"cancelled":true`)
					request("PUT", path, adminSession.AccessToken, input, 409)
					list = request("GET", "/api/community/events", member.AccessToken, nil, 200)
					assert.NotContains(t, list.Body.String(), input.Title)
					history, err = model.RecentCommunityMessages()
					require.NoError(t, err)
					assert.True(t, history[len(history)-1].Event.Cancelled)
					active, err := model.CreateCommunityEvent(admin.Id, input)
					require.NoError(t, err)
					require.NoError(t, model.DB.Model(&model.CommunityEvent{}).Where("id = ?", active.ID).Update("ends_at", now-1).Error)
					request("PUT", fmt.Sprintf("/api/community/events/%d", active.ID), adminSession.AccessToken, input, 409)
					list = request("GET", "/api/community/events", member.AccessToken, nil, 200)
					assert.NotContains(t, list.Body.String(), input.Title)
					require.NoError(t, model.DB.Model(&model.CommunityMessage{}).Where("id = ?", event.ID).Update("deleted", true).Error)
					request("GET", path, member.AccessToken, nil, 404)
					request("PUT", path, adminSession.AccessToken, input, 404)
					history, err = model.RecentCommunityMessages()
					require.NoError(t, err)
					for _, message := range history {
						if message.ID == event.ID {
							assert.Nil(t, message.Event)
						}
					}
					clearEvent, err := model.CreateCommunityEvent(admin.Id, input)
					require.NoError(t, err)
					require.NoError(t, model.DB.Model(&model.CommunityConfig{}).Where("id = 1").Update("cleared_through_id", clearEvent.ID).Error)
					list = request("GET", "/api/community/events", member.AccessToken, nil, 200)
					assert.NotContains(t, list.Body.String(), input.Title)
					request("GET", fmt.Sprintf("/api/community/events/%d", clearEvent.ID), member.AccessToken, nil, 404)
					request("PUT", fmt.Sprintf("/api/community/events/%d", clearEvent.ID), adminSession.AccessToken, input, 404)
					require.NoError(t, model.SaveCommunityConfig(model.CommunityConfig{Enabled: false}))
					request("GET", "/api/community/events", member.AccessToken, nil, 403)
					request("POST", "/api/community/events", adminSession.AccessToken, input, 403)
					request("DELETE", path, adminSession.AccessToken, nil, 403)
					request("PUT", path, adminSession.AccessToken, input, 403)
				})
			}
		})
	}
}

func TestCommunityRedPacketSessionAuthorization(t *testing.T) {
	user, _ := setupSecurityEnrollmentTest(t)
	require.NoError(t, model.LOG_DB.AutoMigrate(&model.Log{}))
	require.NoError(t, model.DB.AutoMigrate(&model.CommunityConfig{}, &model.CommunityMessage{}, &model.CommunityProfile{}, &model.CommunityRedPacket{}, &model.CommunityRedPacketItem{}, &model.Redemption{}, &model.TopUp{}))
	require.NoError(t, model.SaveCommunityConfig(model.CommunityConfig{Enabled: true}))
	member, err := service.CreateLoginSession(user.Id, "password", "127.0.0.1", "packet-test")
	require.NoError(t, err)
	admin := model.User{Username: "packet-admin", AffCode: "pkadmin", Role: common.RoleAdminUser, Status: common.UserStatusEnabled, AuthVersion: 1}
	require.NoError(t, model.DB.Create(&admin).Error)
	adminSession, err := service.CreateLoginSession(admin.Id, "password", "127.0.0.1", "packet-test")
	require.NoError(t, err)
	router := gin.New()
	routes := router.Group("/api/community", middleware.UserAuth(), middleware.DisableCache(), CommunityAccess)
	routes.POST("/red-packets", middleware.AdminAuth(), CreateCommunityRedPacket)
	routes.GET("/red-packets/:id", GetCommunityRedPacket)
	routes.GET("/red-packets/:id/codes", middleware.AdminAuth(), GetCommunityRedPacketCodes)
	routes.POST("/red-packets/:id/claim", ClaimCommunityRedPacket)
	code := model.Redemption{Key: "abababababababababababababababab", Name: "gift", Quota: 100}
	require.NoError(t, code.Insert())
	body := `{"greeting":"Hello","codes":["abababababababababababababababab"]}`
	for _, tc := range []struct {
		token  string
		status int
	}{{"", 401}, {member.AccessToken, 403}, {adminSession.AccessToken, 200}} {
		req := httptest.NewRequest(http.MethodPost, "/api/community/red-packets", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if tc.token != "" {
			req.Header.Set("Authorization", "Bearer "+tc.token)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		assert.Equal(t, tc.status, response.Code, response.Body.String())
		assert.NotContains(t, response.Body.String(), code.Key)
	}
	packets, err := model.ListCommunityRedPackets(0)
	require.NoError(t, err)
	require.Len(t, packets, 1)
	path := fmt.Sprintf("/api/community/red-packets/%d", packets[0].ID)
	for _, tc := range []struct {
		path, method, token string
		status              int
		hasCode             bool
	}{
		{path + "/codes", http.MethodGet, "", 401, false},
		{path + "/codes", http.MethodGet, member.AccessToken, 403, false},
		{path + "/codes?user_id=" + strconv.Itoa(admin.Id), http.MethodGet, member.AccessToken, 403, false},
		{path + "/codes", http.MethodGet, adminSession.AccessToken, 200, true},
		{"/api/community/red-packets/0/codes", http.MethodGet, adminSession.AccessToken, 400, false},
		{"/api/community/red-packets/99999/codes", http.MethodGet, adminSession.AccessToken, 404, false},
		{path + "/claim", http.MethodPost, "", 401, false},
		{path, http.MethodGet, member.AccessToken, 200, false},
		{path + "/claim", http.MethodPost, member.AccessToken, 200, true},
		{path, http.MethodGet, adminSession.AccessToken, 200, false},
		{path, http.MethodGet, member.AccessToken, 200, true},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		if tc.token != "" {
			req.Header.Set("Authorization", "Bearer "+tc.token)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		assert.Equal(t, tc.status, response.Code, response.Body.String())
		if tc.hasCode {
			assert.Contains(t, response.Body.String(), code.Key)
		} else {
			assert.NotContains(t, response.Body.String(), code.Key)
		}
		if tc.status == 200 {
			assert.Contains(t, response.Header().Get("Cache-Control"), "no-store")
		}
	}
	// Cookies and URL parameters cannot substitute for the dashboard bearer session.
	req := httptest.NewRequest(http.MethodPost, path+"/claim?token="+member.AccessToken, nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: member.AccessToken})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	assert.Equal(t, 401, response.Code)
	for _, changes := range []map[string]any{
		{"role": common.RoleCommonUser},
		{"role": common.RoleAdminUser, "status": common.UserStatusDisabled},
	} {
		require.NoError(t, model.DB.Model(&admin).Updates(changes).Error)
		req = httptest.NewRequest(http.MethodGet, path+"/codes", nil)
		req.Header.Set("Authorization", "Bearer "+adminSession.AccessToken)
		response = httptest.NewRecorder()
		router.ServeHTTP(response, req)
		assert.NotEqual(t, 200, response.Code)
		assert.NotContains(t, response.Body.String(), code.Key)
	}
	require.NoError(t, model.DB.Model(&admin).Updates(map[string]any{"role": common.RoleAdminUser, "status": common.UserStatusEnabled}).Error)
	_, err = model.RevokeAllUserSessions(admin.Id, "packet-test")
	require.NoError(t, err)
	req = httptest.NewRequest(http.MethodGet, path+"/codes", nil)
	req.Header.Set("Authorization", "Bearer "+adminSession.AccessToken)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, req)
	assert.Equal(t, 401, response.Code)
	assert.NotContains(t, response.Body.String(), code.Key)
	require.NoError(t, model.SaveCommunityConfig(model.CommunityConfig{Enabled: false}))
	req = httptest.NewRequest(http.MethodPost, path+"/claim", nil)
	req.Header.Set("Authorization", "Bearer "+member.AccessToken)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, req)
	assert.Equal(t, 403, response.Code)
}

func TestCommunityChatHistoryAndAuthorization(t *testing.T) {
	user, _ := setupSecurityEnrollmentTest(t)
	migrations := []any{&model.CommunityConfig{}, &model.CommunityMessage{}, &model.CommunityProfile{}, &model.CommunityBotFeedback{}}
	require.NoError(t, model.DB.AutoMigrate(migrations...))
	config, err := model.GetCommunityConfig()
	require.NoError(t, err)
	assert.False(t, config.Enabled)
	config.Name = "开发者大厅"
	config.Enabled = true
	config.AppSecret = "private-secret"
	config.CallbackToken = "private-token"
	require.NoError(t, model.SaveCommunityConfig(config))
	var storedConfig model.CommunityConfig
	require.NoError(t, model.DB.First(&storedConfig, 1).Error)
	assert.NotEqual(t, config.AppSecret, storedConfig.AppSecret)
	assert.NotEqual(t, config.CallbackToken, storedConfig.CallbackToken)
	require.NoError(t, model.DB.Create(&model.CommunityProfile{UserID: user.Id, Avatar: "https://cdn.example/avatar.png"}).Error)
	for i := range 55 {
		msg := model.CommunityMessage{Kind: "text", Text: strings.Repeat("x", i+1)}
		require.NoError(t, model.CreateCommunityMessage(user.Id, &msg))
	}
	// Repeat migration after populated data: no table/index recreation or lost defaults.
	require.NoError(t, model.DB.AutoMigrate(migrations...))
	rows, err := model.RecentCommunityMessages()
	require.NoError(t, err)
	require.Len(t, rows, 50)
	assert.Equal(t, 6, len(rows[0].Text))
	assert.Equal(t, 55, len(rows[49].Text))
	assert.Equal(t, user.Username, rows[0].Name)
	assert.Equal(t, "https://cdn.example/avatar.png", rows[0].Avatar)
	saved, err := model.GetCommunityConfig()
	require.NoError(t, err)
	assert.Equal(t, "private-secret", saved.AppSecret)
	assert.Equal(t, "开发者大厅", saved.Name)
	bundle, err := service.CreateLoginSession(user.Id, "password", "127.0.0.1", "chat-test")
	require.NoError(t, err)
	router := gin.New()
	router.GET("/api/community/ws", CommunityWebSocket)
	router.POST("/api/community/messages", middleware.UserAuth(), CommunityAccess, SendCommunityMessage)
	router.GET("/api/option/community", middleware.RootAuth(), GetCommunitySettings)
	server := httptest.NewServer(router)
	defer server.Close()
	for _, tc := range []struct {
		token, path string
		want        int
	}{{"", "/api/community/messages", 401}, {bundle.AccessToken, "/api/option/community", 403}} {
		method := "POST"
		if tc.path == "/api/option/community" {
			method = "GET"
		}
		req := httptest.NewRequest(method, tc.path, strings.NewReader(`{"text":"hello"}`))
		req.Header.Set("Authorization", "Bearer "+tc.token)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		assert.Equal(t, tc.want, rr.Code)
	}
	endpoint := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/community/ws"
	_, resp, err := websocket.DefaultDialer.Dial(endpoint, http.Header{"Origin": {"https://evil.example"}})
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, 403, resp.StatusCode)
	resp.Body.Close()
	conn, _, err := websocket.DefaultDialer.Dial(endpoint, http.Header{"Origin": {server.URL}})
	require.NoError(t, err)
	defer conn.Close()
	payload, err := common.Marshal(map[string]string{"token": bundle.AccessToken})
	require.NoError(t, err)
	require.NoError(t, conn.WriteMessage(websocket.TextMessage, payload))
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(10*time.Second)))
	_, data, err := conn.ReadMessage()
	require.NoError(t, err)
	var history struct {
		Messages []model.CommunityMessage `json:"messages"`
	}
	require.NoError(t, common.Unmarshal(data, &history))
	require.Len(t, history.Messages, 50)
	_, data, err = conn.ReadMessage()
	require.NoError(t, err)
	var presence struct {
		Users []model.CommunityMember `json:"users"`
	}
	require.NoError(t, common.Unmarshal(data, &presence))
	require.Len(t, presence.Users, 1)
	assert.Equal(t, user.Id, presence.Users[0].UserID)
	assert.Equal(t, user.Username, presence.Users[0].Name)
	assert.Equal(t, "https://cdn.example/avatar.png", presence.Users[0].Avatar)
	// Sender identity is server-owned and newly posted messages reach connected clients.
	post := httptest.NewRequest("POST", "/api/community/messages", strings.NewReader(`{"text":"new message","user_id":99999,"name":"spoofed"}`))
	post.Header.Set("Authorization", "Bearer "+bundle.AccessToken)
	posted := httptest.NewRecorder()
	router.ServeHTTP(posted, post)
	require.Equal(t, 200, posted.Code, posted.Body.String())
	assert.NotContains(t, posted.Body.String(), "spoofed")
	_, data, err = conn.ReadMessage()
	require.NoError(t, err)
	require.NoError(t, common.Unmarshal(data, &history))
	assert.Equal(t, "new message", history.Messages[len(history.Messages)-1].Text)
	assert.Equal(t, user.Id, history.Messages[len(history.Messages)-1].UserID)
	// Revoking the real login session must terminate a connected client.
	_, err = model.RevokeUserSession(user.Id, bundle.Session.SID, "test")
	require.NoError(t, err)
	_, _, err = conn.ReadMessage()
	require.Error(t, err)
	var closeError *websocket.CloseError
	require.ErrorAs(t, err, &closeError)
	config.Enabled = false
	require.NoError(t, model.SaveCommunityConfig(config))
	other, err := service.CreateLoginSession(user.Id, "password", "127.0.0.1", "chat-test")
	require.NoError(t, err)
	req := httptest.NewRequest("POST", "/api/community/messages", strings.NewReader(`{"text":"hello"}`))
	req.Header.Set("Authorization", "Bearer "+other.AccessToken)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	assert.Equal(t, 403, rr.Code)

	// Test-account setup remains possible while notifications are off.
	callback := gin.New()
	callback.GET("/callback", CommunityWeChatVerify)
	stamp := strconv.FormatInt(time.Now().Unix(), 10)
	parts := []string{config.CallbackToken, stamp, "nonce"}
	slices.Sort(parts)
	hash := sha1.Sum([]byte(strings.Join(parts, "")))
	query := url.Values{"timestamp": {stamp}, "nonce": {"nonce"}, "echostr": {"verified"}, "signature": {hex.EncodeToString(hash[:])}}
	callbackResponse := httptest.NewRecorder()
	callback.ServeHTTP(callbackResponse, httptest.NewRequest("GET", "/callback?"+query.Encode(), nil))
	assert.Equal(t, 200, callbackResponse.Code)
	assert.Equal(t, "verified", callbackResponse.Body.String())
	query.Set("signature", "invalid")
	callbackResponse = httptest.NewRecorder()
	callback.ServeHTTP(callbackResponse, httptest.NewRequest("GET", "/callback?"+query.Encode(), nil))
	assert.Equal(t, 403, callbackResponse.Code)

	// Public configuration never serializes credentials.
	data, err = common.Marshal(config)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "private-secret")
	assert.NotContains(t, string(data), "private-token")
}

func TestCommunityUploadSanitization(t *testing.T) {
	var original bytes.Buffer
	require.NoError(t, png.Encode(&original, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	data, mime, ext, err := sanitizeCommunityUpload(append(original.Bytes(), []byte("<script>bad</script>")...), ".png", true, 5<<20)
	require.NoError(t, err)
	assert.Equal(t, "image/png", mime)
	assert.Equal(t, ".png", ext)
	assert.NotContains(t, string(data), "script")
	for _, tc := range []struct {
		name, ext string
		data      []byte
		visual    bool
		maxBytes  int64
	}{
		{"mismatched extension", ".jpg", original.Bytes(), true, 5 << 20},
		{"active SVG", ".svg", []byte(`<svg onload="bad()"/>`), true, 5 << 20},
		{"oversized", ".txt", bytes.Repeat([]byte("x"), (10<<20)+1), false, 10 << 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, _, err := sanitizeCommunityUpload(tc.data, tc.ext, tc.visual, tc.maxBytes)
			assert.Error(t, err)
		})
	}
	for _, tc := range []struct {
		name, ext string
		data      []byte
	}{
		{"HTML download", ".html", []byte("<html>example</html>")},
		{"arbitrary binary", ".bin", []byte{0, 1, 255}},
		{"unrecognized extension", ".custom", []byte("content")},
		{"no extension", "", []byte("content")},
		{"executable renamed PDF", ".pdf", []byte("MZdata")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, contentType, ext, err := sanitizeCommunityUpload(tc.data, tc.ext, false, 10<<20)
			require.NoError(t, err)
			assert.Equal(t, tc.data, data)
			assert.Equal(t, "application/octet-stream", contentType)
			assert.Equal(t, tc.ext, ext)
		})
	}
	_, mime, _, err = sanitizeCommunityUpload([]byte("hello"), ".txt", false, 10<<20)
	require.NoError(t, err)
	assert.Equal(t, "application/octet-stream", mime)
	frames := &gif.GIF{Image: []*image.Paletted{image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.Black, color.White}), image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.Black, color.White})}, Delay: []int{5, 5}}
	var animated bytes.Buffer
	require.NoError(t, gif.EncodeAll(&animated, frames))
	data, _, _, err = sanitizeCommunityUpload(animated.Bytes(), ".gif", true, 5<<20)
	require.NoError(t, err)
	decoded, err := gif.DecodeAll(bytes.NewReader(data))
	require.NoError(t, err)
	assert.Len(t, decoded.Image, 2)
	assert.False(t, CommunityGIFBudget([]byte("GIF89a")))
}

type communityRoundTripper func(*http.Request) (*http.Response, error)

func (f communityRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCommunityWeChatPayloadAndFailure(t *testing.T) {
	previous := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = previous })
	sends := 0
	http.DefaultTransport = communityRoundTripper(func(r *http.Request) (*http.Response, error) {
		assert.Equal(t, "api.weixin.qq.com", r.URL.Host)
		body := `{"access_token":"test-only-access-token","expires_in":7200}`
		if strings.HasSuffix(r.URL.Path, "/send") {
			sends++
			var request struct {
				ToUser string                       `json:"touser"`
				Data   map[string]map[string]string `json:"data"`
			}
			require.NoError(t, common.DecodeJson(r.Body, &request))
			assert.Equal(t, "receiver", request.ToUser)
			assert.Equal(t, "Alice", request.Data["sender"]["value"])
			assert.Equal(t, "@helper hello", request.Data["content"]["value"])
			body = `{"errcode":0,"msgid":123}`
			if sends == 2 {
				body = `{"errcode":40003,"errmsg":"secret-error-detail"}`
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})
	config := model.CommunityConfig{BotEnabled: true, AppID: "test-chat-app", AppSecret: "secret", TemplateID: "template", Receiver: "receiver"}
	message := model.CommunityMessage{Name: "Alice", Text: "@helper hello", CreatedAt: 1700000000}
	require.NoError(t, service.SendCommunityWeChat(context.Background(), config, message))
	err := service.SendCommunityWeChat(context.Background(), config, message)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "40003")
	assert.NotContains(t, err.Error(), "secret-error-detail")
	assert.True(t, model.CommunityMentionsBot("hi @helper hello", "helper"))
	assert.False(t, model.CommunityMentionsBot("email@helper hello", "helper"))
	assert.False(t, model.CommunityMentionsBot("@helper123", "helper"))
	config.BotEnabled = false
	assert.Error(t, service.SendCommunityWeChat(context.Background(), config, message))
	assert.Equal(t, 2, sends)
}

func TestCommunityAttachmentStorageAndOwnership(t *testing.T) {
	user, _ := setupSecurityEnrollmentTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.CommunityConfig{}, &model.CommunityMessage{}, &model.CommunityProfile{}, &model.CommunityBotFeedback{}))
	require.NoError(t, model.SaveCommunityConfig(model.CommunityConfig{Enabled: true, BotEnabled: true, BotName: "helper", BotReply: "Screenshot received"}))
	uploaded := false
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "PUT", r.Method)
		assert.True(t, strings.HasPrefix(r.URL.Path, "/chat-bucket/community/"))
		assert.NotEmpty(t, r.Header.Get("Authorization"))
		assert.Equal(t, "image/png", r.Header.Get("Content-Type"))
		data, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		_, err = png.Decode(bytes.NewReader(data))
		assert.NoError(t, err)
		uploaded = true
		w.WriteHeader(200)
	}))
	defer storage.Close()
	for name, value := range map[string]string{"HELP_CENTER_IMAGE_S3_ENDPOINT": storage.URL, "HELP_CENTER_IMAGE_S3_BUCKET": "chat-bucket", "HELP_CENTER_IMAGE_S3_ACCESS_KEY": "fake-access", "HELP_CENTER_IMAGE_S3_SECRET_KEY": "fake-secret", "HELP_CENTER_IMAGE_PUBLIC_URL": "https://cdn.example"} {
		t.Setenv(name, value)
	}
	bundle, err := service.CreateLoginSession(user.Id, "password", "127.0.0.1", "upload-test")
	require.NoError(t, err)
	original := model.CommunityMessage{Kind: "text", Text: "Screenshot request"}
	require.NoError(t, model.CreateCommunityMessage(user.Id, &original))
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	require.NoError(t, writer.WriteField("kind", "sticker"))
	require.NoError(t, writer.WriteField("text", "@helper screenshot"))
	require.NoError(t, writer.WriteField("client_id", "dd599fcc-b7ed-4a46-9cb2-a8cd8122fb76"))
	require.NoError(t, writer.WriteField("reply_to_id", strconv.FormatInt(original.ID, 10)))
	file, err := writer.CreateFormFile("file", "hello.png")
	require.NoError(t, err)
	require.NoError(t, png.Encode(file, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	require.NoError(t, writer.Close())
	router := gin.New()
	router.POST("/api/community/attachments", middleware.UserAuth(), CommunityAccess, UploadCommunityAttachment)
	request := httptest.NewRequest("POST", "/api/community/attachments", &body)
	request.Header.Set("Authorization", "Bearer "+bundle.AccessToken)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	require.Equal(t, 200, response.Code, response.Body.String())
	assert.True(t, uploaded)
	var result struct {
		Data model.CommunityMessage `json:"data"`
	}
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
	assert.Equal(t, user.Id, result.Data.UserID)
	require.NotNil(t, result.Data.ReplyToID)
	assert.Equal(t, original.ID, *result.Data.ReplyToID)
	assert.Equal(t, "sticker", result.Data.Kind)
	assert.True(t, strings.HasPrefix(result.Data.URL, "https://cdn.example/community/"))
	assert.NotContains(t, response.Body.String(), "fake-secret")
	require.NotNil(t, result.Data.ClientID)
	assert.Equal(t, "dd599fcc-b7ed-4a46-9cb2-a8cd8122fb76", *result.Data.ClientID)
	records, total, err := model.ListCommunityBotFeedback(0, 20)
	require.NoError(t, err)
	require.Len(t, records, 1)
	assert.EqualValues(t, 1, total)
	assert.Equal(t, result.Data.ID, records[0].MessageID)
	assert.Equal(t, "hello.png", records[0].Filename)
	assert.Contains(t, records[0].ReplyText, "Screenshot received")
}

func TestCommunityPresenceDeduplicatesAndRemovesDisconnectedUsers(t *testing.T) {
	user, _ := setupSecurityEnrollmentTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.CommunityConfig{}, &model.CommunityMessage{}, &model.CommunityProfile{}, &model.CommunityBotFeedback{}))
	require.NoError(t, model.SaveCommunityConfig(model.CommunityConfig{Enabled: true, BotName: "helper"}))
	other := model.User{Username: "chat-other", AffCode: "chatother", DisplayName: "Other user", Status: common.UserStatusEnabled}
	require.NoError(t, model.DB.Create(&other).Error)
	router := gin.New()
	router.GET("/ws", CommunityWebSocket)
	server := httptest.NewServer(router)
	defer server.Close()
	connect := func(id int) *websocket.Conn {
		bundle, err := service.CreateLoginSession(id, "password", "127.0.0.1", "presence-test")
		require.NoError(t, err)
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/ws", http.Header{"Origin": {server.URL}})
		require.NoError(t, err)
		t.Cleanup(func() { conn.Close() })
		data, err := common.Marshal(map[string]string{"token": bundle.AccessToken})
		require.NoError(t, err)
		require.NoError(t, conn.WriteMessage(websocket.TextMessage, data))
		return conn
	}
	readPresence := func(conn *websocket.Conn, count int) []model.CommunityMember {
		require.NoError(t, conn.SetReadDeadline(time.Now().Add(10*time.Second)))
		for {
			_, data, err := conn.ReadMessage()
			require.NoError(t, err)
			var frame struct {
				Type  string                  `json:"type"`
				Users []model.CommunityMember `json:"users"`
			}
			require.NoError(t, common.Unmarshal(data, &frame))
			if frame.Type == "presence" && len(frame.Users) == count {
				return frame.Users
			}
		}
	}
	first := connect(user.Id)
	readPresence(first, 1)
	duplicate := connect(user.Id)
	readPresence(duplicate, 1)
	second := connect(other.Id)
	users := readPresence(second, 2)
	assert.Equal(t, "Other user", users[1].Name)
	assert.NotContains(t, users[1].Name, "chat-other")
	readPresence(first, 2)
	require.NoError(t, duplicate.Close())
	require.NoError(t, second.Close())
	users = readPresence(first, 1)
	assert.Equal(t, user.Id, users[0].UserID)
}

func TestCommunitySettingsNameValidation(t *testing.T) {
	setupSecurityEnrollmentTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.CommunityConfig{}))
	router := gin.New()
	router.PUT("/settings", UpdateCommunitySettings)
	router.GET("/status", GetCommunityStatus)
	for _, tc := range []struct {
		name   string
		status int
	}{
		{" 开发者大厅 ", 200}, {strings.Repeat("名", 80), 200}, {strings.Repeat("名", 81), 400}, {"invalid\nname", 400}, {"", 200},
	} {
		body, err := common.Marshal(map[string]any{"name": tc.name, "bot_name": "helper"})
		require.NoError(t, err)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest("PUT", "/settings", bytes.NewReader(body)))
		require.Equal(t, tc.status, rr.Code, rr.Body.String())
		if tc.status == 200 {
			config, err := model.GetCommunityConfig()
			require.NoError(t, err)
			assert.Equal(t, strings.TrimSpace(tc.name), config.Name)
			rr = httptest.NewRecorder()
			router.ServeHTTP(rr, httptest.NewRequest("GET", "/status", nil))
			var response struct {
				Data struct {
					Name string `json:"name"`
				} `json:"data"`
			}
			require.NoError(t, common.Unmarshal(rr.Body.Bytes(), &response))
			assert.Equal(t, config.Name, response.Data.Name)
		}
	}
}

func TestCommunityCredentialsRequireSingleUseRootVerification(t *testing.T) {
	user, _ := setupSecurityEnrollmentTest(t)
	previousPasswordLogin := common.PasswordLoginEnabled
	common.PasswordLoginEnabled = true
	t.Cleanup(func() { common.PasswordLoginEnabled = previousPasswordLogin })
	require.NoError(t, model.DB.AutoMigrate(&model.CommunityConfig{}))
	require.NoError(t, model.SaveCommunityConfig(model.CommunityConfig{
		BotName: "helper", AppSecret: "saved-app-secret", CallbackToken: "saved-callback-token",
	}))
	bundle, err := service.CreateLoginSession(user.Id, "password", "127.0.0.1", "credential-test")
	require.NoError(t, err)
	identity, err := service.ParseAccessToken(bundle.AccessToken)
	require.NoError(t, err)
	router := gin.New()
	router.POST("/credentials", middleware.RootAuth(), GetCommunityCredentials)
	router.GET("/settings", middleware.RootAuth(), GetCommunitySettings)
	request := func(method, path, token, proof string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("X-Security-Proof", proof)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, r)
		return rr
	}
	assert.Equal(t, http.StatusUnauthorized, request("POST", "/credentials", "", "").Code)
	assert.Equal(t, http.StatusForbidden, request("POST", "/credentials", bundle.AccessToken, "").Code)
	_, err = service.GetVerificationRequirements(identity, service.VerificationScopeCommunityKeyRead)
	assert.ErrorIs(t, err, service.ErrVerificationForbidden)
	require.NoError(t, model.DB.Model(user).Update("role", common.RoleRootUser).Error)
	require.NoError(t, model.PublishUserAuthCache(user.Id))
	settings := request("GET", "/settings", bundle.AccessToken, "")
	require.Equal(t, http.StatusOK, settings.Code)
	assert.NotContains(t, settings.Body.String(), "saved-app-secret")
	assert.NotContains(t, settings.Body.String(), "saved-callback-token")
	input := service.VerificationInput{Scope: service.VerificationScopeCommunityKeyRead, Method: "password", Password: "wrong-password"}
	_, err = service.VerifySecurityInput(identity, input)
	assert.ErrorIs(t, err, service.ErrVerificationFailed)
	input.Password = "enrollment-password"
	for _, tc := range []struct{ name, code string }{
		{"missing", "SECURITY_PROOF_REQUIRED"},
		{"wrong scope", "SECURITY_PROOF_SCOPE_MISMATCH"},
		{"expired", "SECURITY_PROOF_EXPIRED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var proof string
			switch tc.name {
			case "wrong scope":
				proof = issueSecurityEnrollmentProof(t, identity, service.VerificationOperation{Scope: service.VerificationScopeTwoFASetup}, service.VerificationMethodPassword)
			case "expired":
				issued, err := service.VerifySecurityInput(identity, input)
				require.NoError(t, err)
				proof = issued.ProofToken
				var flow model.AuthFlow
				require.NoError(t, model.DB.Order("id DESC").First(&flow).Error)
				require.NoError(t, model.DB.Model(&flow).Update("expires_at", time.Now().Add(-time.Minute)).Error)
			}
			response := request("POST", "/credentials", bundle.AccessToken, proof)
			require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())
			assert.Contains(t, response.Body.String(), tc.code)
			assert.NotContains(t, response.Body.String(), "saved-app-secret")
			assert.NotContains(t, response.Body.String(), "saved-callback-token")
		})
	}
	proof, err := service.VerifySecurityInput(identity, input)
	require.NoError(t, err)
	response := request("POST", "/credentials", bundle.AccessToken, proof.ProofToken)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	assert.Equal(t, "no-store", response.Header().Get("Cache-Control"))
	assert.JSONEq(t, `{"success":true,"data":{"app_secret":"saved-app-secret","callback_token":"saved-callback-token"}}`, response.Body.String())
	response = request("POST", "/credentials", bundle.AccessToken, proof.ProofToken)
	assert.Equal(t, http.StatusForbidden, response.Code)
	assert.Contains(t, response.Body.String(), "SECURITY_PROOF_CONSUMED")
	var logs []model.AuditLog
	require.NoError(t, model.LOG_DB.Find(&logs).Error)
	audit, err := common.Marshal(logs)
	require.NoError(t, err)
	assert.Contains(t, string(audit), "community.credentials_view")
	for _, secret := range []string{"saved-app-secret", "saved-callback-token", proof.ProofToken} {
		assert.NotContains(t, string(audit), secret)
	}
	// Enrolled factors cannot be bypassed with a password, even when unavailable.
	twoFA := model.TwoFA{UserId: user.Id, Secret: "JBSWY3DPEHPK3PXP", IsEnabled: true}
	require.NoError(t, model.DB.Create(&twoFA).Error)
	_, err = service.VerifySecurityInput(identity, input)
	assert.ErrorIs(t, err, service.ErrProofMethod)
	require.NoError(t, model.DB.Model(&twoFA).Update("is_enabled", false).Error)
	common.PasswordLoginEnabled = false
	_, err = service.VerifySecurityInput(identity, input)
	assert.ErrorIs(t, err, service.ErrVerificationUnavailable)
	common.PasswordLoginEnabled = true
	proof, err = service.VerifySecurityInput(identity, input)
	require.NoError(t, err)
	require.NoError(t, model.DB.Model(&model.UserSession{}).Where("sid = ?", bundle.Session.SID).Update("expires_at", time.Now().Add(-time.Minute).Unix()).Error)
	response = request("POST", "/credentials", bundle.AccessToken, proof.ProofToken)
	assert.Equal(t, http.StatusUnauthorized, response.Code)
	assert.NotContains(t, response.Body.String(), "saved-app-secret")
}

type communityMessageBeforeReplies struct {
	ID        int64  `json:"id" gorm:"primaryKey"`
	UserID    int    `json:"user_id" gorm:"index"`
	Name      string `json:"name" gorm:"type:varchar(80)"`
	Avatar    string `json:"avatar" gorm:"type:text"`
	Text      string `json:"text" gorm:"type:text"`
	Kind      string `json:"kind" gorm:"type:varchar(16)"`
	URL       string `json:"url" gorm:"type:text"`
	Filename  string `json:"filename" gorm:"type:varchar(255)"`
	Size      int64  `json:"size"`
	CreatedAt int64  `json:"created_at"`
	Deleted   bool   `json:"deleted"`
}

func TestCommunityRepliesMigrationAndHistory(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			if dialect != "sqlite" && os.Getenv("TEST_"+strings.ToUpper(dialect)+"_DSN") == "" {
				t.Skip("database DSN not configured")
			}
			t.Setenv("TEST_SECURITY_DIALECT", dialect)
			for _, upgrade := range []bool{false, true} {
				t.Run(fmt.Sprintf("upgrade=%t", upgrade), func(t *testing.T) {
					user, _ := setupSecurityEnrollmentTest(t)
					if upgrade {
						require.NoError(t, model.DB.Table("community_messages").AutoMigrate(&communityMessageBeforeReplies{}))
						require.NoError(t, model.DB.Table("community_messages").Create(&communityMessageBeforeReplies{UserID: user.Id, Name: "Original author", Text: "Original question", Kind: "text"}).Error)
					}
					for range 2 {
						require.NoError(t, model.DB.AutoMigrate(&model.CommunityConfig{}, &model.CommunityMessage{}, &model.CommunityProfile{}, &model.CommunityBotFeedback{}))
					}
					require.True(t, model.DB.Migrator().HasIndex(&model.CommunityMessage{}, "UserID"))
					var original model.CommunityMessage
					if upgrade {
						require.NoError(t, model.DB.First(&original).Error)
					} else {
						original = model.CommunityMessage{Text: "Original question", Kind: "text"}
						require.NoError(t, model.CreateCommunityMessage(user.Id, &original))
					}
					assert.Equal(t, "Original question", original.Text)
					// The quoted message may be older than the live history window.
					for range 50 {
						require.NoError(t, model.DB.Create(&model.CommunityMessage{UserID: user.Id, Kind: "text", Text: "Later message"}).Error)
					}
					reply := model.CommunityMessage{Text: "Answer", Kind: "text", ReplyToID: &original.ID}
					require.NoError(t, model.CreateCommunityMessage(user.Id, &reply))
					rows, err := model.RecentCommunityMessages()
					require.NoError(t, err)
					require.Len(t, rows, 50)
					require.NotNil(t, rows[49].Reply)
					assert.Equal(t, original.ID, rows[49].Reply.ID)
					assert.Equal(t, "Original question", rows[49].Reply.Text)
					require.NoError(t, model.DB.Model(&original).Updates(map[string]any{"deleted": true, "text": ""}).Error)
					rows, err = model.RecentCommunityMessages()
					require.NoError(t, err)
					require.NotNil(t, rows[49].Reply)
					assert.True(t, rows[49].Reply.Deleted)
					assert.Empty(t, rows[49].Reply.Text)
					require.Error(t, model.CreateCommunityMessage(user.Id, &model.CommunityMessage{Text: "Invalid", ReplyToID: &original.ID}))
					for _, id := range []int64{0, -1, 999999} {
						require.Error(t, model.CreateCommunityMessage(user.Id, &model.CommunityMessage{Text: "Invalid", ReplyToID: &id}))
					}
				})
			}
		})
	}
}

// The last release (v1.0.0-rc.42) has no community tables. The fresh path
// covers that release; this snapshot also covers existing branch installations.
type communityConfigBeforeBotReplies struct {
	ID            int    `gorm:"primaryKey"`
	Name          string `gorm:"type:varchar(80)"`
	Enabled       bool
	BotEnabled    bool
	BotName       string `gorm:"type:varchar(32)"`
	AppID         string `gorm:"type:varchar(128)"`
	AppSecret     string `gorm:"type:text"`
	TemplateID    string `gorm:"type:varchar(128)"`
	Receiver      string `gorm:"type:varchar(128)"`
	CallbackToken string `gorm:"type:text"`
}

func TestCommunityBotFeedback(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			if dialect != "sqlite" && os.Getenv("TEST_"+strings.ToUpper(dialect)+"_DSN") == "" {
				t.Skip("database DSN not configured")
			}
			t.Setenv("TEST_SECURITY_DIALECT", dialect)
			for _, upgrade := range []bool{false, true} {
				t.Run(fmt.Sprintf("upgrade=%t", upgrade), func(t *testing.T) {
					user, _ := setupSecurityEnrollmentTest(t)
					if upgrade {
						require.NoError(t, model.DB.Table("community_configs").AutoMigrate(&communityConfigBeforeBotReplies{}))
						require.NoError(t, model.DB.Table("community_configs").Create(&communityConfigBeforeBotReplies{ID: 1, Enabled: true, BotEnabled: true, BotName: "helper"}).Error)
						require.NoError(t, model.DB.Table("community_messages").AutoMigrate(&communityMessageBeforeReplies{}))
						require.NoError(t, model.DB.Table("community_messages").Create(&communityMessageBeforeReplies{UserID: user.Id, Name: "Original author", Text: "Earlier message", Kind: "text"}).Error)
					}
					migrations := []any{&model.CommunityConfig{}, &model.CommunityMessage{}, &model.CommunityProfile{}, &model.CommunityBotFeedback{}}
					for range 2 {
						require.NoError(t, model.DB.AutoMigrate(migrations...))
					}
					require.True(t, model.DB.Migrator().HasIndex(&model.CommunityMessage{}, "UserID"))
					config, err := model.GetCommunityConfig()
					require.NoError(t, err)
					assert.Equal(t, model.DefaultCommunityBotReply, config.BotReply)
					if upgrade {
						var old model.CommunityMessage
						require.NoError(t, model.DB.First(&old).Error)
						assert.Equal(t, "Earlier message", old.Text)
						assert.True(t, config.BotEnabled)
					}
					config.Enabled, config.BotEnabled, config.BotName, config.BotReply = true, true, "helper", "We received your message."
					require.NoError(t, model.SaveCommunityConfig(config))
					requestID := "690681f4-f0f2-4218-a8f3-078535807608"
					mention := model.CommunityMessage{Text: "@helper please help", Kind: "text", ClientID: &requestID}
					require.NoError(t, model.CreateCommunityMessage(user.Id, &mention))
					duplicate := model.CommunityMessage{Text: mention.Text, Kind: "text", ClientID: &requestID}
					require.NoError(t, model.CreateCommunityMessage(user.Id, &duplicate))
					assert.Equal(t, mention.ID, duplicate.ID)
					rows, err := model.RecentCommunityMessages()
					require.NoError(t, err)
					reply := rows[len(rows)-1]
					assert.True(t, reply.IsBot)
					assert.Zero(t, reply.UserID)
					require.NotNil(t, reply.Reply)
					assert.Equal(t, mention.ID, reply.Reply.ID)
					assert.Equal(t, mention.Text, reply.Reply.Text)
					assert.Equal(t, fmt.Sprintf("@[%s](user:%d) We received your message.", user.Username, user.Id), reply.Text)
					records, total, err := model.ListCommunityBotFeedback(0, 20)
					require.NoError(t, err)
					require.Len(t, records, 1)
					assert.EqualValues(t, 1, total)
					assert.Equal(t, reply.ID, records[0].ReplyID)
					assert.Equal(t, reply.Text, records[0].ReplyText)
					// Ordinary messages and disabled bots do not create feedback.
					require.NoError(t, model.CreateCommunityMessage(user.Id, &model.CommunityMessage{Text: "email@helper", Kind: "text"}))
					config.BotEnabled = false
					require.NoError(t, model.SaveCommunityConfig(config))
					require.NoError(t, model.CreateCommunityMessage(user.Id, &model.CommunityMessage{Text: "@helper disabled", Kind: "text"}))
					_, total, err = model.ListCommunityBotFeedback(1, 1)
					require.NoError(t, err)
					assert.EqualValues(t, 1, total)
					// A second mention after re-enabling uses the latest configured reply.
					config.BotEnabled, config.BotReply = true, "Updated reply"
					require.NoError(t, model.SaveCommunityConfig(config))
					require.NoError(t, model.CreateCommunityMessage(user.Id, &model.CommunityMessage{Text: "@helper attachment", Kind: "image", Filename: "screen.png", URL: "https://cdn.example/screen.png"}))
					records, total, err = model.ListCommunityBotFeedback(0, 1)
					require.NoError(t, err)
					require.Len(t, records, 1)
					assert.EqualValues(t, 2, total)
					assert.Equal(t, "screen.png", records[0].Filename)
					assert.Contains(t, records[0].ReplyText, "Updated reply")
					// Restart migrations preserve messages, snapshots and uniqueness.
					for range 2 {
						require.NoError(t, model.DB.AutoMigrate(migrations...))
					}
					require.NoError(t, model.CreateCommunityMessage(user.Id, &duplicate))
					_, total, err = model.ListCommunityBotFeedback(0, 20)
					require.NoError(t, err)
					assert.EqualValues(t, 2, total)
					// Feedback failure rolls back both user and bot messages.
					var before int64
					require.NoError(t, model.DB.Model(&model.CommunityMessage{}).Count(&before).Error)
					require.NoError(t, model.DB.Migrator().DropTable(&model.CommunityBotFeedback{}))
					require.Error(t, model.CreateCommunityMessage(user.Id, &model.CommunityMessage{Text: "@helper rollback", Kind: "text"}))
					var after int64
					require.NoError(t, model.DB.Model(&model.CommunityMessage{}).Count(&after).Error)
					assert.Equal(t, before, after)
				})
			}
		})
	}
}

func TestCommunityFeedbackAdministrationAndSettings(t *testing.T) {
	user, _ := setupSecurityEnrollmentTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.CommunityConfig{}, &model.CommunityMessage{}, &model.CommunityProfile{}, &model.CommunityBotFeedback{}))
	bundle, err := service.CreateLoginSession(user.Id, "password", "127.0.0.1", "feedback-test")
	require.NoError(t, err)
	router := gin.New()
	router.GET("/api/community/bot-feedback", middleware.AdminAuth(), GetCommunityBotFeedback)
	router.PUT("/settings", middleware.RootAuth(), UpdateCommunitySettings)
	request := func(method, path, body, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		return rr
	}
	assert.Equal(t, 401, request("GET", "/api/community/bot-feedback", "", "").Code)
	assert.Equal(t, 403, request("GET", "/api/community/bot-feedback", "", bundle.AccessToken).Code)
	require.NoError(t, model.DB.Model(user).Update("role", common.RoleAdminUser).Error)
	require.NoError(t, model.PublishUserAuthCache(user.Id))
	rr := request("GET", "/api/community/bot-feedback?page=1&page_size=20", "", bundle.AccessToken)
	require.Equal(t, 200, rr.Code, rr.Body.String())
	assert.Contains(t, rr.Body.String(), `"items":[]`)
	scoped, _ := createScopedAccessToken(t, user.Id, time.Now().Unix()+3600, "log:read")
	assert.Equal(t, 403, request("GET", "/api/community/bot-feedback", "", scoped).Code)
	assert.Equal(t, 400, request("GET", "/api/community/bot-feedback?page=-1", "", bundle.AccessToken).Code)
	assert.Equal(t, 400, request("GET", "/api/community/bot-feedback?page_size=101", "", bundle.AccessToken).Code)
	require.NoError(t, model.DB.Model(user).Update("role", common.RoleRootUser).Error)
	require.NoError(t, model.PublishUserAuthCache(user.Id))
	rr = request("PUT", "/settings", `{"enabled":true,"bot_enabled":true,"bot_name":"helper","bot_reply":"Custom reply"}`, bundle.AccessToken)
	require.Equal(t, 200, rr.Code, rr.Body.String())
	config, err := model.GetCommunityConfig()
	require.NoError(t, err)
	assert.Equal(t, "Custom reply", config.BotReply)
	body, err := common.Marshal(map[string]any{"bot_name": "helper", "bot_reply": strings.Repeat("x", 2001)})
	require.NoError(t, err)
	assert.Equal(t, 400, request("PUT", "/settings", string(body), bundle.AccessToken).Code)
	_, err = model.RevokeUserSession(user.Id, bundle.Session.SID, "test")
	require.NoError(t, err)
	assert.Equal(t, 401, request("GET", "/api/community/bot-feedback", "", bundle.AccessToken).Code)
}

func TestCommunityWeChatDoesNotDelayChatReply(t *testing.T) {
	user, _ := setupSecurityEnrollmentTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.CommunityConfig{}, &model.CommunityMessage{}, &model.CommunityProfile{}, &model.CommunityBotFeedback{}))
	require.NoError(t, model.SaveCommunityConfig(model.CommunityConfig{Enabled: true, BotEnabled: true, BotName: "helper", BotReply: "Received", AppID: "nonblocking-test", AppSecret: "test-secret", TemplateID: "template", Receiver: "receiver"}))
	previous := http.DefaultTransport
	release := make(chan struct{})
	http.DefaultTransport = communityRoundTripper(func(r *http.Request) (*http.Response, error) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
		return &http.Response{StatusCode: 502, Body: io.NopCloser(strings.NewReader(`{}`)), Header: make(http.Header)}, nil
	})
	t.Cleanup(func() {
		close(release)
		// Wait for the bounded background notifier to finish before restoring transport.
		for range cap(communityBotSlots) {
			communityBotSlots <- struct{}{}
		}
		for range cap(communityBotSlots) {
			<-communityBotSlots
		}
		http.DefaultTransport = previous
	})
	rr := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rr)
	c.Set("id", user.Id)
	c.Request = httptest.NewRequest("POST", "/messages", strings.NewReader(`{"text":"@helper help","client_id":"6f5c8db5-1fc6-4ca6-be59-d1a52cc35654"}`))
	finished := make(chan struct{})
	go func() { SendCommunityMessage(c); close(finished) }()
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("chat send waited for the blocked WeChat response")
	}
	require.Equal(t, 200, rr.Code, rr.Body.String())
	assert.NotContains(t, rr.Body.String(), "bot_status")
	var response struct {
		Data model.CommunityMessage `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rr.Body.Bytes(), &response))
	require.NotNil(t, response.Data.ClientID)
	assert.Equal(t, "6f5c8db5-1fc6-4ca6-be59-d1a52cc35654", *response.Data.ClientID)
	records, total, err := model.ListCommunityBotFeedback(0, 20)
	require.NoError(t, err)
	require.Len(t, records, 1)
	assert.EqualValues(t, 1, total)
	assert.Equal(t, response.Data.ID, records[0].MessageID)
}

func TestCommunityHistoryVisibilityAndSoftDeletion(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			if dialect != "sqlite" && os.Getenv("TEST_"+strings.ToUpper(dialect)+"_DSN") == "" {
				t.Skip("database DSN not configured")
			}
			t.Setenv("TEST_SECURITY_DIALECT", dialect)
			user, _ := setupSecurityEnrollmentTest(t)
			require.NoError(t, model.DB.AutoMigrate(&model.CommunityConfig{}, &model.CommunityMessage{}, &model.CommunityProfile{}, &model.CommunityBotFeedback{}))
			require.NoError(t, model.SaveCommunityConfig(model.CommunityConfig{Enabled: true}))
			location := time.Local
			time.Local = time.FixedZone("site", 8*60*60)
			t.Cleanup(func() { time.Local = location })
			now := time.Now()
			start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
			requestID := "ab0c3fb6-f567-4d4e-9aaf-ed80bc61e6fa"
			old := model.CommunityMessage{UserID: user.Id, Name: "Alice", Text: "Yesterday private archive", CreatedAt: start.Unix() - 1, Kind: "text"}
			require.NoError(t, model.DB.Create(&old).Error)
			first := model.CommunityMessage{UserID: user.Id, Name: "Alice", Text: "At midnight", CreatedAt: start.Unix(), Kind: "text"}
			require.NoError(t, model.DB.Create(&first).Error)
			removed := model.CommunityMessage{UserID: user.Id, Name: "Alice", Text: "Retained original", Filename: "retained.txt", URL: "https://cdn.example/retained.txt", Size: 32, Kind: "file", CreatedAt: start.Unix() + 1, ClientID: &requestID, ReplyToID: &first.ID}
			require.NoError(t, model.DB.Create(&removed).Error)
			quoted := model.CommunityMessage{UserID: user.Id, Text: "Today quote", Kind: "text", CreatedAt: start.Unix() + 2, ReplyToID: &removed.ID}
			require.NoError(t, model.DB.Create(&quoted).Error)
			oldQuote := model.CommunityMessage{UserID: user.Id, Text: "Legacy cross-day quote", Kind: "text", CreatedAt: start.Unix() + 3, ReplyToID: &old.ID}
			require.NoError(t, model.DB.Create(&oldQuote).Error)
			future := model.CommunityMessage{UserID: user.Id, Text: "Tomorrow boundary", Kind: "text", CreatedAt: start.AddDate(0, 0, 1).Unix()}
			require.NoError(t, model.DB.Create(&future).Error)
			bundle, err := service.CreateLoginSession(user.Id, "password", "127.0.0.1", "history-test")
			require.NoError(t, err)
			router := gin.New()
			router.GET("/api/community/messages", middleware.UserAuth(), GetCommunityMessages)
			router.GET("/api/community/history", middleware.AdminAuth(), GetCommunityHistory)
			router.DELETE("/api/community/messages/:id", middleware.RootAuth(), DeleteCommunityMessage)
			router.POST("/api/community/messages", middleware.UserAuth(), SendCommunityMessage)
			request := func(method, path, body, token string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(method, path, strings.NewReader(body))
				req.Header.Set("Authorization", "Bearer "+token)
				rr := httptest.NewRecorder()
				router.ServeHTTP(rr, req)
				return rr
			}
			assert.Equal(t, 401, request("GET", "/api/community/history", "", "").Code)
			assert.Equal(t, 401, request("GET", "/api/community/messages", "", "").Code)
			assert.Equal(t, 403, request("GET", "/api/community/history", "", bundle.AccessToken).Code)
			assert.Equal(t, 403, request("DELETE", fmt.Sprintf("/api/community/messages/%d", removed.ID), "", bundle.AccessToken).Code)
			require.NoError(t, model.DB.Model(user).Update("role", common.RoleRootUser).Error)
			require.NoError(t, model.PublishUserAuthCache(user.Id))
			require.Equal(t, 200, request("DELETE", fmt.Sprintf("/api/community/messages/%d", removed.ID), "", bundle.AccessToken).Code)
			var persisted model.CommunityMessage
			require.NoError(t, model.DB.First(&persisted, removed.ID).Error)
			assert.True(t, persisted.Deleted)
			assert.Equal(t, removed.Text, persisted.Text)
			assert.Equal(t, removed.URL, persisted.URL)
			assert.Equal(t, removed.ReplyToID, persisted.ReplyToID)
			require.NoError(t, model.DB.Model(user).Update("role", common.RoleAdminUser).Error)
			require.NoError(t, model.PublishUserAuthCache(user.Id))
			archive := request("GET", "/api/community/history?limit=100", "", bundle.AccessToken)
			require.Equal(t, 200, archive.Code, archive.Body.String())
			assert.Contains(t, archive.Body.String(), removed.Text)
			assert.Contains(t, archive.Body.String(), old.Text)
			assert.Contains(t, archive.Body.String(), removed.URL)
			scoped, _ := createScopedAccessToken(t, user.Id, time.Now().Unix()+3600, "log:read")
			assert.Equal(t, 403, request("GET", "/api/community/history", "", scoped).Code)
			assert.Equal(t, 403, request("GET", "/api/community/messages", "", scoped).Code)
			require.NoError(t, model.DB.Model(user).Update("role", common.RoleCommonUser).Error)
			require.NoError(t, model.PublishUserAuthCache(user.Id))
			for _, path := range []string{"/api/community/messages?limit=100", fmt.Sprintf("/api/community/messages?before_id=%d&archive=true&day_start=0", removed.ID), fmt.Sprintf("/api/community/messages?before_id=%d", old.ID)} {
				rr := request("GET", path, "", bundle.AccessToken)
				require.Equal(t, 200, rr.Code, rr.Body.String())
				for _, hidden := range []string{old.Text, future.Text, removed.Text, removed.Filename, removed.URL} {
					assert.NotContains(t, rr.Body.String(), hidden)
				}
			}
			var page struct {
				Data model.CommunityHistory `json:"data"`
			}
			rr := request("GET", "/api/community/messages?limit=2", "", bundle.AccessToken)
			require.NoError(t, common.Unmarshal(rr.Body.Bytes(), &page))
			require.Len(t, page.Data.Items, 2)
			assert.Equal(t, start.Unix(), page.Data.DayStart)
			assert.Equal(t, start.AddDate(0, 0, 1).Unix(), page.Data.DayEnd)
			assert.True(t, page.Data.HasMore)
			assert.Equal(t, []int64{removed.ID}, page.Data.DeletedIDs)
			assert.Nil(t, page.Data.Items[1].Reply)
			require.NotNil(t, page.Data.Items[0].Reply)
			assert.True(t, page.Data.Items[0].Reply.Deleted)
			assert.Empty(t, page.Data.Items[0].Reply.Text)
			rr = request("GET", fmt.Sprintf("/api/community/messages?before_id=%d&limit=2", page.Data.Items[0].ID), "", bundle.AccessToken)
			page.Data = model.CommunityHistory{}
			require.NoError(t, common.Unmarshal(rr.Body.Bytes(), &page))
			require.Len(t, page.Data.Items, 2)
			assert.False(t, page.Data.HasMore)
			assert.Equal(t, first.ID, page.Data.Items[0].ID)
			assert.True(t, page.Data.Items[1].Deleted)
			assert.Empty(t, page.Data.Items[1].URL)
			assert.Nil(t, page.Data.Items[1].ReplyToID)
			live, err := model.RecentCommunityMessages()
			require.NoError(t, err)
			require.Len(t, live, 4)
			assert.Empty(t, live[1].Text)
			require.ErrorIs(t, model.ValidateCommunityReply(&old.ID), model.ErrCommunityReplyUnavailable)
			rr = request("POST", "/api/community/messages", fmt.Sprintf(`{"text":"retry","client_id":%q}`, requestID), bundle.AccessToken)
			require.Equal(t, 200, rr.Code, rr.Body.String())
			assert.NotContains(t, rr.Body.String(), removed.Text)
			assert.NotContains(t, rr.Body.String(), removed.URL)
			for _, suffix := range []string{"?limit=101", "?limit=0", "?before_id=-1", "?before_id=abc"} {
				assert.Equal(t, 400, request("GET", "/api/community/messages"+suffix, "", bundle.AccessToken).Code)
			}
			require.NoError(t, model.SaveCommunityConfig(model.CommunityConfig{Enabled: false}))
			assert.Equal(t, 403, request("GET", "/api/community/messages", "", bundle.AccessToken).Code)
			require.NoError(t, model.DB.Model(user).Update("role", common.RoleAdminUser).Error)
			require.NoError(t, model.PublishUserAuthCache(user.Id))
			assert.Equal(t, 200, request("GET", "/api/community/history", "", bundle.AccessToken).Code)
			_, err = model.RevokeUserSession(user.Id, bundle.Session.SID, "test")
			require.NoError(t, err)
			assert.Equal(t, 401, request("GET", "/api/community/history", "", bundle.AccessToken).Code)
		})
	}
}

type communityConfigBeforeHistory struct {
	ID            int    `gorm:"primaryKey"`
	Name          string `gorm:"type:varchar(80)"`
	Enabled       bool
	BotEnabled    bool
	BotName       string `gorm:"type:varchar(32)"`
	BotReply      string `gorm:"type:text"`
	AppID         string `gorm:"type:varchar(128)"`
	AppSecret     string `gorm:"type:text"`
	TemplateID    string `gorm:"type:varchar(128)"`
	Receiver      string `gorm:"type:varchar(128)"`
	CallbackToken string `gorm:"type:text"`
}

func TestCommunityHistoryWindowSettings(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			if dialect != "sqlite" && os.Getenv("TEST_"+strings.ToUpper(dialect)+"_DSN") == "" {
				t.Skip("database DSN not configured")
			}
			t.Setenv("TEST_SECURITY_DIALECT", dialect)
			for _, upgrade := range []bool{false, true} {
				t.Run(fmt.Sprintf("upgrade=%t", upgrade), func(t *testing.T) {
					user, _ := setupSecurityEnrollmentTest(t)
					if upgrade {
						require.NoError(t, model.DB.Table("community_configs").AutoMigrate(&communityConfigBeforeHistory{}))
						require.NoError(t, model.DB.Table("community_configs").Create(&communityConfigBeforeHistory{ID: 1, Name: "Existing chat", Enabled: true, BotName: "helper", BotReply: "Existing reply"}).Error)
					}
					for range 2 {
						require.NoError(t, model.DB.AutoMigrate(&model.CommunityConfig{}, &model.CommunityMessage{}, &model.CommunityProfile{}, &model.CommunityBotFeedback{}))
					}
					config, err := model.GetCommunityConfig()
					require.NoError(t, err)
					assert.Equal(t, 1, config.HistoryDays)
					if upgrade {
						assert.Equal(t, "Existing chat", config.Name)
						assert.Equal(t, "Existing reply", config.BotReply)
					}
					router := gin.New()
					router.Use(func(c *gin.Context) {
						c.Set("id", user.Id)
						c.Set("role", common.RoleRootUser)
						c.Next()
					})
					router.PUT("/settings", UpdateCommunitySettings)
					router.GET("/status", GetCommunityStatus)
					for _, days := range []int{0, -1, 366, 7, 365} {
						rr := httptest.NewRecorder()
						router.ServeHTTP(rr, httptest.NewRequest("PUT", "/settings", strings.NewReader(fmt.Sprintf(`{"enabled":true,"bot_name":"helper","history_days":%d}`, days))))
						if days < 1 || days > 365 {
							assert.Equal(t, 400, rr.Code, rr.Body.String())
							continue
						}
						require.Equal(t, 200, rr.Code, rr.Body.String())
						config, err = model.GetCommunityConfig()
						require.NoError(t, err)
						assert.Equal(t, days, config.HistoryDays)
						rr = httptest.NewRecorder()
						router.ServeHTTP(rr, httptest.NewRequest("GET", "/status", nil))
						var status struct {
							Data struct {
								HistoryDays int `json:"history_days"`
							} `json:"data"`
						}
						require.NoError(t, common.Unmarshal(rr.Body.Bytes(), &status))
						assert.Equal(t, days, status.Data.HistoryDays)
					}
					// Older clients that omit this setting must preserve the saved range.
					rr := httptest.NewRecorder()
					router.ServeHTTP(rr, httptest.NewRequest("PUT", "/settings", strings.NewReader(`{"enabled":true,"bot_name":"helper"}`)))
					require.Equal(t, 200, rr.Code)
					config, err = model.GetCommunityConfig()
					require.NoError(t, err)
					assert.Equal(t, 365, config.HistoryDays)
					config.HistoryDays = 7
					require.NoError(t, model.SaveCommunityConfig(config))
					start, end := config.HistoryBounds(time.Now())
					outside := model.CommunityMessage{UserID: user.Id, Kind: "text", Text: "Outside range", CreatedAt: start.Unix() - 1}
					original := model.CommunityMessage{UserID: user.Id, Kind: "text", Text: "Earlier question", CreatedAt: start.Unix()}
					require.NoError(t, model.DB.Create(&outside).Error)
					require.NoError(t, model.DB.Create(&original).Error)
					answer := model.CommunityMessage{Kind: "text", Text: "Reply across days", ReplyToID: &original.ID}
					require.NoError(t, model.CreateCommunityMessage(user.Id, &answer))
					page, err := model.CommunityMessageHistory(0, 1, false)
					require.NoError(t, err)
					require.Len(t, page.Items, 1)
					assert.True(t, page.HasMore)
					require.NotNil(t, page.Items[0].Reply)
					assert.Equal(t, original.Text, page.Items[0].Reply.Text)
					assert.Equal(t, end.Unix(), page.Items[0].Reply.ExpiresAt)
					page, err = model.CommunityMessageHistory(answer.ID, 1, false)
					require.NoError(t, err)
					require.Len(t, page.Items, 1)
					assert.Equal(t, original.ID, page.Items[0].ID)
					assert.False(t, page.HasMore)
					require.ErrorIs(t, model.ValidateCommunityReply(&outside.ID), model.ErrCommunityReplyUnavailable)
					config.HistoryDays = 1
					require.NoError(t, model.SaveCommunityConfig(config))
					page, err = model.CommunityMessageHistory(0, 50, false)
					require.NoError(t, err)
					require.Len(t, page.Items, 1)
					assert.Nil(t, page.Items[0].Reply)
					require.ErrorIs(t, model.ValidateCommunityReply(&original.ID), model.ErrCommunityReplyUnavailable)
					for range 2 {
						require.NoError(t, model.DB.AutoMigrate(&model.CommunityConfig{}))
					}
					config, err = model.GetCommunityConfig()
					require.NoError(t, err)
					assert.Equal(t, 1, config.HistoryDays)
					var preserved model.CommunityMessage
					require.NoError(t, model.DB.First(&preserved, original.ID).Error)
					assert.Equal(t, original.Text, preserved.Text)
				})
			}
		})
	}
}

func TestCommunityHistoryBoundsAcrossDaylightSaving(t *testing.T) {
	location, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	for _, tc := range []struct {
		date  time.Time
		hours int
	}{
		{time.Date(2026, 3, 8, 12, 0, 0, 0, location), 23},
		{time.Date(2026, 11, 1, 12, 0, 0, 0, location), 25},
	} {
		start, end := (model.CommunityConfig{HistoryDays: 1}).HistoryBounds(tc.date)
		assert.Equal(t, time.Duration(tc.hours)*time.Hour, end.Sub(start))
		assert.Equal(t, 0, start.Hour())
		assert.Equal(t, 0, end.Hour())
		start, end = (model.CommunityConfig{HistoryDays: 7}).HistoryBounds(tc.date)
		assert.Equal(t, time.Duration(tc.hours+6*24)*time.Hour, end.Sub(start))
	}
}

func TestCommunityModerationAndClear(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			if dialect != "sqlite" && os.Getenv("TEST_"+strings.ToUpper(dialect)+"_DSN") == "" {
				t.Skip("database DSN not configured")
			}
			t.Setenv("TEST_SECURITY_DIALECT", dialect)
			user, _ := setupSecurityEnrollmentTest(t)
			migrations := []any{&model.CommunityConfig{}, &model.CommunityMessage{}, &model.CommunityProfile{}, &model.CommunityBotFeedback{}}
			require.NoError(t, model.DB.AutoMigrate(migrations...))
			emptyBoundary, emptyCount, err := model.ClearCommunityMessages()
			require.NoError(t, err)
			assert.Zero(t, emptyBoundary)
			assert.Zero(t, emptyCount)
			config := model.CommunityConfig{Enabled: true, BotEnabled: true, BotName: "helper", BotReply: "Acknowledged", HistoryDays: 7}
			require.NoError(t, model.SaveCommunityConfig(config))
			clientID := "0954c1c6-5d13-46d4-9181-8da98b0914fd"
			message := model.CommunityMessage{Kind: "text", Text: "@helper retained original", ClientID: &clientID}
			require.NoError(t, model.CreateCommunityMessage(user.Id, &message))
			archive, err := model.CommunityMessageHistory(0, 50, true)
			require.NoError(t, err)
			require.Len(t, archive.Items, 2)
			botID := archive.Items[1].ID
			old := model.CommunityMessage{UserID: user.Id + 100, Kind: "file", Text: "Other user old file", URL: "https://cdn.example/retained.txt", CreatedAt: time.Now().AddDate(0, 0, -10).Unix()}
			require.NoError(t, model.DB.Create(&old).Error)
			bundle, err := service.CreateLoginSession(user.Id, "password", "127.0.0.1", "moderation-test")
			require.NoError(t, err)
			router := gin.New()
			router.DELETE("/api/community/messages/:id", middleware.AdminAuth(), DeleteCommunityMessage)
			router.POST("/api/community/messages/clear", middleware.AdminAuth(), ClearCommunityMessages)
			router.GET("/api/community/ws", CommunityWebSocket)
			request := func(method, path, body, token string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(method, path, strings.NewReader(body))
				if token != "" {
					req.Header.Set("Authorization", "Bearer "+token)
				}
				rr := httptest.NewRecorder()
				router.ServeHTTP(rr, req)
				return rr
			}
			clearPath := "/api/community/messages/clear"
			deletePath := fmt.Sprintf("/api/community/messages/%d", old.ID)
			for _, path := range []string{clearPath, deletePath} {
				method := "DELETE"
				if path == clearPath {
					method = "POST"
				}
				assert.Equal(t, 401, request(method, path, `{"confirm":true}`, "").Code)
				assert.Equal(t, 403, request(method, path, `{"confirm":true}`, bundle.AccessToken).Code)
			}
			require.NoError(t, model.DB.Model(user).Update("role", common.RoleAdminUser).Error)
			require.NoError(t, model.PublishUserAuthCache(user.Id))
			scoped, _ := createScopedAccessToken(t, user.Id, time.Now().Unix()+3600, "log:read")
			assert.Equal(t, 403, request("POST", clearPath, `{"confirm":true}`, scoped).Code)
			assert.Equal(t, 403, request("DELETE", deletePath, "", scoped).Code)
			// Ambient cookies alone never authorize a moderation request.
			cookieRequest := httptest.NewRequest("POST", clearPath, strings.NewReader(`{"confirm":true}`))
			cookieRequest.Header.Set("Origin", "https://evil.example")
			cookieRequest.AddCookie(&http.Cookie{Name: "session", Value: bundle.AccessToken})
			cookieResponse := httptest.NewRecorder()
			router.ServeHTTP(cookieResponse, cookieRequest)
			assert.Equal(t, 401, cookieResponse.Code)
			for _, id := range []int64{old.ID, botID} {
				rr := request("DELETE", fmt.Sprintf("/api/community/messages/%d", id), "", bundle.AccessToken)
				require.Equal(t, 200, rr.Code, rr.Body.String())
			}
			assert.Equal(t, 200, request("DELETE", deletePath, "", bundle.AccessToken).Code)
			assert.Equal(t, 404, request("DELETE", "/api/community/messages/9999999", "", bundle.AccessToken).Code)
			assert.Equal(t, 400, request("DELETE", "/api/community/messages/-1", "", bundle.AccessToken).Code)
			for _, body := range []string{"", `{}`, `{"confirm":false}`, `{"confirm":"true"}`} {
				assert.Equal(t, 400, request("POST", clearPath, body, bundle.AccessToken).Code)
			}
			before, err := model.CommunityMessageHistory(0, 50, false)
			require.NoError(t, err)
			assert.Len(t, before.Items, 2)
			// The socket receives a persistent clear boundary, including on another node/reconnect.
			server := httptest.NewServer(router)
			defer server.Close()
			conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/api/community/ws", http.Header{"Origin": {server.URL}})
			require.NoError(t, err)
			defer conn.Close()
			auth, err := common.Marshal(map[string]string{"token": bundle.AccessToken})
			require.NoError(t, err)
			require.NoError(t, conn.WriteMessage(websocket.TextMessage, auth))
			require.NoError(t, conn.SetReadDeadline(time.Now().Add(10*time.Second)))
			_, _, err = conn.ReadMessage()
			require.NoError(t, err)
			_, _, err = conn.ReadMessage() // presence
			require.NoError(t, err)
			rr := request("POST", clearPath, `{"confirm":true}`, bundle.AccessToken)
			require.Equal(t, 200, rr.Code, rr.Body.String())
			var result struct {
				Data struct {
					ThroughID int64 `json:"cleared_through_id"`
					Count     int64 `json:"message_count"`
				} `json:"data"`
			}
			require.NoError(t, common.Unmarshal(rr.Body.Bytes(), &result))
			assert.Equal(t, old.ID, result.Data.ThroughID)
			assert.EqualValues(t, 3, result.Data.Count)
			var audits []model.AuditLog
			require.NoError(t, model.LOG_DB.Where("action IN ?", []string{"community.clear", "community.delete"}).Find(&audits).Error)
			require.Len(t, audits, 4)
			for _, audit := range audits {
				assert.Equal(t, user.Id, audit.UserId)
				assert.Equal(t, common.RoleAdminUser, audit.ActorRole)
				assert.True(t, audit.Success)
			}
			encodedAudit, err := common.Marshal(audits)
			require.NoError(t, err)
			assert.NotContains(t, string(encodedAudit), message.Text)
			assert.NotContains(t, string(encodedAudit), bundle.AccessToken)

			_, frame, err := conn.ReadMessage()
			require.NoError(t, err)
			var snapshot struct {
				Messages  []model.CommunityMessage `json:"messages"`
				ThroughID int64                    `json:"cleared_through_id"`
				HasMore   bool                     `json:"has_more"`
			}
			require.NoError(t, common.Unmarshal(frame, &snapshot))
			assert.Empty(t, snapshot.Messages)
			assert.False(t, snapshot.HasMore)
			assert.Equal(t, old.ID, snapshot.ThroughID)
			assert.ErrorIs(t, model.ValidateCommunityReply(&message.ID), model.ErrCommunityReplyUnavailable)
			require.NoError(t, model.SaveCommunityConfig(config)) // a stale settings form cannot undo clear
			for range 2 {
				require.NoError(t, model.DB.AutoMigrate(migrations...))
			}
			public, err := model.CommunityMessageHistory(old.ID+1, 50, false)
			require.NoError(t, err)
			assert.Empty(t, public.Items)
			assert.False(t, public.HasMore)
			assert.Equal(t, old.ID, public.ClearedThroughID)
			archive, err = model.CommunityMessageHistory(0, 50, true)
			require.NoError(t, err)
			require.Len(t, archive.Items, 3)
			for _, row := range archive.Items {
				assert.True(t, row.Cleared)
				assert.Equal(t, row.ID != message.ID, row.Deleted)
			}
			assert.Equal(t, message.Text, archive.Items[0].Text)
			assert.Equal(t, old.URL, archive.Items[2].URL)
			_, count, err := model.ListCommunityBotFeedback(0, 50)
			require.NoError(t, err)
			assert.EqualValues(t, 1, count)
			replay := model.CommunityMessage{Kind: "text", Text: "retry", ClientID: &clientID}
			require.NoError(t, model.CreateCommunityMessage(user.Id, &replay))
			replay.RedactDeletedContent()
			assert.True(t, replay.Cleared)
			assert.Empty(t, replay.Text)
			rr = request("POST", clearPath, `{"confirm":true}`, bundle.AccessToken)
			require.NoError(t, common.Unmarshal(rr.Body.Bytes(), &result))
			assert.Zero(t, result.Data.Count)
			next := model.CommunityMessage{Kind: "text", Text: "New conversation"}
			require.NoError(t, model.CreateCommunityMessage(user.Id, &next))
			public, err = model.CommunityMessageHistory(0, 50, false)
			require.NoError(t, err)
			require.Len(t, public.Items, 1)
			assert.Equal(t, next.ID, public.Items[0].ID)
			_, err = model.RevokeUserSession(user.Id, bundle.Session.SID, "test")
			require.NoError(t, err)
			assert.Equal(t, 401, request("POST", clearPath, `{"confirm":true}`, bundle.AccessToken).Code)
			assert.Equal(t, 401, request("DELETE", deletePath, "", bundle.AccessToken).Code)
		})
	}
}

func TestCommunityRedPacketRetention(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			if dialect != "sqlite" && os.Getenv("TEST_"+strings.ToUpper(dialect)+"_DSN") == "" {
				t.Skip("database DSN not configured")
			}
			t.Setenv("TEST_SECURITY_DIALECT", dialect)
			for _, upgrade := range []bool{false, true} {
				t.Run(fmt.Sprintf("upgrade=%t", upgrade), func(t *testing.T) {
					user, _ := setupSecurityEnrollmentTest(t)
					if upgrade {
						// The latest release has no community tables. Also exercise
						// existing installations with a config predating retention.
						require.NoError(t, model.DB.Table("community_configs").AutoMigrate(&communityConfigBeforeHistory{}))
						require.NoError(t, model.DB.Table("community_configs").Create(&communityConfigBeforeHistory{ID: 1, Name: "Existing lounge", Enabled: true, BotName: "helper"}).Error)
					}
					models := []any{&model.CommunityConfig{}, &model.CommunityMessage{}, &model.CommunityRedPacket{}, &model.CommunityRedPacketItem{}}
					for range 2 {
						require.NoError(t, model.DB.AutoMigrate(models...))
					}
					config, err := model.GetCommunityConfig()
					require.NoError(t, err)
					require.NotNil(t, config.RedPacketRetentionMinutes)
					assert.Equal(t, 10, *config.RedPacketRetentionMinutes)
					if upgrade {
						assert.Equal(t, "Existing lounge", config.Name)
					}
					router := gin.New()
					router.Use(func(c *gin.Context) { c.Set("id", user.Id); c.Set("role", common.RoleRootUser); c.Next() })
					router.PUT("/settings", UpdateCommunitySettings)
					router.GET("/settings", GetCommunitySettings)
					router.GET("/status", GetCommunityStatus)
					for _, value := range []string{"-1", "1441", "1.5", "\"bad\"", "1440", "25", "0"} {
						rr := httptest.NewRecorder()
						router.ServeHTTP(rr, httptest.NewRequest("PUT", "/settings", strings.NewReader(`{"enabled":true,"bot_name":"helper","red_packet_retention_minutes":`+value+`}`)))
						minutes, err := strconv.Atoi(value)
						if err != nil || minutes < 0 || minutes > 1440 {
							assert.Equal(t, 400, rr.Code)
							continue
						}
						require.Equal(t, 200, rr.Code, rr.Body.String())
						for range 2 {
							require.NoError(t, model.DB.AutoMigrate(models...))
						}
						for _, path := range []string{"/status", "/settings"} {
							rr = httptest.NewRecorder()
							router.ServeHTTP(rr, httptest.NewRequest("GET", path, nil))
							var response struct {
								Data struct {
									Minutes *int `json:"red_packet_retention_minutes"`
								} `json:"data"`
							}
							require.NoError(t, common.Unmarshal(rr.Body.Bytes(), &response))
							require.NotNil(t, response.Data.Minutes)
							assert.Equal(t, minutes, *response.Data.Minutes)
						}
					}
					rr := httptest.NewRecorder()
					router.ServeHTTP(rr, httptest.NewRequest("PUT", "/settings", strings.NewReader(`{"enabled":true,"bot_name":"helper"}`)))
					require.Equal(t, 200, rr.Code)
					config, err = model.GetCommunityConfig()
					require.NoError(t, err)
					assert.Equal(t, 0, *config.RedPacketRetentionMinutes, "omitted values preserve explicit immediate archival")

					for _, packet := range []model.CommunityRedPacket{
						{ID: 1, Total: 2, Claimed: 2, CreatedAt: 100, ExpiresAt: 9000},
						{ID: 2, Total: 2, Claimed: 1, CreatedAt: 100, ExpiresAt: 9000},
						{ID: 3, Total: 1, Claimed: 0, CreatedAt: 100, ExpiresAt: 200},
					} {
						require.NoError(t, model.DB.Create(&model.CommunityMessage{ID: packet.ID, Kind: "red_packet", Text: "Gift", CreatedAt: 100}).Error)
						require.NoError(t, model.DB.Create(&packet).Error)
					}
					for _, item := range []model.CommunityRedPacketItem{
						{PacketID: 1, RedemptionID: 1, UserID: new(11), ClaimedAt: 300},
						{PacketID: 1, RedemptionID: 2, UserID: new(12), ClaimedAt: 600},
						{PacketID: 2, RedemptionID: 3, UserID: new(11), ClaimedAt: 500},
					} {
						require.NoError(t, model.DB.Create(&item).Error)
					}
					for range 2 {
						require.NoError(t, model.DB.AutoMigrate(models...))
					}
					packets, err := model.ListCommunityRedPackets(0)
					require.NoError(t, err)
					require.Len(t, packets, 3)
					assert.Zero(t, packets[0].CompletedAt, "expired unclaimed packets have no completion time")
					assert.Zero(t, packets[1].CompletedAt, "partial claims do not start retention")
					assert.Equal(t, int64(600), packets[2].CompletedAt, "retention starts with the last claim, including old packets")
					detail, err := model.GetCommunityRedPacket(1, 0)
					require.NoError(t, err)
					assert.Equal(t, packets[2].CompletedAt, detail.CompletedAt)
					assert.Len(t, detail.Records, 2, "archival preserves claim records")
					require.NoError(t, model.DB.Model(&model.CommunityMessage{}).Where("id = ?", 1).Update("deleted", true).Error)
					packets, err = model.ListCommunityRedPackets(3)
					require.NoError(t, err)
					require.Len(t, packets, 1)
					assert.Equal(t, int64(2), packets[0].ID, "deleted packets stay hidden in older pages")
				})
			}
		})
	}
}

// The existing options table is unchanged; exercise publication persistence and
// the notification-only socket against every supported primary database.
func TestFrontendReleaseNotifications(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			if dialect != "sqlite" && os.Getenv("TEST_"+strings.ToUpper(dialect)+"_DSN") == "" {
				t.Skip("database DSN not configured")
			}
			t.Setenv("TEST_SECURITY_DIALECT", dialect)
			user, _ := setupSecurityEnrollmentTest(t)
			require.NoError(t, model.DB.AutoMigrate(&model.CommunityConfig{}))
			require.NoError(t, model.SaveCommunityConfig(model.CommunityConfig{Enabled: false}))
			require.NoError(t, model.DB.Create(&model.Option{Key: "Notice", Value: "existing notice"}).Error)
			initial, err := model.GetFrontendRelease()
			require.NoError(t, err)
			assert.Zero(t, initial.Revision)
			member, err := service.CreateLoginSession(user.Id, "password", "127.0.0.1", "release-test")
			require.NoError(t, err)
			root := model.User{Username: "release-root", AffCode: "relroot", Role: common.RoleRootUser, Status: common.UserStatusEnabled, AuthVersion: 1}
			require.NoError(t, model.DB.Create(&root).Error)
			admin, err := service.CreateLoginSession(root.Id, "password", "127.0.0.1", "release-test")
			require.NoError(t, err)
			router := gin.New()
			router.GET("/ws", CommunityWebSocket)
			router.GET("/releases", middleware.RootAuth(), ListFrontendReleases)
			router.POST("/publish", middleware.RootAuth(), PublishFrontendRelease)
			router.DELETE("/release/:revision", middleware.RootAuth(), DeleteFrontendRelease)
			router.POST("/release/delete", middleware.RootAuth(), DeleteFrontendReleases)
			send := func(method, target, token, body string, want int) *httptest.ResponseRecorder {
				req := httptest.NewRequest(method, target, strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				if token != "" {
					req.Header.Set("Authorization", "Bearer "+token)
				}
				rr := httptest.NewRecorder()
				router.ServeHTTP(rr, req)
				require.Equal(t, want, rr.Code, rr.Body.String())
				return rr
			}
			decodeList := func(rr *httptest.ResponseRecorder) model.FrontendReleaseList {
				var resp struct {
					Success bool                      `json:"success"`
					Data    model.FrontendReleaseList `json:"data"`
				}
				require.NoError(t, common.Unmarshal(rr.Body.Bytes(), &resp))
				require.True(t, resp.Success)
				return resp.Data
			}
			send("POST", "/publish", "", `{"version":"v1"}`, 401)
			send("POST", "/publish", member.AccessToken, `{"version":"v1"}`, 403)
			send("GET", "/releases", member.AccessToken, "", 403)
			send("DELETE", "/release/1", member.AccessToken, "", 403)
			send("POST", "/release/delete", member.AccessToken, `{"revisions":[1]}`, 403)
			send("POST", "/publish", admin.AccessToken, `{"version":" "}`, 400)
			send("POST", "/publish", admin.AccessToken, `{"version":"`+strings.Repeat("x", 81)+`"}`, 400)
			send("POST", "/publish", admin.AccessToken, `{"version":"v1","notes":"`+strings.Repeat("x", 2001)+`"}`, 400)
			send("DELETE", "/release/0", admin.AccessToken, "", 400)
			send("DELETE", "/release/abc", admin.AccessToken, "", 400)
			send("DELETE", "/release/99", admin.AccessToken, "", 404)
			send("POST", "/release/delete", admin.AccessToken, `{"revisions":[]}`, 400)
			send("POST", "/release/delete", admin.AccessToken, `{"revisions":[0]}`, 400)
			// Verify legacy single-record option (without history row) backfills seamlessly.
			require.NoError(t, model.DB.Create(&model.Option{
				Key:   model.FrontendReleaseOptionKey,
				Value: `{"revision":1,"version":"legacy-v1","notes":"Initial gateway upgrade","published_at":1700000000}`,
			}).Error)
			legacyList := decodeList(send("GET", "/releases", admin.AccessToken, "", 200))
			assert.EqualValues(t, 1, legacyList.Current.Revision)
			assert.Equal(t, "legacy-v1", legacyList.Current.Version)
			assert.EqualValues(t, 1, legacyList.LastRevision)
			require.Len(t, legacyList.Items, 1)
			assert.Equal(t, "legacy-v1", legacyList.Items[0].Version)

			server := httptest.NewServer(router)
			defer server.Close()
			connect := func() *websocket.Conn {
				conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/ws", http.Header{"Origin": {server.URL}})
				require.NoError(t, err)
				payload, err := common.Marshal(map[string]any{"token": member.AccessToken, "system_events": true})
				require.NoError(t, err)
				require.NoError(t, conn.WriteMessage(websocket.TextMessage, payload))
				return conn
			}
			read := func(conn *websocket.Conn) model.FrontendRelease {
				require.NoError(t, conn.SetReadDeadline(time.Now().Add(8*time.Second)))
				_, data, err := conn.ReadMessage()
				require.NoError(t, err)
				var frame struct {
					Type    string                `json:"type"`
					Release model.FrontendRelease `json:"release"`
				}
				require.NoError(t, common.Unmarshal(data, &frame))
				require.Equal(t, "frontend_release", frame.Type, "disabled chat must not expose history or presence")
				return frame.Release
			}
			conn := connect()
			defer conn.Close()
			assert.EqualValues(t, 1, read(conn).Revision)
			send("POST", "/publish", admin.AccessToken, `{"version":" v2 ","notes":"First update"}`, 200)
			second := read(conn)
			assert.EqualValues(t, 2, second.Revision)
			assert.Equal(t, "v2", second.Version)
			assert.Equal(t, "First update", second.Notes)
			send("POST", "/publish", admin.AccessToken, `{"version":"v3","notes":"Second publication"}`, 200)
			third := read(conn)
			assert.EqualValues(t, 3, third.Revision)

			// Deleting a historical release keeps the active release intact.
			afterHistoricalDelete := decodeList(send("DELETE", "/release/1", admin.AccessToken, "", 200))
			assert.EqualValues(t, 3, afterHistoricalDelete.Current.Revision)
			assert.EqualValues(t, 3, afterHistoricalDelete.LastRevision)
			require.Len(t, afterHistoricalDelete.Items, 2)
			assert.EqualValues(t, 3, afterHistoricalDelete.Items[0].Revision)
			assert.EqualValues(t, 2, afterHistoricalDelete.Items[1].Revision)

			// Deleting the active release falls back to the newest surviving release while keeping last_revision monotonic.
			afterActiveDelete := decodeList(send("DELETE", "/release/3", admin.AccessToken, "", 200))
			assert.EqualValues(t, 2, afterActiveDelete.Current.Revision)
			assert.EqualValues(t, 3, afterActiveDelete.LastRevision)
			require.Len(t, afterActiveDelete.Items, 1)
			assert.EqualValues(t, 2, afterActiveDelete.Items[0].Revision)

			// Batch deleting the last remaining release clears active state but preserves last_revision.
			afterClear := decodeList(send("POST", "/release/delete", admin.AccessToken, `{"revisions":[2]}`, 200))
			assert.Zero(t, afterClear.Current.Revision)
			assert.EqualValues(t, 3, afterClear.LastRevision)
			assert.Empty(t, afterClear.Items)

			// Next publish advances beyond the highest historical revision (4, never reusing 3).
			send("POST", "/publish", admin.AccessToken, `{"version":"v4","notes":"After cleanup"}`, 200)
			var fourth model.FrontendRelease
			for fourth.Revision != 4 {
				fourth = read(conn)
			}
			assert.EqualValues(t, 4, fourth.Revision)
			assert.Equal(t, "v4", fourth.Version)

			// Reconnect delivers the persisted snapshot, not only future publications.
			require.NoError(t, conn.Close())
			reconnected := connect()
			defer reconnected.Close()
			assert.Equal(t, fourth, read(reconnected))
			require.Error(t, model.UpdateOption(model.FrontendReleaseOptionKey, `{}`))
			require.Error(t, model.UpdateOption(model.FrontendReleaseHistoryOptionKey, `[]`))
			var untouched model.Option
			require.NoError(t, model.DB.Where(&model.Option{Key: "Notice"}).First(&untouched).Error)
			assert.Equal(t, "existing notice", untouched.Value)
			// Logout invalidates notification-only sockets as well.
			require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", user.Id).Update("status", common.UserStatusDisabled).Error)
			require.NoError(t, reconnected.SetReadDeadline(time.Now().Add(8*time.Second)))
			_, _, err = reconnected.ReadMessage()
			require.Error(t, err)
		})
	}
}

func TestCommunityBoardPublication(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			if dialect != "sqlite" && os.Getenv("TEST_"+strings.ToUpper(dialect)+"_DSN") == "" {
				t.Skip("database DSN not configured")
			}
			t.Setenv("TEST_SECURITY_DIALECT", dialect)
			user, _ := setupSecurityEnrollmentTest(t)
			require.NoError(t, model.DB.AutoMigrate(&model.CommunityConfig{}, &model.CommunityMessage{}, &model.CommunityProfile{}))
			require.NoError(t, model.SaveCommunityConfig(model.CommunityConfig{Enabled: true}))
			member, err := service.CreateLoginSession(user.Id, "password", "127.0.0.1", "board-test")
			require.NoError(t, err)
			root := model.User{Username: "board-root", AffCode: "boardroot", Role: common.RoleRootUser, Status: common.UserStatusEnabled, AuthVersion: 1}
			require.NoError(t, model.DB.Create(&root).Error)
			admin, err := service.CreateLoginSession(root.Id, "password", "127.0.0.1", "board-test")
			require.NoError(t, err)
			router := gin.New()
			var handlers sync.WaitGroup
			router.GET("/ws", func(c *gin.Context) {
				handlers.Add(1)
				defer handlers.Done()
				CommunityWebSocket(c)
			})
			router.GET("/api/community/board", middleware.UserAuth(), CommunityAccess, GetCommunityBoard)
			router.GET("/api/option/community/board", middleware.RootAuth(), GetCommunityBoard)
			router.PUT("/api/option/community/board", middleware.RootAuth(), UpdateCommunityBoard)
			request := func(method, path, token string, document model.CommunityBoardDocument, status int) model.CommunityBoardDocument {
				payload, e := common.Marshal(document)
				require.NoError(t, e)
				req := httptest.NewRequest(method, path, bytes.NewReader(payload))
				req.Header.Set("Content-Type", "application/json")
				if token != "" {
					req.Header.Set("Authorization", "Bearer "+token)
				}
				response := httptest.NewRecorder()
				router.ServeHTTP(response, req)
				require.Equal(t, status, response.Code, response.Body.String())
				var result struct {
					Data model.CommunityBoardDocument `json:"data"`
				}
				require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
				return result.Data
			}
			d := model.DefaultCommunityBoard()
			request("PUT", "/api/option/community/board", "", d, 401)
			request("PUT", "/api/option/community/board", member.AccessToken, d, 403)
			request("GET", "/api/option/community/board", member.AccessToken, d, 403)
			assert.Equal(t, d, request("GET", "/api/community/board", member.AccessToken, d, 200))
			server := httptest.NewServer(router)
			defer handlers.Wait()
			defer server.Close()
			connect := func() *websocket.Conn {
				conn, _, e := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/ws", http.Header{"Origin": {server.URL}})
				require.NoError(t, e)
				payload, e := common.Marshal(map[string]any{"token": member.AccessToken, "system_events": true})
				require.NoError(t, e)
				require.NoError(t, conn.WriteMessage(websocket.TextMessage, payload))
				return conn
			}
			readVersion := func(conn *websocket.Conn) int64 {
				require.NoError(t, conn.SetReadDeadline(time.Now().Add(8*time.Second)))
				for {
					_, payload, e := conn.ReadMessage()
					require.NoError(t, e)
					var frame struct {
						Type    string `json:"type"`
						Version int64  `json:"version"`
					}
					require.NoError(t, common.Unmarshal(payload, &frame))
					if frame.Type == "board" {
						assert.NotContains(t, string(payload), "blocks")
						return frame.Version
					}
				}
			}
			conn := connect()
			defer conn.Close()
			assert.Zero(t, readVersion(conn))
			d.Blocks[0].Enabled = false
			d.Title = "Community update"
			saved := request("PUT", "/api/option/community/board", admin.AccessToken, d, 200)
			assert.EqualValues(t, 1, readVersion(conn))
			request("PUT", "/api/option/community/board", admin.AccessToken, d, 409)
			public := request("GET", "/api/community/board", member.AccessToken, d, 200)
			assert.Len(t, public.Blocks, len(d.Blocks)-1)
			assert.Equal(t, saved, request("GET", "/api/option/community/board", admin.AccessToken, d, 200))
			invalid := saved
			invalid.SchemaVersion = 99
			request("PUT", "/api/option/community/board", admin.AccessToken, invalid, 400)
			assert.Equal(t, saved, request("GET", "/api/option/community/board", admin.AccessToken, d, 200))
			require.Error(t, model.UpdateOption(model.CommunityBoardOptionKey, `{}`))
			reconnected := connect()
			defer reconnected.Close()
			assert.Equal(t, saved.Version, readVersion(reconnected))
		})
	}
}

func TestCommunityMultiImageAttachments(t *testing.T) {
	type legacyCommunityMessage struct {
		ClientID  *string `gorm:"type:varchar(36);uniqueIndex:idx_community_sender_request,priority:2"`
		IsBot     bool
		ReplyToID *int64
		ID        int64  `gorm:"primaryKey"`
		UserID    int    `gorm:"index;uniqueIndex:idx_community_sender_request,priority:1"`
		Name      string `gorm:"type:varchar(80)"`
		Avatar    string `gorm:"type:text"`
		Text      string `gorm:"type:text"`
		Kind      string `gorm:"type:varchar(16)"`
		URL       string `gorm:"type:text"`
		Filename  string `gorm:"type:varchar(255)"`
		Size      int64
		CreatedAt int64 `gorm:"index"`
		Deleted   bool
	}
	makePNG := func(w, h int) []byte {
		var buf bytes.Buffer
		require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h))))
		return buf.Bytes()
	}

	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			if dialect != "sqlite" && os.Getenv("TEST_"+strings.ToUpper(dialect)+"_DSN") == "" {
				t.Skip("database DSN not configured")
			}
			t.Setenv("TEST_SECURITY_DIALECT", dialect)
			for _, upgrade := range []bool{false, true} {
				t.Run(fmt.Sprintf("upgrade=%t", upgrade), func(t *testing.T) {
					user, _ := setupSecurityEnrollmentTest(t)
					legacyClientID := "10000000-0000-4000-8000-000000000001"
					legacy := legacyCommunityMessage{
						ClientID:  &legacyClientID,
						UserID:    user.Id,
						Name:      "Legacy user",
						Text:      "Before multi-image",
						Kind:      "image",
						URL:       "https://cdn.example/community/legacy.png",
						Filename:  "legacy.png",
						Size:      42,
						CreatedAt: time.Now().Unix(),
					}
					if upgrade {
						require.NoError(t, model.DB.Table("community_messages").AutoMigrate(&legacyCommunityMessage{}))
						require.NoError(t, model.DB.Table("community_messages").Create(&legacy).Error)
					}
					migrations := []any{&model.CommunityConfig{}, &model.CommunityMessage{}, &model.CommunityProfile{}, &model.CommunityBotFeedback{}}
					for range 2 {
						require.NoError(t, model.DB.AutoMigrate(migrations...))
					}
					if upgrade {
						var preserved model.CommunityMessage
						require.NoError(t, model.DB.First(&preserved, legacy.ID).Error)
						assert.Equal(t, legacy.URL, preserved.URL)
						assert.Equal(t, legacy.Filename, preserved.Filename)
						assert.Empty(t, preserved.Attachments)
						dup := preserved
						dup.ID = 0
						assert.Error(t, model.DB.Create(&dup).Error)
					}

					require.NoError(t, model.SaveCommunityConfig(model.CommunityConfig{Enabled: true, BotName: "helper"}))
					var putCount int
					storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						putCount++
						assert.Equal(t, http.MethodPut, r.Method)
						assert.True(t, strings.HasPrefix(r.URL.Path, "/chat-bucket/community/"))
						w.WriteHeader(http.StatusOK)
					}))
					defer storage.Close()
					for name, value := range map[string]string{
						"HELP_CENTER_IMAGE_S3_ENDPOINT":   storage.URL,
						"HELP_CENTER_IMAGE_S3_BUCKET":     "chat-bucket",
						"HELP_CENTER_IMAGE_S3_ACCESS_KEY": "fake-access",
						"HELP_CENTER_IMAGE_S3_SECRET_KEY": "fake-secret",
						"HELP_CENTER_IMAGE_PUBLIC_URL":    "https://cdn.example",
					} {
						t.Setenv(name, value)
					}
					session, err := service.CreateLoginSession(user.Id, "password", "127.0.0.1", "multi-img-test")
					require.NoError(t, err)
					router := gin.New()
					router.POST("/api/community/attachments", middleware.UserAuth(), CommunityAccess, UploadCommunityAttachment)

					upload := func(kind, text, clientID string, files []struct {
						name string
						data []byte
					}) *httptest.ResponseRecorder {
						var body bytes.Buffer
						writer := multipart.NewWriter(&body)
						require.NoError(t, writer.WriteField("kind", kind))
						require.NoError(t, writer.WriteField("text", text))
						if clientID != "" {
							require.NoError(t, writer.WriteField("client_id", clientID))
						}
						for _, f := range files {
							part, e := writer.CreateFormFile("file", f.name)
							require.NoError(t, e)
							_, e = part.Write(f.data)
							require.NoError(t, e)
						}
						require.NoError(t, writer.Close())
						req := httptest.NewRequest(http.MethodPost, "/api/community/attachments", &body)
						req.Header.Set("Authorization", "Bearer "+session.AccessToken)
						req.Header.Set("Content-Type", writer.FormDataContentType())
						rr := httptest.NewRecorder()
						router.ServeHTTP(rr, req)
						return rr
					}

					validPNG := makePNG(2, 2)

					// Reject batches exceeding 9 images without writing to object storage.
					tooMany := make([]struct {
						name string
						data []byte
					}, 10)
					for i := range tooMany {
						tooMany[i] = struct {
							name string
							data []byte
						}{fmt.Sprintf("img-%d.png", i), validPNG}
					}
					rr := upload("image", "too many", "", tooMany)
					assert.Equal(t, http.StatusBadRequest, rr.Code, rr.Body.String())
					assert.Zero(t, putCount)

					// Reject mixed batch with an invalid image before uploading any file.
					rr = upload("image", "mixed", "", []struct {
						name string
						data []byte
					}{
						{"ok.png", validPNG},
						{"bad.png", []byte("not-a-png")},
					})
					assert.Equal(t, http.StatusBadRequest, rr.Code, rr.Body.String())
					assert.Zero(t, putCount)

					// Reject multiple files for non-image kinds.
					for _, nonMultiKind := range []string{"file", "sticker", "avatar"} {
						rr = upload(nonMultiKind, "", "", []struct {
							name string
							data []byte
						}{
							{"a.png", validPNG},
							{"b.png", validPNG},
						})
						assert.Equal(t, http.StatusBadRequest, rr.Code, rr.Body.String())
					}
					assert.Zero(t, putCount)

					// Upload 3 images in one message.
					multiClientID := "20000000-0000-4000-8000-000000000002"
					rr = upload("image", "Three screenshots", multiClientID, []struct {
						name string
						data []byte
					}{
						{"first.png", makePNG(2, 2)},
						{"second.png", makePNG(3, 2)},
						{"third.png", makePNG(2, 3)},
					})
					require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
					assert.Equal(t, 3, putCount)

					var multiResp struct {
						Data model.CommunityMessage `json:"data"`
					}
					require.NoError(t, common.Unmarshal(rr.Body.Bytes(), &multiResp))
					assert.Equal(t, "image", multiResp.Data.Kind)
					assert.Equal(t, "Three screenshots", multiResp.Data.Text)
					assert.Equal(t, "first.png", multiResp.Data.Filename)
					require.Len(t, multiResp.Data.Attachments, 3)
					assert.Equal(t, multiResp.Data.Attachments[0].URL, multiResp.Data.URL)
					assert.Equal(t, []string{"first.png", "second.png", "third.png"}, []string{
						multiResp.Data.Attachments[0].Filename,
						multiResp.Data.Attachments[1].Filename,
						multiResp.Data.Attachments[2].Filename,
					})
					for _, att := range multiResp.Data.Attachments {
						assert.True(t, strings.HasPrefix(att.URL, "https://cdn.example/community/"))
						assert.Positive(t, att.Size)
					}

					// Idempotent client_id replay returns the stored multi-image message.
					replay := upload("image", "Three screenshots", multiClientID, []struct {
						name string
						data []byte
					}{
						{"first.png", validPNG},
						{"second.png", validPNG},
					})
					require.Equal(t, http.StatusOK, replay.Code, replay.Body.String())
					var replayResp struct {
						Data model.CommunityMessage `json:"data"`
					}
					require.NoError(t, common.Unmarshal(replay.Body.Bytes(), &replayResp))
					assert.Equal(t, multiResp.Data.ID, replayResp.Data.ID)
					assert.Equal(t, multiResp.Data.Attachments, replayResp.Data.Attachments)

					// Single-image upload keeps Attachments empty while populating primary fields.
					rr = upload("image", "One screenshot", "", []struct {
						name string
						data []byte
					}{{"solo.png", validPNG}})
					require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
					var soloResp struct {
						Data model.CommunityMessage `json:"data"`
					}
					require.NoError(t, common.Unmarshal(rr.Body.Bytes(), &soloResp))
					assert.Equal(t, "solo.png", soloResp.Data.Filename)
					assert.NotEmpty(t, soloResp.Data.URL)
					assert.Empty(t, soloResp.Data.Attachments)

					// Public history returns attachments before moderation.
					history, err := model.CommunityMessageHistory(0, 50, false)
					require.NoError(t, err)
					var found *model.CommunityMessage
					for i := range history.Items {
						if history.Items[i].ID == multiResp.Data.ID {
							found = &history.Items[i]
							break
						}
					}
					require.NotNil(t, found)
					assert.Equal(t, multiResp.Data.Attachments, found.Attachments)

					// Deleting the message redacts attachments in public history but retains them in admin archive.
					require.NoError(t, model.DB.Model(&model.CommunityMessage{}).Where("id = ?", multiResp.Data.ID).Update("deleted", true).Error)
					publicAfter, err := model.CommunityMessageHistory(0, 50, false)
					require.NoError(t, err)
					found = nil
					for i := range publicAfter.Items {
						if publicAfter.Items[i].ID == multiResp.Data.ID {
							found = &publicAfter.Items[i]
							break
						}
					}
					require.NotNil(t, found)
					assert.Empty(t, found.URL)
					assert.Empty(t, found.Attachments)

					archiveAfter, err := model.CommunityMessageHistory(0, 50, true)
					require.NoError(t, err)
					found = nil
					for i := range archiveAfter.Items {
						if archiveAfter.Items[i].ID == multiResp.Data.ID {
							found = &archiveAfter.Items[i]
							break
						}
					}
					require.NotNil(t, found)
					assert.Equal(t, multiResp.Data.Attachments, found.Attachments)
				})
			}
		})
	}
}

func TestPreviewCommunityAttachment(t *testing.T) {
	user, _ := setupSecurityEnrollmentTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.CommunityConfig{}, &model.CommunityMessage{}, &model.CommunityProfile{}, &model.CommunityBotFeedback{}))
	require.NoError(t, model.SaveCommunityConfig(model.CommunityConfig{Enabled: true, BotName: "helper"}))
	adminUser := model.User{Username: "preview-admin", AffCode: "prevadm", Role: common.RoleAdminUser, Status: common.UserStatusEnabled, AuthVersion: 1}
	require.NoError(t, model.DB.Create(&adminUser).Error)
	memberSession, err := service.CreateLoginSession(user.Id, "password", "127.0.0.1", "preview-test")
	require.NoError(t, err)
	adminSession, err := service.CreateLoginSession(adminUser.Id, "password", "127.0.0.1", "preview-test")
	require.NoError(t, err)

	objects := map[string][]byte{
		"/chat-bucket/community/demo.mp4":  []byte("fake-mp4-bytes"),
		"/chat-bucket/community/demo.html": []byte("<h1>Hello</h1><script>alert(1)</script>"),
	}
	var storageHits int
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		storageHits++
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Contains(t, r.Header.Get("Authorization"), "AWS4-HMAC-SHA256")
		payload, ok := objects[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer storage.Close()

	for name, value := range map[string]string{
		"HELP_CENTER_IMAGE_S3_ENDPOINT":   storage.URL,
		"HELP_CENTER_IMAGE_S3_BUCKET":     "chat-bucket",
		"HELP_CENTER_IMAGE_S3_ACCESS_KEY": "fake-access",
		"HELP_CENTER_IMAGE_S3_SECRET_KEY": "fake-secret",
		"HELP_CENTER_IMAGE_PUBLIC_URL":    "https://cdn.example",
	} {
		t.Setenv(name, value)
	}

	videoMsg := model.CommunityMessage{Kind: "file", URL: "https://cdn.example/community/demo.mp4", Filename: "demo.mp4", Size: 14}
	require.NoError(t, model.CreateCommunityMessage(user.Id, &videoMsg))
	htmlMsg := model.CommunityMessage{Kind: "file", URL: "https://cdn.example/community/demo.html", Filename: "demo.html", Size: 39}
	require.NoError(t, model.CreateCommunityMessage(user.Id, &htmlMsg))
	foreignMsg := model.CommunityMessage{Kind: "file", URL: "https://evil.example/community/demo.mp4", Filename: "evil.mp4", Size: 10}
	require.NoError(t, model.CreateCommunityMessage(user.Id, &foreignMsg))
	imageMsg := model.CommunityMessage{Kind: "image", URL: "https://cdn.example/community/pic.png", Filename: "pic.png", Size: 10}
	require.NoError(t, model.CreateCommunityMessage(user.Id, &imageMsg))

	router := gin.New()
	router.GET("/api/community/messages/:id/preview", middleware.UserAuth(), CommunityAccess, PreviewCommunityAttachment)

	fetch := func(token, id string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/community/messages/"+id+"/preview", nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		return rr
	}

	// Unauthenticated or invalid requests fail without touching object storage.
	assert.Equal(t, http.StatusUnauthorized, fetch("", strconv.FormatInt(videoMsg.ID, 10)).Code)
	assert.Equal(t, http.StatusBadRequest, fetch(memberSession.AccessToken, "bad").Code)
	assert.Equal(t, http.StatusNotFound, fetch(memberSession.AccessToken, strconv.FormatInt(foreignMsg.ID, 10)).Code)
	assert.Equal(t, http.StatusNotFound, fetch(memberSession.AccessToken, strconv.FormatInt(imageMsg.ID, 10)).Code)
	assert.Zero(t, storageHits)

	// Member preview returns raw bytes with strict download/sandbox headers (no same-origin HTML execution).
	rr := fetch(memberSession.AccessToken, strconv.FormatInt(htmlMsg.ID, 10))
	require.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, "application/octet-stream", rr.Header().Get("Content-Type"))
	assert.Equal(t, "nosniff", rr.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "default-src 'none'; sandbox", rr.Header().Get("Content-Security-Policy"))
	assert.Equal(t, "attachment", rr.Header().Get("Content-Disposition"))
	assert.Equal(t, "<h1>Hello</h1><script>alert(1)</script>", rr.Body.String())

	// Deleted message is hidden from regular members but remains inspectable by admins.
	require.NoError(t, model.DB.Model(&model.CommunityMessage{}).Where("id = ?", videoMsg.ID).Update("deleted", true).Error)
	assert.Equal(t, http.StatusNotFound, fetch(memberSession.AccessToken, strconv.FormatInt(videoMsg.ID, 10)).Code)
	adminRR := fetch(adminSession.AccessToken, strconv.FormatInt(videoMsg.ID, 10))
	require.Equal(t, http.StatusOK, adminRR.Code)
	assert.Equal(t, "fake-mp4-bytes", adminRR.Body.String())
}

type communityConfigBeforeUploadLimits struct {
	ClearedThroughID          int64
	ID                        int    `gorm:"primaryKey"`
	Name                      string `gorm:"type:varchar(80)"`
	Enabled                   bool
	HistoryDays               int
	RedPacketRetentionMinutes *int
	BotEnabled                bool
	BotName                   string `gorm:"type:varchar(32)"`
	BotReply                  string `gorm:"type:text"`
	AppID                     string `gorm:"type:varchar(128)"`
	AppSecret                 string `gorm:"type:text"`
	TemplateID                string `gorm:"type:varchar(128)"`
	Receiver                  string `gorm:"type:varchar(128)"`
	CallbackToken             string `gorm:"type:text"`
}

func TestCommunityUploadSizeLimits(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			if dialect != "sqlite" && os.Getenv("TEST_"+strings.ToUpper(dialect)+"_DSN") == "" {
				t.Skip("database DSN not configured")
			}
			t.Setenv("TEST_SECURITY_DIALECT", dialect)
			for _, upgrade := range []bool{false, true} {
				t.Run(fmt.Sprintf("upgrade=%t", upgrade), func(t *testing.T) {
					user, _ := setupSecurityEnrollmentTest(t)
					if upgrade {
						retention := 20
						require.NoError(t, model.DB.Table("community_configs").AutoMigrate(&communityConfigBeforeUploadLimits{}))
						require.NoError(t, model.DB.Table("community_configs").Create(&communityConfigBeforeUploadLimits{
							ID:                        1,
							Name:                      "Existing chat",
							Enabled:                   true,
							HistoryDays:               7,
							RedPacketRetentionMinutes: &retention,
							BotName:                   "helper",
							BotReply:                  "Existing reply",
						}).Error)
					}
					for range 2 {
						require.NoError(t, model.DB.AutoMigrate(&model.CommunityConfig{}, &model.CommunityMessage{}, &model.CommunityProfile{}, &model.CommunityBotFeedback{}))
					}

					config, err := model.GetCommunityConfig()
					require.NoError(t, err)
					assert.Equal(t, model.DefaultCommunityMaxImageSizeMB, config.MaxImageSizeMB)
					assert.Equal(t, model.DefaultCommunityMaxFileSizeMB, config.MaxFileSizeMB)
					if upgrade {
						assert.Equal(t, "Existing chat", config.Name)
						assert.Equal(t, 7, config.HistoryDays)
						require.NotNil(t, config.RedPacketRetentionMinutes)
						assert.Equal(t, 20, *config.RedPacketRetentionMinutes)
					}

					storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						_, _ = io.Copy(io.Discard, r.Body)
						w.WriteHeader(http.StatusOK)
					}))
					defer storage.Close()
					for name, value := range map[string]string{
						"HELP_CENTER_IMAGE_S3_ENDPOINT":   storage.URL,
						"HELP_CENTER_IMAGE_S3_BUCKET":     "chat-bucket",
						"HELP_CENTER_IMAGE_S3_ACCESS_KEY": "fake-access",
						"HELP_CENTER_IMAGE_S3_SECRET_KEY": "fake-secret",
						"HELP_CENTER_IMAGE_PUBLIC_URL":    "https://cdn.example",
					} {
						t.Setenv(name, value)
					}

					session, err := service.CreateLoginSession(user.Id, "password", "127.0.0.1", "upload-limit-test")
					require.NoError(t, err)

					router := gin.New()
					adminRoutes := router.Group("/admin")
					adminRoutes.Use(func(c *gin.Context) {
						c.Set("id", user.Id)
						c.Set("role", common.RoleRootUser)
						c.Next()
					})
					adminRoutes.PUT("/settings", UpdateCommunitySettings)
					adminRoutes.GET("/status", GetCommunityStatus)
					router.POST("/api/community/attachments", middleware.UserAuth(), CommunityAccess, UploadCommunityAttachment)

					// Reject out-of-range limits.
					for _, body := range []string{
						`{"enabled":true,"bot_name":"helper","max_image_size_mb":0,"max_file_size_mb":10}`,
						`{"enabled":true,"bot_name":"helper","max_image_size_mb":51,"max_file_size_mb":10}`,
						`{"enabled":true,"bot_name":"helper","max_image_size_mb":5,"max_file_size_mb":0}`,
						`{"enabled":true,"bot_name":"helper","max_image_size_mb":5,"max_file_size_mb":201}`,
					} {
						rr := httptest.NewRecorder()
						router.ServeHTTP(rr, httptest.NewRequest(http.MethodPut, "/admin/settings", strings.NewReader(body)))
						assert.Equal(t, http.StatusBadRequest, rr.Code, rr.Body.String())
					}

					// Save custom limits (1 MiB image, 1 MiB file) and verify status exposes them.
					rr := httptest.NewRecorder()
					router.ServeHTTP(rr, httptest.NewRequest(http.MethodPut, "/admin/settings", strings.NewReader(`{"enabled":true,"bot_name":"helper","max_image_size_mb":1,"max_file_size_mb":1}`)))
					require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())

					statusRR := httptest.NewRecorder()
					router.ServeHTTP(statusRR, httptest.NewRequest(http.MethodGet, "/admin/status", nil))
					require.Equal(t, http.StatusOK, statusRR.Code, statusRR.Body.String())
					var statusResp struct {
						Data struct {
							MaxImageSizeMB int `json:"max_image_size_mb"`
							MaxFileSizeMB  int `json:"max_file_size_mb"`
						} `json:"data"`
					}
					require.NoError(t, common.Unmarshal(statusRR.Body.Bytes(), &statusResp))
					assert.Equal(t, 1, statusResp.Data.MaxImageSizeMB)
					assert.Equal(t, 1, statusResp.Data.MaxFileSizeMB)

					// Omitting size limits in a subsequent update preserves saved values.
					rr = httptest.NewRecorder()
					router.ServeHTTP(rr, httptest.NewRequest(http.MethodPut, "/admin/settings", strings.NewReader(`{"enabled":true,"bot_name":"helper"}`)))
					require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
					config, err = model.GetCommunityConfig()
					require.NoError(t, err)
					assert.Equal(t, 1, config.MaxImageSizeMB)
					assert.Equal(t, 1, config.MaxFileSizeMB)

					uploadFile := func(payload []byte) *httptest.ResponseRecorder {
						var body bytes.Buffer
						writer := multipart.NewWriter(&body)
						require.NoError(t, writer.WriteField("kind", "file"))
						part, err := writer.CreateFormFile("file", "clip.mp4")
						require.NoError(t, err)
						_, err = part.Write(payload)
						require.NoError(t, err)
						require.NoError(t, writer.Close())
						req := httptest.NewRequest(http.MethodPost, "/api/community/attachments", &body)
						req.Host = "api.example"
						req.Header.Set("Authorization", "Bearer "+session.AccessToken)
						req.Header.Set("Content-Type", writer.FormDataContentType())
						rec := httptest.NewRecorder()
						router.ServeHTTP(rec, req)
						return rec
					}

					// Under a 1 MiB file limit, a 1 MiB + 16 B upload is rejected.
					overOneMiB := bytes.Repeat([]byte("a"), (1<<20)+16)
					rr = uploadFile(overOneMiB)
					assert.Equal(t, http.StatusBadRequest, rr.Code, rr.Body.String())
					assert.Contains(t, rr.Body.String(), "File exceeds 1 MiB")

					// Raising the file limit to 2 MiB allows the same upload.
					rr = httptest.NewRecorder()
					router.ServeHTTP(rr, httptest.NewRequest(http.MethodPut, "/admin/settings", strings.NewReader(`{"enabled":true,"bot_name":"helper","max_image_size_mb":20,"max_file_size_mb":2}`)))
					require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())

					rr = uploadFile(overOneMiB)
					require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())

					// Re-running AutoMigrate preserves configured size limits.
					for range 2 {
						require.NoError(t, model.DB.AutoMigrate(&model.CommunityConfig{}))
					}
					config, err = model.GetCommunityConfig()
					require.NoError(t, err)
					assert.Equal(t, 20, config.MaxImageSizeMB)
					assert.Equal(t, 2, config.MaxFileSizeMB)
				})
			}
		})
	}
}
