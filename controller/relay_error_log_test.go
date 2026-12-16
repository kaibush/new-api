package controller

import (
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	taskdto "github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/errorfilter"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relay"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	settingconfig "github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestRelayPreservesUpstreamErrorWhenRetryChannelsRunOut(t *testing.T) {
	setupResponsesWSRequestTest(t)
	require.NoError(t, i18n.Init())
	previousDB := model.DB
	previousDatabaseType := common.MainDatabaseType()
	previousMemory, previousRedis := common.MemoryCacheEnabled, common.RedisEnabled
	previousRetries, previousCount, previousLogs := common.RetryTimes, constant.CountToken, constant.ErrorLogEnabled
	previousStreamingTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	previousFreePreConsume := operation_setting.GetQuotaSetting().EnableFreeModelPreConsume
	previousRatios := ratio_setting.GroupRatio2JSONString()
	common.MemoryCacheEnabled, common.RedisEnabled = false, false
	common.RetryTimes, constant.CountToken, constant.ErrorLogEnabled = 1, false, false
	common.SetMainDatabaseType(common.DatabaseTypeSQLite)
	operation_setting.GetQuotaSetting().EnableFreeModelPreConsume = false
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"relay-error-test":0}`))
	t.Cleanup(func() {
		constant.StreamingTimeout = previousStreamingTimeout
		model.DB = previousDB
		common.SetMainDatabaseType(previousDatabaseType)
		common.MemoryCacheEnabled, common.RedisEnabled = previousMemory, previousRedis
		common.RetryTimes, constant.CountToken, constant.ErrorLogEnabled = previousRetries, previousCount, previousLogs
		operation_setting.GetQuotaSetting().EnableFreeModelPreConsume = previousFreePreConsume
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios))
	})

	database := model.DB
	require.NoError(t, database.AutoMigrate(&model.Channel{}, &model.Ability{}))

	cases := []struct {
		name, message, code, body, mapping string
		status, wireStatus                 int
	}{
		{name: "bad request", message: "Invalid input", code: "invalid_request", status: 400},
		{name: "upstream credentials", message: "Invalid API key", code: "invalid_api_key", status: 401},
		{name: "payment", message: "Insufficient upstream credits", code: "insufficient_quota", status: 402},
		{name: "forbidden", message: "Access denied", code: "access_denied", status: 403},
		{name: "model not found", message: "Unknown model", code: "model_not_found", status: 404},
		{name: "request timeout", message: "Request timed out", code: "request_timeout", status: 408},
		{name: "conflict", message: "Conflicting request", code: "conflict", status: 409},
		{name: "body limit", message: "请求体超过限制", code: "request_too_large", status: 413},
		{name: "invalid content", message: "Unsupported input", code: "invalid_input", status: 422},
		{name: "rate limit", message: "Rate limit exceeded for this key", code: "rate_limit_exceeded", status: 429},
		{name: "server failure", message: "Upstream server failed", code: "server_error", status: 500},
		{name: "gateway failure", message: "Upstream gateway failed", code: "server_error", status: 502},
		{name: "unavailable", message: "Service unavailable", code: "service_unavailable", status: 503},
		{name: "gateway timeout", message: "Gateway timed out", code: "gateway_timeout", status: 504},
		{name: "origin timeout", message: "Origin timed out", code: "origin_timeout", status: 524},
		{name: "mapped rate limit", message: "Rate limit exceeded", code: "rate_limit_exceeded", status: 429, wireStatus: 503, mapping: `{"429":503}`},
		{name: "HTML gateway error", status: 502, body: "<html>private upstream diagnostic</html>", message: "bad response status code 502", code: string(types.ErrorCodeBadResponseStatusCode)},
		{name: "empty response", status: 503, message: "bad response status code 503", code: string(types.ErrorCodeBadResponseStatusCode)},
		{name: "JSON without message", status: 413, body: `{}`, message: "bad response status code 413", code: string(types.ErrorCodeBadResponseStatusCode)},
		{name: "code without message", status: 429, body: `{"error":{"code":"rate_limit_exceeded","type":"invalid_request_error"}}`, message: "bad response status code 429", code: "rate_limit_exceeded"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := tc.body
			if body == "" && tc.name != "empty response" {
				encoded, err := common.Marshal(gin.H{"error": gin.H{"message": tc.message, "type": "invalid_request_error", "code": tc.code}})
				require.NoError(t, err)
				body = string(encoded)
			}
			wireStatus := tc.wireStatus
			if wireStatus == 0 {
				wireStatus = tc.status
			}
			for _, protocol := range []string{"HTTP", "task", "WebSocket"} {
				t.Run(protocol, func(t *testing.T) {
					var calls atomic.Int32
					upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						calls.Add(1)
						assert.Equal(t, "/v1/responses", r.URL.Path)
						// The attempted channel is no longer eligible for the next retry.
						if !assert.NoError(t, database.Where("model = ?", "relay-error-test").Delete(&model.Ability{}).Error) {
							w.WriteHeader(http.StatusInternalServerError)
							return
						}
						w.Header().Set("Content-Type", "application/json")
						w.WriteHeader(tc.status)
						_, err := io.WriteString(w, body)
						assert.NoError(t, err)
					}))
					t.Cleanup(upstream.Close)
					channel := &model.Channel{Name: "error-upstream", Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled,
						Key: "test-key", BaseURL: &upstream.URL, Group: "relay-error-test", Models: "relay-error-test"}
					channel.SetSetting(dto.ChannelSettings{ResponsesWebSocketEnabled: true})
					if tc.mapping != "" {
						channel.StatusCodeMapping = &tc.mapping
					}
					require.NoError(t, database.Create(channel).Error)
					require.NoError(t, database.Create(&model.Ability{ChannelId: channel.Id, Model: "relay-error-test", Group: "relay-error-test", Enabled: true}).Error)
					response := httptest.NewRecorder()
					c := relayErrorTestContext(response, httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"relay-error-test","input":"hello","stream":true}`)))
					var result struct {
						Status int               `json:"status"`
						Error  types.OpenAIError `json:"error"`
					}
					switch protocol {
					case "HTTP":
						require.Nil(t, middleware.SetupContextForSelectedChannel(c, channel, "relay-error-test"))
						Relay(c, types.RelayFormatOpenAIResponses)
						assert.Equal(t, wireStatus, response.Code)
						require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
					case "task":
						require.Nil(t, middleware.SetupContextForSelectedChannel(c, channel, "relay-error-test"))
						info := taskSubmissionRelayInfo(nil)
						info.ChannelMeta, info.LockedChannel = nil, nil
						info.TokenGroup, info.UsingGroup, info.OriginModelName = "relay-error-test", "relay-error-test", "relay-error-test"
						outcome, taskErr := executeTaskSubmissionWith(c, info, func(ctx *gin.Context, info *relaycommon.RelayInfo) (*relay.TaskSubmitResult, *taskdto.TaskError) {
							info.InitChannelMeta(ctx)
							resp, err := http.Post(upstream.URL+"/v1/responses", "application/json", strings.NewReader(`{}`))
							if err != nil {
								return nil, service.TaskErrorWrapperLocal(err, "request_failed", 500)
							}
							apiErr := service.RelayErrorHandler(ctx, resp, false)
							service.ResetStatusCode(apiErr, tc.mapping)
							return nil, service.TaskErrorWrapper(errors.New(apiErr.Error()), string(apiErr.GetErrorCode()), apiErr.StatusCode)
						})
						require.Nil(t, outcome)
						require.NotNil(t, taskErr)
						respondTaskError(c, taskErr)
						assert.Equal(t, wireStatus, response.Code)
						var taskResponse taskdto.TaskError
						require.NoError(t, common.Unmarshal(response.Body.Bytes(), &taskResponse))
						result.Error.Message, result.Error.Code = taskResponse.Message, taskResponse.Code
					case "WebSocket":
						done := make(chan struct{})
						gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
							defer close(done)
							client, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
							if !assert.NoError(t, err) {
								return
							}
							defer client.Close()
							ctx := relayErrorTestContext(httptest.NewRecorder(), r)
							_ = relay.ResponsesWebSocketHelper(ctx, client, func(request *http.Request, requestID string, run func(*gin.Context) *types.NewAPIError) *types.NewAPIError {
								requestContext := relayErrorTestContext(httptest.NewRecorder(), request)
								requestContext.Set(common.RequestIdKey, requestID)
								return run(requestContext)
							})
						}))
						t.Cleanup(gateway.Close)
						client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gateway.URL, "http")+"/v1/responses", nil)
						require.NoError(t, err)
						t.Cleanup(func() {
							assert.NoError(t, client.Close())
							select {
							case <-done:
							case <-time.After(5 * time.Second):
								t.Error("WebSocket relay did not stop")
							}
						})
						require.NoError(t, client.SetReadDeadline(time.Now().Add(5*time.Second)))
						require.NoError(t, client.WriteMessage(websocket.TextMessage, []byte(`{"type":"response.create","model":"relay-error-test","input":"hello"}`)))
						_, message, err := client.ReadMessage()
						require.NoError(t, err)
						require.NoError(t, common.Unmarshal(message, &result))
						assert.Equal(t, wireStatus, result.Status)
					}
					assert.Equal(t, int32(1), calls.Load())
					assert.Equal(t, tc.message, result.Error.Message)
					assert.Equal(t, tc.code, result.Error.Code)
				})
			}
		})
	}
	t.Run("no preceding upstream attempt", func(t *testing.T) {
		c := relayErrorTestContext(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{}`)))
		info := taskSubmissionRelayInfo(nil)
		info.LockedChannel = nil
		info.TokenGroup, info.UsingGroup, info.OriginModelName = "relay-error-test", "relay-error-test", "relay-error-test"
		outcome, taskErr := executeTaskSubmissionWith(c, info, func(*gin.Context, *relaycommon.RelayInfo) (*relay.TaskSubmitResult, *taskdto.TaskError) {
			t.Error("submission ran without an eligible channel")
			return nil, nil
		})
		require.Nil(t, outcome)
		require.NotNil(t, taskErr)
		assert.Equal(t, "get_channel_failed", taskErr.Code)
		assert.Contains(t, taskErr.Message, "可用渠道不存在")
	})

	for _, scenario := range []string{"retry succeeds", "latest upstream error", "fresh channel setup error", "fresh plugin binding error"} {
		t.Run(scenario, func(t *testing.T) {
			previousConsumeLog := common.LogConsumeEnabled
			common.LogConsumeEnabled = false
			t.Cleanup(func() { common.LogConsumeEnabled = previousConsumeLog })
			channel := &model.Channel{Name: "retry-upstream", Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled,
				Key: "test-key", Group: "relay-error-test", Models: "relay-error-test"}
			response := httptest.NewRecorder()
			c := relayErrorTestContext(response, httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"relay-error-test","input":"hello","stream":true}`)))
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 {
					if scenario == "fresh plugin binding error" {
						c.Set("expected_task_plugin_key", "different-plugin")
					}
					if scenario == "fresh channel setup error" {
						channelInfo := model.ChannelInfo{IsMultiKey: true, MultiKeySize: 1, MultiKeyStatusList: map[int]int{0: common.ChannelStatusManuallyDisabled}}
						if !assert.NoError(t, database.Model(channel).Update("channel_info", channelInfo).Error) {
							return
						}
					}
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusBadGateway)
					_, err := io.WriteString(w, `{"error":{"message":"first failure","code":"first_error"}}`)
					assert.NoError(t, err)
					return
				}
				if scenario == "retry succeeds" {
					w.Header().Set("Content-Type", "text/event-stream")
					_, err := io.WriteString(w, "data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_retry\",\"status\":\"completed\",\"output\":[]}}\n\ndata: [DONE]\n\n")
					assert.NoError(t, err)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_, err := io.WriteString(w, `{"error":{"message":"second failure","code":"second_error"}}`)
				assert.NoError(t, err)
			}))
			t.Cleanup(upstream.Close)
			channel.BaseURL = &upstream.URL
			require.NoError(t, database.Create(channel).Error)
			require.NoError(t, database.Create(&model.Ability{ChannelId: channel.Id, Model: "relay-error-test", Group: "relay-error-test", Enabled: true}).Error)
			t.Cleanup(func() {
				require.NoError(t, database.Where("channel_id = ?", channel.Id).Delete(&model.Ability{}).Error)
			})
			require.Nil(t, middleware.SetupContextForSelectedChannel(c, channel, "relay-error-test"))
			Relay(c, types.RelayFormatOpenAIResponses)
			assert.NotContains(t, response.Body.String(), "first failure")
			switch scenario {
			case "retry succeeds":
				assert.Equal(t, int32(2), calls.Load())
				assert.Equal(t, http.StatusOK, response.Code)
				assert.Contains(t, response.Body.String(), "response.completed")
			case "latest upstream error":
				assert.Equal(t, int32(2), calls.Load())
				assert.Equal(t, http.StatusForbidden, response.Code)
				assert.Contains(t, response.Body.String(), "second failure")
			case "fresh plugin binding error":
				assert.Equal(t, int32(1), calls.Load())
				assert.Equal(t, http.StatusInternalServerError, response.Code)
				assert.Contains(t, response.Body.String(), "selected channel does not match the pinned task plugin")
			case "fresh channel setup error":
				assert.Equal(t, int32(1), calls.Load())
				assert.Equal(t, http.StatusInternalServerError, response.Code)
				assert.Contains(t, response.Body.String(), "no enabled keys")
			}
		})
	}

}

func TestRelayErrorFallbacksAndMasking(t *testing.T) {
	t.Run("unreadable upstream body", func(t *testing.T) {
		apiErr := service.RelayErrorHandler(context.Background(), &http.Response{
			StatusCode: http.StatusBadGateway,
			Body:       io.NopCloser(iotest.ErrReader(errors.New("private read failure"))),
		}, false)
		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusBadGateway, apiErr.StatusCode)
		assert.Equal(t, "bad response status code 502", apiErr.ToOpenAIError().Message)
	})
	t.Run("empty task rate limit message", func(t *testing.T) {
		response := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(response)
		respondTaskError(c, &taskdto.TaskError{StatusCode: http.StatusTooManyRequests, Message: " 	", Code: "rate_limit_exceeded"})
		assert.Equal(t, http.StatusTooManyRequests, response.Code)
		assert.Contains(t, response.Body.String(), "当前分组上游负载已饱和，请稍后再试")
	})
	t.Run("status rule is independent of upstream language", func(t *testing.T) {
		source, err := os.ReadFile("../plugins/tasks/error-mask/plugin.js")
		require.NoError(t, err)
		plugin, err := jsplugin.CompilePlugin(string(source), jsplugin.Options{})
		require.NoError(t, err)
		config, err := plugin.ValidateConfig([]byte(`{"statuses":[413],"matchAll":true,"replacement":"请求过大，请缩短对话后重试。"}`))
		require.NoError(t, err)
		for _, message := range []string{"请求体超过限制", "This request is larger than the limit", "bad response status code 413"} {
			result, err := plugin.CallErrorResponse(context.Background(), jsplugin.TransformContext{Config: config}, jsplugin.ErrorResponse{Status: 413, Message: message})
			require.NoError(t, err)
			assert.Equal(t, jsplugin.ErrorResponseResult{Action: "replace", Message: "请求过大，请缩短对话后重试。"}, result)
		}
		result, err := plugin.CallErrorResponse(context.Background(), jsplugin.TransformContext{Config: config}, jsplugin.ErrorResponse{Status: 429, Message: "Rate limit exceeded"})
		require.NoError(t, err)
		assert.Equal(t, "continue", result.Action)
	})
}

// HTTP and WebSocket tests share the same explicit, free request context.
func relayErrorTestContext(response *httptest.ResponseRecorder, request *http.Request) *gin.Context {
	c, _ := gin.CreateTestContext(response)
	c.Request = request
	c.Request.Header.Set("Content-Type", "application/json")
	common.SetContextKey(c, constant.ContextKeyUserId, 7)
	common.SetContextKey(c, constant.ContextKeyTokenGroup, "relay-error-test")
	common.SetContextKey(c, constant.ContextKeyUsingGroup, "relay-error-test")
	common.SetContextKey(c, constant.ContextKeyUserGroup, "relay-error-test")
	common.SetContextKey(c, constant.ContextKeyUserSetting, dto.UserSetting{AcceptUnsetRatioModel: true})
	return c
}

func TestProcessChannelErrorUsesSnapshotWithoutLeakingChannelMetadata(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousDB, previousLogDB := model.DB, model.LOG_DB
	previousRedisEnabled := common.RedisEnabled
	previousMainDatabaseType := common.MainDatabaseType()
	previousLogDatabaseType := common.LogDatabaseType()
	previousErrorLogEnabled := constant.ErrorLogEnabled

	database, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := database.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, database.AutoMigrate(&model.User{}, &model.Log{}))
	model.DB, model.LOG_DB = database, database
	common.RedisEnabled = false
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	constant.ErrorLogEnabled = true
	t.Cleanup(func() {
		model.DB, model.LOG_DB = previousDB, previousLogDB
		common.RedisEnabled = previousRedisEnabled
		common.SetDatabaseTypes(previousMainDatabaseType, previousLogDatabaseType)
		constant.ErrorLogEnabled = previousErrorLogEnabled
		require.NoError(t, sqlDB.Close())
	})

	require.NoError(t, database.Create(&model.User{Id: 7, Username: "log-owner", Group: "default"}).Error)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ctx.Set("id", 7)
	ctx.Set("username", "log-owner")
	ctx.Set("token_name", "test-token")
	ctx.Set("token_id", 11)
	ctx.Set("original_model", "gpt-test")
	ctx.Set("group", "default")
	ctx.Set("channel_id", 202)
	ctx.Set("channel_name", "mutable-context-channel")
	ctx.Set("channel_type", 9)
	ctx.Set("use_channel", []string{"101"})
	common.SetContextKey(ctx, constant.ContextKeyRequestStartTime, time.Now().Add(-time.Second))

	channelSnapshot := types.ChannelError{
		ChannelId:   101,
		ChannelType: 1,
		ChannelName: "snapshot-channel",
		AutoBan:     false,
	}
	apiErr := types.NewOpenAIError(errors.New("upstream failed"), types.ErrorCodeBadResponseStatusCode, http.StatusBadGateway)

	processChannelError(ctx, channelSnapshot, apiErr, nil)

	var stored model.Log
	require.NoError(t, database.First(&stored).Error)
	assert.Equal(t, channelSnapshot.ChannelId, stored.ChannelId)
	storedOther, err := common.StrToMap(stored.Other)
	require.NoError(t, err)
	assert.Equal(t, float64(http.StatusBadGateway), storedOther["status_code"])
	for _, key := range []string{"channel_id", "channel_name", "channel_type"} {
		assert.NotContains(t, storedOther, key)
	}
	adminInfo, ok := storedOther["admin_info"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, []any{"101"}, adminInfo["use_channel"])

	logs, total, err := model.GetUserLogs(7, model.LogTypeError, 0, 0, "", "", 0, 10, "", "", "")
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, logs, 1)
	assert.Equal(t, channelSnapshot.ChannelId, logs[0].ChannelId)
	assert.Empty(t, logs[0].ChannelName)
	userOther, err := common.StrToMap(logs[0].Other)
	require.NoError(t, err)
	assert.NotContains(t, userOther, "admin_info")
	for _, key := range []string{"channel_id", "channel_name", "channel_type"} {
		assert.NotContains(t, userOther, key)
	}

	t.Run("saved error policy protects user logs and keeps administrator diagnostics", func(t *testing.T) {
		require.NoError(t, database.AutoMigrate(&model.Option{}))
		previousConfig := setting.ErrorFilterConfig()
		common.OptionMapRWMutex.Lock()
		previousOptions := common.OptionMap
		common.OptionMap = maps.Clone(previousOptions)
		if common.OptionMap == nil {
			common.OptionMap = make(map[string]string)
		}
		common.OptionMapRWMutex.Unlock()
		t.Cleanup(func() {
			common.OptionMapRWMutex.Lock()
			defer common.OptionMapRWMutex.Unlock()
			common.OptionMap = previousOptions
			settingconfig.UpdateConfigFromMap(settingconfig.GlobalConfig.Get("error_filter"), map[string]string{"config": previousConfig})
		})

		policy := errorfilter.Defaults()
		policy.Enabled = true
		policy.Rules = []errorfilter.Rule{{Name: "hide provider", Enabled: true, Channels: []int{101}, Field: "message", Match: "contains", Pattern: "tokenharbor", Action: "replace", Replacement: "请求过大，请精简对话。"}}
		encoded, err := common.Marshal(policy)
		require.NoError(t, err)
		saveResponse := httptest.NewRecorder()
		saveContext, _ := gin.CreateTestContext(saveResponse)
		saveContext.Request = httptest.NewRequest(http.MethodPut, "/api/option/error_filter", strings.NewReader(string(encoded)))
		UpdateErrorFilter(saveContext)
		assert.Equal(t, http.StatusOK, saveResponse.Code)
		assert.Contains(t, saveResponse.Body.String(), `"success":true`)
		storedConfig := setting.ErrorFilterConfig()
		assert.JSONEq(t, string(encoded), storedConfig)
		var option model.Option
		require.NoError(t, database.Where("key = ?", setting.ErrorFilterOptionKey).First(&option).Error)
		assert.JSONEq(t, storedConfig, option.Value)

		policy.Rules[0].Replacement = "preview only"
		previewBody, err := common.Marshal(gin.H{"config": policy, "sample": errorfilter.Input{Message: "tokenharbor: free account limit", Status: 413, ChannelID: 101}})
		require.NoError(t, err)
		previewResponse := httptest.NewRecorder()
		previewContext, _ := gin.CreateTestContext(previewResponse)
		previewContext.Request = httptest.NewRequest(http.MethodPost, "/api/option/error_filter/preview", strings.NewReader(string(previewBody)))
		PreviewErrorFilter(previewContext)
		assert.Contains(t, previewResponse.Body.String(), "preview only")
		assert.Equal(t, storedConfig, setting.ErrorFilterConfig())

		providerErr := types.NewOpenAIError(errors.New("tokenharbor: free account limit"), types.ErrorCodeBadResponseStatusCode, 413)
		processChannelError(ctx, channelSnapshot, providerErr, nil)
		var latest model.Log
		require.NoError(t, database.Order("id DESC").First(&latest).Error)
		assert.Equal(t, "请求过大，请精简对话。", latest.Content)
		assert.Equal(t, "tokenharbor: free account limit", providerErr.Error())
		assert.Contains(t, latest.Other, "tokenharbor")
		logs, _, err := model.GetUserLogs(7, model.LogTypeError, 0, 0, "", "", 0, 10, "", "", "")
		require.NoError(t, err)
		for _, entry := range logs {
			assert.NotContains(t, entry.Other, "tokenharbor")
			assert.NotContains(t, entry.Content, "tokenharbor")
		}
	})
}
