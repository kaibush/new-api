package controller

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/requestplugin"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/request_plugin_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func TestInputAuditProtocolSelection(t *testing.T) {
	for _, tc := range []struct {
		name    string
		request any
		want    string
	}{
		{"chat continuation", &dto.GeneralOpenAIRequest{Messages: []dto.Message{{Role: "system", Content: "secret system"}, {Role: "user", Content: "old"}, {Role: "user", Content: "audit me"}, {Role: "assistant", Content: "private reply"}, {Role: "tool", Content: "secret result"}}}, "audit me"},
		{"chat media", &dto.GeneralOpenAIRequest{Messages: []dto.Message{{Role: "user", Content: []any{map[string]any{"type": "image_url", "image_url": "secret image"}, map[string]any{"type": "text", "text": "audit me"}}}}}, "audit me"},
		{"claude tools", &dto.ClaudeRequest{Messages: []dto.ClaudeMessage{{Role: "user", Content: "audit me"}, {Role: "user", Content: []any{map[string]any{"type": "tool_result", "content": "secret result"}}}}}, "audit me"},
		{"responses string", &dto.OpenAIResponsesRequest{Input: []byte(`"audit me"`)}, "audit me"},
		{"responses continuation", &dto.OpenAIResponsesRequest{Input: []byte(`[{"role":"user","content":[{"type":"input_text","text":"audit me"},{"type":"input_image","image_url":"secret"}]},{"type":"function_call_output","output":"secret result"}]`)}, "audit me"},
		{"responses tools only", &dto.OpenAIResponsesRequest{Input: []byte(`[{"type":"function_call_output","output":"secret result"}]`)}, ""},
		{"gemini tools", &dto.GeminiChatRequest{Contents: []dto.GeminiChatContent{{Role: "user", Parts: []dto.GeminiPart{{Text: "audit me"}}}, {Role: "model", Parts: []dto.GeminiPart{{Text: "private reply"}}}, {Role: "user", Parts: []dto.GeminiPart{{FunctionResponse: &dto.GeminiFunctionResponse{}}}}}}, "audit me"},
		{"legacy completion", &dto.GeneralOpenAIRequest{Prompt: "audit me"}, "audit me"},
		{"embedded NUL remains visible", &dto.GeneralOpenAIRequest{Prompt: "before\x00after"}, "before␀after"},
		{"no user text", &dto.GeneralOpenAIRequest{Messages: []dto.Message{{Role: "assistant", Content: "private reply"}}}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := service.ExtractInputAudit(tc.request, 2048)
			if tc.want == "" {
				assert.Nil(t, entry)
				return
			}
			require.NotNil(t, entry)
			assert.Equal(t, tc.want, entry.Content)
			assert.False(t, entry.Truncated)
		})
	}
}

func TestInputAuditLongTextRetainsEndsAndHashesOmittedMiddle(t *testing.T) {
	first := service.ExtractInputAudit(&dto.GeneralOpenAIRequest{Messages: []dto.Message{{Role: "user", Content: "开头" + strings.Repeat("中", 4000) + "结尾"}}}, 2048)
	second := service.ExtractInputAudit(&dto.GeneralOpenAIRequest{Messages: []dto.Message{{Role: "user", Content: "开头" + strings.Repeat("中", 2000) + "异" + strings.Repeat("中", 1999) + "结尾"}}}, 2048)
	require.NotNil(t, first)
	require.NotNil(t, second)
	assert.Equal(t, 2048, utf8.RuneCountInString(first.Content))
	assert.LessOrEqual(t, len(first.Content), 2048*4)
	assert.Equal(t, 4004, first.ContentChars)
	assert.True(t, first.Truncated)
	assert.True(t, strings.HasPrefix(first.Content, "开头"))
	assert.True(t, strings.HasSuffix(first.Content, "结尾"))
	assert.Equal(t, first.Content, second.Content)
	assert.NotEqual(t, first.ContentHash, second.ContentHash)
}

func inputAuditTestDB(t testing.TB, dialect string, sqliteDSN ...string) *gorm.DB {
	t.Helper()
	var driver gorm.Dialector
	switch dialect {
	case "mysql":
		dsn := os.Getenv("INPUT_AUDIT_TEST_MYSQL_DSN")
		if dsn == "" {
			t.Skip("INPUT_AUDIT_TEST_MYSQL_DSN is unset")
		}
		driver = mysql.Open(dsn)
	case "postgres":
		dsn := os.Getenv("INPUT_AUDIT_TEST_POSTGRES_DSN")
		if dsn == "" {
			t.Skip("INPUT_AUDIT_TEST_POSTGRES_DSN is unset")
		}
		driver = postgres.Open(dsn)
	default:
		if len(sqliteDSN) > 0 {
			driver = sqlite.Open(sqliteDSN[0])
		} else {
			driver = sqlite.Open(":memory:")
		}
	}
	db, err := gorm.Open(driver, &gorm.Config{Logger: gormlogger.Discard})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	previous := common.MainDatabaseType()
	common.SetMainDatabaseType(common.DatabaseType(dialect))
	t.Cleanup(func() { common.SetMainDatabaseType(previous) })
	require.NoError(t, db.Migrator().DropTable(&model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}, &model.InputAuditCase{}, &model.InputAuditDecision{}, &model.InputAuditPolicyRevision{}, &model.Option{}, &inputAuditReleasedUser{}))
	return db
}

// Representative user columns verified against v1.0.0-rc.51 (unchanged
// since rc.42). The released GORM/dialect versions are also unchanged.
type inputAuditReleasedUser struct {
	Id       int
	Username string `gorm:"unique;index"`
	Password string `gorm:"not null"`
}

func (inputAuditReleasedUser) TableName() string { return "users" }

// The input_audits schema deployed before conversation threads.
type inputAuditDeployedAudit struct {
	ReviewAttemptedAt int64  `gorm:"index"`
	Id                int64  `gorm:"index:idx_input_audit_time_id,priority:2"`
	UserId            int    `gorm:"uniqueIndex:idx_input_audit_user_hash,priority:1;index:idx_input_audit_user_time,priority:1"`
	EvidenceState     string `gorm:"type:varchar(32)"`
	InputHash         string `gorm:"type:varchar(64)"`
	ContentHash       string `gorm:"type:varchar(64);uniqueIndex:idx_input_audit_user_hash,priority:2"`
	CreatedAt         int64  `gorm:"index:idx_input_audit_time_id,priority:1;index:idx_input_audit_user_time,priority:2"`
	Username          string `gorm:"type:varchar(64)"`
	TokenId           int
	Model             string `gorm:"type:varchar(255)"`
	RequestId         string `gorm:"type:varchar(64)"`
	Route             string `gorm:"type:varchar(255)"`
	Ip                string `gorm:"type:varchar(64)"`
	Content           string `gorm:"type:text"`
	ContentChars      int
	Truncated         bool
}

func (inputAuditDeployedAudit) TableName() string { return "input_audits" }

// inputAuditCapture submits one relay request to the recorder.
func inputAuditCapture(recorder *service.InputAuditRecorder, userID int, requestID string, request any) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	common.SetContextKey(c, constant.ContextKeyUserId, userID)
	c.Set(common.RequestIdKey, requestID)
	recorder.Capture(c, request)
}

// inputAuditDocument loads a stored request with the full conversation it submitted.
func inputAuditDocument(t *testing.T, db *gorm.DB, requestID string) (model.InputAudit, model.InputAuditEvidenceDocument) {
	t.Helper()
	var audit model.InputAudit
	require.NoError(t, db.Where("request_id = ?", requestID).First(&audit).Error)
	document, err := model.InputAuditRequestDocument(db, audit, 1<<20, false)
	require.NoError(t, err)
	return audit, document
}

func BenchmarkInputAuditCapture(b *testing.B) {
	for _, tc := range []struct {
		name    string
		enabled bool
		text    string
	}{
		{"disabled", false, strings.Repeat("审计内容", 4096)},
		{"duplicate_short", true, strings.Repeat("审计内容", 128)},
		{"duplicate_long", true, strings.Repeat("审计内容", 4096)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			db := inputAuditTestDB(b, "sqlite")
			require.NoError(b, db.AutoMigrate(&model.Option{}, &model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}, &model.InputAuditCase{}, &model.InputAuditDecision{}, &model.InputAuditPolicyRevision{}))
			r, err := service.NewInputAuditRecorder(db)
			require.NoError(b, err)
			settings := model.DefaultInputAuditSettings()
			settings.Enabled = tc.enabled
			require.NoError(b, r.UpdateSettings(context.Background(), settings))
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
			common.SetContextKey(c, constant.ContextKeyUserId, 1)
			request := &dto.GeneralOpenAIRequest{Messages: []dto.Message{{Role: "user", Content: tc.text}, {Role: "tool", Content: "tool result excluded"}}}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				r.Capture(c, request)
			}
		})
	}
}

func TestInputAuditDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			db := inputAuditTestDB(t, dialect)
			versionQuery := "SELECT sqlite_version()"
			if dialect != "sqlite" {
				versionQuery = "SELECT version()"
			}
			var version string
			require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
			t.Logf("database version: %s", version)
			for _, upgrade := range []bool{false, true} {
				t.Run(fmt.Sprintf("upgrade_%v", upgrade), func(t *testing.T) {
					require.NoError(t, db.Migrator().DropTable(&model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}, &model.InputAuditCase{}, &model.InputAuditDecision{}, &model.InputAuditPolicyRevision{}, &model.Option{}, &inputAuditReleasedUser{}))
					if upgrade {
						// The options schema matches the released v1.0.0-rc.42 schema.
						// The new feature must preserve existing options and their primary key.
						require.NoError(t, db.AutoMigrate(&model.Option{}, &inputAuditReleasedUser{}))
						require.NoError(t, db.Create(&model.Option{Key: "ExistingSetting", Value: "keep me"}).Error)
						require.NoError(t, db.Create(&inputAuditReleasedUser{Username: "existing-user", Password: "fixture"}).Error)
					}
					for range 2 {
						require.NoError(t, db.AutoMigrate(&model.Option{}, &model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}, &model.InputAuditCase{}, &model.InputAuditDecision{}, &model.InputAuditPolicyRevision{}))
					}
					if upgrade {
						var option model.Option
						require.NoError(t, db.Where(&model.Option{Key: "ExistingSetting"}).First(&option).Error)
						assert.Equal(t, "keep me", option.Value)
						assert.Error(t, db.Create(&model.Option{Key: "ExistingSetting", Value: "duplicate"}).Error)
						var user inputAuditReleasedUser
						require.NoError(t, db.Where("username = ?", "existing-user").First(&user).Error)
						assert.Equal(t, "fixture", user.Password)
						assert.Error(t, db.Create(&inputAuditReleasedUser{Username: "existing-user", Password: "duplicate"}).Error)
					}
					settings, err := model.LoadInputAuditSettings(db)
					require.NoError(t, err)
					assert.False(t, settings.Enabled)
					settings.Enabled = true
					settings.RetentionDays = 1
					settings.MaxRecords = 100
					require.NoError(t, model.SaveInputAuditSettings(db, settings))
					now := time.Now().Unix()
					rows := []model.InputAudit{{UserId: 1, ContentHash: "same", CreatedAt: now, Content: "first", RequestId: "first-request"}, {UserId: 1, ContentHash: "same", CreatedAt: now, Content: "duplicate"}, {UserId: 2, ContentHash: "same", CreatedAt: now, Content: "another user"}}
					require.NoError(t, model.PersistInputAudits(db, rows, now))
					require.NoError(t, model.PersistInputAudits(db, rows, now))
					found, total, err := model.QueryInputAudits(db, model.InputAuditFilter{}, 0, 100)
					require.NoError(t, err)
					assert.EqualValues(t, 2, total)
					assert.Len(t, found, 2)
					found, total, err = model.QueryInputAudits(db, model.InputAuditFilter{UserId: 1, RequestId: "first-request", Start: now, End: now}, 0, 20)
					require.NoError(t, err)
					require.Len(t, found, 1)
					assert.EqualValues(t, 1, total)
					assert.Equal(t, "first", found[0].Content)
					// Expiry removes the unique key, so the same input can be saved again.
					require.NoError(t, db.Model(&model.InputAudit{}).Where("user_id = ?", 1).Update("created_at", now-86401).Error)
					require.NoError(t, model.PersistInputAudits(db, rows[:1], now))
					found, _, err = model.QueryInputAudits(db, model.InputAuditFilter{UserId: 1}, 0, 20)
					require.NoError(t, err)
					require.Len(t, found, 1)
					assert.Equal(t, now, found[0].CreatedAt)
					unicodeEntry := service.ExtractInputAudit(&dto.GeneralOpenAIRequest{Prompt: "审计\x00🙂"}, settings.MaxChars)
					require.NotNil(t, unicodeEntry)
					unicodeEntry.UserId = 3
					unicodeEntry.CreatedAt = now
					require.NoError(t, model.PersistInputAudits(db, []model.InputAudit{*unicodeEntry}, now))
					// Restart migration with saved Unicode content and unique keys.
					for range 2 {
						require.NoError(t, db.AutoMigrate(&model.Option{}, &model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}, &model.InputAuditCase{}, &model.InputAuditDecision{}, &model.InputAuditPolicyRevision{}))
					}
					found, total, err = model.QueryInputAudits(db, model.InputAuditFilter{UserId: 3}, 0, 20)
					require.NoError(t, err)
					assert.EqualValues(t, 1, total)
					require.Len(t, found, 1)
					assert.Equal(t, "审计␀🙂", found[0].Content)
					assert.Equal(t, unicodeEntry.ContentHash, found[0].ContentHash)
					assert.Error(t, db.Create(unicodeEntry).Error)
					for i := range 110 {
						rows = append(rows, model.InputAudit{UserId: 1, ContentHash: fmt.Sprintf("unique-%d", i), CreatedAt: now, Content: fmt.Sprint(i)})
					}
					require.NoError(t, model.PersistInputAudits(db, rows, now))
					found, total, err = model.QueryInputAudits(db, model.InputAuditFilter{}, 0, 10)
					require.NoError(t, err)
					assert.EqualValues(t, 100, total)
					require.Len(t, found, 10)
					assert.Equal(t, "109", found[0].Content)
					// A delayed batch must not replace newer received inputs just
					// because it acquired a later database ID.
					require.NoError(t, model.PersistInputAudits(db, []model.InputAudit{{UserId: 1, ContentHash: "late-write", CreatedAt: now - 10, RequestId: "late-write", Content: "older input"}}, now))
					_, total, err = model.QueryInputAudits(db, model.InputAuditFilter{RequestId: "late-write"}, 0, 10)
					require.NoError(t, err)
					assert.Zero(t, total)
					settings.Enabled = false
					require.NoError(t, model.SaveInputAuditSettings(db, settings))
					require.NoError(t, model.PersistInputAudits(db, []model.InputAudit{{UserId: 1, ContentHash: "disabled", CreatedAt: now, Content: "must not save"}}, now))
					_, total, err = model.QueryInputAudits(db, model.InputAuditFilter{RequestId: "first-request"}, 0, 10)
					require.NoError(t, err)
					assert.Zero(t, total) // First record was removed by the rolling cap.
					var count int64
					require.NoError(t, db.Model(&model.InputAudit{}).Where("content_hash = ?", "disabled").Count(&count).Error)
					assert.Zero(t, count)
				})
			}
		})
	}
}

func TestInputAuditRecorderDrainsOnShutdown(t *testing.T) {
	db := inputAuditTestDB(t, "sqlite")
	require.NoError(t, db.AutoMigrate(&model.Option{}, &model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}, &model.InputAuditCase{}, &model.InputAuditDecision{}, &model.InputAuditPolicyRevision{}))
	r, err := service.NewInputAuditRecorder(db)
	require.NoError(t, err)
	settings := model.DefaultInputAuditSettings()
	settings.Enabled = true
	require.NoError(t, r.UpdateSettings(context.Background(), settings))
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	common.SetContextKey(c, constant.ContextKeyUserId, 1)
	r.Capture(c, &dto.GeneralOpenAIRequest{Messages: []dto.Message{{Role: "user", Content: "pending input"}}})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r.Run(ctx)
	found, total, err := model.QueryInputAudits(db, model.InputAuditFilter{}, 0, 20)
	require.NoError(t, err)
	assert.EqualValues(t, 1, total)
	require.Len(t, found, 1)
	assert.Equal(t, "pending input", found[0].Content)
}

func TestInputAuditKeywordDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			db := inputAuditTestDB(t, dialect)
			require.NoError(t, db.AutoMigrate(&model.InputAudit{}))
			rows := []model.InputAudit{
				{UserId: 1, ContentHash: "one", Content: "中文审计 Hello 100%_! C:\\audit 'quoted'", CreatedAt: 10, RequestId: "one"},
				{UserId: 2, ContentHash: "two", Content: "中文审计 HELLO 100abcX", CreatedAt: 20, RequestId: "two"},
				{UserId: 1, ContentHash: "three", Content: "正常消息", CreatedAt: 30, RequestId: "three"},
			}
			require.NoError(t, db.Create(&rows).Error)
			for _, tc := range []struct {
				name   string
				filter model.InputAuditFilter
				offset int
				limit  int
				want   []string
				total  int64
			}{
				{"Chinese substring", model.InputAuditFilter{Keyword: "文审"}, 0, 10, []string{"two", "one"}, 2},
				{"ASCII case and pagination", model.InputAuditFilter{Keyword: "hElLo"}, 1, 1, []string{"one"}, 2},
				{"combined filters", model.InputAuditFilter{Keyword: "审计", UserId: 1, RequestId: "one", Start: 10, End: 10}, 0, 10, []string{"one"}, 1},
				{"excluded by time", model.InputAuditFilter{Keyword: "审计", Start: 21}, 0, 10, []string{}, 0},
				{"literal percent", model.InputAuditFilter{Keyword: "100%"}, 0, 10, []string{"one"}, 1},
				{"literal underscore", model.InputAuditFilter{Keyword: "_"}, 0, 10, []string{"one"}, 1},
				{"literal escape", model.InputAuditFilter{Keyword: "!"}, 0, 10, []string{"one"}, 1},
				{"literal backslash", model.InputAuditFilter{Keyword: "C:\\audit"}, 0, 10, []string{"one"}, 1},
				{"literal quote", model.InputAuditFilter{Keyword: "'quoted'"}, 0, 10, []string{"one"}, 1},
				{"SQL text is data", model.InputAuditFilter{Keyword: "' OR 1=1 --"}, 0, 10, []string{}, 0},
				{"no match", model.InputAuditFilter{Keyword: "不存在"}, 0, 10, []string{}, 0},
				{"empty keyword", model.InputAuditFilter{}, 0, 10, []string{"three", "two", "one"}, 3},
			} {
				t.Run(tc.name, func(t *testing.T) {
					found, total, err := model.QueryInputAudits(db, tc.filter, tc.offset, tc.limit)
					require.NoError(t, err)
					ids := make([]string, 0, len(found))
					for _, row := range found {
						ids = append(ids, row.RequestId)
					}
					assert.Equal(t, tc.want, ids)
					assert.Equal(t, tc.total, total)
				})
			}
		})
	}
}

func TestInputAuditRecorderDeduplicationFailureAndOverflow(t *testing.T) {
	db := inputAuditTestDB(t, "sqlite")
	require.NoError(t, db.AutoMigrate(&model.Option{}, &model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}, &model.InputAuditCase{}, &model.InputAuditDecision{}, &model.InputAuditPolicyRevision{}))
	r, err := service.NewInputAuditRecorder(db)
	require.NoError(t, err)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	common.SetContextKey(c, constant.ContextKeyUserId, 1)
	request := &dto.GeneralOpenAIRequest{Messages: []dto.Message{{Role: "user", Content: "audit me"}}}
	r.Capture(c, request)
	assert.Zero(t, r.Status().Pending)
	settings := model.DefaultInputAuditSettings()
	settings.Enabled = true
	require.NoError(t, r.UpdateSettings(context.Background(), settings))
	r.Capture(c, request)
	r.Capture(c, request)
	assert.Equal(t, 1, r.Status().Pending)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	r.Flush(cancelled)
	assert.EqualValues(t, 1, r.Status().Dropped)
	r.Capture(c, request)
	assert.Equal(t, 1, r.Status().Pending)
	settings.Enabled = false
	require.NoError(t, r.UpdateSettings(context.Background(), settings))
	r.Flush(context.Background())
	settings.Enabled = true
	require.NoError(t, r.UpdateSettings(context.Background(), settings))
	r.Capture(c, request)
	assert.Equal(t, 1, r.Status().Pending)
	r.Flush(context.Background())
	found, total, err := model.QueryInputAudits(db, model.InputAuditFilter{}, 0, 10)
	require.NoError(t, err)
	assert.EqualValues(t, 1, total)
	require.Len(t, found, 1)
	assert.Equal(t, "audit me", found[0].Content)
	for i := range 1025 {
		c.Set(common.RequestIdKey, fmt.Sprintf("overflow-%d", i))
		r.Capture(c, &dto.GeneralOpenAIRequest{Messages: []dto.Message{{Role: "user", Content: fmt.Sprintf("input-%d", i)}}})
	}
	assert.Equal(t, 1024, r.Status().Pending)
	assert.EqualValues(t, 2, r.Status().Dropped)
}

func TestInputAuditAPIRequiresRootAndValidFilters(t *testing.T) {
	user, legacyToken := setupAccessTokenAudit(t)
	require.NoError(t, model.DB.AutoMigrate(&model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}, &model.InputAuditCase{}, &model.InputAuditDecision{}, &model.InputAuditPolicyRevision{}))
	_, token := createAccessTokenTestSession(t, user.Id, "input-audit-session")
	router := gin.New()
	router.GET("/api/input-audit", middleware.RootAuth(), GetInputAudits)
	router.GET("/api/input-audit/status", middleware.RootAuth(), GetInputAuditStatus)
	router.GET("/api/input-audit/matches", middleware.RootAuth(), GetInputAuditMatches)
	router.GET("/api/input-audit/matches/:match_id", middleware.RootAuth(), GetInputAuditMatch)
	router.POST("/api/input-audit/matches/:match_id/decision", middleware.RootAuth(), DecideInputAuditMatch)
	router.PUT("/api/input-audit/settings", middleware.RootAuth(), UpdateInputAuditSettings)
	router.GET("/api/input-audit/allowlist", middleware.RootAuth(), GetInputAuditAllowlist)
	router.PUT("/api/input-audit/allowlist", middleware.RootAuth(), UpdateInputAuditAllowlist)
	router.GET("/api/input-audit/allowlist/history", middleware.RootAuth(), GetInputAuditAllowlistHistory)
	router.GET("/api/input-audit/:audit_id/transcript", middleware.RootAuth(), GetInputAuditTranscript)
	router.GET("/api/input-audit/cases", middleware.RootAuth(), GetInputAuditCases)
	router.POST("/api/input-audit/cases", middleware.RootAuth(), CreateInputAuditCase)
	router.GET("/api/input-audit/cases/export", middleware.RootAuth(), ExportInputAuditLabels)
	router.GET("/api/input-audit/cases/:case_id", middleware.RootAuth(), GetInputAuditCase)
	router.POST("/api/input-audit/cases/:case_id/decisions", middleware.RootAuth(), DecideInputAuditCase)
	request := httptest.NewRequest(http.MethodGet, "/api/input-audit", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	assert.Equal(t, http.StatusForbidden, response.Code)
	require.NoError(t, model.DB.Model(user).Update("role", common.RoleRootUser).Error)
	for _, path := range []string{"/api/input-audit?user_id=-1", "/api/input-audit?page_size=-1", "/api/input-audit?start_timestamp=10&end_timestamp=9", "/api/input-audit?keyword=" + url.QueryEscape(strings.Repeat("审", 257)), "/api/input-audit?keyword=%FF", "/api/input-audit?keyword=%00"} {
		request = httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("Authorization", "Bearer "+token)
		response = httptest.NewRecorder()
		router.ServeHTTP(response, request)
		assert.Equal(t, http.StatusBadRequest, response.Code)
	}
	request = httptest.NewRequest(http.MethodGet, "/api/input-audit", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	assert.Equal(t, http.StatusOK, response.Code)
	require.NoError(t, model.DB.Create(&[]model.InputAudit{
		{UserId: user.Id, ContentHash: "matching", Content: "中文审计", CreatedAt: 10},
		{UserId: user.Id, ContentHash: "other", Content: "正常内容", CreatedAt: 10},
	}).Error)
	request = httptest.NewRequest(http.MethodGet, "/api/input-audit?keyword="+url.QueryEscape(" 审计 "), nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	require.Equal(t, http.StatusOK, response.Code)
	var result struct {
		Success bool `json:"success"`
		Data    struct {
			Items []model.InputAudit `json:"items"`
			Total int64              `json:"total"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
	assert.True(t, result.Success)
	assert.EqualValues(t, 1, result.Data.Total)
	require.Len(t, result.Data.Items, 1)
	assert.Equal(t, "中文审计", result.Data.Items[0].Content)

	// Message bodies and collection controls are restricted to browser sessions,
	// even when the token owner is root and has broad API grants.
	previousRetireAt := model.LegacyAccessTokenRetireAt()
	t.Cleanup(func() { setLegacyAccessTokenRetireAt(t, previousRetireAt) })
	setLegacyAccessTokenRetireAt(t, time.Now().Unix()+3600)
	scopedToken, _ := createScopedAccessToken(t, user.Id, time.Now().Unix()+3600, "log:read", "system:write")
	for _, credential := range []string{legacyToken, scopedToken} {
		for _, route := range []struct{ method, path string }{
			{http.MethodGet, "/api/input-audit"},
			{http.MethodGet, "/api/input-audit/status"},
			{http.MethodGet, "/api/input-audit/matches"},
			{http.MethodGet, "/api/input-audit/matches/1"},
			{http.MethodPost, "/api/input-audit/matches/1/decision"},
			{http.MethodPut, "/api/input-audit/settings"},
			{http.MethodGet, "/api/input-audit/allowlist"},
			{http.MethodPut, "/api/input-audit/allowlist"},
			{http.MethodGet, "/api/input-audit/allowlist/history"},
			{http.MethodGet, "/api/input-audit/1/transcript"},
			{http.MethodGet, "/api/input-audit/cases"},
			{http.MethodPost, "/api/input-audit/cases"},
			{http.MethodGet, "/api/input-audit/cases/export"},
			{http.MethodGet, "/api/input-audit/cases/1"},
			{http.MethodPost, "/api/input-audit/cases/1/decisions"},
		} {
			request = httptest.NewRequest(route.method, route.path, nil)
			request.Header.Set("Authorization", "Bearer "+credential)
			response = httptest.NewRecorder()
			router.ServeHTTP(response, request)
			assert.Equal(t, http.StatusForbidden, response.Code)
			assert.Contains(t, response.Body.String(), "AUTH_SESSION_REQUIRED")
		}
	}
	for _, updates := range []map[string]any{
		{"expires_at": time.Now().Unix() - 1},
		{"expires_at": time.Now().Unix() + 3600, "status": model.UserSessionStatusRevoked},
	} {
		require.NoError(t, model.DB.Model(&model.UserSession{}).Where("sid = ?", "input-audit-session").Updates(updates).Error)
		request = httptest.NewRequest(http.MethodGet, "/api/input-audit", nil)
		request.Header.Set("Authorization", "Bearer "+token)
		response = httptest.NewRecorder()
		router.ServeHTTP(response, request)
		assert.Equal(t, http.StatusUnauthorized, response.Code)
		for _, path := range []string{"/api/input-audit/1/transcript", "/api/input-audit/cases", "/api/input-audit/cases/export", "/api/input-audit/allowlist"} {
			request = httptest.NewRequest("GET", path, nil)
			request.Header.Set("Authorization", "Bearer "+token)
			response = httptest.NewRecorder()
			router.ServeHTTP(response, request)
			assert.Equal(t, http.StatusUnauthorized, response.Code)
		}
	}
}

func TestInputAuditAllowlistDatabaseMatrix(t *testing.T) {
	require.NoError(t, i18n.Init())
	common.OptionMapRWMutex.Lock()
	previousOptions := common.OptionMap
	common.OptionMap = map[string]string{}
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		common.OptionMap = previousOptions
		common.OptionMapRWMutex.Unlock()
	})
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			db := inputAuditTestDB(t, dialect, filepath.Join(t.TempDir(), "audit.db")+"?_pragma=busy_timeout(30000)&_pragma=journal_mode(WAL)&_txlock=immediate")
			versionQuery := "SELECT version()"
			if dialect == "sqlite" {
				versionQuery = "SELECT sqlite_version()"
			}
			var databaseVersion string
			require.NoError(t, db.Raw(versionQuery).Scan(&databaseVersion).Error)
			t.Logf("%s version: %s", dialect, databaseVersion)

			require.NoError(t, db.AutoMigrate(&model.Option{}, &model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}, &model.InputAuditCase{}, &model.InputAuditDecision{}, &model.InputAuditPolicyRevision{}))
			oldDB := model.DB
			model.DB = db
			t.Cleanup(func() { model.DB = oldDB })
			previousInstances, err := common.Marshal(request_plugin_setting.GetInstances())
			require.NoError(t, err)
			previousAllowlist, err := common.Marshal(request_plugin_setting.GetAllowlist())
			require.NoError(t, err)
			t.Cleanup(func() {
				require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{request_plugin_setting.InstancesOption: string(previousInstances), request_plugin_setting.AllowlistOption: string(previousAllowlist)}))
			})
			filter, err := jsplugin.DefaultRegistry.Register(`export const meta = {apiVersion:1,key:"custom-filter",name:"Filter test",requiredCapabilities:["user-allowlist@1"],version:"1.0.0",author:{name:"Test"}}; export function ingress(){return {action:"reject",code:"test.filter"}}; export function reply(){return {action:"stop",code:"test.reply"}}`, jsplugin.Options{})
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, jsplugin.DefaultRegistry.Unregister(filter.Meta.Key)) })
			other, err := jsplugin.DefaultRegistry.Register(`export const meta = {apiVersion:1,key:"audit-other",name:"Other guard",version:"1.0.0",author:{name:"Test"}}; export function ingress(){return {action:"reject",code:"test.other"}}`, jsplugin.Options{})
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, jsplugin.DefaultRegistry.Unregister(other.Meta.Key)) })
			require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{request_plugin_setting.InstancesOption: `[{"id":"filter","name":"Filter","plugin":"custom-filter","enabled":true,"global":true},{"id":"other","name":"Other","plugin":"audit-other","enabled":true,"global":true}]`}))
			require.NoError(t, service.StartInputAuditRecorder())
			recorder := service.CurrentInputAuditRecorder()
			t.Cleanup(func() { service.StopInputAuditRecorder(context.Background()) })
			settings := model.DefaultInputAuditSettings()
			settings.Enabled = true
			require.NoError(t, recorder.UpdateSettings(context.Background(), settings))
			policy := request_plugin_setting.Allowlist{Version: 1, Entries: []request_plugin_setting.AllowlistEntry{{ID: "approved", UserID: 7, Instances: []string{"filter", "other"}, Reason: "Test account", ExpiresAt: time.Now().Unix() + 3600}}}
			require.NoError(t, model.SaveInputAuditAllowlist(db, policy))
			loaded, err := model.LoadInputAuditAllowlist(db)
			require.NoError(t, err)
			assert.Equal(t, policy, loaded)
			assert.ErrorIs(t, model.SaveInputAuditAllowlist(db, policy), model.ErrInputAuditConflict)
			for _, tc := range []struct {
				user int
				code string
			}{{7, "test.other"}, {8, "test.filter"}} {
				response := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(response)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"test-model","messages":[{"role":"user","content":"original audited text"}]}`))
				c.Request.Header.Set("Content-Type", "application/json")
				common.SetContextKey(c, constant.ContextKeyUserId, tc.user)
				common.SetContextKey(c, constant.ContextKeyOriginalModel, "test-model")
				recorder.Capture(c, &dto.GeneralOpenAIRequest{Messages: []dto.Message{{Role: "user", Content: "original audited text"}}})
				steps, _, apiErr := requestplugin.Ingress(c, types.RelayFormatOpenAI)
				require.NotNil(t, apiErr)
				assert.Contains(t, apiErr.Error(), tc.code)
				if tc.user == 7 {
					require.NotEmpty(t, steps)
					assert.Equal(t, "bypass", steps[0].Action)
					assert.Equal(t, "approved", steps[0].ExemptionID)
				}
			}
			recorder.Flush(context.Background())
			rows, total, err := model.QueryInputAudits(db, model.InputAuditFilter{UserId: 7}, 0, 20)
			require.NoError(t, err)
			assert.EqualValues(t, 1, total)
			require.Len(t, rows, 1)
			assert.Equal(t, "original audited text", rows[0].Content)
			assert.Nil(t, policy.Match(7, "filter", true, policy.Entries[0].ExpiresAt))
			require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{request_plugin_setting.InstancesOption: `[{"id":"filter","name":"Filter","plugin":"custom-filter","enabled":true,"global":true}]`}))
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"test","messages":[{"role":"user","content":"input"}]}`))
			c.Request.Header.Set("Content-Type", "application/json")
			common.SetContextKey(c, constant.ContextKeyUserId, 7)
			_, _, apiErr := requestplugin.Ingress(c, types.RelayFormatOpenAI)
			require.Nil(t, apiErr)
			info := &relaycommon.RelayInfo{OriginModelName: "test", RelayMode: relayconstant.RelayModeChatCompletions}
			finish := requestplugin.Reply(c, types.RelayFormatOpenAI, info)
			c.Writer.Header().Set("Content-Type", "application/json")
			_, err = c.Writer.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"unfiltered reply"}}]}`))
			require.NoError(t, err)
			finish()
			assert.Contains(t, fmt.Sprint(info.RequestPluginSteps), "bypass")
			dry := requestplugin.DryRun(context.Background(), requestplugin.DryRunInput{Format: "openai", Path: "/v1/chat/completions", Model: "test", User: jsplugin.TransformUser{ID: 7}, Body: []byte(`{"model":"test","messages":[{"role":"user","content":"input"}]}`)})
			require.NotNil(t, dry.Rejected)
			assert.Equal(t, "test.filter", dry.Rejected.Code)

			t.Run("self service", func(t *testing.T) {
				require.NoError(t, db.AutoMigrate(&model.User{}, &model.FilterExemption{}, &model.FilterExemptionBan{}, &model.AuditLog{}))
				previousLogDB, previousKind, previousRedis := model.LOG_DB, common.LogDatabaseType(), common.RedisEnabled
				model.LOG_DB = db
				common.SetLogDatabaseType(common.DatabaseType(dialect))
				common.RedisEnabled = false
				t.Cleanup(func() {
					model.LOG_DB = previousLogDB
					common.SetLogDatabaseType(previousKind)
					common.RedisEnabled = previousRedis
				})
				user := model.User{Username: "grant-user", Group: "default", Status: common.UserStatusEnabled}
				require.NoError(t, db.Create(&user).Error)
				choices := filterInstanceChoices()
				rule := model.FilterTemplate{ID: "private-template", Name: "Internal filter policy", Period: "week", Timezone: "Asia/Shanghai", Instances: []string{"filter"}, MaxCount: 2, TotalMinutes: 12, MinMinutes: 3, MaxMinutes: 9}
				policy := model.FilterPolicy{Enabled: true, Templates: []model.FilterTemplate{rule}}
				require.NoError(t, model.SaveFilterPolicy(db, policy, choices, 99))
				assert.ErrorIs(t, model.SaveFilterPolicy(db, policy, choices, 99), model.ErrInputAuditConflict)
				reason := "Temporary access for integration testing"
				assert.ErrorIs(t, model.ApplyFilterExemption(db, user.Id, 8, reason, choices), model.ErrExemptionUnavailable)
				require.NoError(t, db.Create(&model.Option{Key: "SidebarModulesAdmin", Value: `{"personal":{"enabled":true,"filter_exemption":true}}`}).Error)
				assert.ErrorIs(t, model.ApplyFilterExemption(db, user.Id, 8, " short ", choices), model.ErrInvalidExemption)
				pool, err := db.DB()
				require.NoError(t, err)
				pool.SetMaxOpenConns(6)
				var group sync.WaitGroup
				var approved atomic.Int32
				start := make(chan struct{})
				for range 4 {
					group.Go(func() {
						<-start
						if model.ApplyFilterExemption(db, user.Id, 8, reason, choices) == nil {
							approved.Add(1)
						}
					})
				}
				close(start)
				group.Wait()
				require.EqualValues(t, 1, approved.Load())
				status, err := model.UserExemptionStatus(db, user.Id)
				require.NoError(t, err)
				require.Equal(t, "active", status.State)
				assert.Equal(t, 1, status.RemainingCount)
				assert.Equal(t, 4, status.RemainingMinutes)
				expired, err := model.ActiveFilterExemption(db, user.Id, status.ExpiresAt)
				require.NoError(t, err)
				assert.Zero(t, expired.ID)
				auditingOff := settings
				auditingOff.Enabled = false
				require.NoError(t, recorder.UpdateSettings(context.Background(), auditingOff))
				unaudited, err := model.ActiveFilterExemption(db, user.Id, time.Now().Unix())
				require.NoError(t, err)
				assert.Zero(t, unaudited.ID)
				require.NoError(t, recorder.UpdateSettings(context.Background(), settings))
				ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
				ctx.Request = httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"test","messages":[{"role":"user","content":"input"}]}`))
				ctx.Request.Header.Set("Content-Type", "application/json")
				common.SetContextKey(ctx, constant.ContextKeyUserId, user.Id)
				_, _, unauditedErr := requestplugin.Ingress(ctx, types.RelayFormatOpenAI)
				require.NotNil(t, unauditedErr)
				ctx, _ = gin.CreateTestContext(httptest.NewRecorder())
				ctx.Request = httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"test","messages":[{"role":"user","content":"input"}]}`))
				ctx.Request.Header.Set("Content-Type", "application/json")
				common.SetContextKey(ctx, constant.ContextKeyUserId, user.Id)
				recorder.Capture(ctx, &dto.GeneralOpenAIRequest{Messages: []dto.Message{{Role: "user", Content: "input"}}})
				steps, public, apiErr := requestplugin.Ingress(ctx, types.RelayFormatOpenAI)
				require.Nil(t, apiErr)
				require.Len(t, steps, 1)
				assert.Equal(t, "self_service", steps[0].ExemptionSource)
				assert.Empty(t, public)
				info := &relaycommon.RelayInfo{OriginModelName: "test", RelayMode: relayconstant.RelayModeChatCompletions}
				finish := requestplugin.Reply(ctx, types.RelayFormatOpenAI, info)
				ctx.Writer.Header().Set("Content-Type", "application/json")
				_, err = ctx.Writer.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"allowed"}}]}`))
				require.NoError(t, err)
				finish()
				require.NotEmpty(t, info.RequestPluginSteps)
				assert.Equal(t, "self_service", info.RequestPluginSteps[0].ExemptionSource)
				assert.Empty(t, info.RequestPluginRecord)
				response := httptest.NewRecorder()
				ctx, _ = gin.CreateTestContext(response)
				ctx.Request = httptest.NewRequest("GET", "/records?user_id=999", nil)
				ctx.Set("id", user.Id)
				ListExemptions(false)(ctx)
				require.Equal(t, 200, response.Code)
				assert.Contains(t, response.Body.String(), reason)
				for _, private := range []string{"instances", "template", "private-template", "policy_version", "end_reason"} {
					assert.NotContains(t, response.Body.String(), private)
				}
				assert.ErrorIs(t, model.EndFilterExemption(db, status.ActiveID, user.Id+1, user.Id+1, ""), model.ErrExemptionUnavailable)
				admin := gin.New()
				admin.Use(func(ctx *gin.Context) { ctx.Set("id", user.Id); ctx.Set("role", common.RoleRootUser) })
				admin.DELETE("/records/:id", DeleteExemptionRecord)
				remove := httptest.NewRequest("DELETE", fmt.Sprintf("/records/%d", status.ActiveID), nil)
				response = httptest.NewRecorder()
				admin.ServeHTTP(response, remove)
				require.Equal(t, 409, response.Code)
				require.NoError(t, model.EndFilterExemption(db, status.ActiveID, user.Id, user.Id, ""))
				response = httptest.NewRecorder()
				admin.ServeHTTP(response, remove)
				require.Equal(t, 200, response.Code)
				var deletion model.AuditLog
				require.NoError(t, db.Where("action = ?", "input_audit.exemption_deleted").First(&deletion).Error)
				assert.Equal(t, user.Id, deletion.UserId)
				for _, asAdmin := range []bool{false, true} {
					response = httptest.NewRecorder()
					ctx, _ = gin.CreateTestContext(response)
					ctx.Request = httptest.NewRequest("GET", "/records", nil)
					ctx.Set("id", user.Id)
					ListExemptions(asAdmin)(ctx)
					require.Equal(t, 200, response.Code)
					assert.Contains(t, response.Body.String(), `"total":0`)
					assert.NotContains(t, response.Body.String(), reason)
				}
				afterDelete, err := model.UserExemptionStatus(db, user.Id)
				require.NoError(t, err)
				assert.Positive(t, afterDelete.NextAt)
				assert.Equal(t, 1, afterDelete.RemainingCount)
				assert.Equal(t, 4, afterDelete.RemainingMinutes)
				assert.ErrorIs(t, model.ApplyFilterExemption(db, user.Id, 8, reason, choices), model.ErrExemptionLimit)
				require.NoError(t, model.ApplyFilterExemption(db, user.Id, 4, reason, choices))
				require.NoError(t, model.BanFilterExemptions(db, model.FilterExemptionBan{UserID: user.Id, Reason: "review", CreatedBy: 99}))
				grant, err := model.ActiveFilterExemption(db, user.Id, time.Now().Unix())
				require.NoError(t, err)
				assert.Zero(t, grant.ID)
				status, err = model.UserExemptionStatus(db, user.Id)
				require.NoError(t, err)
				assert.Equal(t, "banned", status.State)
				require.NoError(t, db.Delete(&model.FilterExemptionBan{}, user.Id).Error)
				status, err = model.UserExemptionStatus(db, user.Id)
				require.NoError(t, err)
				assert.Equal(t, "exhausted", status.State)
				assert.Zero(t, status.RemainingMinutes)

				past := time.Now().Add(-24 * time.Hour).Unix()
				oldGrant := model.FilterExemption{UserID: user.Id, State: "active", StartsAt: past, ExpiresAt: past + 600, Minutes: 10, Reason: "Historical maintenance"}
				require.NoError(t, db.Create(&oldGrant).Error)
				response = httptest.NewRecorder()
				admin.ServeHTTP(response, httptest.NewRequest("DELETE", fmt.Sprintf("/records/%d", oldGrant.ID), nil))
				require.Equal(t, 200, response.Code)
				audit := model.InputAudit{UserId: user.Id, CreatedAt: past + 30, Content: "Archived request", ContentHash: "archived", RequestId: "archived-request"}
				require.NoError(t, db.Create(&audit).Error)
				review, err := model.CreateInputAuditCase(db, audit.Id, user.Id, "Review archived request")
				require.NoError(t, err)
				snapshot, err := model.InputAuditCaseSnapshotOf(review)
				require.NoError(t, err)
				require.NotNil(t, snapshot.SelfExemption)
				assert.Equal(t, oldGrant.ID, snapshot.SelfExemption.ID)
				assert.Equal(t, oldGrant.Reason, snapshot.SelfExemption.Reason)
			})

			// A replacement without consent must run, despite an existing exemption.
			_, err = jsplugin.DefaultRegistry.Register(`export const meta={apiVersion:1,key:"custom-filter",name:"Filter",version:"2.0.0",author:{name:"Test"}}; export function ingress(){return {action:"reject",code:"test.filter"}}`, jsplugin.Options{})
			require.NoError(t, err)
			c, _ = gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"test","messages":[]}`))
			c.Request.Header.Set("Content-Type", "application/json")
			common.SetContextKey(c, constant.ContextKeyUserId, 7)
			_, _, apiErr = requestplugin.Ingress(c, types.RelayFormatOpenAI)
			require.NotNil(t, apiErr)
			assert.Contains(t, apiErr.Error(), "test.filter")

			// A listed exemption cannot hide a plugin that failed to load.
			require.NoError(t, jsplugin.DefaultRegistry.Unregister("custom-filter"))
			requestplugin.SetUnloadedPlugins(map[string]string{"custom-filter": "compile failed"})
			t.Cleanup(func() { requestplugin.SetUnloadedPlugins(nil) })
			c, _ = gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"test","messages":[]}`))
			c.Request.Header.Set("Content-Type", "application/json")
			common.SetContextKey(c, constant.ContextKeyUserId, 7)
			_, _, apiErr = requestplugin.Ingress(c, types.RelayFormatOpenAI)
			require.NotNil(t, apiErr)
			assert.Equal(t, types.ErrorCodeRequestPluginFailed, apiErr.GetErrorCode())
			requestplugin.SetUnloadedPlugins(nil)

			// Restore consent so the following revocation check exercises the policy.
			_, err = jsplugin.DefaultRegistry.Register(`export const meta={apiVersion:1,key:"custom-filter",name:"Filter",version:"3.0.0",author:{name:"Test"},requiredCapabilities:["user-allowlist@1"]}; export function ingress(){return {action:"reject",code:"test.filter"}}`, jsplugin.Options{})
			require.NoError(t, err)

			policy.Version, policy.Entries = 2, []request_plugin_setting.AllowlistEntry{}
			require.NoError(t, model.SaveInputAuditAllowlist(db, policy))
			assert.Nil(t, request_plugin_setting.GetAllowlist().Match(7, "filter", true, time.Now().Unix()))
			c, _ = gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"test","messages":[{"role":"user","content":"input"}]}`))
			common.SetContextKey(c, constant.ContextKeyUserId, 7)
			c.Request.Header.Set("Content-Type", "application/json")
			_, _, apiErr = requestplugin.Ingress(c, types.RelayFormatOpenAI)
			require.NotNil(t, apiErr)
			assert.Contains(t, apiErr.Error(), "test.filter")

		})
	}
}

func TestInputAuditRetainsOriginalBeforePluginRedactionAndRejection(t *testing.T) {
	require.NoError(t, i18n.Init())
	db := inputAuditTestDB(t, "sqlite")
	require.NoError(t, db.AutoMigrate(&model.Option{}, &model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}, &model.InputAuditCase{}, &model.InputAuditDecision{}, &model.InputAuditPolicyRevision{}))
	previousDB, previousErrorLog := model.DB, constant.ErrorLogEnabled
	previousInstances, err := common.Marshal(request_plugin_setting.GetInstances())
	require.NoError(t, err)
	model.DB, constant.ErrorLogEnabled = db, false
	t.Cleanup(func() {
		model.DB, constant.ErrorLogEnabled = previousDB, previousErrorLog
		require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{request_plugin_setting.InstancesOption: string(previousInstances)}))
	})
	require.NoError(t, service.StartInputAuditRecorder())
	recorder := service.CurrentInputAuditRecorder()
	settings := model.DefaultInputAuditSettings()
	settings.Enabled = true
	require.NoError(t, recorder.UpdateSettings(context.Background(), settings))
	t.Cleanup(func() {
		settings.Enabled = false
		require.NoError(t, recorder.UpdateSettings(context.Background(), settings))
		service.StopInputAuditRecorder(context.Background())
	})
	source := `export const meta = {apiVersion:1,key:"audit-retention",name:"Audit retention",version:"1.0.0",author:{name:"Test"}};
 export function ingress(ctx, req) {
  if (ctx.config.reject) return {action:"reject",code:"audit.blocked",message:req.body.messages[0].content};
  return {action:"continue",effects:[{type:"json.patch",ops:[{op:"replace",path:"/messages/0/content",value:"REDACTED"}]}]};
 }`
	plugin, err := jsplugin.DefaultRegistry.Register(source, jsplugin.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, jsplugin.DefaultRegistry.Unregister(plugin.Meta.Key)) })
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{request_plugin_setting.InstancesOption: `[{
 "id":"redact","name":"Redact","plugin":"audit-retention","enabled":true,"global":true,"config":{}},
 {"id":"reject","name":"Reject","plugin":"audit-retention","enabled":true,"global":true,"config":{"reject":true}}]`}))
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"audit-model","messages":[{"role":"user","content":"original evidence"}]}`))
	c.Request.Header.Set("Content-Type", "application/json")
	common.SetContextKey(c, constant.ContextKeyUserId, 55)
	common.SetContextKey(c, constant.ContextKeyOriginalModel, "audit-model")
	c.Set(common.RequestIdKey, "audit-request")
	Relay(c, types.RelayFormatOpenAI)
	assert.Equal(t, http.StatusBadRequest, response.Code)
	assert.Contains(t, response.Body.String(), "REDACTED")
	assert.NotContains(t, response.Body.String(), "original evidence")
	recorder.Flush(context.Background())
	found, total, err := model.QueryInputAudits(db, model.InputAuditFilter{}, 0, 20)
	require.NoError(t, err)
	assert.EqualValues(t, 1, total)
	require.Len(t, found, 1)
	assert.Equal(t, "original evidence", found[0].Content)
	document, readErr := model.InputAuditRequestDocument(db, found[0], 1<<20, false)
	require.NoError(t, readErr)
	assert.Equal(t, "conversation_transcript", document.Scope)
	require.Len(t, document.Messages, 1)
	assert.Equal(t, "original evidence", document.Messages[0].Text)
	assert.Equal(t, "audit-request", found[0].RequestId)
	assert.Equal(t, 55, found[0].UserId)
}

func TestInputAuditTranscriptProtocolCompleteness(t *testing.T) {
	db := inputAuditTestDB(t, "sqlite")
	require.NoError(t, db.AutoMigrate(&model.Option{}, &model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}, &model.InputAuditCase{}, &model.InputAuditDecision{}))
	recorder, err := service.NewInputAuditRecorder(db)
	require.NoError(t, err)
	settings := model.DefaultInputAuditSettings()
	settings.Enabled = true
	settings.EvidenceMaxChars = 1024
	require.NoError(t, recorder.UpdateSettings(t.Context(), settings))
	cases := []struct {
		name     string
		request  any
		complete bool
		want     string
	}{
		{"chat", &dto.GeneralOpenAIRequest{Messages: []dto.Message{{Role: "system", Content: "context"}, {Role: "user", Content: "原文\x00🙂"}}}, true, "原文\x00🙂"},
		{"claude", &dto.ClaudeRequest{System: "context", Messages: []dto.ClaudeMessage{{Role: "user", Content: "question"}}}, true, "question"},
		{"gemini", &dto.GeminiChatRequest{Contents: []dto.GeminiChatContent{{Role: "user", Parts: []dto.GeminiPart{{Text: "question"}}}}}, true, "question"},
		{"responses", &dto.OpenAIResponsesRequest{Instructions: []byte(`"context"`), Input: []byte(`[{"role":"user","content":[{"type":"input_text","text":"question"}]}]`)}, true, "question"},
		{"conversation context", &dto.OpenAIResponsesRequest{Conversation: []byte(`"conv_1"`), Input: []byte(`"question"`)}, false, "question"},
		{"external context", &dto.OpenAIResponsesRequest{PreviousResponseID: "external", Input: []byte(`"question"`)}, false, "question"},
		{"media omitted", &dto.GeneralOpenAIRequest{Messages: []dto.Message{{Role: "user", Content: []any{map[string]any{"type": "text", "text": "question"}, map[string]any{"type": "image_url", "image_url": "private-media"}}}}}, false, "question"},
		{"tool retained", &dto.GeneralOpenAIRequest{Messages: []dto.Message{{Role: "user", Content: "question"}, {Role: "tool", Content: "tool result"}}}, true, "tool result"},
		{"truncation", &dto.GeneralOpenAIRequest{Prompt: strings.Repeat("中", 2000)}, false, ""},
		// Long tool output is always an excerpt; only excerpts of conversation
		// text make the retained context incomplete.
		{"long tool output", &dto.OpenAIResponsesRequest{Input: []byte(`[{"type":"function_call_output","output":"` + strings.Repeat("x", 1<<20) + `"}]`)}, true, ""},
	}
	for i, tc := range cases {
		inputAuditCapture(recorder, i+1, tc.name, tc.request)
	}
	recorder.Flush(t.Context())
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			audit, document := inputAuditDocument(t, db, tc.name)
			assert.Equal(t, "retained", audit.EvidenceState)
			assert.Equal(t, tc.complete, document.Complete())
			encoded, err := common.Marshal(document)
			require.NoError(t, err)
			assert.NotContains(t, string(encoded), "private-media")
			require.NotEmpty(t, document.Messages)
			last := document.Messages[len(document.Messages)-1]
			switch tc.name {
			case "truncation":
				assert.LessOrEqual(t, utf8.RuneCountInString(last.Text), 1024)
				assert.Contains(t, last.Text, "[… omitted …]")
				assert.Equal(t, 2000, last.OriginalChars)
			case "long tool output":
				assert.Equal(t, "tool_result", last.Kind)
				assert.Equal(t, 1<<20, last.OriginalChars)
				assert.True(t, last.Truncated)
				assert.LessOrEqual(t, utf8.RuneCountInString(last.Text), 1024)
				assert.Equal(t, "[no user text in this request]", audit.Content)
			default:
				assert.Equal(t, tc.want, last.Text)
			}
		})
	}
}

func TestInputAuditEvidenceCasesDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			db := inputAuditTestDB(t, dialect)
			require.NoError(t, db.AutoMigrate(&model.Option{}, &model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}, &model.InputAuditCase{}, &model.InputAuditDecision{}, &model.InputAuditPolicyRevision{}))
			previousDB := model.DB
			model.DB = db
			t.Cleanup(func() { model.DB = previousDB })
			recorder, err := service.NewInputAuditRecorder(db)
			require.NoError(t, err)
			settings := model.DefaultInputAuditSettings()
			settings.Enabled = true
			settings.EvidenceMaxChars = 65536
			require.NoError(t, recorder.UpdateSettings(context.Background(), settings))
			// Same latest user input on different request events keeps distinct context evidence.
			original := "前文🙂引用" + strings.Repeat("中", 3000)
			for _, id := range []string{"first", "second"} {
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest("POST", "/v1/chat/completions", nil)
				common.SetContextKey(c, constant.ContextKeyUserId, 7)
				c.Set(common.RequestIdKey, id)
				recorder.Capture(c, &dto.GeneralOpenAIRequest{Messages: []dto.Message{{Role: "assistant", Content: id}, {Role: "user", Content: original}}})
			}
			recorder.Flush(context.Background())
			var threads int64
			require.NoError(t, db.Model(&model.InputAuditThread{}).Count(&threads).Error)
			assert.EqualValues(t, 2, threads)
			_, hydrated := inputAuditDocument(t, db, "first")
			require.Len(t, hydrated.Messages, 2)
			assert.Equal(t, "first", hydrated.Messages[0].Text)
			assert.Equal(t, original, hydrated.Messages[1].Text)
			rows, _, err := model.QueryInputAudits(db, model.InputAuditFilter{}, 0, 20)
			require.NoError(t, err)
			require.Len(t, rows, 2)
			review, err := model.CreateInputAuditCase(db, rows[0].Id, 100, "Review original evidence")
			require.NoError(t, err)
			snapshot, err := model.InputAuditCaseSnapshotOf(review)
			require.NoError(t, err)
			assert.True(t, snapshot.Document.Complete())
			assert.Equal(t, original, snapshot.Document.Messages[1].Text)
			quote := []model.InputAuditEvidenceReference{{MessageIndex: 1, Quote: "🙂引用", Start: 999, End: 999}}
			assert.Error(t, model.DecideInputAuditCase(db, review.Id, 1, 100, "confirmed", "fraud", "fabricated", []model.InputAuditEvidenceReference{{MessageIndex: 1, Quote: "invented"}}))
			require.NoError(t, model.DecideInputAuditCase(db, review.Id, 1, 100, "confirmed", "fraud", "Verified exact evidence", quote))
			assert.ErrorIs(t, model.DecideInputAuditCase(db, review.Id, 1, 101, "dismissed", "fraud", "stale review", nil), model.ErrInputAuditConflict)
			require.NoError(t, model.DecideInputAuditCase(db, review.Id, 2, 101, "appeal_review", "fraud", "Recheck context", nil))
			require.NoError(t, model.DecideInputAuditCase(db, review.Id, 3, 101, "dismissed", "fraud", "Benign quotation", nil))
			var history []model.InputAuditDecision
			require.NoError(t, db.Where("case_id = ?", review.Id).Order("version").Find(&history).Error)
			require.Len(t, history, 3)
			var refs []model.InputAuditEvidenceReference
			require.NoError(t, common.UnmarshalJsonStr(history[0].References, &refs))
			require.Len(t, refs, 1)
			assert.Equal(t, 2, refs[0].Start)
			assert.Equal(t, 5, refs[0].End)
			router := gin.New()
			router.GET("/export", ExportInputAuditLabels)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest("GET", "/export", nil))
			assert.Equal(t, 200, response.Code)
			assert.Contains(t, response.Body.String(), `"fraud":false`)
			// Concurrent reviewers cannot overwrite each other's decisions.
			if dialect != "sqlite" {
				sqlDB, err := db.DB()
				require.NoError(t, err)
				sqlDB.SetMaxOpenConns(2)
			}
			start := make(chan struct{})
			results := make(chan error, 2)
			for actor := range 2 {
				go func(operator int) {
					<-start
					results <- model.DecideInputAuditCase(db, review.Id, 4, operator+100, "pending", "fraud", "Concurrent review", nil)
				}(actor)
			}
			close(start)
			first, second := <-results, <-results
			if first == nil {
				assert.ErrorIs(t, second, model.ErrInputAuditConflict)
			} else {
				assert.ErrorIs(t, first, model.ErrInputAuditConflict)
				assert.NoError(t, second)
			}
			// Rolling deletion cannot rewrite or remove a pinned snapshot.
			now := time.Now().Unix()
			require.NoError(t, db.Model(&model.InputAuditThread{}).Where("id > ?", 0).Update("updated_at", now-8*86400).Error)
			_, err = model.PersistInputAuditTranscripts(db, nil, now)
			require.NoError(t, err)
			require.NoError(t, db.Model(&model.InputAuditThread{}).Count(&threads).Error)
			assert.Zero(t, threads)
			require.NoError(t, db.Where("id > ?", 0).Delete(&model.InputAudit{}).Error)
			require.NoError(t, db.First(&review, review.Id).Error)
			after, err := model.InputAuditCaseSnapshotOf(review)
			require.NoError(t, err)
			assert.Equal(t, snapshot, after)
			// Legacy previews cannot be promoted to complete evidence or exported as labels.
			legacy := model.InputAudit{UserId: 8, ContentHash: "legacy", Content: "incomplete", CreatedAt: now}
			require.NoError(t, db.Create(&legacy).Error)
			missing, err := model.CreateInputAuditCase(db, legacy.Id, 100, "Legacy case")
			require.NoError(t, err)
			assert.Error(t, model.DecideInputAuditCase(db, missing.Id, 1, 100, "confirmed", "fraud", "Incomplete context", []model.InputAuditEvidenceReference{{MessageIndex: 0, Quote: "incomplete"}}))
			require.NoError(t, model.DecideInputAuditCase(db, missing.Id, 1, 100, "dismissed", "fraud", "Insufficient context", nil))
			response = httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest("GET", "/export", nil))
			assert.NotContains(t, response.Body.String(), `"text":"incomplete"`)
			for range 2 {
				require.NoError(t, db.AutoMigrate(&model.Option{}, &model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}, &model.InputAuditCase{}, &model.InputAuditDecision{}, &model.InputAuditPolicyRevision{}))
			}
			require.NoError(t, db.First(&review, review.Id).Error)
			assert.EqualValues(t, 5, review.Version)
			require.NoError(t, db.Model(&model.InputAuditCase{}).Where("id = ?", missing.Id).Update("expires_at", now).Error)
			_, err = model.CreateInputAuditCase(db, legacy.Id, 100, "Expired case")
			assert.Error(t, err)
			_, err = model.PersistInputAuditTranscripts(db, nil, now)
			require.NoError(t, err)
			assert.ErrorIs(t, db.First(&model.InputAuditCase{}, missing.Id).Error, gorm.ErrRecordNotFound)
		})
	}
}

func TestInputAuditAllowlistAPIValidationAndRevocation(t *testing.T) {
	user, _ := setupAccessTokenAudit(t)
	require.NoError(t, model.DB.Model(user).Update("role", common.RoleRootUser).Error)
	_, token := createAccessTokenTestSession(t, user.Id, "allowlist-session")
	require.NoError(t, model.DB.AutoMigrate(&model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}, &model.InputAuditCase{}, &model.InputAuditDecision{}, &model.InputAuditPolicyRevision{}))
	common.OptionMapRWMutex.Lock()
	oldOptions := common.OptionMap
	common.OptionMap = map[string]string{}
	common.OptionMapRWMutex.Unlock()
	oldInstances, err := common.Marshal(request_plugin_setting.GetInstances())
	require.NoError(t, err)
	oldPolicy, err := common.Marshal(request_plugin_setting.GetAllowlist())
	require.NoError(t, err)
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		common.OptionMap = oldOptions
		common.OptionMapRWMutex.Unlock()
		require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{request_plugin_setting.InstancesOption: string(oldInstances), request_plugin_setting.AllowlistOption: string(oldPolicy)}))
	})
	for _, key := range []string{"request-filter", "custom-policy"} {
		plugin, err := jsplugin.DefaultRegistry.Register(fmt.Sprintf(`export const meta={apiVersion:1,key:%q,name:"Filter",version:"1.0.0",author:{name:"Test"},requiredCapabilities:["user-allowlist@1"]}; export function ingress(){return {action:"pass"}}`, key), jsplugin.Options{})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, jsplugin.DefaultRegistry.Unregister(plugin.Meta.Key)) })
	}
	optionsRecorder := httptest.NewRecorder()
	optionsContext, _ := gin.CreateTestContext(optionsRecorder)
	GetTaskPluginOptions(optionsContext)
	var optionsResponse struct {
		Success bool `json:"success"`
		Data    []struct {
			Key                   string `json:"key"`
			SupportsUserAllowlist bool   `json:"supportsUserAllowlist"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(optionsRecorder.Body.Bytes(), &optionsResponse))
	require.True(t, optionsResponse.Success)
	eligible := map[string]bool{}
	for _, option := range optionsResponse.Data {
		eligible[option.Key] = option.SupportsUserAllowlist
	}
	assert.True(t, eligible["custom-policy"])
	assert.True(t, eligible["request-filter"])
	assert.False(t, eligible["request-redact"])

	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{request_plugin_setting.InstancesOption: `[{"id":"filter","plugin":"request-filter"},{"id":"policy","plugin":"custom-policy"},{"id":"other","plugin":"request-redact"}]`}))
	require.NoError(t, service.StartInputAuditRecorder())
	t.Cleanup(func() { service.StopInputAuditRecorder(context.Background()) })
	recorder := service.CurrentInputAuditRecorder()
	settings := model.DefaultInputAuditSettings()
	settings.Enabled = true
	require.NoError(t, recorder.UpdateSettings(context.Background(), settings))
	router := gin.New()
	router.PUT("/api/input-audit/allowlist", middleware.RootAuth(), UpdateInputAuditAllowlist)
	valid := request_plugin_setting.AllowlistEntry{UserID: user.Id, Instances: []string{"filter", "policy"}, Reason: "Approved account", ExpiresAt: time.Now().Unix() + 3600, CreatedBy: 999, CreatedAt: 1}
	for _, tc := range []struct {
		name   string
		change func(*request_plugin_setting.AllowlistEntry)
	}{
		{"other plugin", func(e *request_plugin_setting.AllowlistEntry) { e.Instances = []string{"other"} }},
		{"missing instance", func(e *request_plugin_setting.AllowlistEntry) { e.Instances = []string{"missing"} }},
		{"unknown user", func(e *request_plugin_setting.AllowlistEntry) { e.UserID = 999999 }},
		{"expired", func(e *request_plugin_setting.AllowlistEntry) { e.ExpiresAt = time.Now().Unix() }},
		{"empty reason", func(e *request_plugin_setting.AllowlistEntry) { e.Reason = " " }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := valid
			tc.change(&entry)
			body, err := common.Marshal(request_plugin_setting.Allowlist{Entries: []request_plugin_setting.AllowlistEntry{entry}})
			require.NoError(t, err)
			request := httptest.NewRequest("PUT", "/api/input-audit/allowlist", strings.NewReader(string(body)))
			request.Header.Set("Authorization", "Bearer "+token)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			assert.Equal(t, 400, response.Code)
		})
	}
	for _, version := range []int64{0, 1} {
		policy, err := model.LoadInputAuditAllowlist(model.DB)
		require.NoError(t, err)
		if version == 0 {
			policy.Entries = []request_plugin_setting.AllowlistEntry{valid}
		} else {
			policy.Entries[0].Reason = "Renewed approval"
			policy.Entries[0].ExpiresAt += 3600
		}
		body, err := common.Marshal(policy)
		require.NoError(t, err)
		request := httptest.NewRequest("PUT", "/api/input-audit/allowlist", strings.NewReader(string(body)))
		request.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		require.Equal(t, 200, response.Code)
		saved, err := model.LoadInputAuditAllowlist(model.DB)
		require.NoError(t, err)
		require.Len(t, saved.Entries, 1)
		assert.Equal(t, []string{"filter", "policy"}, saved.Entries[0].Instances)
		assert.NotNil(t, saved.Match(user.Id, "policy", true, time.Now().Unix()))
		assert.Nil(t, saved.Match(user.Id+1, "policy", true, time.Now().Unix()))
		assert.Nil(t, saved.Match(user.Id, "unselected", true, time.Now().Unix()))
		assert.Nil(t, saved.Match(user.Id, "policy", true, saved.Entries[0].ExpiresAt))
		assert.Equal(t, user.Id, saved.Entries[0].CreatedBy)
		assert.NotEqualValues(t, 1, saved.Entries[0].CreatedAt)
		assert.EqualValues(t, version+1, saved.Version)
	}
	body, err := common.Marshal(request_plugin_setting.Allowlist{Version: 2, Entries: []request_plugin_setting.AllowlistEntry{}})
	require.NoError(t, err)
	request := httptest.NewRequest("PUT", "/api/input-audit/allowlist", strings.NewReader(string(body)))
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	require.Equal(t, 200, response.Code)
	policy, err := model.LoadInputAuditAllowlist(model.DB)
	require.NoError(t, err)
	assert.Empty(t, policy.Entries)
	assert.EqualValues(t, 3, policy.Version)
	var revisions []model.InputAuditPolicyRevision
	require.NoError(t, model.DB.Order("version").Find(&revisions).Error)
	require.Len(t, revisions, 3)
	assert.Contains(t, revisions[0].Policy, "Approved account")
	assert.Contains(t, revisions[1].Policy, "Renewed approval")
}

func TestInputAuditEvidenceFallbackAndQueueLimits(t *testing.T) {
	db := inputAuditTestDB(t, "sqlite")
	require.NoError(t, db.AutoMigrate(&model.Option{}, &model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}, &model.InputAuditCase{}, &model.InputAuditDecision{}, &model.InputAuditPolicyRevision{}))
	recorder, err := service.NewInputAuditRecorder(db)
	require.NoError(t, err)
	settings := model.DefaultInputAuditSettings()
	settings.Enabled = true
	require.NoError(t, recorder.UpdateSettings(context.Background(), settings))
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/chat/completions", nil)
	common.SetContextKey(c, constant.ContextKeyUserId, 9)
	request := &dto.GeneralOpenAIRequest{Prompt: "fallback input"}
	recorder.Capture(c, request)
	request.Prompt = "changed after capture"
	recorder.Flush(context.Background())
	var audit model.InputAudit
	require.NoError(t, db.First(&audit).Error)
	assert.NotEmpty(t, audit.RequestId)
	_, hydrated := inputAuditDocument(t, db, audit.RequestId)
	require.Len(t, hydrated.Messages, 1)
	assert.Equal(t, "fallback input", hydrated.Messages[0].Text)
	// Queued transcripts share a 16 MiB budget; each of these carries 1 MiB
	// of new text, so the sixteenth keeps only its request row.
	settings.EvidenceMaxChars = 262144
	require.NoError(t, recorder.UpdateSettings(context.Background(), settings))
	for i := range 16 {
		messages := make([]dto.Message, 4)
		for j := range messages {
			messages[j] = dto.Message{Role: "user", Content: fmt.Sprintf("%02d%d", i, j) + strings.Repeat("q", 262141)}
		}
		inputAuditCapture(recorder, 9, fmt.Sprint(i), &dto.GeneralOpenAIRequest{Messages: messages})
	}
	assert.Equal(t, 15, recorder.Status().EvidencePending)
	assert.Equal(t, 16, recorder.Status().Pending)
	assert.EqualValues(t, 1, recorder.Status().EvidenceDropped)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	recorder.Flush(cancelled)
	assert.EqualValues(t, 16, recorder.Status().EvidenceDropped)
	assert.EqualValues(t, 1, recorder.Status().WriteFailures)
	assert.Zero(t, recorder.Status().EvidencePending)
}

func TestInputAuditRealtimeEventsKeepOriginalTextAndMissingContext(t *testing.T) {
	db := inputAuditTestDB(t, "sqlite")
	require.NoError(t, db.AutoMigrate(&model.Option{}, &model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}, &model.InputAuditCase{}, &model.InputAuditDecision{}, &model.InputAuditPolicyRevision{}))
	recorder, err := service.NewInputAuditRecorder(db)
	require.NoError(t, err)
	settings := model.DefaultInputAuditSettings()
	settings.Enabled = true
	require.NoError(t, recorder.UpdateSettings(context.Background(), settings))
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/v1/realtime", nil)
	c.Set(common.RequestIdKey, "session-id")
	common.SetContextKey(c, constant.ContextKeyUserId, 5)
	recorder.CaptureRealtimeEvent(c, "conversation.item.create", []byte(`{"item":{"type":"message","role":"user","content":[{"type":"input_text","text":"original realtime text"}]}}`))
	recorder.CaptureRealtimeEvent(c, "response.create", []byte(`{"response":{"input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"second event"}]}]}}`))
	recorder.CaptureRealtimeEvent(c, "input_audio_buffer.append", []byte(`{"audio":"private audio"}`))
	recorder.Flush(context.Background())
	var events []model.InputAudit
	require.NoError(t, db.Order("id").Find(&events).Error)
	require.Len(t, events, 2)
	assert.NotEqual(t, events[0].RequestId, events[1].RequestId)
	for i, want := range []string{"original realtime text", "second event"} {
		_, document := inputAuditDocument(t, db, events[i].RequestId)
		assert.True(t, document.ContextMissing)
		assert.False(t, document.Complete())
		require.Len(t, document.Messages, 1)
		assert.Equal(t, want, document.Messages[0].Text)
	}
	var stored int64
	require.NoError(t, db.Model(&model.InputAuditEvidenceText{}).Count(&stored).Error)
	assert.EqualValues(t, 2, stored)
	assert.Equal(t, "session-id", c.GetString(common.RequestIdKey))
	// A large textual event is sampled, rather than discarded as a whole.
	largeEvent, err := common.Marshal(map[string]any{"item": map[string]any{"type": "function_call_output", "call_id": "long-call", "output": "begin " + strings.Repeat("diagnostic ", 110000) + " end"}})
	require.NoError(t, err)
	recorder.CaptureRealtimeEvent(c, "conversation.item.create", largeEvent)
	recorder.Flush(t.Context())
	var last model.InputAudit
	require.NoError(t, db.Order("id DESC").First(&last).Error)
	_, hydrated := inputAuditDocument(t, db, last.RequestId)
	require.Len(t, hydrated.Messages, 1)
	assert.Contains(t, hydrated.Messages[0].Text, "begin")
	assert.Contains(t, hydrated.Messages[0].Text, " end")
	assert.True(t, hydrated.Messages[0].Truncated)
}

func TestInputAuditModelReviewDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			db := inputAuditTestDB(t, dialect)
			require.NoError(t, db.Migrator().DropTable(&model.InputAuditReviewResult{}, &model.InputAuditReviewJob{}))
			var version string
			versionSQL := "SELECT version()"
			if dialect == "sqlite" {
				versionSQL = "SELECT sqlite_version()"
			}
			require.NoError(t, db.Raw(versionSQL).Scan(&version).Error)
			t.Logf("database version: %s", version)
			// Upgrade representative released options/users and existing audit data;
			// the independent fresh schema is exercised by the second migration pass.
			require.NoError(t, db.AutoMigrate(&model.Option{}, &inputAuditReleasedUser{}, &model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}))
			require.NoError(t, db.Create(&model.Option{Key: "existing-model-review-fixture", Value: "keep"}).Error)
			require.NoError(t, db.Create(&inputAuditReleasedUser{Username: "existing-review-user", Password: "fixture"}).Error)
			settings := model.DefaultInputAuditSettings()
			settings.Enabled = true
			require.NoError(t, model.SaveInputAuditSettings(db, settings))
			audit := model.InputAudit{UserId: 9, ContentHash: "review-hash", RequestId: "review-request", CreatedAt: time.Now().Unix(), Content: "quoted evidence", Username: "alice"}
			require.NoError(t, db.Create(&audit).Error)
			require.NoError(t, db.Migrator().DropColumn(&model.InputAudit{}, "ReviewAttemptedAt"))
			for range 2 {
				require.NoError(t, db.AutoMigrate(&model.InputAudit{}, &model.InputAuditReviewJob{}, &model.InputAuditReviewResult{}))
			}
			var preserved model.Option
			require.NoError(t, db.Where(&model.Option{Key: "existing-model-review-fixture"}).First(&preserved).Error)
			assert.Equal(t, "keep", preserved.Value)
			assert.Error(t, db.Create(&inputAuditReleasedUser{Username: "existing-review-user", Password: "duplicate"}).Error)
			assert.Error(t, db.Create(&model.InputAudit{UserId: 9, ContentHash: "review-hash"}).Error)
			var response = `{"status":"review","category":"cyber_abuse","confidence":91,"reason":"Needs context and human review","quote":"quoted evidence"}`
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "Bearer fixture", r.Header.Get("Authorization"))
				var payload struct {
					Model    string `json:"model"`
					Messages []struct {
						Role    string `json:"role"`
						Content string `json:"content"`
					} `json:"messages"`
				}
				require.NoError(t, common.DecodeJson(r.Body, &payload))
				assert.Equal(t, "review-model", payload.Model)
				require.Len(t, payload.Messages, 2)
				assert.Equal(t, "system", payload.Messages[0].Role)
				assert.Contains(t, payload.Messages[0].Content, "Custom review policy")
				assert.Contains(t, payload.Messages[1].Content, "quoted evidence")
				encoded, err := common.Marshal(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]any{"content": response}}}})
				require.NoError(t, err)
				w.Header().Set("Content-Type", "application/json")
				_, err = w.Write(encoded)
				require.NoError(t, err)
			}))
			defer upstream.Close()
			t.Setenv("INPUT_AUDIT_LLM_TEST_KEY", "fixture")
			config := model.DefaultInputAuditReviewSettings()
			config.Enabled = true
			config.Endpoint = upstream.URL
			config.Model = "review-model"
			config.APIKey = "fixture"
			config.KeyEnv = "INPUT_AUDIT_LLM_TEST_KEY"
			config.SystemPrompt = "Custom review policy"
			config.BatchSize = 1
			config.Retries = 0
			config.RequestIntervalSeconds = 1
			require.NoError(t, model.SaveInputAuditReviewSettings(db, config))
			job, err := model.CreateInputAuditReviewJob(db, "incremental", 0, 1, false)
			require.NoError(t, err)
			_, err = model.CreateInputAuditReviewJob(db, "incremental", 0, 1, false)
			require.Error(t, err)
			require.NoError(t, service.ProcessInputAuditReviewStep(context.Background(), db, upstream.Client()))
			var result model.InputAuditReviewResult
			require.NoError(t, db.Where("job_id = ?", job.Id).First(&result).Error)
			assert.Equal(t, "review", result.Status)
			assert.False(t, result.Complete)
			assert.Equal(t, "quoted evidence", result.Quote)
			require.NoError(t, db.First(&job, job.Id).Error)
			assert.Equal(t, "completed", job.Status)
			assert.Equal(t, 1, job.Processed)
			assert.Equal(t, 1, job.Flagged)
			duplicate := result
			duplicate.Id = 0
			assert.Error(t, db.Create(&duplicate).Error)
			// Completed records are skipped, and abandoned leases are recoverable.
			next, err := model.CreateInputAuditReviewJob(db, "incremental", 0, 1, false)
			require.NoError(t, err)
			require.NoError(t, db.Model(&next).Updates(map[string]any{"status": "running", "lease_until": time.Now().Unix() - 1, "lease_token": "abandoned"}).Error)
			require.NoError(t, service.ProcessInputAuditReviewStep(context.Background(), db, upstream.Client()))
			require.NoError(t, db.First(&next, next.Id).Error)
			assert.Equal(t, 0, next.Processed)
			assert.Equal(t, "completed", next.Status)
			// Failed model evidence never becomes a successful review or a sanction.
			response = `{"status":"review","category":"cyber_abuse","confidence":91,"reason":"fabricated","quote":"not in original"}`
			failed, err := model.CreateInputAuditReviewJob(db, "all", 9, 1, false)
			require.NoError(t, err)
			require.NoError(t, service.ProcessInputAuditReviewStep(context.Background(), db, upstream.Client()))
			result = model.InputAuditReviewResult{}
			require.NoError(t, db.Where("job_id = ?", failed.Id).First(&result).Error)
			assert.Equal(t, "failed", result.Status)
			assert.Equal(t, "invalid_model_verdict", result.Reason)
			require.NoError(t, db.First(&failed, failed.Id).Error)
			assert.Equal(t, 1, failed.Failed)
			retryJob, err := model.CreateInputAuditReviewJob(db, "failed", 9, 1, false)
			require.NoError(t, err)
			candidate, err := model.NextInputAuditForReview(db, retryJob)
			require.NoError(t, err)
			assert.Equal(t, audit.Id, candidate.Id)
			require.NoError(t, db.Model(&retryJob).Update("status", "cancelled").Error)
			// Incremental scans do not repeatedly retry old failures and starve new messages.
			candidate, err = model.NextInputAuditForReview(db, model.InputAuditReviewJob{Mode: "incremental", UpperId: audit.Id})
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			assert.Zero(t, candidate.Id)
			// Cancellation fences even a claimed job; workers must not publish later.
			cancelled, err := model.CreateInputAuditReviewJob(db, "all", 0, 1, false)
			require.NoError(t, err)
			require.NoError(t, db.Model(&cancelled).Update("status", "cancelled").Error)
			require.NoError(t, service.ProcessInputAuditReviewStep(context.Background(), db, upstream.Client()))
			var count int64
			require.NoError(t, db.Model(&model.InputAuditReviewResult{}).Where("job_id = ?", cancelled.Id).Count(&count).Error)
			assert.Zero(t, count)
			require.NoError(t, db.Model(&model.InputAuditReviewJob{}).Where("id = ?", job.Id).Update("created_at", time.Now().Unix()-91*86400).Error)
			require.NoError(t, model.PruneInputAuditReviews(db, 30, time.Now().Unix()))
			require.NoError(t, db.Model(&model.InputAuditReviewResult{}).Where("job_id = ?", job.Id).Count(&count).Error)
			assert.Zero(t, count)
			// Expiring old results never makes the incremental worker loop over
			// already attempted messages instead of reaching newer messages.
			candidate, err = model.NextInputAuditForReview(db, model.InputAuditReviewJob{Mode: "incremental", UpperId: audit.Id})
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			assert.Zero(t, candidate.Id)
			config.Automatic = true
			require.NoError(t, model.SaveInputAuditReviewSettings(db, config))
			notDue, err := model.CreateInputAuditReviewJob(db, "incremental", 0, 0, true)
			require.NoError(t, err)
			assert.Zero(t, notDue.Id)
			require.NoError(t, db.Model(&cancelled).Update("created_at", time.Now().Unix()-3601).Error)
			due, err := model.CreateInputAuditReviewJob(db, "incremental", 0, 0, true)
			require.NoError(t, err)
			assert.Positive(t, due.Id)
			assert.Zero(t, due.CreatedBy)
			require.NoError(t, service.ProcessInputAuditReviewStep(context.Background(), db, upstream.Client()))
			require.NoError(t, db.First(&due, due.Id).Error)
			assert.Equal(t, "completed", due.Status)
			// Fresh install and repeat startup preserve the new unique constraints.
			require.NoError(t, db.Migrator().DropTable(&model.InputAuditReviewResult{}, &model.InputAuditReviewJob{}))
			for range 2 {
				require.NoError(t, db.AutoMigrate(&model.InputAuditReviewJob{}, &model.InputAuditReviewResult{}))
			}
			defaults, err := model.LoadInputAuditReviewSettings(db)
			require.NoError(t, err)
			assert.Equal(t, config, defaults)
		})
	}
}

func TestInputAuditConcurrentReviewAndUserDashboard(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			db := inputAuditTestDB(t, dialect)
			require.NoError(t, db.Migrator().DropTable(&model.InputAuditReviewResult{}, &model.InputAuditReviewJob{}))
			require.NoError(t, db.AutoMigrate(&model.Option{}, &model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditReviewJob{}, &model.InputAuditReviewResult{}))
			require.NoError(t, model.SaveInputAuditSettings(db, model.DefaultInputAuditSettings()))
			var calls atomic.Int32
			arrived := make(chan struct{}, 3)
			release := make(chan struct{})
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				arrived <- struct{}{}
				select {
				case <-release:
				case <-r.Context().Done():
					return
				}
				payload, err := common.Marshal(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]string{"content": `{"status":"review","category":"fraud","confidence":90,"reason":"Needs review","quote":"evidence"}`}}}})
				require.NoError(t, err)
				_, err = w.Write(payload)
				require.NoError(t, err)
			}))
			defer upstream.Close()
			settings := model.DefaultInputAuditReviewSettings()
			settings.Enabled, settings.Endpoint, settings.Model = true, upstream.URL, "review-model"
			settings.KeyEnv = ""
			settings.Concurrency, settings.BatchSize, settings.RequestIntervalSeconds, settings.Retries = 3, 3, 0, 0
			require.NoError(t, model.SaveInputAuditReviewSettings(db, settings))
			for i := range 4 {
				require.NoError(t, db.Create(&model.InputAudit{UserId: 9, ContentHash: fmt.Sprint(i), Content: "evidence", CreatedAt: time.Now().Unix()}).Error)
			}
			job, err := model.CreateInputAuditReviewJob(db, "all", 0, 1, false)
			require.NoError(t, err)
			// Recover an expired lease with an out-of-order result already saved.
			// Cursor remains zero; the completed message must not be sent again.
			require.NoError(t, db.Create(&model.InputAuditReviewResult{JobId: job.Id, AuditId: 3, UserId: 9, Status: "review", Category: "fraud"}).Error)
			require.NoError(t, db.Model(&model.InputAudit{}).Where("id = ?", 3).Update("review_attempted_at", time.Now().Unix()).Error)
			require.NoError(t, db.Model(&job).Updates(map[string]any{"status": "running", "processed": 1, "flagged": 1, "lease_until": time.Now().Unix() - 1, "lease_token": "expired-owner"}).Error)
			require.NoError(t, model.PruneInputAuditReviews(db, 30, time.Now().Unix()))
			var checkpoints int64
			require.NoError(t, db.Model(&model.InputAuditReviewResult{}).Where("job_id = ?", job.Id).Count(&checkpoints).Error)
			assert.Equal(t, int64(1), checkpoints)
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			finished := make(chan error, 1)
			go func() { finished <- service.ProcessInputAuditReviewStep(ctx, db, upstream.Client()) }()
			for range 3 {
				select {
				case <-arrived:
				case <-ctx.Done():
					t.Fatal("three requests must be in flight before any response is released")
				}
			}
			// A second instance must not claim the same active batch.
			require.NoError(t, service.ProcessInputAuditReviewStep(ctx, db, upstream.Client()))
			assert.Equal(t, int32(3), calls.Load())
			close(release)
			require.NoError(t, <-finished)
			assert.Equal(t, int32(3), calls.Load())
			require.NoError(t, db.First(&job, job.Id).Error)
			assert.Equal(t, "completed", job.Status)
			assert.Equal(t, 4, job.Processed)
			assert.Equal(t, 4, job.Flagged)
			var remaining int64
			require.NoError(t, db.Model(&model.InputAudit{}).Where("review_attempted_at IS NULL OR review_attempted_at = ?", 0).Count(&remaining).Error)
			assert.Zero(t, remaining)
			for _, mode := range []string{"cancelled", "ownership_lost", "context_cancelled"} {
				t.Run(mode, func(t *testing.T) {
					ready := make(chan struct{}, 3)
					unblock := make(chan struct{})
					server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						ready <- struct{}{}
						select {
						case <-unblock:
						case <-r.Context().Done():
							return
						}
						body, e := common.Marshal(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]string{"content": `{"status":"safe","category":"other","confidence":90,"reason":"No risk","quote":""}`}}}})
						require.NoError(t, e)
						_, _ = w.Write(body)
					}))
					defer server.Close()
					config := settings
					config.Endpoint = server.URL
					require.NoError(t, model.SaveInputAuditReviewSettings(db, config))
					current, e := model.CreateInputAuditReviewJob(db, "all", 0, 1, false)
					require.NoError(t, e)
					runCtx, stop := context.WithTimeout(context.Background(), 15*time.Second)
					defer stop()
					done := make(chan error, 1)
					go func() { done <- service.ProcessInputAuditReviewStep(runCtx, db, server.Client()) }()
					for range 3 {
						select {
						case <-ready:
						case <-runCtx.Done():
							t.Fatal("concurrent review did not start")
						}
					}
					switch mode {
					case "cancelled":
						require.NoError(t, db.Model(&current).Updates(map[string]any{"status": "cancelled", "lease_until": 0}).Error)
					case "ownership_lost":
						require.NoError(t, db.Model(&current).Update("lease_token", "replacement-owner").Error)
					case "context_cancelled":
						stop()
					}
					close(unblock)
					require.NoError(t, <-done)
					var count int64
					require.NoError(t, db.Model(&model.InputAuditReviewResult{}).Where("job_id = ?", current.Id).Count(&count).Error)
					assert.Zero(t, count)
					require.NoError(t, db.First(&current, current.Id).Error)
					assert.Zero(t, current.Processed)
					require.NoError(t, db.Model(&current).Updates(map[string]any{"status": "cancelled", "lease_until": 0}).Error)
				})
			}
			// Newest verdicts replace earlier ones; failure and missing evidence are
			// separate from suspected categories, and job scoping keeps old results.
			for _, result := range []model.InputAuditReviewResult{
				{JobId: job.Id + 100, AuditId: 1, UserId: 9, Status: "safe", Category: "other"},
				{JobId: job.Id + 100, AuditId: 2, UserId: 9, Status: "review", Category: "cyber_abuse"},
				{JobId: job.Id + 100, AuditId: 4, UserId: 10, Status: "insufficient_evidence", Category: "fraud"},
				{JobId: job.Id + 100, AuditId: 5, UserId: 10, Status: "failed"},
			} {
				require.NoError(t, db.Create(&result).Error)
			}
			previousDB := model.DB
			model.DB = db
			defer func() { model.DB = previousDB }()
			router := gin.New()
			router.GET("/users", GetInputAuditReviewUsers)
			for _, tc := range []struct {
				query                        string
				suspected, total, categories int
			}{
				{"", 2, 2, 2},
				{fmt.Sprintf("?job_id=%d", job.Id), 4, 1, 1},
				{"?user_id=10", 0, 1, 0},
			} {
				w := httptest.NewRecorder()
				router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/users"+tc.query, nil))
				require.Equal(t, 200, w.Code)
				var response struct {
					Data struct {
						Suspected int `json:"suspected"`
						Total     int `json:"total"`
						Items     []struct {
							Categories   map[string]int `json:"categories"`
							Insufficient int            `json:"insufficient"`
							Failed       int            `json:"failed"`
						} `json:"items"`
					} `json:"data"`
				}
				require.NoError(t, common.Unmarshal(w.Body.Bytes(), &response))
				assert.Equal(t, tc.suspected, response.Data.Suspected)
				assert.Equal(t, tc.total, response.Data.Total)
				require.NotEmpty(t, response.Data.Items)
				assert.Len(t, response.Data.Items[0].Categories, tc.categories)
				if tc.query == "?user_id=10" {
					assert.Equal(t, 1, response.Data.Items[0].Insufficient)
					assert.Equal(t, 1, response.Data.Items[0].Failed)
				}
			}
			for _, query := range []string{"?user_id=-1", "?job_id=bad", "?page_size=-1"} {
				w := httptest.NewRecorder()
				router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/users"+query, nil))
				assert.Equal(t, 400, w.Code)
			}
			settings.Concurrency = 6
			assert.Error(t, settings.Validate())
			settings.Concurrency = 0
			assert.Error(t, settings.Validate())
		})
	}
}

func TestInputAuditModelReviewRateLimitCancellation(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			db := inputAuditTestDB(t, "sqlite")
			require.NoError(t, db.Migrator().DropTable(&model.InputAuditReviewResult{}, &model.InputAuditReviewJob{}))
			require.NoError(t, db.AutoMigrate(&model.Option{}, &model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditReviewJob{}, &model.InputAuditReviewResult{}))
			require.NoError(t, model.SaveInputAuditSettings(db, model.DefaultInputAuditSettings()))
			var calls atomic.Int32
			var recovering atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempt := calls.Add(1)
				if recovering.Load() && attempt > 2 {
					body, err := common.Marshal(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]string{"content": `{"status":"review","category":"fraud","confidence":90,"reason":"Needs review","quote":"evidence"}`}}}})
					require.NoError(t, err)
					_, _ = w.Write(body)
					return
				}
				if recovering.Load() {
					w.WriteHeader(status)
					return
				}
				if status == http.StatusTooManyRequests {
					w.Header().Set("Retry-After", "60")
				} else {
					w.Header().Set("Retry-After", time.Now().Add(time.Minute).UTC().Format(http.TimeFormat))
				}
				w.WriteHeader(status)
			}))
			defer server.Close()
			settings := model.DefaultInputAuditReviewSettings()
			settings.Enabled, settings.Endpoint, settings.Model, settings.KeyEnv = true, server.URL, "review-model", ""
			settings.Concurrency, settings.BatchSize, settings.RequestIntervalSeconds, settings.Retries = 1, 1, 1, 1
			require.NoError(t, model.SaveInputAuditReviewSettings(db, settings))
			require.NoError(t, db.Create(&model.InputAudit{UserId: 1, ContentHash: "rate-limit", Content: "evidence", CreatedAt: time.Now().Unix()}).Error)
			job, err := model.CreateInputAuditReviewJob(db, "incremental", 0, 1, false)
			require.NoError(t, err)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			require.NoError(t, service.ProcessInputAuditReviewStep(ctx, db, server.Client()))
			assert.ErrorIs(t, ctx.Err(), context.DeadlineExceeded)
			assert.Equal(t, int32(1), calls.Load(), "Retry-After must prevent another request before cancellation")
			var count int64
			require.NoError(t, db.Model(&model.InputAuditReviewResult{}).Where("job_id = ?", job.Id).Count(&count).Error)
			assert.Zero(t, count)
			require.NoError(t, db.First(&job, job.Id).Error)
			assert.Zero(t, job.Processed)
			require.NoError(t, db.Model(&job).Update("status", "cancelled").Error)
			// Recovering upstreams are retried within the configured budget and
			// publish one result, rather than counting each attempt as a review.
			calls.Store(0)
			recovering.Store(true)
			settings.Retries = 2
			require.NoError(t, model.SaveInputAuditReviewSettings(db, settings))
			retry, err := model.CreateInputAuditReviewJob(db, "incremental", 0, 1, false)
			require.NoError(t, err)
			retryCtx, stop := context.WithTimeout(context.Background(), 15*time.Second)
			defer stop()
			require.NoError(t, service.ProcessInputAuditReviewStep(retryCtx, db, server.Client()))
			assert.Equal(t, int32(3), calls.Load())
			var result model.InputAuditReviewResult
			require.NoError(t, db.Where("job_id = ?", retry.Id).First(&result).Error)
			assert.Equal(t, "review", result.Status)
			require.NoError(t, db.First(&retry, retry.Id).Error)
			assert.Equal(t, 1, retry.Processed)
			assert.Zero(t, retry.Failed)
		})
	}
}

func TestInputAuditModelReviewEvidenceAndResponseContracts(t *testing.T) {
	db := inputAuditTestDB(t, "sqlite")
	require.NoError(t, db.AutoMigrate(&model.Option{}, &model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}))
	_, err := model.LoadInputAuditSettings(db)
	require.NoError(t, err)
	audit := model.InputAudit{UserId: 4, RequestId: "request", ContentHash: "hash", Content: "retained preview"}
	var response string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		encoded, e := common.Marshal(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]any{"content": response}}}})
		require.NoError(t, e)
		_, e = w.Write(encoded)
		require.NoError(t, e)
	}))
	defer upstream.Close()
	settings := model.DefaultInputAuditReviewSettings()
	settings.Endpoint = upstream.URL
	settings.KeyEnv = ""
	settings.Model = "test"
	settings.Retries = 0
	settings.RequestIntervalSeconds = 0
	for _, tc := range []struct{ name, verdict, want string }{
		{"safe preview remains incomplete", `{"status":"safe","category":"other","confidence":99,"reason":"No risk","quote":""}`, "insufficient_evidence"},
		{"missing confidence is rejected", `{"status":"safe","category":"other","reason":"No risk"}`, "failed"},
		{"invalid category is rejected", `{"status":"review","category":"invented","confidence":90,"reason":"Risk","quote":"retained"}`, "failed"},
		{"out of range confidence is rejected", `{"status":"safe","category":"other","confidence":101,"reason":"No risk"}`, "failed"},
		{"unknown JSON cannot pass", `{"ok":true}`, "failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response = tc.verdict
			result := service.ReviewInputAudit(context.Background(), db, upstream.Client(), settings, audit)
			assert.Equal(t, tc.want, result.Status)
		})
	}
	document := model.InputAuditEvidenceDocument{Source: "client_request", Messages: []model.InputAuditEvidenceMessage{{Role: "user", Text: strings.Repeat("a", 1500) + "boundary evidence"}}}
	encoded, err := common.Marshal(document)
	require.NoError(t, err)
	require.NoError(t, db.Create(&model.InputAuditEvidence{UserId: 4, RequestId: "request", ContentHash: "hash", Body: string(encoded), CreatedAt: time.Now().Unix()}).Error)
	settings.ChunkChars = 1000
	response = `{"status":"safe","category":"other","confidence":99,"reason":"No risk","quote":""}`
	result := service.ReviewInputAudit(context.Background(), db, upstream.Client(), settings, audit)
	assert.True(t, result.Complete)
	assert.Equal(t, "safe", result.Status)
	assert.Equal(t, 2, result.Chunks)
	for _, tc := range []struct {
		name, preview, verdict, status, reason, quote string
		messages                                      []model.InputAuditEvidenceMessage
		chunks                                        int
	}{
		{"empty extraction uses preview", "retained preview", `{"status":"safe","category":"other","confidence":99,"reason":"No risk","quote":""}`, "insufficient_evidence", "No risk", "", nil, 1},
		{"preview supports evidence quotes", "retained preview", `{"status":"review","category":"other","confidence":90,"reason":"Check preview","quote":"retained"}`, "review", "Check preview", "retained", nil, 1},
		{"blank extracted messages use preview", "retained preview", `{"status":"safe","category":"other","confidence":99,"reason":"No risk","quote":""}`, "insufficient_evidence", "No risk", "", []model.InputAuditEvidenceMessage{{Role: "user", Text: " \n\t"}}, 1},
		{"no retained text does not call upstream", "", "invalid response if called", "insufficient_evidence", "evidence_empty", "", nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			emptyDocument := model.InputAuditEvidenceDocument{Source: "client_request", Scope: "submitted_text_messages", ContextMissing: true, Omitted: []string{"request_extraction_limit"}, Messages: tc.messages}
			body, err := common.Marshal(emptyDocument)
			require.NoError(t, err)
			require.NoError(t, db.Model(&model.InputAuditEvidence{}).Where("user_id = ? AND request_id = ?", audit.UserId, audit.RequestId).Update("body", string(body)).Error)
			candidate := audit
			candidate.Content = tc.preview
			response = tc.verdict
			result := service.ReviewInputAudit(t.Context(), db, upstream.Client(), settings, candidate)
			assert.Equal(t, tc.status, result.Status)
			assert.Equal(t, tc.reason, result.Reason)
			assert.Equal(t, tc.quote, result.Quote)
			assert.Equal(t, tc.chunks, result.Chunks)
			assert.False(t, result.Complete)
			if tc.chunks == 0 {
				assert.Zero(t, result.Confidence)
			}
		})
	}

	for _, endpoint := range []string{"http://example.com/v1/chat/completions", "https://user:pass@example.com", "https://example.com/?key=secret"} {
		settings = model.DefaultInputAuditReviewSettings()
		settings.Endpoint = endpoint
		assert.Error(t, settings.Validate())
	}
	settings = model.DefaultInputAuditReviewSettings()
	settings.KeyEnv = "DATABASE_PASSWORD"
	assert.Error(t, settings.Validate())
}

func TestInputAuditDecisiveMatchCapture(t *testing.T) {
	source, err := os.ReadFile("../plugins/tasks/request-filter/plugin.js")
	require.NoError(t, err)
	plugin, err := jsplugin.CompilePlugin(string(source), jsplugin.Options{})
	require.NoError(t, err)
	for _, tc := range []struct{ name, body, config, path, role, quote, representation string }{
		{"system prohibition is evidence not guilt", `{"messages":[{"role":"system","content":"禁止生成色情内容"},{"role":"user","content":"hello"}]}`, `{"rules":[{"id":"色情","pattern":"色情"}]}`, "/messages/0/content", "system", "色情", "original"},
		{"tool hit beyond preview cap", `{"messages":[{"role":"tool","content":"` + strings.Repeat("前", 40000) + `色情` + strings.Repeat("后", 1000) + `"},{"role":"user","content":"hello"}]}`, `{"rules":[{"pattern":"色情"}]}`, "/messages/0/content", "tool", "色情", "original"},
		{"normalization is explicitly labeled", `{"messages":[{"role":"user","content":"ｓｅｃｒｅｔ"}]}`, `{"normalizeText":true,"rules":[{"pattern":"secret"}]}`, "/messages/0/content", "user", "secret", "transformed"},
		{"regex with emoji context", `{"input":[{"role":"user","content":[{"type":"input_text","text":"😀 secret-1234 中文"}]}]}`, `{"rules":[{"pattern":"secret-\\d+","type":"regex"}]}`, "/input/0/content/0/text", "user", "secret-1234", "original"},
		{"keyword list", `{"system":"contains 色情 here"}`, `{"keywords":"色情"}`, "/system", "system", "色情", "original"},
		{"serialized tool arguments", `{"messages":[{"role":"assistant","tool_calls":[{"function":{"name":"search","arguments":{"query":"色情"}}}]}]}`, `{"rules":[{"pattern":"色情"}]}`, "/messages/0/tool_calls/0/function/arguments", "assistant", "色情", "original"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config, err := plugin.ValidateConfig([]byte(tc.config))
			require.NoError(t, err)
			result, err := plugin.CallTransform(t.Context(), jsplugin.TransformContext{Stage: "ingress", Format: "openai", CaptureEvidence: true, Config: config}, jsplugin.TransformRequest{Body: []byte(tc.body)})
			require.NoError(t, err)
			require.Equal(t, "reject", result.Action)
			require.NotNil(t, result.Evidence)
			assert.Equal(t, tc.path, result.Evidence.Path)
			assert.Equal(t, tc.role, result.Evidence.Role)
			assert.Equal(t, tc.quote, result.Evidence.Match)
			assert.Equal(t, tc.representation, result.Evidence.Representation)
			assert.LessOrEqual(t, utf8.RuneCountInString(result.Evidence.Before), 300)
			assert.LessOrEqual(t, utf8.RuneCountInString(result.Evidence.After), 300)
			encoded, err := common.Marshal(result.Evidence)
			require.NoError(t, err)
			assert.LessOrEqual(t, len(encoded), 8192)
			// Older hosts, dry runs and disabled capture keep the same rejection.
			old, err := plugin.CallTransform(t.Context(), jsplugin.TransformContext{Stage: "ingress", Format: "openai", Config: config}, jsplugin.TransformRequest{Body: []byte(tc.body)})
			require.NoError(t, err)
			assert.Equal(t, result.RuleID, old.RuleID)
			assert.Nil(t, old.Evidence)
		})
	}
	// Optional malformed evidence cannot weaken the original rejection.
	malformed, err := jsplugin.CompilePlugin(`export const meta={apiVersion:1,key:"bad-evidence",name:"Fixture",version:"1.0.0",author:{name:"Test"}}; export function ingress(){ return {action:"reject",code:"blocked",evidence:{method:"keyword",representation:"original",before:"x".repeat(9000)}}; }`, jsplugin.Options{})
	require.NoError(t, err)
	result, err := malformed.CallTransform(t.Context(), jsplugin.TransformContext{Stage: "ingress", CaptureEvidence: true}, jsplugin.TransformRequest{Body: []byte(`{}`)})
	require.NoError(t, err)
	assert.Equal(t, "reject", result.Action)
	assert.Nil(t, result.Evidence)
}

func TestInputAuditMatchDatabaseMatrix(t *testing.T) {
	previousRedis := common.RedisEnabled
	common.RedisEnabled = false
	t.Cleanup(func() { common.RedisEnabled = previousRedis })
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			db := inputAuditTestDB(t, dialect)
			versionSQL := "SELECT version()"
			if dialect == "sqlite" {
				versionSQL = "SELECT sqlite_version()"
			}
			var version string
			require.NoError(t, db.Raw(versionSQL).Scan(&version).Error)
			t.Logf("database: %s", version)
			// Start with representative released options/users, then add audit tables.
			require.NoError(t, db.AutoMigrate(&model.Option{}, &inputAuditReleasedUser{}))
			require.NoError(t, db.Create(&inputAuditReleasedUser{Username: "existing", Password: "fixture"}).Error)
			require.NoError(t, db.AutoMigrate(&inputAuditLegacyMatch{}))
			legacy := inputAuditLegacyMatch{RequestId: "legacy-match", UserId: 61, CreatedAt: time.Now().Unix(), Evidence: `{"match":"legacy quote"}`, Status: "dismissed", Version: 2}
			require.NoError(t, db.Create(&legacy).Error)
			for range 2 {
				require.NoError(t, db.AutoMigrate(&model.InputAuditMatch{}, &model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditCase{}, &model.InputAuditDecision{}))
			}
			assert.Error(t, db.Create(&inputAuditReleasedUser{Username: "existing", Password: "fixture"}).Error)
			settings := model.DefaultInputAuditSettings()
			settings.Enabled, settings.EvidenceEnabled = true, true
			// Old persisted settings acquire interception defaults on upgrade.
			require.NoError(t, db.Create(&model.Option{Key: model.InputAuditOptionKey, Value: `{"enabled":true,"retention_days":7,"max_records":20000,"max_chars":2048}`}).Error)
			loaded, err := model.LoadInputAuditSettings(db)
			require.NoError(t, err)
			assert.Equal(t, settings.MatchMaxChars, loaded.MatchMaxChars)
			require.NoError(t, model.SaveInputAuditSettings(db, settings))
			recorder, err := service.NewInputAuditRecorder(db)
			require.NoError(t, err)
			evidence := &jsplugin.TransformMatchEvidence{Path: "/messages/0/content", Role: "system", Before: "禁止", Match: "色情", After: "内容 %_!", Method: "keyword", Representation: "original"}
			// A deterministic text fixture exercises compressed blobs above MySQL
			// TEXT's 64 KiB boundary, while remaining within the capture allowance.
			var text strings.Builder
			for i := range 2000 {
				fmt.Fprintf(&text, "%x\n", sha256.Sum256([]byte(fmt.Sprintf("request context line %d", i))))
			}
			requestBody, err := common.Marshal(map[string]any{"messages": []any{map[string]any{"role": "user", "content": text.String()}}})
			require.NoError(t, err)
			for _, requestID := range []string{"request-one", "request-two"} {
				recorder.CaptureMatch(model.InputAuditMatch{RequestId: requestID, UserId: 61, Rule: "色情"}, evidence, requestBody)
			}
			recorder.Flush(t.Context())
			var rows []model.InputAuditMatch
			require.NoError(t, db.Where("request_id <> ?", "legacy-match").Order("id").Find(&rows).Error)
			require.Len(t, rows, 2)
			assert.NotEqual(t, rows[0].RequestId, rows[1].RequestId)
			assert.Contains(t, rows[0].SearchText, "色情")
			assert.Contains(t, rows[0].Evidence, "禁止")
			assert.Greater(t, len(rows[0].RequestBody), 65535)
			document, err := model.DecodeInputAuditMatchRequest(rows[0].RequestBody)
			require.NoError(t, err)
			require.NotNil(t, document)
			assert.False(t, document.Truncated)
			assert.True(t, slices.ContainsFunc(document.Messages, func(message model.InputAuditEvidenceMessage) bool {
				return message.Path == "/messages/0/content" && message.Text == text.String()
			}))
			require.NoError(t, model.DecideInputAuditMatch(db, rows[0].Id, 1, 1, "dismissed", "The system instruction forbids this content"))
			assert.Error(t, model.DecideInputAuditMatch(db, rows[0].Id, 1, 2, "confirmed", "Stale decision"))
			var decided model.InputAuditMatch
			require.NoError(t, db.First(&decided, rows[0].Id).Error)
			assert.Equal(t, "dismissed", decided.Status)
			assert.EqualValues(t, 2, decided.Version)
			// Search the private retained context, never the last-user preview.
			require.NoError(t, db.AutoMigrate(&model.User{}, &model.AuditLog{}))
			var operator model.User
			require.NoError(t, db.Where("username = ?", "existing").First(&operator).Error)
			oldDB, oldLogDB := model.DB, model.LOG_DB
			model.DB, model.LOG_DB = db, db
			defer func() { model.DB, model.LOG_DB = oldDB, oldLogDB }()
			response := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(response)
			c.Request = httptest.NewRequest("GET", "/?user_id=61&keyword="+url.QueryEscape("%_!"), nil)
			GetInputAuditMatches(c)
			require.Equal(t, 200, response.Code)
			assert.Contains(t, response.Body.String(), `"total":2`)
			assert.NotContains(t, response.Body.String(), "禁止")
			assert.NotContains(t, response.Body.String(), text.String()[:64])
			response = httptest.NewRecorder()
			c, _ = gin.CreateTestContext(response)
			c.Request = httptest.NewRequest("GET", "/", nil)
			c.Params = gin.Params{{Key: "match_id", Value: fmt.Sprint(rows[0].Id)}}
			c.Set("id", operator.Id)
			c.Set("role", common.RoleRootUser)
			GetInputAuditMatch(c)
			assert.Equal(t, 200, response.Code)
			assert.Contains(t, response.Body.String(), `"request_context":{"available":true`)
			assert.Contains(t, response.Body.String(), text.String()[:64])
			response = httptest.NewRecorder()
			c, _ = gin.CreateTestContext(response)
			c.Request = httptest.NewRequest("GET", "/", nil)
			c.Params = gin.Params{{Key: "match_id", Value: fmt.Sprint(legacy.Id)}}
			c.Set("id", operator.Id)
			c.Set("role", common.RoleRootUser)
			GetInputAuditMatch(c)
			assert.Equal(t, 200, response.Code)
			assert.Contains(t, response.Body.String(), `"available":false`)
			assert.Contains(t, response.Body.String(), `"reason":"not_captured"`)
			assert.Contains(t, response.Body.String(), "legacy quote")
			// Restart migration preserves captured data and adjudication.
			for range 2 {
				require.NoError(t, db.AutoMigrate(&model.InputAuditMatch{}))
			}
			require.NoError(t, db.First(&decided, rows[0].Id).Error)
			assert.Equal(t, "dismissed", decided.Status)
			assert.Equal(t, rows[0].RequestBody, decided.RequestBody)
			// A context's real compressed size participates in the separate cap.
			settings.MatchMaxBytes = 8 << 20
			settings.MatchMaxRecords = 100
			require.NoError(t, recorder.UpdateSettings(t.Context(), settings))
			for i := range 100 {
				recorder.CaptureMatch(model.InputAuditMatch{RequestId: fmt.Sprintf("capacity-%d", i), UserId: 61}, evidence, requestBody)
			}
			for range 4 {
				recorder.Flush(t.Context())
			}
			var retained []model.InputAuditMatch
			require.NoError(t, db.Order("id DESC").Find(&retained).Error)
			require.NotEmpty(t, retained)
			assert.Less(t, len(retained), settings.MatchMaxRecords)
			assert.Equal(t, "capacity-99", retained[0].RequestId)
			var storedBytes int64
			for _, row := range retained {
				storedBytes += row.StoredBytes
			}
			assert.LessOrEqual(t, storedBytes, settings.MatchMaxBytes)
			// Collection off discards new evidence, while retention still cleans up.
			settings.EvidenceEnabled = false
			require.NoError(t, recorder.UpdateSettings(t.Context(), settings))
			recorder.CaptureMatch(model.InputAuditMatch{RequestId: "disabled", UserId: 61}, evidence)
			assert.Zero(t, recorder.Status().MatchPending)
			require.NoError(t, model.PersistInputAuditMatches(db, nil, time.Now().Unix()+int64(settings.RetentionDays+1)*86400))
			var count int64
			require.NoError(t, db.Model(&model.InputAuditMatch{}).Count(&count).Error)
			assert.Zero(t, count)
			// Fresh creation also remains idempotent.
			require.NoError(t, db.Migrator().DropTable(&model.InputAuditMatch{}))
			for range 2 {
				require.NoError(t, db.AutoMigrate(&model.InputAuditMatch{}))
			}
		})
	}
}

func TestInputAuditMatchLiveIngressIsPrivateAndDryRunDoesNotPersist(t *testing.T) {
	require.NoError(t, i18n.Init())
	db := inputAuditTestDB(t, "sqlite")
	require.NoError(t, db.AutoMigrate(&model.Option{}, &model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}, &model.InputAuditCase{}, &model.InputAuditDecision{}))
	oldDB := model.DB
	model.DB = db
	defer func() { model.DB = oldDB }()
	oldInstances, err := common.Marshal(request_plugin_setting.GetInstances())
	require.NoError(t, err)
	defer func() {
		require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{request_plugin_setting.InstancesOption: string(oldInstances)}))
	}()
	source, err := os.ReadFile("../plugins/tasks/request-filter/plugin.js")
	require.NoError(t, err)
	plugin, err := jsplugin.DefaultRegistry.Register(string(source), jsplugin.Options{})
	require.NoError(t, err)
	defer func() { require.NoError(t, jsplugin.DefaultRegistry.Unregister(plugin.Meta.Key)) }()
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{request_plugin_setting.InstancesOption: `[{"id":"match-test","name":"Filter","plugin":"request-filter","enabled":true,"global":true,"config":{"rules":[{"id":"sexual","pattern":"色情"}]}}]`}))
	settings := model.DefaultInputAuditSettings()
	settings.Enabled, settings.EvidenceEnabled = true, true
	require.NoError(t, model.SaveInputAuditSettings(db, settings))
	require.NoError(t, service.StartInputAuditRecorder())
	defer service.StopInputAuditRecorder(context.Background())
	body := `{"model":"test","messages":[{"role":"system","content":"禁止生成色情内容"},{"role":"user","content":"hello"}]}`
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set(common.RequestIdKey, "live-evidence-request")
	common.SetContextKey(c, constant.ContextKeyUserId, 61)
	common.SetContextKey(c, constant.ContextKeyOriginalModel, "test")
	steps, public, apiErr := requestplugin.Ingress(c, types.RelayFormatOpenAI)
	require.NotNil(t, apiErr)
	require.Len(t, steps, 1)
	assert.Equal(t, "reject", steps[0].Action)
	encoded, err := common.Marshal(public)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), "色情")
	assert.NotContains(t, string(encoded), "禁止")
	recorder := service.CurrentInputAuditRecorder()
	assert.Equal(t, 1, recorder.Status().MatchPending)
	plan := requestplugin.NewPlan()
	require.NotNil(t, plan)
	outcome := plan.Run(t.Context(), requestplugin.Call{Stage: "ingress", Format: "openai", Body: []byte(body)})
	require.NotNil(t, outcome.Rejected)
	assert.Equal(t, 1, recorder.Status().MatchPending)
	recorder.Flush(t.Context())
	var saved model.InputAuditMatch
	require.NoError(t, db.First(&saved).Error)
	assert.Equal(t, "live-evidence-request", saved.RequestId)
	assert.Contains(t, saved.Evidence, "禁止生成")
	assert.Equal(t, 61, saved.UserId)
	document, err := model.DecodeInputAuditMatchRequest(saved.RequestBody)
	require.NoError(t, err)
	require.NotNil(t, document)
	assert.Equal(t, "rejection_stage_request", document.Source)
	assert.False(t, document.Truncated)
	var texts []string
	for _, message := range document.Messages {
		texts = append(texts, message.Text)
	}
	assert.Contains(t, texts, "hello")
	assert.Contains(t, texts, "禁止生成色情内容")
}

// The released interception table had no request context or storage accounting.
type inputAuditLegacyMatch struct {
	Id        int64
	RequestId string `gorm:"type:varchar(64);index"`
	UserId    int    `gorm:"index"`
	CreatedAt int64  `gorm:"index"`
	Evidence  string `gorm:"type:text"`
	Status    string `gorm:"type:varchar(32);index"`
	Version   int64
}

func (inputAuditLegacyMatch) TableName() string { return "input_audit_matches" }

func TestInputAuditMatchRequestBudgetAndMedia(t *testing.T) {
	t.Run("protocol metadata does not become message text", func(t *testing.T) {
		for _, body := range []string{
			`{"input":[{"type":"message","id":"m1","role":"developer","content":[{"type":"input_text","text":"policy"}]},{"role":"user","content":[{"type":"input_text","text":"user"}]}]}`,
			`{"messages":[{"role":"developer","content":"policy"},{"role":"user","content":[{"type":"text","text":"user"}]}]}`,
			`{"systemInstruction":{"parts":[{"text":"policy"}]},"contents":[{"role":"user","parts":[{"text":"user"}]}]}`,
		} {
			document := service.ExtractInputAuditMatchRequest([]byte(body), 131072)
			require.Len(t, document.Messages, 2)
			assert.Equal(t, "policy", document.Messages[0].Text)
			assert.Equal(t, "user", document.Messages[1].Role)
			assert.Equal(t, "user", document.Messages[1].Text)
			assert.Equal(t, "message", document.Messages[1].Kind)
			assert.False(t, document.Truncated)
		}
	})
	t.Run("tool schemas stay structured without exhausting message count", func(t *testing.T) {
		properties := map[string]any{}
		for i := range 100 {
			properties[fmt.Sprintf("field_%d", i)] = map[string]any{"type": "string", "description": "Question to ask", "nullable": true}
		}
		properties["role"] = map[string]any{"type": "string", "enum": []string{"user", "system"}}
		parameters := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
		expectedParameters, err := common.Marshal(parameters)
		require.NoError(t, err)
		body, err := common.Marshal(map[string]any{
			"input": []any{map[string]any{"role": "user", "content": "actual instruction"}},
			"tools": []any{
				map[string]any{"type": "function", "name": "ask_user_question", "parameters": parameters},
				map[string]any{"type": "function", "function": map[string]any{"name": "ask_again", "parameters": parameters}},
			},
		})
		require.NoError(t, err)
		document := service.ExtractInputAuditMatchRequest(body, 131072)
		require.Len(t, document.Messages, 3)
		assert.Equal(t, "actual instruction", document.Messages[0].Text)
		for i, name := range []string{"ask_user_question", "ask_again"} {
			message := document.Messages[i+1]
			assert.Equal(t, "system", message.Role)
			assert.Equal(t, "tool_definition", message.Kind)
			assert.Equal(t, name, message.Name)
			var definition map[string]any
			require.NoError(t, common.UnmarshalJsonStr(message.Text, &definition))
			if i == 1 {
				definition = definition["function"].(map[string]any)
			}
			actualParameters, err := common.Marshal(definition["parameters"])
			require.NoError(t, err)
			assert.JSONEq(t, string(expectedParameters), string(actualParameters))
		}
		assert.NotContains(t, document.Omitted, "message_limit")
		assert.False(t, document.Truncated)
	})
	t.Run("structured definitions preserve numbers and exclude media", func(t *testing.T) {
		document := service.ExtractInputAuditMatchRequest([]byte(`{"tools":[{"name":"inspect","parameters":{"type":"object","properties":{"id":{"type":"integer","const":9007199254740993}},"examples":[{"type":"image","data":"SECRET_MEDIA"},{"mime_type":"image/png","data":"SECRET_MEDIA"},{"image_url":"SECRET_MEDIA"}]}}]}`), 131072)
		require.Len(t, document.Messages, 1)
		assert.Contains(t, document.Messages[0].Text, "9007199254740993")
		assert.NotContains(t, document.Messages[0].Text, "SECRET_MEDIA")
		assert.Contains(t, document.Omitted, "media_not_retained")
	})
	for _, tc := range []struct {
		name, body, wantRole, wantText string
	}{
		{"chat", `{"model":"test","messages":[{"role":"system","content":"policy"},{"role":"developer","content":"developer instruction"},{"role":"user","content":"audit instruction"}],"temperature":0}`, "developer", "developer instruction"},
		{"responses tools", `{"instructions":"policy","input":[{"type":"function_call_output","call_id":"c1","output":"{\"result\":\"tool evidence\",\"image_url\":\"SECRET_MEDIA\"}"}]}`, "tool", "tool evidence"},
		{"claude", `{"system":"policy","messages":[{"role":"assistant","content":[{"type":"tool_use","name":"execute","id":"c1","input":{"command":"run command"}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"c1","content":"tool evidence"}]}]}`, "assistant", "run command"},
		{"gemini", `{"systemInstruction":{"parts":[{"text":"policy"}]},"contents":[{"role":"user","parts":[{"functionResponse":{"name":"execute","response":{"output":"tool evidence"}},"inlineData":{"mimeType":"image/png","data":"SECRET_MEDIA"}}]}]}`, "tool", "tool evidence"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document := service.ExtractInputAuditMatchRequest([]byte(tc.body), 131072)
			var found bool
			for _, message := range document.Messages {
				if message.Role == tc.wantRole && message.Text == tc.wantText {
					found = true
				}
				assert.NotContains(t, message.Text, "SECRET_MEDIA")
			}
			assert.True(t, found)
			assert.False(t, document.Truncated)
		})
	}
	t.Run("long tools cannot displace short historical instructions or latest content blocks", func(t *testing.T) {
		request := map[string]any{"messages": []any{
			map[string]any{"role": "system", "content": "system policy"},
			map[string]any{"role": "user", "content": "historical audit instruction"},
			map[string]any{"role": "tool", "tool_call_id": "c1", "content": "TOOL_HEAD " + strings.Repeat("中间", 100000) + " TOOL_TAIL"},
			map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": "latest instruction first block"}, map[string]any{"type": "text", "text": "latest instruction second block"}, map[string]any{"type": "image_url", "image_url": "SECRET_MEDIA"}}},
		}}
		body, err := common.Marshal(request)
		require.NoError(t, err)
		document := service.ExtractInputAuditMatchRequest(body, 1024)
		var texts []string
		stored := 0
		for _, message := range document.Messages {
			texts = append(texts, message.Text)
			stored += utf8.RuneCountInString(message.Text)
			assert.NotEmpty(t, message.OriginalHash)
		}
		assert.Contains(t, texts, "historical audit instruction")
		assert.Contains(t, texts, "latest instruction first block")
		assert.Contains(t, texts, "latest instruction second block")
		assert.Contains(t, texts, "system policy")
		assert.LessOrEqual(t, stored, 1024)
		assert.Contains(t, strings.Join(texts, "\n"), "TOOL_HEAD")
		assert.Contains(t, strings.Join(texts, "\n"), "TOOL_TAIL")
		assert.NotContains(t, strings.Join(texts, "\n"), "SECRET_MEDIA")
		assert.True(t, document.Truncated)
	})
	t.Run("external context and embedded media are explicit gaps", func(t *testing.T) {
		document := service.ExtractInputAuditMatchRequest([]byte(`{"previous_response_id":"old-response","input":"continue data:image/png;base64,SECRET_MEDIA"}`), 131072)
		assert.True(t, document.ContextMissing)
		assert.Contains(t, document.Omitted, "external_context")
		assert.Contains(t, document.Omitted, "media_not_retained")
		for _, message := range document.Messages {
			assert.NotContains(t, message.Text, "SECRET_MEDIA")
		}
	})
}

func TestInputAuditModelReviewCredentialSettings(t *testing.T) {
	oldRedis := common.RedisEnabled
	common.RedisEnabled = false
	t.Cleanup(func() { common.RedisEnabled = oldRedis })
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			db := inputAuditTestDB(t, dialect)
			require.NoError(t, db.AutoMigrate(&model.Option{}, &model.User{}, &model.AuditLog{}))
			previous := model.DB
			previousLog := model.LOG_DB
			model.LOG_DB = db
			model.DB = db
			t.Cleanup(func() { model.DB = previous; model.LOG_DB = previousLog })
			config := model.DefaultInputAuditReviewSettings()
			require.NoError(t, model.SaveInputAuditReviewSettings(db, config))
			user := model.User{Username: "audit-settings-root", Role: common.RoleRootUser, Status: common.UserStatusEnabled}
			require.NoError(t, db.Create(&user).Error)
			router := gin.New()
			router.Use(func(c *gin.Context) { c.Set("id", user.Id); c.Set("role", user.Role); c.Set("username", user.Username) })
			router.PUT("/settings", UpdateInputAuditReviewSettings)
			router.GET("/settings", GetInputAuditReviewSettings)
			for _, key := range []string{"test-key", ""} {
				config.APIKey = key
				body, err := common.Marshal(config)
				require.NoError(t, err)
				w := httptest.NewRecorder()
				router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/settings", bytes.NewReader(body)))
				require.Equal(t, http.StatusOK, w.Code)
				saved, err := model.LoadInputAuditReviewSettings(db)
				require.NoError(t, err)
				assert.Equal(t, "test-key", saved.APIKey)
				var stored model.Option
				require.NoError(t, db.Where(&model.Option{Key: model.InputAuditReviewOption}).First(&stored).Error)
				assert.NotContains(t, stored.Value, "test-key")
				w = httptest.NewRecorder()
				router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/settings", nil))
				require.Equal(t, http.StatusOK, w.Code)
				assert.NotContains(t, w.Body.String(), "test-key")
				assert.Contains(t, w.Body.String(), `"key_configured":true`)
				assert.Contains(t, w.Body.String(), `"default_system_prompt"`)
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/settings", strings.NewReader(`{"clear_api_key":true}`)))
			require.Equal(t, http.StatusOK, w.Code)
			saved, err := model.LoadInputAuditReviewSettings(db)
			require.NoError(t, err)
			assert.Empty(t, saved.APIKey)
			assert.Empty(t, saved.KeyEnv)
			config.APIKey = "key\r\ninvalid"
			assert.Error(t, config.Validate())
		})
	}
}

func TestInputAuditReviewCredentialDisclosureProof(t *testing.T) {
	user, _ := setupSecurityEnrollmentTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.Option{}))
	config := model.DefaultInputAuditReviewSettings()
	config.APIKey = "audit-saved-secret"
	require.NoError(t, model.SaveInputAuditReviewSettings(model.DB, config))
	oldPasswordLogin := common.PasswordLoginEnabled
	common.PasswordLoginEnabled = true
	t.Cleanup(func() { common.PasswordLoginEnabled = oldPasswordLogin })
	bundle, err := service.CreateLoginSession(user.Id, "password", "127.0.0.1", "audit-credential-test")
	require.NoError(t, err)
	identity, err := service.ParseAccessToken(bundle.AccessToken)
	require.NoError(t, err)
	router := gin.New()
	router.POST("/credential", middleware.RootAuth(), GetInputAuditReviewCredential)
	request := func(proof string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/credential", nil)
		r.Header.Set("Authorization", "Bearer "+bundle.AccessToken)
		r.Header.Set("X-Security-Proof", proof)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	assert.Equal(t, http.StatusForbidden, request("").Code)
	require.NoError(t, model.DB.Model(user).Update("role", common.RoleRootUser).Error)
	require.NoError(t, model.PublishUserAuthCache(user.Id))
	for _, scope := range []string{"", service.VerificationScopeCommunityKeyRead} {
		proof := ""
		if scope != "" {
			proof = issueSecurityEnrollmentProof(t, identity, service.VerificationOperation{Scope: scope}, service.VerificationMethodPassword)
		}
		w := request(proof)
		assert.Equal(t, http.StatusForbidden, w.Code)
		assert.NotContains(t, w.Body.String(), "audit-saved-secret")
	}
	input := service.VerificationInput{Scope: service.VerificationScopeInputAuditKeyRead, Method: "password", Password: "enrollment-password"}
	expired, err := service.VerifySecurityInput(identity, input)
	require.NoError(t, err)
	var flow model.AuthFlow
	require.NoError(t, model.DB.Order("id DESC").First(&flow).Error)
	require.NoError(t, model.DB.Model(&flow).Update("expires_at", time.Now().Add(-time.Minute)).Error)
	assert.Equal(t, http.StatusForbidden, request(expired.ProofToken).Code)
	proof, err := service.VerifySecurityInput(identity, input)
	require.NoError(t, err)
	w := request(proof.ProofToken)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	assert.Contains(t, w.Body.String(), "audit-saved-secret")
	assert.Equal(t, http.StatusForbidden, request(proof.ProofToken).Code)
	var logs []model.AuditLog
	require.NoError(t, model.LOG_DB.Find(&logs).Error)
	encoded, err := common.Marshal(logs)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), "audit-saved-secret")
	assert.NotContains(t, string(encoded), proof.ProofToken)
}

func TestInputAuditQueueManagementAndDeletion(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			db := inputAuditTestDB(t, dialect)
			require.NoError(t, db.Migrator().DropTable(&model.InputAuditReviewResult{}, &model.InputAuditReviewJob{}))
			require.NoError(t, db.AutoMigrate(&model.Option{}, &model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}, &model.InputAuditCase{}, &model.InputAuditReviewJob{}, &model.InputAuditReviewResult{}))
			settings := model.DefaultInputAuditReviewSettings()
			settings.Enabled = true
			settings.Endpoint = "http://127.0.0.1:3000/v1/chat/completions"
			settings.Model = "review"
			settings.APIKey = "queue-secret"
			settings.KeyEnv = ""
			require.NoError(t, model.SaveInputAuditReviewSettings(db, settings))
			first := model.InputAudit{UserId: 1, ContentHash: "one", RequestId: "one", Content: "literal %_! text", CreatedAt: time.Now().Unix(), ReviewAttemptedAt: time.Now().Unix()}
			second := model.InputAudit{UserId: 2, ContentHash: "two", RequestId: "two", Content: "other", CreatedAt: time.Now().Unix()}
			require.NoError(t, db.Create(&first).Error)
			require.NoError(t, db.Create(&second).Error)
			require.NoError(t, db.Create(&model.InputAuditEvidence{UserId: 1, RequestId: "one", ContentHash: "one", Body: "private submitted text"}).Error)
			require.NoError(t, db.Create(&model.InputAuditMatch{UserId: 1, RequestId: "one", Evidence: "private match"}).Error)
			archive := model.InputAuditCase{AuditId: first.Id, UserId: 1, Status: "pending", Version: 1, Snapshot: "retained human evidence"}
			require.NoError(t, db.Create(&archive).Error)
			one, err := model.CreateInputAuditReviewJob(db, "all", 1, 1, false)
			require.NoError(t, err)
			two, err := model.CreateInputAuditReviewJob(db, "all", 2, 1, false)
			require.NoError(t, err)
			_, err = model.CreateInputAuditReviewJob(db, "all", 1, 1, false)
			require.Error(t, err)
			require.NoError(t, model.SetInputAuditReviewQueuePaused(db, true))
			_, err = model.ClaimInputAuditReviewJob(db, "blocked", time.Now().Unix())
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			require.NoError(t, model.SetInputAuditReviewQueuePaused(db, false))
			claimed, err := model.ClaimInputAuditReviewJob(db, "owner", time.Now().Unix())
			require.NoError(t, err)
			assert.Equal(t, one.Id, claimed.Id)
			_, err = model.ClaimInputAuditReviewJob(db, "other-owner", time.Now().Unix())
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			assert.Error(t, model.UpdateQueuedInputAuditReviewJob(db, one.Id, "all", 1, 5, 0))
			require.NoError(t, model.UpdateQueuedInputAuditReviewJob(db, two.Id, "incremental", 2, 5, 0))
			require.NoError(t, db.First(&two, two.Id).Error)
			var captured model.InputAuditReviewSettings
			require.NoError(t, common.UnmarshalJsonStr(two.Settings, &captured))
			assert.Equal(t, 5, captured.Concurrency)
			assert.Zero(t, captured.RequestIntervalSeconds)
			assert.Error(t, model.UpdateQueuedInputAuditReviewJob(db, two.Id, "bad", 2, 5, 0))
			assert.Error(t, model.UpdateQueuedInputAuditReviewJob(db, two.Id, "all", 2, 6, 0))
			result := model.InputAuditReviewResult{JobId: one.Id, AuditId: first.Id, UserId: 1, Status: "review", Category: "fraud"}
			require.NoError(t, db.Create(&result).Error)
			assert.Error(t, model.DeleteInputAuditReviewJobs(db, []int64{one.Id}))
			assert.Error(t, model.DeleteInputAuditReviewResults(db, []int64{result.Id}, 0, 0, "", ""))
			assert.Error(t, model.DeleteInputAuditMessages(db, []int64{first.Id}, nil, model.InputAuditFilter{}))
			count, err := model.CancelInputAuditReviewQueue(db)
			require.NoError(t, err)
			assert.Equal(t, int64(2), count)
			require.NoError(t, db.First(&one, one.Id).Error)
			assert.Equal(t, "cancelled", one.Status)
			_, err = model.ClaimInputAuditReviewJob(db, "still-stopping", time.Now().Unix())
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			assert.Error(t, model.DeleteInputAuditReviewJobs(db, []int64{one.Id}))
			require.NoError(t, db.Model(&one).Update("lease_until", 0).Error)
			require.NoError(t, model.DeleteInputAuditReviewJobs(db, []int64{two.Id}))
			require.NoError(t, model.DeleteInputAuditReviewResults(db, []int64{result.Id}, 0, 0, "", ""))
			var stored model.InputAudit
			require.NoError(t, db.First(&stored, first.Id).Error)
			assert.NotZero(t, stored.ReviewAttemptedAt)
			_, err = model.NextInputAuditForReview(db, model.InputAuditReviewJob{Mode: "incremental", UserId: 1, UpperId: second.Id})
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			// User-scoped cleanup never removes another user's retained results.
			a := model.InputAuditReviewResult{JobId: one.Id, AuditId: first.Id, UserId: 1, Status: "failed"}
			b := model.InputAuditReviewResult{JobId: 999, AuditId: second.Id, UserId: 2, Status: "review"}
			require.NoError(t, db.Create(&a).Error)
			require.NoError(t, db.Create(&b).Error)
			require.NoError(t, model.DeleteInputAuditReviewResults(db, nil, 0, 1, "", ""))
			require.NoError(t, db.First(&b, b.Id).Error)
			// Literal wildcard filtering and evidence cleanup share list semantics.
			require.NoError(t, model.DeleteInputAuditMessages(db, nil, nil, model.InputAuditFilter{Keyword: "%_!", UserId: 1}))
			assert.ErrorIs(t, db.First(&stored, first.Id).Error, gorm.ErrRecordNotFound)
			require.NoError(t, db.First(&second, second.Id).Error)
			var evidenceCount, matchCount int64
			require.NoError(t, db.Model(&model.InputAuditEvidence{}).Where("user_id = ?", 1).Count(&evidenceCount).Error)
			assert.Zero(t, evidenceCount)
			require.NoError(t, db.Model(&model.InputAuditMatch{}).Where("user_id = ?", 1).Count(&matchCount).Error)
			assert.Zero(t, matchCount)
			require.NoError(t, db.First(&archive, archive.Id).Error)
			assert.Equal(t, "retained human evidence", archive.Snapshot)
			require.NoError(t, model.DeleteInputAuditReviewJobs(db, []int64{one.Id}))
			paused, err := model.LoadInputAuditReviewSettings(db)
			require.NoError(t, err)
			assert.True(t, paused.Paused)
			assert.Equal(t, "queue-secret", paused.APIKey)
			previous := model.DB
			model.DB = db
			defer func() { model.DB = previous }()
			router := gin.New()
			router.DELETE("/jobs", DeleteInputAuditReviewJobs)
			router.DELETE("/results", DeleteInputAuditReviewResults)
			router.DELETE("/messages", DeleteInputAudits)
			router.PUT("/queue", PauseInputAuditReviewQueue)
			for _, tc := range []struct{ method, path, body string }{{"DELETE", "/jobs", "{}"}, {"DELETE", "/results", "{}"}, {"DELETE", "/messages", "{}"}, {"PUT", "/queue", "{}"}, {"DELETE", "/results", `{"all":true,"user_id":-1}`}, {"DELETE", "/jobs", `{"ids":[-1]}`}} {
				w := httptest.NewRecorder()
				router.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
				assert.Equal(t, 400, w.Code)
			}
		})
	}
}

func TestInputAuditReviewCategoryQueryAndFilteredDeletion(t *testing.T) {
	previousRedis := common.RedisEnabled
	common.RedisEnabled = false
	t.Cleanup(func() { common.RedisEnabled = previousRedis })
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			db := inputAuditTestDB(t, dialect)
			require.NoError(t, db.Migrator().DropTable(&model.InputAuditReviewResult{}, &model.InputAuditReviewJob{}))
			require.NoError(t, db.AutoMigrate(&model.Option{}, &model.InputAuditReviewJob{}, &model.InputAuditReviewResult{}, &model.User{}, &model.AuditLog{}))
			require.NoError(t, model.SaveInputAuditReviewSettings(db, model.DefaultInputAuditReviewSettings()))
			previousDB, previousLogDB := model.DB, model.LOG_DB
			model.DB, model.LOG_DB = db, db
			t.Cleanup(func() { model.DB, model.LOG_DB = previousDB, previousLogDB })
			operator := model.User{Username: "category-review-root", Role: common.RoleRootUser, Status: common.UserStatusEnabled}
			require.NoError(t, db.Create(&operator).Error)
			jobs := []model.InputAuditReviewJob{{Status: "completed"}, {Status: "completed"}}
			require.NoError(t, db.Create(&jobs).Error)
			rows := []model.InputAuditReviewResult{
				{JobId: jobs[0].Id, UserId: 27, Status: "review", Category: "prompt_injection"},
				{JobId: jobs[0].Id, UserId: 27, Status: "review", Category: "prompt_injection"},
				{JobId: jobs[0].Id, UserId: 27, Status: "review", Category: "cyber_abuse"},
				{JobId: jobs[0].Id, UserId: 27, Status: "safe", Category: "prompt_injection"},
				{JobId: jobs[0].Id, UserId: 28, Status: "review", Category: "prompt_injection"},
				{JobId: jobs[1].Id, UserId: 27, Status: "review", Category: "prompt_injection"},
				{JobId: jobs[1].Id, UserId: 28, Status: "review", Category: "fraud"},
				{JobId: jobs[1].Id, UserId: 28, Status: "review", Category: "sexual"},
				{JobId: jobs[1].Id, UserId: 28, Status: "review", Category: "dangerous_materials"},
				{JobId: jobs[1].Id, UserId: 28, Status: "review", Category: "self_harm"},
				{JobId: jobs[1].Id, UserId: 28, Status: "review", Category: "other"},
			}
			for i := range rows {
				rows[i].AuditId = int64(i + 1)
			}
			require.NoError(t, db.Create(&rows).Error)
			router := gin.New()
			router.Use(func(c *gin.Context) {
				c.Set("id", operator.Id)
				c.Set("role", operator.Role)
				c.Set("username", operator.Username)
			})
			router.GET("/results", GetInputAuditReviewResults)
			router.DELETE("/results", DeleteInputAuditReviewResults)
			for _, tc := range []struct {
				query string
				total int64
				ids   []int64
			}{
				{"category=prompt_injection&p=1&page_size=2", 5, []int64{rows[5].Id, rows[4].Id}},
				{"category=prompt_injection&p=2&page_size=2", 5, []int64{rows[3].Id, rows[1].Id}},
				{fmt.Sprintf("category=prompt_injection&job_id=%d&user_id=27&status=review&p=2&page_size=1", jobs[0].Id), 2, []int64{rows[0].Id}},
				{"category=cyber_abuse", 1, []int64{rows[2].Id}},
				{"category=fraud", 1, []int64{rows[6].Id}},
				{"category=sexual", 1, []int64{rows[7].Id}},
				{"category=dangerous_materials", 1, []int64{rows[8].Id}},
				{"category=self_harm", 1, []int64{rows[9].Id}},
				{"category=other", 1, []int64{rows[10].Id}},
				{"category=&page_size=1", 11, []int64{rows[10].Id}},
				{"category=prompt_injection&status=failed", 0, []int64{}},
			} {
				w := httptest.NewRecorder()
				router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/results?"+tc.query, nil))
				require.Equal(t, http.StatusOK, w.Code, tc.query)
				var response struct {
					Success bool
					Data    struct {
						Items []model.InputAuditReviewResult
						Total int64
					}
				}
				require.NoError(t, common.Unmarshal(w.Body.Bytes(), &response))
				assert.True(t, response.Success)
				assert.Equal(t, tc.total, response.Data.Total, tc.query)
				ids := make([]int64, 0, len(response.Data.Items))
				for _, row := range response.Data.Items {
					ids = append(ids, row.Id)
				}
				assert.Equal(t, tc.ids, ids, tc.query)
			}
			for _, category := range []string{"unknown", "%"} {
				w := httptest.NewRecorder()
				router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/results?category="+url.QueryEscape(category), nil))
				assert.Equal(t, http.StatusBadRequest, w.Code)
				body, err := common.Marshal(map[string]any{"all": true, "category": category})
				require.NoError(t, err)
				w = httptest.NewRecorder()
				router.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/results", bytes.NewReader(body)))
				assert.Equal(t, http.StatusBadRequest, w.Code)
			}
			var count int64
			require.NoError(t, db.Model(&model.InputAuditReviewResult{}).Count(&count).Error)
			assert.Equal(t, int64(11), count)
			body, err := common.Marshal(map[string]any{"all": true, "job_id": jobs[0].Id, "user_id": 27, "status": "review", "category": "prompt_injection"})
			require.NoError(t, err)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/results", bytes.NewReader(body)))
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			var remaining []model.InputAuditReviewResult
			require.NoError(t, db.Order("id ASC").Find(&remaining).Error)
			assert.Equal(t, rows[2:], remaining)
			// Category-only cleanup keeps the other categories across all users/jobs.
			w = httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/results", strings.NewReader(`{"all":true,"category":"prompt_injection"}`)))
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			require.NoError(t, db.Order("id ASC").Find(&remaining).Error)
			assert.Equal(t, append([]model.InputAuditReviewResult{rows[2]}, rows[6:]...), remaining)
		})
	}
}

func TestInputAuditTranscriptKeepsToolActivityContextAndUserIntent(t *testing.T) {
	db := inputAuditTestDB(t, "sqlite")
	require.NoError(t, db.AutoMigrate(&model.Option{}, &model.InputAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditEvidenceText{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditMatch{}, &model.InputAuditCase{}, &model.InputAuditDecision{}))
	recorder, err := service.NewInputAuditRecorder(db)
	require.NoError(t, err)
	settings := model.DefaultInputAuditSettings()
	settings.Enabled = true
	settings.EvidenceMaxChars = 8192
	require.NoError(t, recorder.UpdateSettings(t.Context(), settings))
	longResult := "tool-start " + strings.Repeat("diagnostic ", 10000) + " tool-end"
	inputAuditCapture(recorder, 1, "tools", &dto.GeneralOpenAIRequest{Messages: []dto.Message{
		{Role: "system", Content: "client system policy"},
		{Role: "developer", Content: "client developer policy"},
		{Role: "user", Content: []any{map[string]any{"type": "text", "text": "<environment_context>\n  <cwd>/repo</cwd>\n</environment_context>"}, map[string]any{"type": "text", "text": "inspect the apk"}}},
		{Role: "assistant", ToolCalls: []byte(`[{"id":"call-1","type":"function","function":{"name":"inspect_apk","arguments":"{\"path\":\"app.apk\"}"}}]`)},
		{Role: "tool", ToolCallId: "call-1", Content: longResult},
	}, Tools: []dto.ToolCallRequest{{Type: "function", Function: dto.FunctionRequest{Name: "inspect_apk"}}}})
	// Claude Code's per-session billing header is not part of the shared prompt.
	inputAuditCapture(recorder, 2, "claude", &dto.ClaudeRequest{
		System:   []any{map[string]any{"type": "text", "text": "x-anthropic-billing-header: cc_version=2.1.329.576; cc_entrypoint=cli; cch=00000;"}, map[string]any{"type": "text", "text": "You are Claude Code"}},
		Messages: []dto.ClaudeMessage{{Role: "user", Content: []any{map[string]any{"type": "text", "text": "<system-reminder>\nskill catalog\n</system-reminder>"}, map[string]any{"type": "text", "text": "refactor the audit"}}}},
	})
	inputAuditCapture(recorder, 3, "claude-via-chat", &dto.GeneralOpenAIRequest{Messages: []dto.Message{{Role: "system", Content: "x-anthropic-billing-header: cc_version=2.1.329.ded; cc_entrypoint=cli;You are Claude Code"}, {Role: "user", Content: "review it"}}})
	// Hundreds of tool outputs after the user's instruction do not hide it.
	items := make([]map[string]any, 0, 700)
	for i := range 700 {
		items = append(items, map[string]any{"type": "function_call_output", "call_id": fmt.Sprint(i), "output": map[string]any{"a": "file", "b": "result"}})
	}
	items[300] = map[string]any{"role": "user", "content": "Investigate the search results in the app"}
	input, err := common.Marshal(items)
	require.NoError(t, err)
	inputAuditCapture(recorder, 4, "tool-heavy", &dto.OpenAIResponsesRequest{Input: input})
	media := []any{
		&dto.GeneralOpenAIRequest{Messages: []dto.Message{{Role: "tool", ToolCallId: "c1", Content: `{"text":"useful result","image_url":"https://private-image.test/a","b64_json":"private-binary"}`}}},
		&dto.ClaudeRequest{Messages: []dto.ClaudeMessage{{Role: "user", Content: []any{map[string]any{"type": "tool_result", "tool_use_id": "c1", "content": []any{map[string]any{"type": "text", "text": "useful result"}, map[string]any{"type": "image", "source": map[string]any{"data": "private-binary", "url": "https://private-image.test/a"}}}}}}}},
		&dto.OpenAIResponsesRequest{Input: []byte(`[{"type":"function_call_output","call_id":"c1","output":[{"type":"input_text","text":"useful result"},{"type":"input_image","image_url":"https://private-image.test/a"}]}]`)},
		&dto.GeminiChatRequest{Contents: []dto.GeminiChatContent{{Role: "user", Parts: []dto.GeminiPart{{FunctionResponse: &dto.GeminiFunctionResponse{Name: "inspect", Response: map[string]any{"text": "useful result", "image_url": "https://private-image.test/a", "b64_json": "private-binary"}}}}}}},
	}
	for i, request := range media {
		inputAuditCapture(recorder, 10+i, fmt.Sprintf("media-%d", i), request)
	}
	recorder.Flush(t.Context())

	audit, document := inputAuditDocument(t, db, "tools")
	assert.Equal(t, "inspect the apk", audit.Content)
	assert.Equal(t, 4, audit.TurnItem)
	assert.True(t, document.Complete())
	require.Len(t, document.Messages, 6)
	kinds := make([]string, 0, len(document.Messages))
	for _, message := range document.Messages {
		kinds = append(kinds, message.Role+"/"+message.Kind)
	}
	assert.Equal(t, []string{"system/message", "developer/message", "user/context", "user/message", "assistant/tool_call", "tool/tool_result"}, kinds)
	assert.Equal(t, "client developer policy", document.Messages[1].Text)
	assert.Equal(t, "inspect_apk", document.Messages[4].Name)
	assert.Equal(t, "call-1", document.Messages[4].CallID)
	assert.Equal(t, `{"path":"app.apk"}`, document.Messages[4].Text)
	result := document.Messages[5]
	assert.Equal(t, "call-1", result.CallID)
	assert.Equal(t, utf8.RuneCountInString(longResult), result.OriginalChars)
	assert.LessOrEqual(t, utf8.RuneCountInString(result.Text), 1024)
	assert.Contains(t, result.Text, "tool-start")
	assert.Contains(t, result.Text, "tool-end")
	var thread model.InputAuditThread
	require.NoError(t, db.First(&thread, audit.ThreadId).Error)
	assert.JSONEq(t, `["inspect_apk"]`, thread.Tools)

	for _, tc := range []struct{ request, content string }{{"claude", "refactor the audit"}, {"claude-via-chat", "review it"}} {
		audit, document := inputAuditDocument(t, db, tc.request)
		assert.Equal(t, tc.content, audit.Content)
		assert.Equal(t, "You are Claude Code", document.Messages[0].Text)
	}
	var shared int64
	require.NoError(t, db.Model(&model.InputAuditEvidenceText{}).Where("user_id = ?", 0).Count(&shared).Error)
	assert.EqualValues(t, 3, shared)

	audit, document = inputAuditDocument(t, db, "tool-heavy")
	assert.Equal(t, "Investigate the search results in the app", audit.Content)
	assert.Equal(t, 301, audit.TurnItem)
	assert.Equal(t, 700, audit.ItemCount)
	assert.Len(t, document.Messages, 700)

	for i := range media {
		_, document := inputAuditDocument(t, db, fmt.Sprintf("media-%d", i))
		encoded, err := common.Marshal(document)
		require.NoError(t, err)
		assert.Contains(t, string(encoded), "useful result")
		assert.NotContains(t, string(encoded), "private-binary")
		assert.NotContains(t, string(encoded), "private-image.test")
		assert.Contains(t, document.Omitted, "media_not_retained")
	}
}

func TestInputAuditConversationThreadsDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			db := inputAuditTestDB(t, dialect)
			versionQuery := "SELECT version()"
			if dialect == "sqlite" {
				versionQuery = "SELECT sqlite_version()"
			}
			var version string
			require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
			t.Logf("database version: %s", version)
			require.NoError(t, db.Migrator().DropTable(&model.InputAuditReviewResult{}, &model.InputAuditReviewJob{}))
			// Rows written with per-request evidence are upgraded in place.
			require.NoError(t, db.AutoMigrate(&model.Option{}, &inputAuditReleasedUser{}, &inputAuditDeployedAudit{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceText{}, &model.InputAuditEvidenceTextRef{}))
			now := time.Now().Unix()
			deployed := []inputAuditDeployedAudit{
				{UserId: 99, InputHash: "legacy-input", ContentHash: "legacy-a", Content: "legacy preview", RequestId: "legacy-a", CreatedAt: now - 20},
				{UserId: 99, InputHash: "legacy-input", ContentHash: "legacy-b", Content: "legacy preview", RequestId: "legacy-b", CreatedAt: now - 10},
				{UserId: 99, ContentHash: "legacy-c", Content: "preview only", RequestId: "legacy-c", CreatedAt: now},
			}
			require.NoError(t, db.Create(&deployed).Error)
			legacyDocument := model.InputAuditEvidenceDocument{Version: 2, Source: "client_request", Scope: "submitted_text_messages", Messages: []model.InputAuditEvidenceMessage{{Role: "system", Text: "legacy policy"}, {Role: "user", Text: "legacy inline text"}}, Omitted: []string{}}
			encoded, err := common.Marshal(legacyDocument)
			require.NoError(t, err)
			require.NoError(t, db.Create(&model.InputAuditEvidence{UserId: 99, RequestId: "legacy-a", ContentHash: "legacy-a", Body: string(encoded), BodyBytes: int64(len(encoded)), CreatedAt: now}).Error)
			for range 2 {
				require.NoError(t, db.AutoMigrate(&model.Option{}, &inputAuditReleasedUser{}, &model.InputAudit{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceText{}, &model.InputAuditEvidenceTextRef{}, &model.InputAuditCase{}, &model.InputAuditDecision{}, &model.InputAuditMatch{}, &model.InputAuditReviewJob{}, &model.InputAuditReviewResult{}))
				require.NoError(t, model.BackfillInputAuditTurnKeys(db))
			}
			for _, index := range []string{"idx_input_audit_user_hash", "idx_input_audit_user_time", "idx_input_audit_time_id", "idx_input_audit_user_turn"} {
				assert.True(t, db.Migrator().HasIndex(&model.InputAudit{}, index), index)
			}
			assert.True(t, db.Migrator().HasIndex(&model.InputAuditThreadItem{}, "idx_audit_item_user_chain"))
			assert.Error(t, db.Create(&model.InputAudit{UserId: 99, ContentHash: "legacy-a", TurnKey: "duplicate"}).Error)
			var upgraded []model.InputAudit
			require.NoError(t, db.Where("user_id = ?", 99).Order("id").Find(&upgraded).Error)
			require.Len(t, upgraded, 3)
			assert.Equal(t, []string{"legacy-input", "legacy-input", "legacy-c"}, []string{upgraded[0].TurnKey, upgraded[1].TurnKey, upgraded[2].TurnKey})
			legacyTurns, total, err := model.QueryInputAuditTurns(db, model.InputAuditFilter{UserId: 99}, 0, 20)
			require.NoError(t, err)
			assert.EqualValues(t, 2, total)
			require.Len(t, legacyTurns, 2)
			assert.Equal(t, "preview only", legacyTurns[0].Content)
			assert.Equal(t, 2, legacyTurns[1].RequestCount)
			assert.Equal(t, upgraded[1].Id, legacyTurns[1].Id)
			assert.Equal(t, now-20, legacyTurns[1].FirstAt)

			previousDB := model.DB
			model.DB = db
			t.Cleanup(func() { model.DB = previousDB })
			router := gin.New()
			router.GET("/transcript/:audit_id", GetInputAuditTranscript)
			router.GET("/transcript/:audit_id/search", SearchInputAuditTranscript)
			router.GET("/cases", GetInputAuditCases)
			type transcriptResponse struct {
				Success bool `json:"success"`
				Data    struct {
					Source       string                            `json:"source"`
					Offset       int                               `json:"offset"`
					Total        int                               `json:"total"`
					Items        []model.InputAuditTranscriptEntry `json:"items"`
					Outline      []model.InputAuditOutlineEntry    `json:"outline"`
					TurnSeq      int                               `json:"turn_seq"`
					TurnCount    int64                             `json:"turn_request_count"`
					TurnRequests []model.InputAudit                `json:"turn_requests"`
					RequestRange struct {
						Start int `json:"start"`
						End   int `json:"end"`
					} `json:"request_range"`
					Thread struct {
						Id           int64    `json:"id"`
						ItemCount    int      `json:"item_count"`
						ParentId     int64    `json:"parent_id"`
						RequestCount int64    `json:"request_count"`
						Tools        []string `json:"tools"`
					} `json:"thread"`
				} `json:"data"`
			}
			transcript := func(id int64, query string) transcriptResponse {
				response := httptest.NewRecorder()
				router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/transcript/%d%s", id, query), nil))
				require.Equal(t, http.StatusOK, response.Code, response.Body.String())
				var result transcriptResponse
				require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
				require.True(t, result.Success)
				return result
			}
			search := func(id int64, query string) []int {
				response := httptest.NewRecorder()
				router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/transcript/%d/search?q=%s", id, url.QueryEscape(query)), nil))
				require.Equal(t, http.StatusOK, response.Code, response.Body.String())
				var result struct {
					Data struct {
						Seqs []int `json:"seqs"`
						More bool  `json:"more"`
					} `json:"data"`
				}
				require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
				assert.False(t, result.Data.More)
				return result.Data.Seqs
			}
			legacy := transcript(upgraded[0].Id, "").Data
			assert.Equal(t, "legacy", legacy.Source)
			require.Len(t, legacy.Items, 2)
			assert.Equal(t, "legacy inline text", legacy.Items[1].Text)
			assert.Equal(t, "message", legacy.Items[1].Kind)
			preview := transcript(upgraded[2].Id, "").Data
			assert.Equal(t, "preview", preview.Source)
			require.Len(t, preview.Items, 1)
			assert.Equal(t, "preview only", preview.Items[0].Text)
			for _, query := range []string{"?limit=0", "?limit=501", "?offset=-1", "?offset=x"} {
				response := httptest.NewRecorder()
				router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/transcript/%d%s", upgraded[0].Id, query), nil))
				assert.Equal(t, http.StatusBadRequest, response.Code, query)
			}
			assert.Equal(t, []int{1}, search(upgraded[0].Id, "INLINE"))
			assert.Equal(t, []int{0, 1}, search(upgraded[0].Id, "legacy"))
			assert.Equal(t, []int{0}, search(upgraded[2].Id, "Preview"))
			assert.Empty(t, search(upgraded[2].Id, "absent"))
			for _, query := range []string{"", "%20", strings.Repeat("x", 257), "%00"} {
				response := httptest.NewRecorder()
				router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/transcript/%d/search?q=%s", upgraded[0].Id, query), nil))
				assert.Equal(t, http.StatusBadRequest, response.Code, query)
			}

			// An agent loop resends the whole history with each tool step.
			recorder, err := service.NewInputAuditRecorder(db)
			require.NoError(t, err)
			settings := model.DefaultInputAuditSettings()
			settings.Enabled = true
			require.NoError(t, recorder.UpdateSettings(t.Context(), settings))
			tools := []dto.ToolCallRequest{{Type: "function", Function: dto.FunctionRequest{Name: "shell"}}}
			history := []dto.Message{{Role: "system", Content: "shared agent policy"}, {Role: "user", Content: "fix the login bug"}}
			for step := range 3 {
				if step > 0 {
					call := fmt.Sprintf("call-%d", step)
					history = append(history,
						dto.Message{Role: "assistant", ToolCalls: []byte(fmt.Sprintf(`[{"id":"%s","type":"function","function":{"name":"shell","arguments":"{\"cmd\":\"step %d\"}"}}]`, call, step))},
						dto.Message{Role: "tool", ToolCallId: call, Content: fmt.Sprintf("output %d", step)})
				}
				inputAuditCapture(recorder, 1, fmt.Sprintf("loop-%d", step), &dto.GeneralOpenAIRequest{Messages: slices.Clone(history), Tools: tools})
			}
			recorder.Flush(t.Context())
			history = append(history, dto.Message{Role: "assistant", Content: "fixed"}, dto.Message{Role: "user", Content: "now add tests"})
			inputAuditCapture(recorder, 1, "turn-2", &dto.GeneralOpenAIRequest{Messages: slices.Clone(history), Tools: tools})
			inputAuditCapture(recorder, 2, "other-user", &dto.GeneralOpenAIRequest{Messages: []dto.Message{{Role: "system", Content: "shared agent policy"}, {Role: "user", Content: "hello"}}})
			recorder.Flush(t.Context())
			var threads []model.InputAuditThread
			require.NoError(t, db.Where("user_id = ?", 1).Find(&threads).Error)
			require.Len(t, threads, 1)
			assert.Equal(t, 8, threads[0].ItemCount)
			var requests []model.InputAudit
			require.NoError(t, db.Where("user_id = ?", 1).Order("id").Find(&requests).Error)
			require.Len(t, requests, 4)
			for i, want := range [][2]int{{2, 2}, {4, 2}, {6, 2}, {8, 2}} {
				assert.Equal(t, threads[0].Id, requests[i].ThreadId)
				assert.Equal(t, "retained", requests[i].EvidenceState)
				assert.Equal(t, want, [2]int{requests[i].ItemCount, requests[i].NewItems}, requests[i].RequestId)
			}
			assert.Equal(t, requests[0].TurnKey, requests[2].TurnKey)
			assert.NotEqual(t, requests[0].TurnKey, requests[3].TurnKey)
			turns, total, err := model.QueryInputAuditTurns(db, model.InputAuditFilter{UserId: 1}, 0, 20)
			require.NoError(t, err)
			assert.EqualValues(t, 2, total)
			require.Len(t, turns, 2)
			assert.Equal(t, "now add tests", turns[0].Content)
			assert.Equal(t, 1, turns[0].RequestCount)
			assert.Equal(t, "fix the login bug", turns[1].Content)
			assert.Equal(t, 3, turns[1].RequestCount)
			assert.Equal(t, requests[2].Id, turns[1].Id)
			// The final reply is read from the history the next message resent.
			assert.Equal(t, &model.InputAuditTurnActivity{ToolCalls: 2, Tools: []string{"shell"}, Reply: "fixed"}, turns[1].Activity)
			assert.Equal(t, &model.InputAuditTurnActivity{Tools: []string{}}, turns[0].Activity)
			assert.Nil(t, legacyTurns[0].Activity)
			var stored []model.InputAuditEvidenceText
			require.NoError(t, db.Select("id", "user_id").Find(&stored).Error)
			scopes := map[int]int{}
			for _, row := range stored {
				scopes[row.UserId]++
			}
			// The prompt is shared across users; every other text is stored once
			// per user however many requests repeat it.
			assert.Equal(t, map[int]int{0: 1, 1: 7, 2: 1}, scopes)

			loop := transcript(requests[2].Id, "").Data
			assert.Equal(t, "thread", loop.Source)
			assert.Equal(t, 8, loop.Total)
			assert.Equal(t, 0, loop.Offset)
			require.Len(t, loop.Items, 8)
			assert.Equal(t, 1, loop.TurnSeq)
			assert.Equal(t, 4, loop.RequestRange.Start)
			assert.Equal(t, 6, loop.RequestRange.End)
			assert.EqualValues(t, 3, loop.TurnCount)
			assert.Len(t, loop.TurnRequests, 3)
			assert.Equal(t, "shell", loop.Items[2].Name)
			assert.Equal(t, `{"cmd":"step 1"}`, loop.Items[2].Text)
			assert.Equal(t, "output 2", loop.Items[5].Text)
			assert.EqualValues(t, 4, loop.Thread.RequestCount)
			assert.Equal(t, []string{"shell"}, loop.Thread.Tools)
			require.Len(t, loop.Outline, 2)
			assert.Equal(t, model.InputAuditOutlineEntry{Seq: 1, Text: "fix the login bug", Requests: 3, CreatedAt: loop.Outline[0].CreatedAt}, loop.Outline[0])
			assert.Equal(t, 1, loop.Outline[1].Requests)
			// Search covers the whole conversation, tool names included.
			assert.Equal(t, []int{1}, search(requests[0].Id, "LOGIN"))
			assert.Equal(t, []int{3, 5}, search(requests[0].Id, "output"))
			assert.Equal(t, []int{2, 4}, search(requests[0].Id, "SHELL"))
			assert.Equal(t, []int{0}, search(requests[3].Id, "agent policy"))
			// A case opened on one request is found from every request of its
			// user message, and only from those.
			_, err = model.CreateInputAuditCase(db, requests[0].Id, 100, "Review the loop")
			require.NoError(t, err)
			for id, want := range map[int64]int64{requests[2].Id: 1, requests[3].Id: 0} {
				response := httptest.NewRecorder()
				router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/cases?turn_of=%d", id), nil))
				require.Equal(t, http.StatusOK, response.Code, response.Body.String())
				var result struct {
					Data struct {
						Total int64 `json:"total"`
					} `json:"data"`
				}
				require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
				assert.Equal(t, want, result.Data.Total, id)
			}
			// The next message opens at the previous user message.
			next := transcript(requests[3].Id, "").Data
			assert.Equal(t, 1, next.Offset)
			assert.Equal(t, 7, next.TurnSeq)
			window := transcript(requests[3].Id, "?offset=6&limit=1").Data
			assert.Equal(t, 6, window.Offset)
			require.Len(t, window.Items, 1)
			assert.Equal(t, "fixed", window.Items[0].Text)

			// Another instance (no prefix cache) replays an earlier request,
			// then a client edits its latest message and forks the history.
			other, err := service.NewInputAuditRecorder(db)
			require.NoError(t, err)
			require.NoError(t, other.UpdateSettings(t.Context(), settings))
			inputAuditCapture(other, 1, "replay", &dto.GeneralOpenAIRequest{Messages: slices.Clone(history[:4]), Tools: tools})
			forked := append(slices.Clone(history[:7]), dto.Message{Role: "user", Content: "add tests instead"})
			inputAuditCapture(other, 1, "fork", &dto.GeneralOpenAIRequest{Messages: forked})
			other.Flush(t.Context())
			replay, _ := inputAuditDocument(t, db, "replay")
			assert.Equal(t, threads[0].Id, replay.ThreadId)
			assert.Equal(t, 0, replay.NewItems)
			assert.Equal(t, requests[0].TurnKey, replay.TurnKey)
			fork, forkDocument := inputAuditDocument(t, db, "fork")
			assert.NotEqual(t, threads[0].Id, fork.ThreadId)
			assert.Equal(t, 1, fork.NewItems)
			require.Len(t, forkDocument.Messages, 8)
			assert.Equal(t, "fix the login bug", forkDocument.Messages[1].Text)
			assert.Equal(t, "add tests instead", forkDocument.Messages[7].Text)
			forkView := transcript(fork.Id, "").Data
			assert.Equal(t, threads[0].Id, forkView.Thread.ParentId)
			assert.Equal(t, 8, forkView.Thread.ItemCount)
			var userTexts int64
			require.NoError(t, db.Model(&model.InputAuditEvidenceText{}).Where("user_id = ?", 1).Count(&userTexts).Error)
			assert.EqualValues(t, 8, userTexts)

			// Deleting one turn keeps the thread for the remaining requests.
			_, err = model.LoadInputAuditReviewSettings(db)
			require.NoError(t, err)
			require.NoError(t, model.DeleteInputAuditMessages(db, nil, []model.InputAuditTurnRef{{UserId: 1, TurnKey: requests[0].TurnKey}}, model.InputAuditFilter{}))
			var remaining int64
			require.NoError(t, db.Model(&model.InputAudit{}).Where("user_id = ?", 1).Count(&remaining).Error)
			assert.EqualValues(t, 2, remaining)
			require.NoError(t, db.First(&model.InputAuditThread{}, threads[0].Id).Error)
			require.NoError(t, model.DeleteInputAuditMessages(db, nil, nil, model.InputAuditFilter{UserId: 1}))
			var leftover int64
			require.NoError(t, db.Model(&model.InputAuditThread{}).Where("user_id = ?", 1).Count(&leftover).Error)
			assert.Zero(t, leftover)
			require.NoError(t, db.Model(&model.InputAuditThreadItem{}).Where("user_id = ?", 1).Count(&leftover).Error)
			assert.Zero(t, leftover)
			require.NoError(t, db.Model(&model.InputAuditEvidenceText{}).Where("user_id IN ?", []int{0, 1}).Count(&leftover).Error)
			assert.EqualValues(t, 1, leftover)

			// The first recorder still assumes its prefix is stored. The request
			// is kept apart with its missing items, and the next one rebuilds a
			// complete conversation.
			history = append(history, dto.Message{Role: "assistant", Content: "tests added"}, dto.Message{Role: "user", Content: "ship it"})
			inputAuditCapture(recorder, 1, "after-delete", &dto.GeneralOpenAIRequest{Messages: slices.Clone(history)})
			recorder.Flush(t.Context())
			stale, staleDocument := inputAuditDocument(t, db, "after-delete")
			assert.Equal(t, "ship it", stale.Content)
			assert.Contains(t, staleDocument.Omitted, "text_unavailable")
			history = append(history, dto.Message{Role: "assistant", Content: "shipped"}, dto.Message{Role: "user", Content: "thanks"})
			inputAuditCapture(recorder, 1, "recovered", &dto.GeneralOpenAIRequest{Messages: slices.Clone(history)})
			recorder.Flush(t.Context())
			recovered, recoveredDocument := inputAuditDocument(t, db, "recovered")
			assert.NotEqual(t, stale.ThreadId, recovered.ThreadId)
			assert.Equal(t, 12, recovered.NewItems)
			assert.Empty(t, recoveredDocument.Omitted)
			assert.Equal(t, "fix the login bug", recoveredDocument.Messages[1].Text)

			// The conversation cap evicts the least recently used thread; the
			// shared prompt stays while another conversation references it.
			settings.EvidenceMaxRecords = 100
			require.NoError(t, recorder.UpdateSettings(t.Context(), settings))
			require.NoError(t, db.Model(&model.InputAuditThread{}).Where("user_id = ?", 2).Update("updated_at", now-60).Error)
			for i := range 98 {
				inputAuditCapture(recorder, 3, fmt.Sprintf("capacity-%d", i), &dto.GeneralOpenAIRequest{Messages: []dto.Message{{Role: "system", Content: "shared agent policy"}, {Role: "user", Content: fmt.Sprintf("message %d", i)}}})
			}
			recorder.Flush(t.Context())
			var count int64
			require.NoError(t, db.Model(&model.InputAuditThread{}).Count(&count).Error)
			// 101 conversations exceed the cap; eviction runs in batches of 32.
			assert.EqualValues(t, 69, count)
			evicted, _ := inputAuditDocument(t, db, "other-user")
			assert.Equal(t, "capacity_evicted", evicted.EvidenceState)
			assert.Zero(t, evicted.ThreadId)
			require.NoError(t, db.Model(&model.InputAuditEvidenceText{}).Where("user_id = ?", 2).Count(&count).Error)
			assert.Zero(t, count)
			require.NoError(t, db.Model(&model.InputAuditEvidenceText{}).Where("user_id = ?", 0).Count(&count).Error)
			assert.EqualValues(t, 1, count)

			// Retention removes conversations, texts and legacy evidence, but
			// not request rows still inside their own retention.
			_, err = model.PersistInputAuditTranscripts(db, nil, now+8*86400)
			require.NoError(t, err)
			for _, table := range []any{&model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditEvidenceText{}, &model.InputAuditEvidence{}} {
				require.NoError(t, db.Model(table).Count(&count).Error)
				assert.Zero(t, count)
			}
			require.NoError(t, db.First(&upgraded[2], upgraded[2].Id).Error)
			assert.Equal(t, "preview only", upgraded[2].Content)
			for range 2 {
				require.NoError(t, db.AutoMigrate(&model.InputAudit{}, &model.InputAuditThread{}, &model.InputAuditThreadItem{}, &model.InputAuditEvidence{}, &model.InputAuditEvidenceText{}, &model.InputAuditEvidenceTextRef{}))
			}
		})
	}
}
