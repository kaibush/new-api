package model

import (
	"context"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/common"
)

type UserPortraitCandidate struct {
	ID          int    `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Quota       int64  `json:"quota"`
	WalletQuota int    `json:"wallet_quota"`
}

type UserPortraitIdentity struct {
	ID           int      `json:"id"`
	Username     string   `json:"username"`
	DisplayName  string   `json:"display_name"`
	Role         int      `json:"role"`
	Status       int      `json:"status"`
	Group        string   `json:"group"`
	EmailMasked  string   `json:"email_masked,omitempty"`
	Remark       string   `json:"remark,omitempty"`
	CreatedAt    int64    `json:"created_at"`
	LastLoginAt  int64    `json:"last_login_at,omitempty"`
	LastActiveAt int64    `json:"last_active_at,omitempty"`
	Bindings     []string `json:"bindings"`
}

type UserPortraitBalance struct {
	TotalAvailableQuota       int64    `json:"total_available_quota"`
	WalletQuota               int64    `json:"wallet_quota"`
	SubscriptionQuota         int64    `json:"subscription_quota"`
	ActiveSubscriptions       int      `json:"active_subscriptions"`
	UnlimitedSubscription     bool     `json:"unlimited_subscription"`
	SubscriptionNearestExpire int64    `json:"subscription_nearest_expire_at,omitempty"`
	SubscriptionNearestReset  int64    `json:"subscription_nearest_reset_at,omitempty"`
	CheckinQuota              int64    `json:"checkin_quota"`
	CheckinNearestExpire      int64    `json:"checkin_nearest_expire_at,omitempty"`
	AffQuota                  int64    `json:"aff_quota"`
	LifetimeUsedQuota         int64    `json:"lifetime_used_quota"`
	LifetimeRequestCount      int      `json:"lifetime_request_count"`
	AverageDailyQuota         float64  `json:"avg_daily_quota_7d"`
	EstimatedRunwayDays       *float64 `json:"estimated_runway_days"`
}

type UserPortraitSummary struct {
	User    UserPortraitIdentity `json:"user"`
	Balance UserPortraitBalance  `json:"balance"`
}

func GetUserPortraitCandidates(ctx context.Context, since, now int64, limit int) ([]UserPortraitCandidate, error) {
	ranked, err := ReadUserPortraitCandidates(ctx, portraitHourStart(since), portraitHourStart(now), limit)
	if err != nil {
		return nil, err
	}
	result := make([]UserPortraitCandidate, 0, len(ranked))
	if len(ranked) == 0 {
		return result, nil
	}
	ids := make([]int, 0, len(ranked))
	for _, row := range ranked {
		ids = append(ids, row.UserID)
	}
	type candidateUser struct {
		ID          int
		Username    string
		DisplayName string
		Quota       int
	}
	var users []candidateUser
	if err := DB.WithContext(ctx).Model(&User{}).Select("id", "username", "display_name", "quota").Where("id IN ?", ids).Find(&users).Error; err != nil {
		return nil, err
	}
	byID := make(map[int]candidateUser, len(users))
	for _, user := range users {
		byID[user.ID] = user
	}
	for _, row := range ranked {
		if user, ok := byID[row.UserID]; ok {
			result = append(result, UserPortraitCandidate{
				ID: user.ID, Username: user.Username, DisplayName: user.DisplayName, Quota: row.Quota, WalletQuota: user.Quota,
			})
		}
	}
	return result, nil
}

func GetUserPortraitSummary(ctx context.Context, userID int, now int64) (*UserPortraitSummary, error) {
	db := DB.WithContext(ctx)
	var user User
	if err := db.Select("id", "username", "display_name", "role", "status", "group", "email", "remark",
		"created_at", "last_login_at", "github_id", "discord_id", "oidc_id", "wechat_id", "telegram_id", "linux_do_id",
		"aff_quota", "used_quota", "request_count").First(&user, userID).Error; err != nil {
		return nil, err
	}
	result := &UserPortraitSummary{
		User: UserPortraitIdentity{
			ID: user.Id, Username: user.Username, DisplayName: user.DisplayName, Group: user.Group,
			Role: user.Role, Status: user.Status, Remark: user.Remark, CreatedAt: user.CreatedAt, LastLoginAt: user.LastLoginAt,
			Bindings: make([]string, 0, 9),
		},
		Balance: UserPortraitBalance{
			AffQuota: int64(user.AffQuota), LifetimeUsedQuota: int64(user.UsedQuota), LifetimeRequestCount: user.RequestCount,
		},
	}
	if user.Email != "" {
		result.User.EmailMasked = common.MaskEmail(user.Email)
	}
	for _, binding := range []struct{ key, value string }{
		{"email", user.Email}, {"github", user.GitHubId}, {"discord", user.DiscordId}, {"oidc", user.OidcId},
		{"wechat", user.WeChatId}, {"telegram", user.TelegramId}, {"linuxdo", user.LinuxDOId},
	} {
		if binding.value != "" {
			result.User.Bindings = append(result.User.Bindings, binding.key)
		}
	}
	for _, factor := range []struct {
		key   string
		query string
		args  []any
		model any
	}{
		{"2fa", "user_id = ? AND is_enabled = ?", []any{userID, true}, &TwoFA{}},
		{"passkey", "user_id = ?", []any{userID}, &PasskeyCredential{}},
		{"oauth", "user_id = ?", []any{userID}, &UserOAuthBinding{}},
	} {
		var count int64
		if err := db.Model(factor.model).Where(factor.query, factor.args...).Count(&count).Error; err != nil {
			return nil, err
		}
		if count > 0 {
			result.User.Bindings = append(result.User.Bindings, factor.key)
		}
	}

	balances, err := GetCheckinBalances(userID)
	if err != nil {
		return nil, err
	}
	balance := &result.Balance
	balance.WalletQuota = int64(balances.WalletQuota)
	balance.CheckinQuota = balances.CheckinQuota
	if err := db.Model(&CheckinGrant{}).Where("user_id = ? AND expires_at > ? AND remaining > 0", userID, now).
		Select("COALESCE(MIN(expires_at), 0)").Scan(&balance.CheckinNearestExpire).Error; err != nil {
		return nil, err
	}
	subs, err := GetAllActiveUserSubscriptions(userID)
	if err != nil {
		return nil, err
	}
	for _, item := range subs {
		sub := item.Subscription
		balance.ActiveSubscriptions++
		if sub.AmountTotal <= 0 {
			balance.UnlimitedSubscription = true
		} else {
			balance.SubscriptionQuota += max(sub.AmountTotal-sub.AmountUsed, 0)
		}
		if balance.SubscriptionNearestExpire == 0 || sub.EndTime < balance.SubscriptionNearestExpire {
			balance.SubscriptionNearestExpire = sub.EndTime
		}
		if sub.NextResetTime > now && (balance.SubscriptionNearestReset == 0 || sub.NextResetTime < balance.SubscriptionNearestReset) {
			balance.SubscriptionNearestReset = sub.NextResetTime
		}
	}
	// Invitation rewards require an explicit transfer before they can fund requests.
	balance.TotalAvailableQuota = balance.WalletQuota + balance.CheckinQuota + balance.SubscriptionQuota

	weekStart := portraitHourStart(now - int64(7*24*time.Hour/time.Second))
	recent, err := ReadUserPortraitQuotaData(ctx, userID, weekStart, portraitHourStart(now))
	if err != nil {
		return nil, err
	}
	var weeklyQuota int64
	for _, row := range recent {
		weeklyQuota += int64(row.Quota) - row.RefundQuota
		if row.Count > 0 {
			result.User.LastActiveAt = max(result.User.LastActiveAt, row.CreatedAt, row.LastEventAt)
		}
	}
	if result.User.LastActiveAt == 0 {
		if err := portraitQuotaData(db).Where("user_id = ? AND count > 0", userID).
			Select("COALESCE(MAX(CASE WHEN last_event_at > created_at THEN last_event_at ELSE created_at END), 0)").
			Scan(&result.User.LastActiveAt).Error; err != nil {
			return nil, err
		}
	}
	balance.AverageDailyQuota = float64(max(weeklyQuota, 0)) / 7
	if balance.AverageDailyQuota > 0 && !balance.UnlimitedSubscription {
		days := float64(max(balance.TotalAvailableQuota, 0)) / balance.AverageDailyQuota
		balance.EstimatedRunwayDays = &days
	}
	return result, nil
}

// Avoid fetching unrelated credentials when naming tokens and channels for a portrait.
func fillUserPortraitFlowNames(ctx context.Context, userID int, flows []UserPortraitFlow) error {
	rows := make([]*FlowQuotaData, 0, len(flows))
	for _, flow := range flows {
		rows = append(rows, &FlowQuotaData{TokenID: flow.TokenID, ChannelID: flow.ChannelID})
	}
	db := DB.WithContext(ctx)
	// The existing flow lookup uses a single IN expression. Bound each batch so
	// a long range with many rotated tokens stays within database parameter limits.
	for batch := range slices.Chunk(rows, 500) {
		if err := fillFlowTokenNames(db.Where("user_id = ?", userID), batch); err != nil {
			return err
		}
		if err := fillFlowChannelNames(db, batch); err != nil {
			return err
		}
	}
	for i, row := range rows {
		flows[i].TokenName = row.TokenName
		flows[i].ChannelName = row.ChannelName
	}
	return nil
}
