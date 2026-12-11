package model

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func resetQuotaDataTestCache(t *testing.T) {
	t.Helper()
	quotaCacheMu.Lock()
	quotaDataCache = make(map[int]map[quotaBucketKey]*cachedQuotaBucket)
	quotaCacheMu.Unlock()
	t.Cleanup(func() {
		quotaCacheMu.Lock()
		quotaDataCache = make(map[int]map[quotaBucketKey]*cachedQuotaBucket)
		quotaCacheMu.Unlock()
	})
}

func seedFlowQuotaData(t *testing.T, quotaData QuotaData) {
	t.Helper()
	require.NoError(t, DB.Create(&quotaData).Error)
}

func seedFlowLookupData(t *testing.T) {
	t.Helper()
	require.NoError(t, DB.Create(&Channel{Id: 1, Name: "east"}).Error)
	require.NoError(t, DB.Create(&Channel{Id: 2, Name: "west"}).Error)
	require.NoError(t, DB.Create(&Token{Id: 11, UserId: 1, Key: "sk-primary", Name: "primary"}).Error)
	require.NoError(t, DB.Create(&Token{Id: 22, UserId: 2, Key: "sk-backup", Name: "backup"}).Error)
	require.NoError(t, DB.Delete(&Token{Id: 11}).Error)
}

func TestGetFlowQuotaDataUsesQuotaDataRoleSpecificDimensions(t *testing.T) {
	truncateTables(t)
	seedFlowLookupData(t)

	seedFlowQuotaData(t, QuotaData{
		UserID:    1,
		Username:  "alice",
		NodeName:  "node-a",
		TokenID:   11,
		UseGroup:  "vip",
		ModelName: "gpt-a",
		ChannelID: 1,
		CreatedAt: 1000,
		Count:     2,
		Quota:     100,
		TokenUsed: 40,
	})
	seedFlowQuotaData(t, QuotaData{
		UserID:    1,
		Username:  "alice",
		NodeName:  "node-a",
		TokenID:   11,
		UseGroup:  "vip",
		ModelName: "gpt-a",
		ChannelID: 1,
		CreatedAt: 1100,
		Count:     1,
		Quota:     50,
		TokenUsed: 20,
	})
	seedFlowQuotaData(t, QuotaData{
		UserID:    1,
		Username:  "alice",
		NodeName:  "node-a",
		TokenID:   11,
		UseGroup:  "vip",
		ModelName: "gpt-a",
		ChannelID: 2,
		CreatedAt: 1200,
		Count:     1,
		Quota:     25,
		TokenUsed: 10,
	})
	seedFlowQuotaData(t, QuotaData{
		UserID:    2,
		Username:  "bob",
		NodeName:  "node-b",
		TokenID:   22,
		UseGroup:  "default",
		ModelName: "gpt-b",
		ChannelID: 1,
		CreatedAt: 1300,
		Count:     3,
		Quota:     70,
		TokenUsed: 30,
	})
	seedFlowQuotaData(t, QuotaData{
		UserID:    1,
		Username:  "alice",
		ModelName: "legacy",
		CreatedAt: 1400,
		Count:     99,
		Quota:     999,
		TokenUsed: 999,
	})

	rootRows, err := GetFlowQuotaData(900, 2000, "", 0, common.RoleRootUser)
	require.NoError(t, err)
	require.Len(t, rootRows, 3)
	// Token 11 was soft-deleted, so its name is intentionally left empty for the
	// frontend to render a localized "deleted (id)" label instead.
	require.Equal(t, FlowQuotaData{
		UserID:      1,
		Username:    "alice",
		NodeName:    "node-a",
		TokenID:     11,
		TokenName:   "",
		UseGroup:    "vip",
		ChannelID:   1,
		ChannelName: "east",
		ModelName:   "gpt-a",
		TokenUsed:   60,
		Count:       3,
		Quota:       150,
	}, *rootRows[0])
	// A token that still exists resolves to its current name.
	require.Equal(t, 22, rootRows[1].TokenID)
	require.Equal(t, "backup", rootRows[1].TokenName)

	adminRows, err := GetFlowQuotaData(900, 2000, "alice", 0, common.RoleAdminUser)
	require.NoError(t, err)
	require.Len(t, adminRows, 2)
	require.Equal(t, 0, adminRows[0].TokenID)
	require.Empty(t, adminRows[0].TokenName)
	require.Empty(t, adminRows[0].NodeName)
	require.Equal(t, "alice", adminRows[0].Username)
	require.Equal(t, "vip", adminRows[0].UseGroup)
	require.Equal(t, "east", adminRows[0].ChannelName)
	require.Equal(t, 150, adminRows[0].Quota)

	selfRows, err := GetFlowQuotaData(900, 2000, "", 1, common.RoleCommonUser)
	require.NoError(t, err)
	require.Len(t, selfRows, 1)
	require.Empty(t, selfRows[0].Username)
	require.Equal(t, 0, selfRows[0].ChannelID)
	require.Empty(t, selfRows[0].ChannelName)
	require.Empty(t, selfRows[0].TokenName)
	require.Equal(t, "vip", selfRows[0].UseGroup)
	require.Equal(t, 175, selfRows[0].Quota)
}

func TestLogQuotaDataSplitsRowsByUseGroupTokenChannelAndNode(t *testing.T) {
	truncateTables(t)
	resetQuotaDataTestCache(t)

	LogQuotaData(QuotaDataLogParams{
		UserID:    1,
		Username:  "alice",
		ModelName: "gpt-a",
		CreatedAt: 3661,
		UseGroup:  "vip",
		TokenID:   11,
		ChannelID: 1,
		NodeName:  "node-a",
		Quota:     100,
		TokenUsed: 40,
	})
	LogQuotaData(QuotaDataLogParams{
		UserID:    1,
		Username:  "alice",
		ModelName: "gpt-a",
		CreatedAt: 3700,
		UseGroup:  "vip",
		TokenID:   11,
		ChannelID: 1,
		NodeName:  "node-a",
		Quota:     50,
		TokenUsed: 20,
	})
	LogQuotaData(QuotaDataLogParams{
		UserID:    1,
		Username:  "alice",
		ModelName: "gpt-a",
		CreatedAt: 3700,
		UseGroup:  "default",
		TokenID:   11,
		ChannelID: 1,
		NodeName:  "node-a",
		Quota:     25,
		TokenUsed: 10,
	})

	require.NoError(t, SaveQuotaDataCache())

	var rows []QuotaData
	require.NoError(t, DB.Order("quota DESC").Find(&rows).Error)
	require.Len(t, rows, 2)
	require.Equal(t, int64(3600), rows[0].CreatedAt)
	require.Equal(t, "vip", rows[0].UseGroup)
	require.Equal(t, 11, rows[0].TokenID)
	require.Equal(t, 1, rows[0].ChannelID)
	require.Equal(t, "node-a", rows[0].NodeName)
	require.Equal(t, 2, rows[0].Count)
	require.Equal(t, 150, rows[0].Quota)
	require.Equal(t, 60, rows[0].TokenUsed)
	require.Equal(t, "default", rows[1].UseGroup)
	require.Equal(t, 25, rows[1].Quota)
}

func TestPortraitUsageMergesExistingRowsAndPendingFlushRetry(t *testing.T) {
	truncateTables(t)
	resetQuotaDataTestCache(t)
	hour := time.Now().Truncate(time.Hour).Add(time.Hour).Unix()
	old := QuotaData{
		UserID: 1, Username: "alice", ModelName: "gpt-a", CreatedAt: hour,
		Count: 2, Quota: 30, TokenUsed: 15,
	}
	seedFlowQuotaData(t, old)
	seedFlowQuotaData(t, old)
	usage := QuotaDataLogParams{
		UserID: 1, Username: "alice", ModelName: "gpt-a", CreatedAt: hour + 1,
		Quota: 18, PromptTokens: 7, CompletionTokens: 3,
	}
	LogQuotaData(usage)
	require.NoError(t, SaveQuotaDataCache())

	usage.CreatedAt++
	usage.Quota = 22
	LogQuotaData(usage)
	uncertain, cancel := context.WithCancel(context.Background())
	cancel()
	original := DB
	t.Cleanup(func() { DB = original })
	DB = original.WithContext(uncertain)
	saveErr := SaveQuotaDataCache()
	DB = original
	require.Error(t, saveErr)

	for _, retry := range []bool{false, true} {
		if retry {
			require.NoError(t, SaveQuotaDataCache())
		}
		rows, err := ReadUserPortraitQuotaData(t.Context(), 1, hour, hour)
		require.NoError(t, err)
		var count, tokens, quota int
		var prompt, completion, last int64
		for _, row := range rows {
			count += row.Count
			tokens += row.TokenUsed
			quota += row.Quota
			prompt += row.PromptTokens
			completion += row.CompletionTokens
			last = max(last, row.LastEventAt)
		}
		assert.Equal(t, 6, count)
		assert.Equal(t, 50, tokens)
		assert.Equal(t, 100, quota)
		assert.Equal(t, int64(14), prompt)
		assert.Equal(t, int64(6), completion)
		assert.Equal(t, hour+2, last)
	}
	legacy, err := GetQuotaDataByUsername("alice", hour, hour)
	require.NoError(t, err)
	require.Len(t, legacy, 1)
	assert.Equal(t, 100, legacy[0].Quota)
}

func TestPortraitUsageTracksNetTaskAdjustmentsWithDashboardOff(t *testing.T) {
	truncateTables(t)
	resetQuotaDataTestCache(t)
	oldExport, oldLog := common.DataExportEnabled, common.LogConsumeEnabled
	t.Cleanup(func() {
		common.DataExportEnabled, common.LogConsumeEnabled = oldExport, oldLog
	})
	common.DataExportEnabled, common.LogConsumeEnabled = false, false

	require.NoError(t, DB.Create(&User{Id: 101, Username: "alice", AffCode: "a101"}).Error)
	require.NoError(t, DB.Create(&User{Id: 102, Username: "bob", AffCode: "b102"}).Error)
	require.NoError(t, DB.Create(&User{Id: 103, Username: "carol", AffCode: "c103"}).Error)
	require.NoError(t, DB.Delete(&User{Id: 103}).Error)
	now := common.GetTimestamp()
	hour := now - now%3600
	seedFlowQuotaData(t, QuotaData{UserID: 102, Username: "bob", CreatedAt: hour, Quota: 160, Count: 1})
	seedFlowQuotaData(t, QuotaData{UserID: 103, Username: "carol", CreatedAt: hour, Quota: 900, Count: 1})

	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Set("username", "alice")
	RecordConsumeLog(ctx, 101, RecordConsumeLogParams{
		ModelName: "task-video", Quota: 120, PromptTokens: 5, CompletionTokens: 9,
	})
	RecordTaskBillingLog(RecordTaskBillingLogParams{UserId: 101, ModelName: "task-video", LogType: LogTypeConsume, Quota: 80})
	RecordTaskBillingLog(RecordTaskBillingLogParams{UserId: 101, ModelName: "task-video", LogType: LogTypeRefund, Quota: 60})

	for _, flush := range []bool{false, true} {
		if flush {
			require.NoError(t, SaveQuotaDataCache())
		}
		top, err := ReadUserPortraitCandidates(t.Context(), hour, hour+3600, 2)
		require.NoError(t, err)
		assert.Equal(t, []UserPortraitCandidateUsage{
			{UserID: 102, Quota: 160, RequestCount: 1},
			{UserID: 101, Quota: 140, RequestCount: 1},
		}, top)
	}
	dashboard, err := GetQuotaDataByUserId(101, hour, hour+3600)
	require.NoError(t, err)
	assert.Empty(t, dashboard)
	rows, err := ReadUserPortraitQuotaData(t.Context(), 101, hour, hour+3600)
	require.NoError(t, err)
	var prompt, completion int64
	for _, row := range rows {
		prompt += row.PromptTokens
		completion += row.CompletionTokens
	}
	assert.Equal(t, int64(5), prompt)
	assert.Equal(t, int64(9), completion)

	LogQuotaData(QuotaDataLogParams{
		UserID: 101, Username: "alice", ModelName: "task-video", CreatedAt: now,
		Quota: 25, PortraitOnly: true,
	})
	top, err := ReadUserPortraitCandidates(t.Context(), hour, hour+3600, 1)
	require.NoError(t, err)
	assert.Equal(t, []UserPortraitCandidateUsage{{UserID: 101, Quota: 165, RequestCount: 2}}, top)

	common.DataExportEnabled, common.LogConsumeEnabled = true, true
	RecordTaskBillingLog(RecordTaskBillingLogParams{UserId: 101, ModelName: "task-video", LogType: LogTypeConsume, Quota: 35})
	require.NoError(t, SaveQuotaDataCache())
	dashboard, err = GetQuotaDataByUserId(101, hour, hour+3600)
	require.NoError(t, err)
	require.Len(t, dashboard, 1)
	assert.Equal(t, 35, dashboard[0].Quota)
	assert.Equal(t, 1, dashboard[0].Count)
	top, err = ReadUserPortraitCandidates(t.Context(), hour, hour+3600, 1)
	require.NoError(t, err)
	assert.Equal(t, []UserPortraitCandidateUsage{{UserID: 101, Quota: 200, RequestCount: 2}}, top)
}

func TestPortraitUsageRetainsFullNamesBeyondDashboardWidths(t *testing.T) {
	truncateTables(t)
	resetQuotaDataTestCache(t)
	const hour int64 = 3600
	longName := strings.Repeat("模型", 32) + "-v1"
	LogQuotaData(QuotaDataLogParams{
		UserID: 1, Username: "alice", ModelName: longName, UseGroup: "my-" + longName,
		NodeName: "node-" + longName, CreatedAt: hour + 1, Quota: 25,
	})
	for _, flush := range []bool{false, true} {
		if flush {
			require.NoError(t, SaveQuotaDataCache())
		}
		rows, err := ReadUserPortraitQuotaData(t.Context(), 1, hour, hour)
		require.NoError(t, err)
		require.Len(t, rows, 1)
		assert.Equal(t, longName, rows[0].ModelName)
		assert.Equal(t, "my-"+longName, rows[0].UseGroup)
		assert.Equal(t, "node-"+longName, rows[0].NodeName)
		assert.Equal(t, 25, rows[0].Quota)
	}
	rows, err := GetQuotaDataByUserId(1, hour, hour)
	require.NoError(t, err)
	assert.Empty(t, rows)
}

func TestPortraitUsageExcludesUnbilledChannelTests(t *testing.T) {
	truncateTables(t)
	resetQuotaDataTestCache(t)
	oldExport, oldLog := common.DataExportEnabled, common.LogConsumeEnabled
	t.Cleanup(func() {
		common.DataExportEnabled, common.LogConsumeEnabled = oldExport, oldLog
	})
	common.DataExportEnabled, common.LogConsumeEnabled = true, true

	const userID = 101
	require.NoError(t, DB.Create(&User{Id: userID, Username: "alice", AffCode: "a101"}).Error)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/", nil)
	c.Set("username", "alice")
	now := common.GetTimestamp()
	hour := now - now%3600
	params := RecordConsumeLogParams{ModelName: "gpt-a", Quota: 100, PromptTokens: 10, DashboardOnly: true}
	RecordConsumeLog(c, userID, params)
	common.LogConsumeEnabled = false
	RecordConsumeLog(c, userID, params)

	var logCount int64
	require.NoError(t, LOG_DB.Model(&Log{}).Where("user_id = ?", userID).Count(&logCount).Error)
	assert.Equal(t, int64(1), logCount)
	for _, flush := range []bool{false, true} {
		if flush {
			require.NoError(t, SaveQuotaDataCache())
		}
		rows, err := ReadUserPortraitQuotaData(t.Context(), userID, hour, hour+3600)
		require.NoError(t, err)
		assert.Empty(t, rows)
		candidates, err := ReadUserPortraitCandidates(t.Context(), hour, hour+3600, 1)
		require.NoError(t, err)
		assert.Empty(t, candidates)
	}
	legacy, err := GetQuotaDataByUserId(userID, hour, hour+3600)
	require.NoError(t, err)
	require.Len(t, legacy, 1)
	assert.Equal(t, 100, legacy[0].Quota)
	assert.Equal(t, 10, legacy[0].TokenUsed)
}
