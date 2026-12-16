package model

import (
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// TestFormatUserLogsStripsQuotaSaturation verifies the admin-only quota
// saturation marker (nested under other.admin_info) is removed for non-admin
// log views, since formatUserLogs strips the whole admin_info object.
func TestFormatUserLogsStripsQuotaSaturation(t *testing.T) {
	other := common.MapToJsonStr(map[string]any{
		"model_price": 0.004,
		"admin_info": map[string]any{
			"quota_saturation": map[string]any{
				"op":      "QuotaFromDecimal",
				"kind":    "overflow",
				"clamped": common.MaxQuota,
			},
		},
	})
	logs := []*Log{{Other: other}}

	formatUserLogs(logs, 0, false)

	parsed, err := common.StrToMap(logs[0].Other)
	require.NoError(t, err)
	_, hasAdminInfo := parsed["admin_info"]
	require.False(t, hasAdminInfo, "admin_info (and nested quota_saturation) must be stripped for non-admin views")
	// Non-admin billing fields remain visible.
	require.Contains(t, parsed, "model_price")
}

func TestTaskPluginLogVisibilityIsRoleSeparated(t *testing.T) {
	other := common.MapToJsonStr(map[string]any{
		"model_price": 1.25,
		"admin_info": map[string]any{
			"task_plugin": map[string]any{
				"key":     "document-parser",
				"name":    "Document Parser",
				"version": "1.2.3",
			},
		},
		"root_info": map[string]any{
			"upstream_task_id": "upstream-private",
			"task_plugin": map[string]any{
				"generation": 42,
			},
		},
	})

	t.Run("user", func(t *testing.T) {
		logs := []*Log{{Other: other}}
		formatUserLogs(logs, 0, false)

		parsed, err := common.StrToMap(logs[0].Other)
		require.NoError(t, err)
		assert.NotContains(t, parsed, "admin_info")
		assert.NotContains(t, parsed, "root_info")
		assert.Equal(t, 1.25, parsed["model_price"])
	})

	t.Run("admin", func(t *testing.T) {
		logs := []*Log{{Other: other}}
		FormatAdminLogs(logs)

		parsed, err := common.StrToMap(logs[0].Other)
		require.NoError(t, err)
		assert.Contains(t, parsed, "admin_info")
		assert.NotContains(t, parsed, "root_info")
	})

	t.Run("root", func(t *testing.T) {
		logs := []*Log{{Other: other}}
		FormatRootLogs(logs)

		parsed, err := common.StrToMap(logs[0].Other)
		require.NoError(t, err)
		assert.Contains(t, parsed, "admin_info")
		assert.Contains(t, parsed, "root_info")
	})
}

func TestLegacyLogOtherVisibilityIsRoleSeparated(t *testing.T) {
	other := common.MapToJsonStr(map[string]any{
		"request_path":  "/v1/chat/completions",
		"channel_id":    202,
		"channel_name":  "legacy-secret-channel",
		"channel_type":  1,
		"reject_reason": "legacy-policy-rejection",
		"admin_info": map[string]any{
			"existing_admin_field": "preserved",
		},
		"root_info": map[string]any{
			"upstream_request_id": "upstream-private",
		},
		"audit_info": map[string]any{
			"method": "POST",
		},
	})

	t.Run("user", func(t *testing.T) {
		logs := []*Log{{
			Id:          99,
			ChannelId:   77,
			ChannelName: "resolved-secret-channel",
			Other:       other,
		}}

		formatUserLogs(logs, 10, false)

		assert.Equal(t, 11, logs[0].Id)
		assert.Equal(t, 77, logs[0].ChannelId)
		assert.Empty(t, logs[0].ChannelName)
		parsed, err := common.StrToMap(logs[0].Other)
		require.NoError(t, err)
		assert.Equal(t, "/v1/chat/completions", parsed["request_path"])
		for _, key := range []string{
			"channel_id",
			"channel_name",
			"channel_type",
			"reject_reason",
			"admin_info",
			"root_info",
			"audit_info",
		} {
			assert.NotContains(t, parsed, key)
		}
	})

	t.Run("admin", func(t *testing.T) {
		logs := []*Log{{Other: other}}

		FormatAdminLogs(logs)

		parsed, err := common.StrToMap(logs[0].Other)
		require.NoError(t, err)
		assert.Equal(t, "legacy-secret-channel", parsed["channel_name"])
		assert.NotContains(t, parsed, "reject_reason")
		assert.NotContains(t, parsed, "root_info")
		assert.Contains(t, parsed, "audit_info")
		adminInfo, ok := parsed["admin_info"].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, "preserved", adminInfo["existing_admin_field"])
		assert.Equal(t, "legacy-policy-rejection", adminInfo["reject_reason"])
	})

	t.Run("root", func(t *testing.T) {
		logs := []*Log{{Other: other}}

		FormatRootLogs(logs)

		parsed, err := common.StrToMap(logs[0].Other)
		require.NoError(t, err)
		assert.Equal(t, "legacy-secret-channel", parsed["channel_name"])
		assert.NotContains(t, parsed, "reject_reason")
		assert.Contains(t, parsed, "root_info")
		assert.Contains(t, parsed, "audit_info")
		adminInfo, ok := parsed["admin_info"].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, "preserved", adminInfo["existing_admin_field"])
		assert.Equal(t, "legacy-policy-rejection", adminInfo["reject_reason"])
	})
}

func TestLegacyRejectReasonDoesNotOverrideScopedValue(t *testing.T) {
	other := common.MapToJsonStr(map[string]any{
		"reject_reason": "legacy-value",
		"admin_info": map[string]any{
			"reject_reason": "scoped-value",
		},
	})
	logs := []*Log{{Other: other}}

	FormatRootLogs(logs)

	parsed, err := common.StrToMap(logs[0].Other)
	require.NoError(t, err)
	assert.NotContains(t, parsed, "reject_reason")
	adminInfo, ok := parsed["admin_info"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "scoped-value", adminInfo["reject_reason"])
}

func TestLegacyRejectReasonHandlesNullAdminInfo(t *testing.T) {
	logs := []*Log{{Other: `{"reject_reason":"legacy-value","admin_info":null}`}}

	FormatAdminLogs(logs)

	parsed, err := common.StrToMap(logs[0].Other)
	require.NoError(t, err)
	assert.NotContains(t, parsed, "reject_reason")
	adminInfo, ok := parsed["admin_info"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "legacy-value", adminInfo["reject_reason"])
}

func TestLogFormattingPreservesLargeIntegerLexemes(t *testing.T) {
	const other = `{"public_id":9007199254740993,"admin_info":{"admin_id":9007199254740995},"root_info":{"generation":18446744073709551615}}`

	t.Run("user", func(t *testing.T) {
		logs := []*Log{{Other: other}}

		formatUserLogs(logs, 0, false)

		assert.Contains(t, logs[0].Other, `"public_id":9007199254740993`)
		assert.NotContains(t, logs[0].Other, "admin_id")
		assert.NotContains(t, logs[0].Other, "generation")
	})

	t.Run("admin", func(t *testing.T) {
		logs := []*Log{{Other: other}}

		FormatAdminLogs(logs)

		assert.Contains(t, logs[0].Other, `"public_id":9007199254740993`)
		assert.Contains(t, logs[0].Other, `"admin_id":9007199254740995`)
		assert.NotContains(t, logs[0].Other, "generation")
	})

	t.Run("root", func(t *testing.T) {
		logs := []*Log{{Other: other}}

		FormatRootLogs(logs)

		assert.Equal(t, other, logs[0].Other)
	})

	t.Run("unprivileged", func(t *testing.T) {
		const unprivileged = `{"public_id":9007199254740993,"model_price":0.004}`

		userLogs := []*Log{{Other: unprivileged}}
		formatUserLogs(userLogs, 0, false)
		assert.Equal(t, unprivileged, userLogs[0].Other)

		adminLogs := []*Log{{Other: unprivileged}}
		FormatAdminLogs(adminLogs)
		assert.Equal(t, unprivileged, adminLogs[0].Other)
	})
}

func TestRequestIpLoggingVisibilityAndFilter(t *testing.T) {
	gin.SetMode(gin.TestMode)

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)

	previousDB, previousLogDB := DB, LOG_DB
	previousMainType, previousLogType := common.MainDatabaseType(), common.LogDatabaseType()
	previousConsume, previousRequestIp := common.LogConsumeEnabled, common.LogRequestIpEnabled
	previousRedis, previousMemory, previousExport := common.RedisEnabled, common.MemoryCacheEnabled, common.DataExportEnabled

	DB, LOG_DB = db, db
	common.SetMainDatabaseType(common.DatabaseTypeSQLite)
	common.SetLogDatabaseType(common.DatabaseTypeSQLite)
	common.LogConsumeEnabled = true
	common.RedisEnabled = false
	common.MemoryCacheEnabled = false
	common.DataExportEnabled = false
	initCol()
	t.Cleanup(func() {
		DB, LOG_DB = previousDB, previousLogDB
		common.SetMainDatabaseType(previousMainType)
		common.SetLogDatabaseType(previousLogType)
		common.LogConsumeEnabled = previousConsume
		common.LogRequestIpEnabled = previousRequestIp
		common.RedisEnabled = previousRedis
		common.MemoryCacheEnabled = previousMemory
		common.DataExportEnabled = previousExport
		initCol()
		require.NoError(t, sqlDB.Close())
	})

	require.NoError(t, db.AutoMigrate(&User{}, &Channel{}, &Log{}, &QuotaData{}))

	privateUser := User{Username: "private-user", AffCode: "priv-aff", Setting: `{"record_ip_log":false}`}
	optInUser := User{Username: "opt-in-user", AffCode: "opt-aff", Setting: `{"record_ip_log":true}`}
	require.NoError(t, db.Create(&privateUser).Error)
	require.NoError(t, db.Create(&optInUser).Error)

	newReqContext := func(username, remoteAddr string) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", "/v1/chat/completions", nil)
		c.Request.RemoteAddr = remoteAddr
		c.Set("username", username)
		return c
	}

	// Global switch off: only opt-in user records IP.
	common.LogRequestIpEnabled = false
	RecordConsumeLog(newReqContext(privateUser.Username, "198.51.100.10:1234"), privateUser.Id, RecordConsumeLogParams{
		ModelName: "gpt-4o", TokenId: 10, TokenName: "priv-key", Quota: 1,
	})
	RecordConsumeLog(newReqContext(optInUser.Username, "198.51.100.20:1234"), optInUser.Id, RecordConsumeLogParams{
		ModelName: "gpt-4o", TokenId: 20, TokenName: "opt-key", Quota: 1,
	})

	// Global switch on: records caller IP for all users on both consume and error logs.
	common.LogRequestIpEnabled = true
	RecordConsumeLog(newReqContext(privateUser.Username, "203.0.113.11:5555"), privateUser.Id, RecordConsumeLogParams{
		ModelName: "gpt-4o", TokenId: 10, TokenName: "priv-key", Quota: 2,
	})
	RecordErrorLog(newReqContext(privateUser.Username, "203.0.113.12:6666"), privateUser.Id, 1, "gpt-4o", "priv-key", "boom", 10, 1, false, "default", nil)
	require.NoError(t, db.Create(&Log{
		UserId:   privateUser.Id,
		Username: privateUser.Username,
		Type:     LogTypeLogin,
		Ip:       "203.0.113.99",
		Content:  "login",
	}).Error)

	// Admin queries see recorded IPs and can filter by exact IP or prefix wildcard.
	exactLogs, exactTotal, err := GetAllLogs(LogTypeUnknown, 0, 0, "", "", "", 0, 20, 0, "", "", "", LogTargetFilter{Ip: "203.0.113.11"})
	require.NoError(t, err)
	require.Equal(t, int64(1), exactTotal)
	require.Len(t, exactLogs, 1)
	assert.Equal(t, "203.0.113.11", exactLogs[0].Ip)

	prefixLogs, prefixTotal, err := GetAllLogs(LogTypeUnknown, 0, 0, "", "", "", 0, 20, 0, "", "", "", LogTargetFilter{Ip: "203.0.113.1%"})
	require.NoError(t, err)
	assert.Equal(t, int64(2), prefixTotal)
	assert.Len(t, prefixLogs, 2)

	offModeLogs, _, err := GetAllLogs(LogTypeConsume, 0, 0, "", privateUser.Username, "", 0, 20, 0, "", "", "", LogTargetFilter{})
	require.NoError(t, err)
	require.Len(t, offModeLogs, 2)
	ipsByQuota := map[int]string{}
	for _, entry := range offModeLogs {
		ipsByQuota[entry.Quota] = entry.Ip
	}
	assert.Empty(t, ipsByQuota[1], "global toggle off should not record IP for non-opt-in user")
	assert.Equal(t, "203.0.113.11", ipsByQuota[2], "global toggle on should record IP for admin view")

	// Regular user without record_ip_log does not see consume/error IPs, while login IP remains visible.
	privateUserLogs, _, err := GetUserLogs(privateUser.Id, LogTypeUnknown, 0, 0, "", "", 0, 20, "", "", "")
	require.NoError(t, err)
	require.Len(t, privateUserLogs, 4)
	for _, entry := range privateUserLogs {
		if entry.Type == LogTypeLogin {
			assert.Equal(t, "203.0.113.99", entry.Ip)
		} else {
			assert.Empty(t, entry.Ip, "consume/error IP must be hidden for users without record_ip_log")
		}
	}

	privateTokenLogs, err := GetLogByTokenId(10)
	require.NoError(t, err)
	require.Len(t, privateTokenLogs, 3)
	for _, entry := range privateTokenLogs {
		assert.Empty(t, entry.Ip)
	}

	// Regular user with record_ip_log=true continues seeing their own recorded IP.
	optInLogs, _, err := GetUserLogs(optInUser.Id, LogTypeConsume, 0, 0, "", "", 0, 20, "", "", "")
	require.NoError(t, err)
	require.Len(t, optInLogs, 1)
	assert.Equal(t, "198.51.100.20", optInLogs[0].Ip)

	optInTokenLogs, err := GetLogByTokenId(20)
	require.NoError(t, err)
	require.Len(t, optInTokenLogs, 1)
	assert.Equal(t, "198.51.100.20", optInTokenLogs[0].Ip)
}
