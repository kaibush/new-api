package model

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/request_plugin_setting"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

const FilterPolicyKey = "input_audit.self_exemption"

var ErrExemptionUnavailable = errors.New("Exemption unavailable")
var ErrExemptionLimit = errors.New("Exemption limit reached")
var ErrInvalidExemption = errors.New("Invalid exemption request")

type FilterTemplate struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Group        string   `json:"group"`
	Audience     string   `json:"audience"`
	Instances    []string `json:"instances"`
	Period       string   `json:"period"`
	Timezone     string   `json:"timezone"`
	MaxCount     int      `json:"max_count"`
	TotalMinutes int      `json:"total_minutes"`
	MinMinutes   int      `json:"min_minutes"`
	MaxMinutes   int      `json:"max_minutes"`
	Cooldown     int      `json:"cooldown"`
}

type FilterPolicy struct {
	Version   int64            `json:"version"`
	Enabled   bool             `json:"enabled"`
	Templates []FilterTemplate `json:"templates"`
}

type FilterExemption struct {
	ID            int64          `json:"id" gorm:"primaryKey"`
	UserID        int            `json:"user_id" gorm:"index:idx_filter_user_time,priority:1;index:idx_filter_user_expiry,priority:1"`
	TemplateID    string         `json:"template_id" gorm:"type:varchar(64)"`
	TemplateName  string         `json:"template_name" gorm:"type:varchar(128)"`
	Instances     []string       `json:"instances" gorm:"serializer:json;type:text"`
	PolicyVersion int64          `json:"policy_version"`
	Reason        string         `json:"reason" gorm:"type:text"`
	Minutes       int            `json:"minutes"`
	StartsAt      int64          `json:"starts_at" gorm:"index:idx_filter_user_time,priority:2"`
	ExpiresAt     int64          `json:"expires_at" gorm:"index:idx_filter_user_expiry,priority:2"`
	EndedAt       int64          `json:"ended_at"`
	EndedBy       int            `json:"ended_by"`
	State         string         `json:"state" gorm:"type:varchar(16)"`
	EndReason     string         `json:"end_reason" gorm:"type:text"`
	DeletedAt     gorm.DeletedAt `json:"-"`
}

type FilterExemptionBan struct {
	UserID    int    `json:"user_id" gorm:"primaryKey;autoIncrement:false"`
	Reason    string `json:"reason" gorm:"type:text"`
	ExpiresAt int64  `json:"expires_at"`
	CreatedBy int    `json:"created_by"`
}

type ExemptionStatus struct {
	Available        bool   `json:"available"`
	State            string `json:"state"`
	ActiveID         int64  `json:"active_id"`
	ExpiresAt        int64  `json:"expires_at"`
	NextAt           int64  `json:"next_at"`
	ResetAt          int64  `json:"reset_at"`
	RemainingCount   int    `json:"remaining_count"`
	RemainingMinutes int    `json:"remaining_minutes"`
	MaxCount         int    `json:"max_count"`
	TotalMinutes     int    `json:"total_minutes"`
	MinMinutes       int    `json:"min_minutes"`
	MaxMinutes       int    `json:"max_minutes"`
}

func validExemptionText(text string, minimum, maximum int) bool {
	length := utf8.RuneCountInString(text)
	return utf8.ValidString(text) && !strings.ContainsRune(text, '\x00') && strings.TrimSpace(text) == text && length >= minimum && length <= maximum
}

func LoadFilterPolicy(db *gorm.DB) (FilterPolicy, error) {
	policy := FilterPolicy{Templates: []FilterTemplate{}}
	var row Option
	result := db.Where(&Option{Key: FilterPolicyKey}).Limit(1).Find(&row)
	if result.Error != nil || result.RowsAffected == 0 {
		return policy, result.Error
	}
	err := common.UnmarshalJsonStr(row.Value, &policy)
	if policy.Templates == nil {
		policy.Templates = []FilterTemplate{}
	}
	return policy, err
}

func SaveFilterPolicy(db *gorm.DB, policy FilterPolicy, eligible map[string]bool, operator int) error {
	if len(policy.Templates) > 32 || (policy.Enabled && len(policy.Templates) == 0) || policy.Version < 0 || policy.Version >= 9007199254740991 {
		return ErrInvalidExemption
	}
	ids, scopes := map[string]bool{}, map[[2]string]bool{}
	for index := range policy.Templates {
		template := &policy.Templates[index]
		scope := [2]string{template.Group, template.Audience}
		if ids[template.ID] || scopes[scope] || !validExemptionText(template.ID, 1, 64) || !validExemptionText(template.Name, 1, 128) {
			return ErrInvalidExemption
		}
		if !validExemptionText(template.Group, 0, 64) || !validExemptionText(template.Audience, 0, 128) || (template.Group != "" && template.Audience != "") {
			return ErrInvalidExemption
		}
		if !slices.Contains([]string{"week", "month", "rolling_7d"}, template.Period) || template.Timezone == "" || template.Timezone == "Local" || len(template.Timezone) > 64 {
			return ErrInvalidExemption
		}
		if template.MaxCount < 1 || template.MaxCount > 1000 || template.MinMinutes < 1 || template.MaxMinutes < template.MinMinutes || template.MaxMinutes > 10080 {
			return ErrInvalidExemption
		}
		if template.TotalMinutes < template.MaxMinutes || template.TotalMinutes > 44640 || template.Cooldown < 0 || template.Cooldown > 44640 || len(template.Instances) < 1 || len(template.Instances) > 32 {
			return ErrInvalidExemption
		}
		if _, err := time.LoadLocation(template.Timezone); err != nil {
			return ErrInvalidExemption
		}
		ids[template.ID], scopes[scope] = true, true
		slices.Sort(template.Instances)
		template.Instances = slices.Compact(template.Instances)
		for _, id := range template.Instances {
			if policy.Enabled && !eligible[id] {
				return ErrInvalidExemption
			}
		}
	}
	return db.Transaction(func(tx *gorm.DB) error {
		seed := Option{Key: FilterPolicyKey, Value: `{"version":0,"templates":[]}`}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&seed).Error; err != nil {
			return err
		}
		previous, err := LoadFilterPolicy(lockForUpdate(tx))
		if err != nil {
			return err
		}
		if previous.Version != policy.Version {
			return ErrInputAuditConflict
		}
		if policy.Enabled {
			audit, err := LoadInputAuditSettings(tx)
			if err != nil {
				return err
			}
			if !audit.Enabled {
				return ErrExemptionUnavailable
			}
		}
		policy.Version++
		encoded, err := common.Marshal(policy)
		if err != nil {
			return err
		}
		if err = tx.Model(&Option{}).Where(&Option{Key: FilterPolicyKey}).Update("value", string(encoded)).Error; err != nil {
			return err
		}
		now := time.Now().Unix()
		for _, old := range previous.Templates {
			unchanged := slices.ContainsFunc(policy.Templates, func(next FilterTemplate) bool {
				return old.ID == next.ID && old.Group == next.Group && old.Audience == next.Audience && slices.Equal(old.Instances, next.Instances)
			})
			if policy.Enabled && unchanged {
				continue
			}
			if err := tx.Model(&FilterExemption{}).Where("template_id = ? AND state = ? AND expires_at > ?", old.ID, "active", now).Updates(map[string]any{"state": "revoked", "ended_at": now, "ended_by": operator, "end_reason": "policy_changed"}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (policy FilterPolicy) match(db *gorm.DB, user User) (*FilterTemplate, error) {
	if !policy.Enabled || user.Status != common.UserStatusEnabled {
		return nil, nil
	}
	var audiences map[string][]int
	if slices.ContainsFunc(policy.Templates, func(template FilterTemplate) bool { return template.Audience != "" }) {
		var row Option
		if err := db.Where(&Option{Key: setting.CatalogVisibilityKey}).Limit(1).Find(&row).Error; err != nil {
			return nil, err
		}
		if row.Value != "" {
			rules, err := setting.ParseCatalogVisibility(row.Value)
			if err != nil {
				return nil, err
			}
			audiences = rules.Audiences
		}
	}
	var global, group *FilterTemplate
	for index := range policy.Templates {
		template := &policy.Templates[index]
		switch {
		case template.Audience != "":
			if slices.Contains(audiences[template.Audience], user.Id) {
				return template, nil
			}
		case template.Group != "":
			if template.Group == user.Group {
				group = template
			}
		default:
			global = template
		}
	}
	if group != nil {
		return group, nil
	}
	return global, nil
}

func FilterIntakeOpen(db *gorm.DB) (bool, error) {
	var row Option
	if err := db.Where(&Option{Key: "SidebarModulesAdmin"}).Limit(1).Find(&row).Error; err != nil {
		return false, err
	}
	var modules struct {
		Personal struct {
			Enabled   *bool `json:"enabled"`
			Exemption bool  `json:"filter_exemption"`
		} `json:"personal"`
	}
	if row.Value == "" || common.UnmarshalJsonStr(row.Value, &modules) != nil {
		return false, nil
	}
	return modules.Personal.Exemption && (modules.Personal.Enabled == nil || *modules.Personal.Enabled), nil
}

func exemptionStatus(db *gorm.DB, user User, policy FilterPolicy, now time.Time) (status ExemptionStatus, template *FilterTemplate, err error) {
	status.State = "unavailable"
	open, err := FilterIntakeOpen(db)
	if err != nil || !open || !policy.Enabled {
		return status, nil, err
	}
	audit, err := LoadInputAuditSettings(db)
	if err != nil || !audit.Enabled {
		return status, nil, err
	}
	template, err = policy.match(db, user)
	if err != nil || template == nil {
		return status, nil, err
	}
	var bans int64
	if err = db.Model(&FilterExemptionBan{}).Where("user_id = ? AND (expires_at = 0 OR expires_at > ?)", user.Id, now.Unix()).Count(&bans).Error; err != nil {
		return status, nil, err
	}
	if bans > 0 {
		status.State = "banned"
		return status, nil, nil
	}
	status.Available = true
	manual, err := LoadInputAuditAllowlist(db)
	if err != nil {
		return status, nil, err
	}
	if slices.ContainsFunc(manual.Entries, func(entry request_plugin_setting.AllowlistEntry) bool {
		return entry.UserID == user.Id && entry.ExpiresAt > now.Unix() && !slices.ContainsFunc(template.Instances, func(id string) bool { return !slices.Contains(entry.Instances, id) })
	}) {
		status.State = "managed"
	}
	zone, err := time.LoadLocation(template.Timezone)
	if err != nil {
		return status, nil, err
	}
	local := now.In(zone)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, zone)
	switch template.Period {
	case "week":
		start = start.AddDate(0, 0, -(int(start.Weekday())+6)%7)
		status.ResetAt = start.AddDate(0, 0, 7).Unix()
	case "month":
		start = start.AddDate(0, 0, 1-start.Day())
		status.ResetAt = start.AddDate(0, 1, 0).Unix()
	case "rolling_7d":
		start = now.Add(-7*24*time.Hour + time.Second)
	default:
		return status, nil, ErrInvalidExemption
	}
	var used struct {
		Count   int
		Minutes int
		First   int64
	}
	if err = db.Unscoped().Model(&FilterExemption{}).Select("COUNT(*) AS count, COALESCE(SUM(minutes),0) AS minutes, COALESCE(MIN(starts_at),0) AS first").Where("user_id = ? AND starts_at >= ? AND starts_at <= ?", user.Id, start.Unix(), now.Unix()).Scan(&used).Error; err != nil {
		return status, nil, err
	}
	if template.Period == "rolling_7d" && used.Count > 0 {
		status.ResetAt = used.First + 7*86400
	}
	status.MaxCount, status.TotalMinutes, status.MinMinutes, status.MaxMinutes = template.MaxCount, template.TotalMinutes, template.MinMinutes, template.MaxMinutes
	status.RemainingCount, status.RemainingMinutes = max(0, template.MaxCount-used.Count), max(0, template.TotalMinutes-used.Minutes)
	var last FilterExemption
	query := db.Unscoped().Select("id", "template_id", "expires_at", "ended_at", "state").Where("user_id = ?", user.Id).Order("id DESC").Limit(1).Find(&last)
	if query.Error != nil {
		return status, nil, query.Error
	}
	if last.ID != 0 {
		end := last.ExpiresAt
		if last.EndedAt != 0 {
			end = last.EndedAt
		}
		status.NextAt = end + int64(template.Cooldown)*60
		if last.State == "active" && end > now.Unix() {
			status.ActiveID, status.ExpiresAt = last.ID, end
			status.State = "active"
			if last.TemplateID != template.ID {
				status.State = "unavailable"
			}
			return status, template, nil
		}
	}
	if status.State != "managed" {
		switch {
		case status.NextAt > now.Unix():
			status.State = "cooldown"
		case status.RemainingCount == 0 || status.RemainingMinutes < template.MinMinutes:
			status.State = "exhausted"
		default:
			status.State = "ready"
		}
	}
	return status, template, nil
}

func UserExemptionStatus(db *gorm.DB, userID int) (ExemptionStatus, error) {
	var user User
	if err := db.Select("id", "group", "status").First(&user, userID).Error; err != nil {
		return ExemptionStatus{}, err
	}
	policy, err := LoadFilterPolicy(db)
	if err != nil {
		return ExemptionStatus{}, err
	}
	status, _, err := exemptionStatus(db, user, policy, time.Now())
	return status, err
}

func ApplyFilterExemption(db *gorm.DB, userID, minutes int, reason string, eligible map[string]bool) error {
	reason = strings.TrimSpace(reason)
	if !validExemptionText(reason, 10, 500) || minutes < 1 || minutes > 10080 {
		return ErrInvalidExemption
	}
	return db.Session(&gorm.Session{Logger: logger.Discard}).Transaction(func(tx *gorm.DB) error {
		policy, err := LoadFilterPolicy(lockForUpdate(tx))
		if err != nil {
			return err
		}
		if !policy.Enabled {
			return ErrExemptionUnavailable
		}
		var user User
		if err := lockForUpdate(tx).Select("id", "group", "status").First(&user, userID).Error; err != nil {
			return err
		}
		now := time.Now()
		status, template, err := exemptionStatus(tx, user, policy, now)
		if err != nil {
			return err
		}
		if template == nil || !status.Available {
			return ErrExemptionUnavailable
		}
		if status.State != "ready" || minutes > status.RemainingMinutes {
			return ErrExemptionLimit
		}
		if minutes < template.MinMinutes || minutes > template.MaxMinutes {
			return ErrInvalidExemption
		}
		if !slices.ContainsFunc(template.Instances, func(id string) bool { return eligible[id] }) {
			return ErrExemptionUnavailable
		}
		instances := slices.DeleteFunc(slices.Clone(template.Instances), func(id string) bool { return !eligible[id] })
		return tx.Create(&FilterExemption{UserID: user.Id, TemplateID: template.ID, TemplateName: template.Name, PolicyVersion: policy.Version, Instances: instances, Reason: reason, Minutes: minutes, StartsAt: now.Unix(), ExpiresAt: now.Unix() + int64(minutes)*60, State: "active"}).Error
	})
}

func ActiveFilterExemption(db *gorm.DB, userID int, now int64) (FilterExemption, error) {
	var grant FilterExemption
	result := db.Select("id", "template_id", "policy_version", "instances", "expires_at").Where("user_id = ? AND state = ? AND starts_at <= ? AND expires_at > ?", userID, "active", now, now).Limit(1).Find(&grant)
	if result.Error != nil || result.RowsAffected == 0 {
		return FilterExemption{}, result.Error
	}
	audit, err := LoadInputAuditSettings(db)
	if err != nil || !audit.Enabled {
		return FilterExemption{}, err
	}
	policy, err := LoadFilterPolicy(db)
	if err != nil {
		return FilterExemption{}, err
	}
	var user User
	if err = db.Select("id", "group", "status").First(&user, userID).Error; err != nil {
		return FilterExemption{}, err
	}
	template, err := policy.match(db, user)
	if err != nil || template == nil || template.ID != grant.TemplateID {
		return FilterExemption{}, err
	}
	grant.Instances = slices.DeleteFunc(grant.Instances, func(id string) bool { return !slices.Contains(template.Instances, id) })
	return grant, nil
}

func EndFilterExemption(db *gorm.DB, id int64, userID, operator int, reason string) error {
	state := "revoked"
	if userID != 0 {
		state = "cancelled"
	} else if !validExemptionText(reason, 1, 500) {
		return ErrInvalidExemption
	}
	now := time.Now().Unix()
	query := db.Model(&FilterExemption{}).Where("id = ? AND state = ? AND expires_at > ?", id, "active", now)
	if userID != 0 {
		query = query.Where("user_id = ?", userID)
	}
	result := query.Updates(map[string]any{"state": state, "ended_at": now, "ended_by": operator, "end_reason": reason})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrExemptionUnavailable
	}
	return nil
}

func BanFilterExemptions(db *gorm.DB, ban FilterExemptionBan) error {
	now := time.Now().Unix()
	if ban.UserID <= 0 || !validExemptionText(ban.Reason, 1, 500) || (ban.ExpiresAt != 0 && (ban.ExpiresAt <= now || ban.ExpiresAt > now+365*86400)) {
		return ErrInvalidExemption
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var user User
		if err := lockForUpdate(tx).Select("id").First(&user, ban.UserID).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&ban).Error; err != nil {
			return err
		}
		return tx.Model(&FilterExemption{}).Where("user_id = ? AND state = ? AND expires_at > ?", ban.UserID, "active", now).Updates(map[string]any{"state": "revoked", "ended_at": now, "ended_by": ban.CreatedBy, "end_reason": ban.Reason}).Error
	})
}
