package router

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/service/authz"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserPortraitAPI(t *testing.T) {
	for _, engine := range []struct{ name, mainDSNEnv, logDSNEnv string }{
		{name: "sqlite"}, {name: "mysql", mainDSNEnv: "PORTRAIT_TEST_MYSQL_DSN"},
		{name: "postgres", mainDSNEnv: "PORTRAIT_TEST_POSTGRES_DSN"}, {name: "clickhouse-log", logDSNEnv: "PORTRAIT_TEST_CLICKHOUSE_DSN"},
	} {
		t.Run(engine.name, func(t *testing.T) {
			mainDSN, logDSN := os.Getenv(engine.mainDSNEnv), os.Getenv(engine.logDSNEnv)
			if engine.mainDSNEnv != "" && mainDSN == "" || engine.logDSNEnv != "" && logDSN == "" {
				t.Skip("configure a dedicated test database to run this dialect")
			}
			t.Setenv("SQL_DSN", mainDSN)
			t.Setenv("LOG_SQL_DSN", logDSN)
			previousDB, previousLogDB := model.DB, model.LOG_DB
			previousType, previousLogType := common.MainDatabaseType(), common.LogDatabaseType()
			previousRedis, previousMemory, previousMaster := common.RedisEnabled, common.MemoryCacheEnabled, common.IsMasterNode
			previousSecret, previousSQLitePath := common.SessionSecret, common.SQLitePath
			t.Cleanup(func() {
				model.DB, model.LOG_DB = previousDB, previousLogDB
				common.SetMainDatabaseType(previousType)
				common.SetLogDatabaseType(previousLogType)
				common.RedisEnabled, common.MemoryCacheEnabled, common.IsMasterNode = previousRedis, previousMemory, previousMaster
				common.SessionSecret, common.SQLitePath = previousSecret, previousSQLitePath
			})
			common.RedisEnabled, common.MemoryCacheEnabled, common.IsMasterNode = false, false, true
			common.SessionSecret = "portrait-integration-test-signing-secret"
			common.SQLitePath = filepath.Join(t.TempDir(), "portrait.db")
			require.NoError(t, model.InitDB())
			require.NoError(t, model.InitLogDB())
			require.NoError(t, authz.Init(model.DB))
			db, logDB := model.DB, model.LOG_DB
			t.Cleanup(func() { require.NoError(t, model.CloseDB()) })
			versionSQL := "SELECT version()"
			if mainDSN == "" {
				versionSQL = "SELECT sqlite_version()"
			}
			var version string
			require.NoError(t, db.Raw(versionSQL).Scan(&version).Error)
			t.Logf("primary database version: %s", version)
			if logDSN != "" {
				require.NoError(t, logDB.Raw("SELECT version()").Scan(&version).Error)
				t.Logf("separate log database version: %s", version)
			}

			start := time.Date(2025, time.November, 2, 5, 0, 0, 0, time.UTC).Unix()
			end := start + 7200 // Two distinct 01:00 hours after the DST fallback in New York.
			now := time.Now().Unix()
			suffix := common.GetUUID()[:8]
			member := model.User{Username: "person-" + suffix, DisplayName: "Renamed user", Password: "portrait-test-hash",
				Email: "private-name@example.org", GitHubId: "private-github-id", Quota: 1000, UsedQuota: 317, RequestCount: 17,
				Role: common.RoleCommonUser, AffQuota: 55, CreatedAt: start - 10000, AffCode: "m" + suffix}
			admin := model.User{Username: "admin-" + suffix, Password: "test", Role: common.RoleAdminUser, AffCode: "a" + suffix}
			root := model.User{Username: "root-" + suffix, Password: "test", Role: common.RoleRootUser, AffCode: "r" + suffix}
			require.NoError(t, db.Create([]*model.User{&member, &admin, &root}).Error)
			targetID := member.Id
			require.NoError(t, db.Create(&model.CheckinAccount{UserID: targetID, GiftRemaining: 40, ObservedSince: start - 10000}).Error)
			require.NoError(t, db.Create(&model.CheckinGrant{CheckinID: targetID, UserID: targetID, Quota: 70, Remaining: 70, ExpiresAt: now + 1000}).Error)
			require.NoError(t, db.Create(&model.UserSubscription{UserId: targetID, AmountTotal: 1150, AmountUsed: 200, Status: "active", StartTime: now - 1000, EndTime: now + 1000}).Error)
			require.NoError(t, db.Create(&model.TwoFA{UserId: targetID, IsEnabled: true, Secret: "portrait-totp-secret"}).Error)
			require.NoError(t, db.Create(&[]model.CheckinUsage{
				{UserID: targetID, CreatedAt: start + 30, SourceKey: "wallet", Wallet: true, Quota: 70, GiftUsed: 10, ExpiringUsed: 5},
				{UserID: targetID, CreatedAt: start + 4500, SourceKey: "subscription", Quota: 20},
			}).Error)
			require.NoError(t, db.Create(&[]model.QuotaData{
				{UserID: targetID, CreatedAt: start - 3600, ModelName: "gpt-local", Count: 1, Quota: 42, TokenUsed: 50},
				{UserID: targetID, CreatedAt: start, Username: "old-display-name", ModelName: "gpt-local", NodeName: "private-node", Count: 1, Quota: 20, TokenUsed: 80},
			}).Error)
			model.LogQuotaData(model.QuotaDataLogParams{UserID: targetID, Username: member.Username, CreatedAt: start + 4500,
				ModelName: "gpt-local", NodeName: "private-node", Quota: 100, PromptTokens: 75, CompletionTokens: 25})
			model.LogQuotaData(model.QuotaDataLogParams{UserID: targetID, Username: member.Username, CreatedAt: start + 5200,
				ModelName: "gpt-local", NodeName: "private-node", RefundQuota: 30, Adjustment: true})
			model.LogQuotaData(model.QuotaDataLogParams{UserID: targetID, Username: member.Username, CreatedAt: now - 5,
				ModelName: "recent-model", Quota: 35, PromptTokens: 21})

			router := newAccessTokenScopeTestEngine(t)
			adminSession, err := service.CreateLoginSession(admin.Id, "password", "127.0.0.1", "portrait test")
			require.NoError(t, err)
			rootSession, err := service.CreateLoginSession(root.Id, "password", "127.0.0.1", "portrait test")
			require.NoError(t, err)
			memberSession, err := service.CreateLoginSession(targetID, "password", "127.0.0.1", "portrait test")
			require.NoError(t, err)
			get := func(path string, session *service.AuthBundle, userID int) *httptest.ResponseRecorder {
				req := httptest.NewRequest(http.MethodGet, path, nil)
				if session != nil {
					req.Header.Set("Authorization", "Bearer "+session.AccessToken)
					req.Header.Set("X-Auth-Session", session.Session.SID)
					req.Header.Set("New-Api-User", strconv.Itoa(userID))
				}
				recorder := httptest.NewRecorder()
				router.ServeHTTP(recorder, req)
				return recorder
			}
			basePath := fmt.Sprintf("/api/user/%d/portrait", targetID)
			summaryPath := basePath + "/summary"
			analyticsPath := fmt.Sprintf("%s/analytics?start_timestamp=%d&end_timestamp=%d&granularity=hour&tz=America/New_York", basePath, start, end)
			candidatesPath := "/api/user/portrait/candidates?limit=12"
			for _, path := range []string{summaryPath, analyticsPath, candidatesPath} {
				assert.Equal(t, http.StatusUnauthorized, get(path, nil, 0).Code)
				assert.Equal(t, http.StatusForbidden, get(path, memberSession, targetID).Code)
			}

			summary := get(summaryPath, adminSession, admin.Id)
			require.Equal(t, http.StatusOK, summary.Code, summary.Body.String())
			assert.Contains(t, summary.Header().Get("Cache-Control"), "no-store")
			assert.NotContains(t, summary.Body.String(), "portrait-test-hash")
			assert.NotContains(t, summary.Body.String(), "portrait-totp-secret")
			assert.NotContains(t, summary.Body.String(), "private-github-id")
			assert.NotContains(t, summary.Body.String(), "private-name@example.org")
			var snapshot struct{ Data model.UserPortraitSummary }
			require.NoError(t, common.Unmarshal(summary.Body.Bytes(), &snapshot))
			assert.ElementsMatch(t, []string{"github", "2fa", "email"}, snapshot.Data.User.Bindings)
			assert.Equal(t, "***@example.org", snapshot.Data.User.EmailMasked)
			assert.EqualValues(t, 2020, snapshot.Data.Balance.TotalAvailableQuota)
			assert.EqualValues(t, 960, snapshot.Data.Balance.WalletQuota)
			assert.EqualValues(t, 110, snapshot.Data.Balance.CheckinQuota)
			assert.EqualValues(t, 950, snapshot.Data.Balance.SubscriptionQuota)
			assert.EqualValues(t, 55, snapshot.Data.Balance.AffQuota)

			analytics := get(analyticsPath, adminSession, admin.Id)
			require.Equal(t, http.StatusOK, analytics.Code, analytics.Body.String())
			assert.NotContains(t, analytics.Body.String(), "private-node")
			var report struct{ Data model.UserPortraitAnalytics }
			require.NoError(t, common.Unmarshal(analytics.Body.Bytes(), &report))
			assert.Equal(t, []int64{start, start + 3600}, report.Data.Meta.Buckets)
			assert.EqualValues(t, 2, report.Data.KPIs.RequestCount)
			assert.EqualValues(t, 180, report.Data.KPIs.TotalTokens)
			assert.EqualValues(t, 80, report.Data.KPIs.UnsplitTokens)
			assert.EqualValues(t, 90, report.Data.KPIs.Quota)
			assert.EqualValues(t, 120, report.Data.KPIs.GrossQuota)
			assert.EqualValues(t, 30, report.Data.KPIs.RefundQuota)
			assert.EqualValues(t, 42, report.Data.KPIs.PrevQuota)
			assert.Equal(t, model.UserPortraitFunding{WalletQuota: 55, SubscriptionQuota: 20, CheckinQuota: 15, CoverageSince: start - 10000, HistoryComplete: true}, report.Data.KPIs.Funding)
			require.Len(t, report.Data.Heatmap, 1)
			assert.Equal(t, 7, report.Data.Heatmap[0].Weekday)
			assert.Equal(t, 1, report.Data.Heatmap[0].Hour)
			assert.Contains(t, get(analyticsPath, rootSession, root.Id).Body.String(), "private-node")

			adjustedPath := fmt.Sprintf("%s/analytics?start_timestamp=%d&end_timestamp=%d&tz=Asia/Kathmandu", basePath, start+900, end-900)
			adjusted := get(adjustedPath, adminSession, admin.Id)
			require.Equal(t, http.StatusOK, adjusted.Code, adjusted.Body.String())
			require.NoError(t, common.Unmarshal(adjusted.Body.Bytes(), &report))
			assert.True(t, report.Data.Meta.Approximate)
			assert.Equal(t, start, report.Data.Meta.EffectiveStart)
			assert.Equal(t, end, report.Data.Meta.EffectiveEnd)

			assert.Equal(t, http.StatusBadRequest, get(basePath+"/analytics?start_timestamp=10&end_timestamp=1", adminSession, admin.Id).Code)
			assert.Equal(t, http.StatusNotFound, get("/api/user/2147480000/portrait/summary", adminSession, admin.Id).Code)
			assert.Contains(t, get(candidatesPath, adminSession, admin.Id).Body.String(), member.Username)
			require.NoError(t, model.SaveQuotaDataCache())
			assert.JSONEq(t, analytics.Body.String(), get(analyticsPath, adminSession, admin.Id).Body.String())

			rankingHour := start - 86400
			reusedName := "reused-" + suffix
			require.NoError(t, db.Create(&[]model.QuotaData{
				{UserID: targetID, Username: member.Username, CreatedAt: rankingHour, ModelName: "gpt-local", Count: 2, Quota: 40, TokenUsed: 100},
				{UserID: targetID, Username: member.Username, CreatedAt: rankingHour, ModelName: "other-model", Count: 3, Quota: 60, TokenUsed: 300},
				{UserID: targetID, Username: reusedName, CreatedAt: rankingHour, ModelName: "gpt-local", Count: 1, Quota: 20, TokenUsed: 70},
				{UserID: admin.Id, Username: reusedName, CreatedAt: rankingHour, ModelName: "gpt-local", Count: 4, Quota: 30, TokenUsed: 90},
			}).Error)
			rankingPath := fmt.Sprintf("/api/data/users?start_timestamp=%d&end_timestamp=%d", rankingHour, rankingHour)
			ranking := get(rankingPath, adminSession, admin.Id)
			require.Equal(t, http.StatusOK, ranking.Code, ranking.Body.String())
			var rankings struct {
				Success bool
				Data    []model.QuotaData
			}
			require.NoError(t, common.Unmarshal(ranking.Body.Bytes(), &rankings))
			require.True(t, rankings.Success, ranking.Body.String())
			assert.ElementsMatch(t, []model.QuotaData{
				{UserID: targetID, Username: member.Username, CreatedAt: rankingHour, Count: 5, Quota: 100, TokenUsed: 400},
				{Username: reusedName, CreatedAt: rankingHour, Count: 5, Quota: 50, TokenUsed: 160},
			}, rankings.Data)

			// A historical name change and a model name containing a literal percent
			// must both survive the drilldown filters, including on a separate log DB.
			require.NoError(t, logDB.Create(&[]model.Log{
				{UserId: targetID, Username: "old-display-name", ModelName: "gpt-%", Type: model.LogTypeConsume, Quota: 11, CreatedAt: start + 10, RequestId: "portrait-match-" + suffix},
				{UserId: targetID, Username: member.Username, ModelName: "gpt-local", Type: model.LogTypeConsume, Quota: 13, CreatedAt: start + 20, RequestId: "portrait-model-" + suffix},
				{UserId: admin.Id, Username: admin.Username, ModelName: "gpt-%", Type: model.LogTypeConsume, Quota: 17, CreatedAt: start + 30, RequestId: "portrait-user-" + suffix},
				{UserId: targetID, Username: member.Username, ModelName: "GPT-%", Type: model.LogTypeConsume, Quota: 19, CreatedAt: start + 40, RequestId: "portrait-case-" + suffix},
			}).Error)
			filters := url.Values{"user_id": {strconv.Itoa(targetID)}, "model_name": {"gpt-%"}, "model_name_exact": {"true"}}.Encode()
			logs := get("/api/log/?"+filters, adminSession, admin.Id)
			require.Equal(t, http.StatusOK, logs.Code, logs.Body.String())
			assert.Contains(t, logs.Body.String(), "old-display-name")
			assert.NotContains(t, logs.Body.String(), "portrait-model-")
			assert.NotContains(t, logs.Body.String(), "portrait-user-")
			assert.NotContains(t, logs.Body.String(), "portrait-case-")
			var stats struct{ Data model.Stat }
			quota := get("/api/log/stat?"+filters, adminSession, admin.Id)
			require.Equal(t, http.StatusOK, quota.Code, quota.Body.String())
			require.NoError(t, common.Unmarshal(quota.Body.Bytes(), &stats))
			assert.EqualValues(t, 11, stats.Data.Quota)

			require.NoError(t, authz.SetUserPermissions(admin.Id, authz.PermissionsMap{authz.ResourceUserPortrait: {authz.ActionRead: false}}))
			assert.Equal(t, http.StatusForbidden, get(summaryPath, adminSession, admin.Id).Code)
			revoked, err := model.RevokeUserSession(root.Id, rootSession.Session.SID, "integration-test")
			require.NoError(t, err)
			require.True(t, revoked)
			assert.Equal(t, http.StatusUnauthorized, get(summaryPath, rootSession, root.Id).Code)
		})
	}
}
