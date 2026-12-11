package model

import (
	"cmp"
	"context"
	"slices"
	"time"
)

const portraitHour = int64(time.Hour / time.Second)

type UserPortraitWindow struct {
	Start int64
	End   int64 // exclusive
}

type UserPortraitQuery struct {
	Window       UserPortraitWindow
	Previous     *UserPortraitWindow
	Location     *time.Location
	Granularity  string
	Now          int64
	IncludeNodes bool
}

type UserPortraitMeta struct {
	Start              int64   `json:"start_timestamp"`
	End                int64   `json:"end_timestamp"`
	EffectiveStart     int64   `json:"effective_start_timestamp"`
	EffectiveEnd       int64   `json:"effective_end_timestamp"`
	PrevStart          int64   `json:"prev_start_timestamp,omitempty"`
	PrevEnd            int64   `json:"prev_end_timestamp,omitempty"`
	Granularity        string  `json:"granularity"`
	Timezone           string  `json:"timezone"`
	ResolutionSeconds  int64   `json:"resolution_seconds"`
	Approximate        bool    `json:"approximate"`
	IncludesLocalCache bool    `json:"includes_realtime_cache"`
	Buckets            []int64 `json:"buckets"`
	PrevBuckets        []int64 `json:"prev_buckets"`
}

type UserPortraitMetrics struct {
	Quota            int64 `json:"quota"`
	GrossQuota       int64 `json:"gross_quota"`
	RefundQuota      int64 `json:"refund_quota"`
	TokenUsed        int64 `json:"token_used"`
	PromptTokens     int64 `json:"prompt_tokens"`
	CompletionTokens int64 `json:"completion_tokens"`
	UnsplitTokens    int64 `json:"unsplit_tokens"`
	Count            int64 `json:"count"`
}

func (m *UserPortraitMetrics) add(row QuotaData) {
	m.Quota += int64(row.Quota) - row.RefundQuota
	m.GrossQuota += max(int64(row.Quota), 0)
	m.RefundQuota += row.RefundQuota
	m.TokenUsed += int64(row.TokenUsed)
	m.PromptTokens += row.PromptTokens
	m.CompletionTokens += row.CompletionTokens
	m.UnsplitTokens += max(int64(row.TokenUsed)-row.PromptTokens-row.CompletionTokens, 0)
	m.Count += int64(row.Count)
}

type UserPortraitFunding struct {
	WalletQuota       int64 `json:"wallet_quota"`
	SubscriptionQuota int64 `json:"subscription_quota"`
	CheckinQuota      int64 `json:"checkin_quota"`
	UnclassifiedQuota int64 `json:"unclassified_quota"`
	CoverageSince     int64 `json:"coverage_since,omitempty"`
	HistoryComplete   bool  `json:"history_complete"`
}

type UserPortraitKPIs struct {
	Quota            int64               `json:"quota"`
	GrossQuota       int64               `json:"gross_quota"`
	RefundQuota      int64               `json:"refund_quota"`
	PrevQuota        int64               `json:"prev_quota"`
	TotalTokens      int64               `json:"total_tokens"`
	PrevTotalTokens  int64               `json:"prev_total_tokens"`
	PromptTokens     int64               `json:"prompt_tokens"`
	CompletionTokens int64               `json:"completion_tokens"`
	UnsplitTokens    int64               `json:"unsplit_tokens"`
	RequestCount     int64               `json:"request_count"`
	PrevRequestCount int64               `json:"prev_request_count"`
	DistinctModels   int                 `json:"distinct_models"`
	ActiveBuckets    int                 `json:"active_buckets"`
	TotalBuckets     int                 `json:"total_buckets"`
	Funding          UserPortraitFunding `json:"funding_source"`
}

type UserPortraitSeries struct {
	Bucket    int64  `json:"bucket"`
	ModelName string `json:"model_name"`
	UserPortraitMetrics
}

type UserPortraitPreviousPoint struct {
	BucketIndex int `json:"bucket_index"`
	UserPortraitMetrics
}

type UserPortraitModel struct {
	ModelName  string  `json:"model_name"`
	QuotaShare float64 `json:"quota_share"`
	TokenShare float64 `json:"token_share"`
	LastUsedAt int64   `json:"last_used_at,omitempty"`
	UserPortraitMetrics
}

type UserPortraitToken struct {
	TokenID    int     `json:"token_id"`
	TokenName  string  `json:"token_name"`
	Deleted    bool    `json:"deleted"`
	QuotaShare float64 `json:"quota_share"`
	UserPortraitMetrics
}

type UserPortraitFlow struct {
	NodeName    string `json:"node_name,omitempty"`
	TokenID     int    `json:"token_id"`
	TokenName   string `json:"token_name"`
	UseGroup    string `json:"use_group"`
	ModelName   string `json:"model_name"`
	ChannelID   int    `json:"channel_id"`
	ChannelName string `json:"channel_name"`
	UserPortraitMetrics
}

type UserPortraitHeatmapCell struct {
	Weekday int `json:"weekday"` // ISO weekday, Monday = 1
	Hour    int `json:"hour"`
	UserPortraitMetrics
}

type UserPortraitAnalytics struct {
	Meta     UserPortraitMeta            `json:"meta"`
	KPIs     UserPortraitKPIs            `json:"kpis"`
	Tags     []string                    `json:"tags"`
	Series   []UserPortraitSeries        `json:"series_by_model"`
	Previous []UserPortraitPreviousPoint `json:"prev_totals_by_bucket"`
	Models   []UserPortraitModel         `json:"models"`
	Tokens   []UserPortraitToken         `json:"tokens_breakdown"`
	Flows    []UserPortraitFlow          `json:"flows"`
	Heatmap  []UserPortraitHeatmapCell   `json:"weekday_hour_heatmap"`
}

func portraitHourStart(timestamp int64) int64 {
	return timestamp - timestamp%portraitHour
}

func (w UserPortraitWindow) hourly(asOf int64) UserPortraitWindow {
	end := portraitHourStart(w.End-1) + portraitHour
	return UserPortraitWindow{Start: portraitHourStart(w.Start), End: min(end, asOf)}
}

// Calendar buckets are derived from actual UTC hours, including repeated and
// missing hours at DST transitions. Quota rows cannot split a UTC hour across
// two local days in a zone with a fractional-hour offset.
func portraitBuckets(window UserPortraitWindow, loc *time.Location, granularity string) ([]int64, map[int64]int64) {
	buckets := make([]int64, 0)
	byHour := make(map[int64]int64)
	for hour := window.Start; hour < window.End; hour += portraitHour {
		bucket := hour
		if granularity != "hour" {
			local := time.Unix(hour, 0).In(loc)
			y, m, d := local.Date()
			switch granularity {
			case "week":
				d -= (int(local.Weekday()) + 6) % 7
			case "month":
				d = 1
			}
			calendarDate := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
			y, m, d = calendarDate.Date()
			boundary := time.Date(y, m, d, 0, 0, 0, 0, loc)
			if boundary.Year() != y || boundary.Month() != m || boundary.Day() != d {
				// Some zones skip midnight. Date may resolve the gap to the
				// preceding day; start the bucket at the transition instead.
				_, transition := boundary.ZoneBounds()
				if !transition.IsZero() && transition.Year() == y && transition.Month() == m && transition.Day() == d {
					boundary = transition
				}
			}
			bucket = boundary.Unix()
		}
		byHour[hour] = bucket
		if len(buckets) == 0 || buckets[len(buckets)-1] != bucket {
			buckets = append(buckets, bucket)
		}
	}
	return buckets, byHour
}

func GetUserPortraitAnalytics(ctx context.Context, userID int, query UserPortraitQuery) (*UserPortraitAnalytics, error) {
	var user struct{ CreatedAt int64 }
	db := DB.WithContext(ctx)
	if err := db.Model(&User{}).Select("created_at").Where("id = ?", userID).Take(&user).Error; err != nil {
		return nil, err
	}
	effective := query.Window.hourly(query.Now)
	buckets, bucketByHour := portraitBuckets(effective, query.Location, query.Granularity)
	result := &UserPortraitAnalytics{
		Meta: UserPortraitMeta{
			Start: query.Window.Start, End: query.Window.End, EffectiveStart: effective.Start, EffectiveEnd: effective.End,
			Granularity: query.Granularity, Timezone: query.Location.String(), ResolutionSeconds: portraitHour,
			Approximate: effective != query.Window, IncludesLocalCache: true, Buckets: buckets, PrevBuckets: []int64{},
		},
		Tags: []string{}, Series: []UserPortraitSeries{}, Previous: []UserPortraitPreviousPoint{},
		Models: []UserPortraitModel{}, Tokens: []UserPortraitToken{}, Flows: []UserPortraitFlow{}, Heatmap: []UserPortraitHeatmapCell{},
	}
	rows, err := ReadUserPortraitQuotaData(ctx, userID, effective.Start, effective.End-1)
	if err != nil {
		return nil, err
	}
	if err := result.aggregate(ctx, userID, query, rows, bucketByHour); err != nil {
		return nil, err
	}
	result.KPIs.Funding, err = userPortraitFunding(ctx, userID, user.CreatedAt, effective, result.KPIs.Quota)
	if err != nil {
		return nil, err
	}
	if query.Previous == nil {
		return result, nil
	}
	previous := query.Previous.hourly(query.Now)
	// Attribute a shared edge hour only to the current window.
	previous.End = min(previous.End, effective.Start)
	if previous.End <= previous.Start {
		return result, nil
	}
	result.Meta.PrevStart, result.Meta.PrevEnd = previous.Start, previous.End
	result.Meta.Approximate = result.Meta.Approximate || previous != *query.Previous
	prevBuckets, prevByHour := portraitBuckets(previous, query.Location, query.Granularity)
	result.Meta.PrevBuckets = prevBuckets
	prevIndex := make(map[int64]int, len(prevBuckets))
	result.Previous = make([]UserPortraitPreviousPoint, len(prevBuckets))
	for i, bucket := range prevBuckets {
		prevIndex[bucket] = i
		result.Previous[i].BucketIndex = i
	}
	prevRows, err := ReadUserPortraitQuotaData(ctx, userID, previous.Start, previous.End-1)
	if err != nil {
		return nil, err
	}
	var total UserPortraitMetrics
	for _, row := range prevRows {
		result.Previous[prevIndex[prevByHour[row.CreatedAt]]].add(row)
		total.add(row)
	}
	result.KPIs.PrevQuota = total.Quota
	result.KPIs.PrevTotalTokens = total.TokenUsed
	result.KPIs.PrevRequestCount = total.Count
	return result, nil
}

func (result *UserPortraitAnalytics) aggregate(ctx context.Context, userID int, query UserPortraitQuery, rows []QuotaData, buckets map[int64]int64) error {
	type seriesKey struct {
		bucket int64
		model  string
	}
	type flowKey struct {
		node, group, model string
		token, channel     int
	}
	var total UserPortraitMetrics
	series := make(map[seriesKey]*UserPortraitSeries)
	models := make(map[string]*UserPortraitModel)
	tokens := make(map[int]*UserPortraitToken)
	flows := make(map[flowKey]*UserPortraitFlow)
	var heatmap [7][24]UserPortraitMetrics
	active := make(map[int64]struct{})
	for _, row := range rows {
		total.add(row)
		bucket := buckets[row.CreatedAt]
		if row.Count > 0 {
			active[bucket] = struct{}{}
		}
		key := seriesKey{bucket, row.ModelName}
		if series[key] == nil {
			series[key] = &UserPortraitSeries{Bucket: bucket, ModelName: row.ModelName}
		}
		series[key].add(row)
		if models[row.ModelName] == nil {
			models[row.ModelName] = &UserPortraitModel{ModelName: row.ModelName}
		}
		model := models[row.ModelName]
		model.add(row)
		if row.Count > 0 {
			model.LastUsedAt = max(model.LastUsedAt, row.LastEventAt, row.CreatedAt)
		}
		if tokens[row.TokenID] == nil {
			tokens[row.TokenID] = &UserPortraitToken{TokenID: row.TokenID}
		}
		tokens[row.TokenID].add(row)
		node := ""
		if query.IncludeNodes {
			node = row.NodeName
		}
		flow := flowKey{node: node, group: row.UseGroup, model: row.ModelName, token: row.TokenID, channel: row.ChannelID}
		if flows[flow] == nil {
			flows[flow] = &UserPortraitFlow{NodeName: node, TokenID: row.TokenID, UseGroup: row.UseGroup, ModelName: row.ModelName, ChannelID: row.ChannelID}
		}
		flows[flow].add(row)
		local := time.Unix(row.CreatedAt, 0).In(query.Location)
		if _, offset := local.Zone(); offset%int(portraitHour) != 0 {
			result.Meta.Approximate = true
		}
		weekday := (int(local.Weekday()) + 6) % 7
		heatmap[weekday][local.Hour()].add(row)
	}
	result.KPIs = UserPortraitKPIs{
		Quota: total.Quota, GrossQuota: total.GrossQuota, RefundQuota: total.RefundQuota, TotalTokens: total.TokenUsed,
		PromptTokens: total.PromptTokens, CompletionTokens: total.CompletionTokens, UnsplitTokens: total.UnsplitTokens,
		RequestCount: total.Count, ActiveBuckets: len(active), TotalBuckets: len(result.Meta.Buckets),
	}
	for _, point := range series {
		result.Series = append(result.Series, *point)
	}
	slices.SortFunc(result.Series, func(a, b UserPortraitSeries) int {
		return cmp.Or(cmp.Compare(a.Bucket, b.Bucket), cmp.Compare(a.ModelName, b.ModelName))
	})
	var leadingTokenShare float64
	for _, model := range models {
		model.QuotaShare = portraitShare(model.GrossQuota, total.GrossQuota)
		model.TokenShare = portraitShare(model.TokenUsed, total.TokenUsed)
		leadingTokenShare = max(leadingTokenShare, model.TokenShare)
		if model.ModelName != "" && (model.Count > 0 || model.TokenUsed > 0) {
			result.KPIs.DistinctModels++
		}
		result.Models = append(result.Models, *model)
	}
	slices.SortFunc(result.Models, func(a, b UserPortraitModel) int {
		return cmp.Or(cmp.Compare(b.Quota, a.Quota), cmp.Compare(a.ModelName, b.ModelName))
	})
	for _, flow := range flows {
		result.Flows = append(result.Flows, *flow)
	}
	slices.SortFunc(result.Flows, func(a, b UserPortraitFlow) int {
		return cmp.Or(cmp.Compare(b.GrossQuota, a.GrossQuota), cmp.Compare(a.ModelName, b.ModelName), cmp.Compare(a.TokenID, b.TokenID),
			cmp.Compare(a.ChannelID, b.ChannelID), cmp.Compare(a.UseGroup, b.UseGroup), cmp.Compare(a.NodeName, b.NodeName))
	})
	if err := fillUserPortraitFlowNames(ctx, userID, result.Flows); err != nil {
		return err
	}
	for _, flow := range result.Flows {
		tokens[flow.TokenID].TokenName = flow.TokenName
	}
	for _, token := range tokens {
		token.Deleted = token.TokenID > 0 && token.TokenName == ""
		token.QuotaShare = portraitShare(token.GrossQuota, total.GrossQuota)
		result.Tokens = append(result.Tokens, *token)
	}
	slices.SortFunc(result.Tokens, func(a, b UserPortraitToken) int {
		return cmp.Or(cmp.Compare(b.Quota, a.Quota), cmp.Compare(a.TokenID, b.TokenID))
	})
	for weekday, day := range heatmap {
		for hour, metrics := range day {
			if metrics != (UserPortraitMetrics{}) {
				result.Heatmap = append(result.Heatmap, UserPortraitHeatmapCell{Weekday: weekday + 1, Hour: hour, UserPortraitMetrics: metrics})
			}
		}
	}
	if float64(total.Count)/max(float64(query.Window.End-query.Window.Start)/86400, 1) >= 100 {
		result.Tags = append(result.Tags, "high_frequency")
	}
	if leadingTokenShare >= 0.65 {
		result.Tags = append(result.Tags, "model_concentrated")
	}
	if total.Count > 0 && total.PromptTokens/total.Count >= 16000 {
		result.Tags = append(result.Tags, "long_context")
	}
	return nil
}

func portraitShare(value, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return float64(value) / float64(total)
}

func userPortraitFunding(ctx context.Context, userID int, createdAt int64, window UserPortraitWindow, netQuota int64) (UserPortraitFunding, error) {
	db := DB.WithContext(ctx)
	var account CheckinAccount
	if err := db.Select("observed_since").Where("user_id = ?", userID).Find(&account).Error; err != nil {
		return UserPortraitFunding{}, err
	}
	var sums struct {
		Wallet     int64
		Subscribed int64
		Gifts      int64
		Pending    int64
	}
	// The journal stores absolute settled funding amounts. Its timestamps can
	// differ from usage event hours (for example a refund of a previous task).
	if err := db.Model(&CheckinUsage{}).Where("user_id = ? AND created_at >= ? AND created_at < ?", userID, window.Start, window.End).
		Select(`COALESCE(SUM(CASE WHEN pending = ? AND wallet = ? THEN quota - gift_used - COALESCE(expiring_used, 0) ELSE 0 END), 0) AS wallet,
			COALESCE(SUM(CASE WHEN pending = ? AND wallet = ? THEN quota ELSE 0 END), 0) AS subscribed,
			COALESCE(SUM(CASE WHEN pending = ? AND wallet = ? THEN gift_used + COALESCE(expiring_used, 0) ELSE 0 END), 0) AS gifts,
			COALESCE(SUM(CASE WHEN pending = ? THEN 1 ELSE 0 END), 0) AS pending`, false, true, false, false, false, true, true).
		Scan(&sums).Error; err != nil {
		return UserPortraitFunding{}, err
	}
	attributed := sums.Wallet + sums.Subscribed + sums.Gifts
	return UserPortraitFunding{
		WalletQuota: sums.Wallet, SubscriptionQuota: sums.Subscribed, CheckinQuota: sums.Gifts,
		UnclassifiedQuota: max(netQuota-attributed, 0), CoverageSince: account.ObservedSince,
		HistoryComplete: account.ObservedSince > 0 && account.ObservedSince <= max(window.Start, createdAt) && sums.Pending == 0 && attributed == netQuota,
	}, nil
}
