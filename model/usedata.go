package model

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// QuotaData 柱状图数据
type QuotaData struct {
	Id               int     `json:"id"`
	UserID           int     `json:"user_id" gorm:"index;index:idx_qdt_user_created,priority:1"`
	Username         string  `json:"username" gorm:"index:idx_qdt_model_user_name,priority:2;size:64;default:''"`
	ModelName        string  `json:"model_name" gorm:"index:idx_qdt_model_user_name,priority:1;size:64;default:''"`
	CreatedAt        int64   `json:"created_at" gorm:"bigint;index:idx_qdt_created_at,priority:2;index:idx_qdt_user_created,priority:2"`
	UseGroup         string  `json:"use_group" gorm:"index;size:64;default:''"`
	TokenID          int     `json:"token_id" gorm:"index;default:0"`
	ChannelID        int     `json:"channel_id" gorm:"index;default:0"`
	NodeName         string  `json:"node_name" gorm:"index;size:64;default:''"`
	TokenUsed        int     `json:"token_used" gorm:"default:0"`
	Count            int     `json:"count" gorm:"default:0"`
	Quota            int     `json:"quota" gorm:"default:0"`
	PromptTokens     int64   `json:"-" gorm:"default:0"`
	CompletionTokens int64   `json:"-" gorm:"default:0"`
	RefundQuota      int64   `json:"-" gorm:"default:0"`
	LastEventAt      int64   `json:"-" gorm:"default:0"`
	BucketID         *string `json:"-" gorm:"size:32;uniqueIndex:idx_qdt_bucket_id"`
	PortraitOnly     bool    `json:"-"`
	DashboardOnly    bool    `json:"-"`
	FullUsername     string  `json:"-" gorm:"type:text"`
	FullModelName    string  `json:"-" gorm:"type:text"`
	FullUseGroup     string  `json:"-" gorm:"type:text"`
	FullNodeName     string  `json:"-" gorm:"type:text"`
}

type QuotaDataLogParams struct {
	UserID           int
	Username         string
	ModelName        string
	Quota            int
	CreatedAt        int64
	TokenUsed        int
	PromptTokens     int
	CompletionTokens int
	UseGroup         string
	TokenID          int
	ChannelID        int
	NodeName         string
	RefundQuota      int
	Adjustment       bool
	PortraitOnly     bool
	DashboardOnly    bool
}

func UpdateQuotaData() {
	for {
		if err := SaveQuotaDataCache(); err != nil {
			common.SysError("failed to save usage buckets: " + err.Error())
		}
		interval := min(max(common.DataExportInterval, 1), 1440)
		time.Sleep(time.Duration(interval) * time.Minute)
	}
}

type quotaBucketKey struct {
	username      string
	model         string
	hour          int64
	group         string
	tokenID       int
	channelID     int
	node          string
	portraitOnly  bool
	dashboardOnly bool
}

type cachedQuotaBucket struct {
	row      QuotaData
	revision uint64
	saved    uint64
}

var (
	quotaDataCache = make(map[int]map[quotaBucketKey]*cachedQuotaBucket)
	quotaCacheMu   sync.RWMutex
	// This lock gives each portrait read a consistent database and cache view.
	// Recording usage only takes quotaCacheMu and can continue during DB I/O.
	quotaFlushMu sync.RWMutex
)

func LogQuotaData(params QuotaDataLogParams) {
	if params.UserID <= 0 {
		return
	}
	key := quotaBucketKey{
		username:      params.Username,
		model:         params.ModelName,
		hour:          params.CreatedAt - params.CreatedAt%3600,
		group:         params.UseGroup,
		tokenID:       params.TokenID,
		channelID:     params.ChannelID,
		node:          params.NodeName,
		portraitOnly:  params.PortraitOnly,
		dashboardOnly: params.DashboardOnly,
	}
	// Bound each event before adding it to the hourly stats. Detailed logs
	// keep the original values for diagnostics.
	prompt := min(max(params.PromptTokens, 0), common.MaxQuota)
	completion := min(max(params.CompletionTokens, 0), common.MaxQuota-prompt)
	tokens := min(max(params.TokenUsed, prompt+completion), common.MaxQuota)

	quotaCacheMu.Lock()
	defer quotaCacheMu.Unlock()
	userBuckets := quotaDataCache[params.UserID]
	if userBuckets == nil {
		userBuckets = make(map[quotaBucketKey]*cachedQuotaBucket)
		quotaDataCache[params.UserID] = userBuckets
	}
	bucket := userBuckets[key]
	if bucket == nil {
		bucketID := common.GetUUID()
		username, fullUsername := quotaDataIndexedName(key.username)
		modelName, fullModelName := quotaDataIndexedName(key.model)
		group, fullGroup := quotaDataIndexedName(key.group)
		node, fullNode := quotaDataIndexedName(key.node)
		bucket = &cachedQuotaBucket{row: QuotaData{
			UserID:        params.UserID,
			Username:      username,
			ModelName:     modelName,
			CreatedAt:     key.hour,
			UseGroup:      group,
			TokenID:       key.tokenID,
			ChannelID:     key.channelID,
			NodeName:      node,
			BucketID:      &bucketID,
			PortraitOnly:  key.portraitOnly || fullUsername != "" || fullModelName != "" || fullGroup != "" || fullNode != "",
			DashboardOnly: key.dashboardOnly,
			FullUsername:  fullUsername,
			FullModelName: fullModelName,
			FullUseGroup:  fullGroup,
			FullNodeName:  fullNode,
		}}
		userBuckets[key] = bucket
	}
	bucket.revision++
	if !params.Adjustment {
		bucket.row.Count++
		bucket.row.LastEventAt = max(bucket.row.LastEventAt, params.CreatedAt)
	}
	bucket.row.Quota += params.Quota
	bucket.row.TokenUsed += tokens
	bucket.row.PromptTokens += int64(prompt)
	bucket.row.CompletionTokens += int64(completion)
	bucket.row.RefundQuota += int64(params.RefundQuota)
}

// Keep the existing varchar(64) indexes valid while retaining longer names
// for portrait readers on every database.
func quotaDataIndexedName(name string) (indexed, full string) {
	if len(name) <= 64 || utf8.RuneCountInString(name) <= 64 {
		return name, ""
	}
	return "", name
}

const quotaDataBatchSize = 40 // Keep a batch under SQLite's legacy 999-parameter limit.

// SaveQuotaDataCache writes absolute totals under a per-process bucket ID.
// Retrying an uncertain write is idempotent and older rows or other instances
// keep their own IDs, so their contributions are summed by readers.
func SaveQuotaDataCache() error {
	quotaFlushMu.Lock()
	defer quotaFlushMu.Unlock()

	type pendingBucket struct {
		bucket   *cachedQuotaBucket
		revision uint64
		row      QuotaData
	}
	var pending []pendingBucket
	quotaCacheMu.RLock()
	for _, userBuckets := range quotaDataCache {
		for _, bucket := range userBuckets {
			if bucket.revision != bucket.saved {
				pending = append(pending, pendingBucket{bucket, bucket.revision, bucket.row})
			}
		}
	}
	quotaCacheMu.RUnlock()

	upsert := clause.OnConflict{
		Columns: []clause.Column{{Name: "bucket_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"count", "quota", "token_used", "prompt_tokens", "completion_tokens", "refund_quota", "last_event_at",
		}),
	}
	var saveErr error
	for batch := range slices.Chunk(pending, quotaDataBatchSize) {
		rows := make([]QuotaData, 0, len(batch))
		for _, entry := range batch {
			rows = append(rows, entry.row)
		}
		if err := DB.Clauses(upsert).Create(&rows).Error; err != nil {
			saveErr = errors.Join(saveErr, err)
			continue
		}
		quotaCacheMu.Lock()
		for _, entry := range batch {
			entry.bucket.saved = entry.revision
		}
		quotaCacheMu.Unlock()
	}
	now := common.GetTimestamp()
	hour := now - now%3600
	quotaCacheMu.Lock()
	for userID, userBuckets := range quotaDataCache {
		for key, bucket := range userBuckets {
			if key.hour < hour && bucket.revision == bucket.saved {
				delete(userBuckets, key)
			}
		}
		if len(userBuckets) == 0 {
			delete(quotaDataCache, userID)
		}
	}
	quotaCacheMu.Unlock()
	return saveErr
}

// ReadUserPortraitQuotaData includes both hourly endpoints and replaces any
// earlier persisted snapshot of a dirty bucket with its current local totals.
func ReadUserPortraitQuotaData(ctx context.Context, userID int, start, end int64) ([]QuotaData, error) {
	quotaFlushMu.RLock()
	defer quotaFlushMu.RUnlock()

	pending := make(map[string]QuotaData)
	quotaCacheMu.RLock()
	for key, bucket := range quotaDataCache[userID] {
		if !key.dashboardOnly && key.hour >= start && key.hour <= end && bucket.revision != bucket.saved {
			pending[*bucket.row.BucketID] = bucket.row
		}
	}
	quotaCacheMu.RUnlock()

	var rows []QuotaData
	err := portraitQuotaData(DB.WithContext(ctx)).Where("user_id = ? AND created_at >= ? AND created_at <= ?", userID, start, end).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	for i, row := range rows {
		if row.BucketID == nil {
			continue
		}
		if current, ok := pending[*row.BucketID]; ok {
			current.Id = row.Id
			rows[i] = current
			delete(pending, *row.BucketID)
		}
	}
	for _, row := range pending {
		rows = append(rows, row)
	}
	for i := range rows {
		row := &rows[i]
		if row.FullUsername != "" {
			row.Username = row.FullUsername
		}
		if row.FullModelName != "" {
			row.ModelName = row.FullModelName
		}
		if row.FullUseGroup != "" {
			row.UseGroup = row.FullUseGroup
		}
		if row.FullNodeName != "" {
			row.NodeName = row.FullNodeName
		}
	}
	return rows, nil
}

type UserPortraitCandidateUsage struct {
	UserID       int
	Quota        int64
	RequestCount int64
}

// ReadUserPortraitCandidates ranks live users by net quota and request count.
// A changed bucket contributes only the difference from its durable snapshot.
func ReadUserPortraitCandidates(ctx context.Context, start, end int64, limit int) ([]UserPortraitCandidateUsage, error) {
	if limit <= 0 {
		return []UserPortraitCandidateUsage{}, nil
	}
	quotaFlushMu.RLock()
	defer quotaFlushMu.RUnlock()

	pendingIDs := make([]string, 0)
	pendingTotals := make(map[int]UserPortraitCandidateUsage)
	quotaCacheMu.RLock()
	for userID, userBuckets := range quotaDataCache {
		total := UserPortraitCandidateUsage{UserID: userID}
		for key, bucket := range userBuckets {
			if !key.dashboardOnly && key.hour >= start && key.hour <= end && bucket.revision != bucket.saved {
				pendingIDs = append(pendingIDs, *bucket.row.BucketID)
				total.Quota += int64(bucket.row.Quota) - bucket.row.RefundQuota
				total.RequestCount += int64(bucket.row.Count)
				pendingTotals[userID] = total
			}
		}
	}
	quotaCacheMu.RUnlock()

	db := DB.WithContext(ctx)
	for batch := range slices.Chunk(pendingIDs, 500) {
		var persisted []QuotaData
		if err := db.Model(&QuotaData{}).Select("user_id, quota, refund_quota, count").
			Where("bucket_id IN ?", batch).Find(&persisted).Error; err != nil {
			return nil, err
		}
		for _, row := range persisted {
			total := pendingTotals[row.UserID]
			total.Quota -= int64(row.Quota) - row.RefundQuota
			total.RequestCount -= int64(row.Count)
			pendingTotals[row.UserID] = total
		}
	}
	changedIDs := make([]int, 0, len(pendingTotals))
	for userID, total := range pendingTotals {
		if total.Quota != 0 || total.RequestCount != 0 {
			changedIDs = append(changedIDs, userID)
		}
	}

	var top []UserPortraitCandidateUsage
	const netQuota = "COALESCE(SUM(q.quota), 0) - COALESCE(SUM(q.refund_quota), 0)"
	const totals = netQuota + " AS quota, COALESCE(SUM(q.count), 0) AS request_count"
	// At most len(changedIDs) unchanged users can be displaced by changed
	// totals. Reading that many extra durable candidates covers refunds too.
	if err := db.Table("quota_data AS q").
		Select("q.user_id, "+totals).
		Joins("JOIN users AS u ON u.id = q.user_id AND u.deleted_at IS NULL").
		Where("(q.dashboard_only IS NULL OR q.dashboard_only = ?)", false).
		Where("q.created_at BETWEEN ? AND ?", start, end).Group("q.user_id").
		Having(netQuota + " > 0 OR (" + netQuota + " = 0 AND SUM(q.count) > 0)").
		Order("quota DESC, request_count DESC, q.user_id ASC").Limit(limit + len(changedIDs)).
		Find(&top).Error; err != nil {
		return nil, err
	}
	ranked := make(map[int]UserPortraitCandidateUsage, len(top)+len(changedIDs))
	for _, row := range top {
		ranked[row.UserID] = row
	}
	for batch := range slices.Chunk(changedIDs, 500) {
		var changed []UserPortraitCandidateUsage
		err := db.Table("users AS u").Select("u.id AS user_id, "+totals).
			Joins("LEFT JOIN quota_data AS q ON q.user_id = u.id AND q.created_at BETWEEN ? AND ? AND (q.dashboard_only IS NULL OR q.dashboard_only = ?)", start, end, false).
			Where("u.id IN ? AND u.deleted_at IS NULL", batch).Group("u.id").Find(&changed).Error
		if err != nil {
			return nil, err
		}
		for _, row := range changed {
			pending := pendingTotals[row.UserID]
			row.Quota += pending.Quota
			row.RequestCount += pending.RequestCount
			ranked[row.UserID] = row
		}
	}
	top = top[:0]
	for _, row := range ranked {
		if row.Quota > 0 || (row.Quota == 0 && row.RequestCount > 0) {
			top = append(top, row)
		}
	}
	slices.SortFunc(top, func(a, b UserPortraitCandidateUsage) int {
		if order := cmp.Compare(b.Quota, a.Quota); order != 0 {
			return order
		}
		if order := cmp.Compare(b.RequestCount, a.RequestCount); order != 0 {
			return order
		}
		return cmp.Compare(a.UserID, b.UserID)
	})
	return top[:min(len(top), limit)], nil
}

// dashboardQuotaData includes rows from older releases (whose portrait_only
// column is null) and usage collected with the dashboard and consume log on.
func dashboardQuotaData() *gorm.DB {
	return DB.Model(&QuotaData{}).Where("(portrait_only IS NULL OR portrait_only = ?)", false)
}

func portraitQuotaData(db *gorm.DB) *gorm.DB {
	return db.Model(&QuotaData{}).Where("(dashboard_only IS NULL OR dashboard_only = ?)", false)
}

func GetQuotaDataByUsername(username string, startTime int64, endTime int64) (quotaData []*QuotaData, err error) {
	var quotaDatas []*QuotaData
	err = dashboardQuotaData().
		Select("user_id, username, model_name, created_at, sum(count) as count, sum(quota) as quota, sum(token_used) as token_used").
		Where("username = ? and created_at >= ? and created_at <= ?", username, startTime, endTime).
		Group("user_id, username, model_name, created_at").
		Find(&quotaDatas).Error
	return quotaDatas, err
}

func GetQuotaDataByUserId(userId int, startTime int64, endTime int64) (quotaData []*QuotaData, err error) {
	var quotaDatas []*QuotaData
	err = dashboardQuotaData().
		Select("user_id, username, model_name, created_at, sum(count) as count, sum(quota) as quota, sum(token_used) as token_used").
		Where("user_id = ? and created_at >= ? and created_at <= ?", userId, startTime, endTime).
		Group("user_id, username, model_name, created_at").
		Find(&quotaDatas).Error
	return quotaDatas, err
}

func GetQuotaDataGroupByUser(startTime int64, endTime int64) (quotaData []*QuotaData, err error) {
	var quotaDatas []*QuotaData
	// A historical username can have belonged to multiple accounts. Only link a
	// bucket to a portrait when all of its usage belongs to the same user ID.
	err = dashboardQuotaData().
		Select(`username, created_at, sum(count) as count, sum(quota) as quota, sum(token_used) as token_used,
			CASE WHEN COUNT(user_id) = COUNT(*) AND MIN(user_id) = MAX(user_id) THEN MIN(user_id) ELSE 0 END AS user_id`).
		Where("created_at >= ? and created_at <= ?", startTime, endTime).
		Group("username, created_at").
		Find(&quotaDatas).Error
	return quotaDatas, err
}

func GetAllQuotaDates(startTime int64, endTime int64, username string) (quotaData []*QuotaData, err error) {
	if username != "" {
		return GetQuotaDataByUsername(username, startTime, endTime)
	}
	var quotaDatas []*QuotaData
	err = dashboardQuotaData().Select("model_name, sum(count) as count, sum(quota) as quota, sum(token_used) as token_used, created_at").Where("created_at >= ? and created_at <= ?", startTime, endTime).Group("model_name, created_at").Find(&quotaDatas).Error
	return quotaDatas, err
}
