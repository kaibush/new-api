package controller

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/request_plugin_setting"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func filterInstanceChoices() map[string]bool {
	eligible := map[string]bool{}
	for _, instance := range request_plugin_setting.GetInstances() {
		plugin, _ := jsplugin.DefaultRegistry.GetIgnoringMasterSwitch(instance.Plugin)
		eligible[instance.ID] = instance.Enabled && plugin.SupportsUserAllowlist()
	}
	return eligible
}

func filterResult(c *gin.Context, data any, err error) {
	if err == nil {
		common.ApiSuccess(c, data)
		return
	}
	switch {
	case errors.Is(err, model.ErrInvalidExemption):
		common.ApiErrorStatus(c, 400, err)
	case errors.Is(err, model.ErrExemptionLimit), errors.Is(err, model.ErrInputAuditConflict):
		common.ApiErrorStatus(c, 409, err)
	case errors.Is(err, model.ErrExemptionUnavailable), errors.Is(err, gorm.ErrRecordNotFound):
		common.ApiErrorStatus(c, 403, model.ErrExemptionUnavailable)
	default:
		common.ApiErrorStatus(c, 503, errors.New("Exemption service unavailable"))
	}
}

func GetFilterPolicy(c *gin.Context) {
	policy, err := model.LoadFilterPolicy(model.DB.WithContext(c.Request.Context()))
	filterResult(c, policy, err)
}

func UpdateFilterPolicy(c *gin.Context) {
	var policy model.FilterPolicy
	if err := common.DecodeJson(http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10), &policy); err != nil {
		filterResult(c, nil, model.ErrInvalidExemption)
		return
	}
	if policy.Templates == nil {
		policy.Templates = []model.FilterTemplate{}
	}
	err := model.SaveFilterPolicy(model.DB.WithContext(c.Request.Context()), policy, filterInstanceChoices(), c.GetInt("id"))
	if err == nil {
		policy.Version++
		recordManageAudit(c, "input_audit.exemption_policy", map[string]any{"version": policy.Version, "enabled": policy.Enabled})
	}
	filterResult(c, policy, err)
}

func GetExemptionStatus(c *gin.Context) {
	if recorder := service.CurrentInputAuditRecorder(); recorder == nil || !recorder.Status().Settings.Enabled {
		filterResult(c, model.ExemptionStatus{State: "unavailable"}, nil)
		return
	}
	status, err := model.UserExemptionStatus(model.DB.WithContext(c.Request.Context()), c.GetInt("id"))
	filterResult(c, status, err)
}

func ApplyFilterExemption(c *gin.Context) {
	var body struct {
		Minutes int    `json:"duration_minutes"`
		Reason  string `json:"reason"`
	}
	if err := common.DecodeJson(http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10), &body); err != nil {
		filterResult(c, nil, model.ErrInvalidExemption)
		return
	}
	if recorder := service.CurrentInputAuditRecorder(); recorder == nil || !recorder.Status().Settings.Enabled {
		filterResult(c, nil, model.ErrExemptionUnavailable)
		return
	}
	err := model.ApplyFilterExemption(model.DB.WithContext(c.Request.Context()), c.GetInt("id"), body.Minutes, body.Reason, filterInstanceChoices())
	filterResult(c, nil, err)
}

type personalExemption struct {
	ID        int64  `json:"id"`
	Reason    string `json:"reason"`
	Minutes   int    `json:"minutes"`
	StartsAt  int64  `json:"starts_at"`
	ExpiresAt int64  `json:"expires_at"`
	EndedAt   int64  `json:"ended_at"`
	State     string `json:"state"`
}

func ListExemptions(admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		db := model.DB.WithContext(c.Request.Context())
		query := db.Model(&model.FilterExemption{})
		now := time.Now().Unix()
		if !admin {
			open, err := model.FilterIntakeOpen(db)
			if err != nil || !open {
				filterResult(c, nil, model.ErrExemptionUnavailable)
				return
			}
			query = query.Where("user_id = ?", c.GetInt("id"))
		} else {
			if raw := c.Query("user_id"); raw != "" {
				id, err := strconv.Atoi(raw)
				if err != nil || id <= 0 {
					filterResult(c, nil, model.ErrInvalidExemption)
					return
				}
				query = query.Where("user_id = ?", id)
			}
			if reason := strings.TrimSpace(c.Query("reason")); reason != "" {
				if len(reason) > 2000 {
					filterResult(c, nil, model.ErrInvalidExemption)
					return
				}
				query = query.Where("reason LIKE ?", "%"+reason+"%")
			}
			switch state := c.Query("state"); state {
			case "":
			case "expired":
				query = query.Where("state = ? AND expires_at <= ?", "active", now)
			case "active":
				query = query.Where("state = ? AND expires_at > ?", "active", now)
			case "revoked", "cancelled":
				query = query.Where("state = ?", state)
			default:
				filterResult(c, nil, model.ErrInvalidExemption)
				return
			}
			for _, bound := range []struct{ key, condition string }{{"start", "starts_at >= ?"}, {"end", "starts_at <= ?"}} {
				if raw := c.Query(bound.key); raw != "" {
					value, err := strconv.ParseInt(raw, 10, 64)
					if err != nil || value < 0 {
						filterResult(c, nil, model.ErrInvalidExemption)
						return
					}
					query = query.Where(bound.condition, value)
				}
			}
		}
		page := common.GetPageQuery(c)
		if page.Page < 1 || page.Page > 1000000 || page.PageSize < 1 {
			filterResult(c, nil, model.ErrInvalidExemption)
			return
		}
		var count int64
		if err := query.Count(&count).Error; err != nil {
			filterResult(c, nil, err)
			return
		}
		page.Total = int(count)
		query = query.Order("id DESC").Offset(page.GetStartIdx()).Limit(page.PageSize)
		var err error
		if admin {
			rows := []model.FilterExemption{}
			err = query.Find(&rows).Error
			for index := range rows {
				if rows[index].State == "active" && rows[index].ExpiresAt <= now {
					rows[index].State = "expired"
				}
			}
			page.Items = rows
		} else {
			rows := []personalExemption{}
			err = query.Select("id", "reason", "minutes", "starts_at", "expires_at", "ended_at", "state").Find(&rows).Error
			for index := range rows {
				if rows[index].State == "active" && rows[index].ExpiresAt <= now {
					rows[index].State = "expired"
				}
			}
			page.Items = rows
		}
		filterResult(c, page, err)
	}
}

func EndExemption(admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			filterResult(c, nil, model.ErrInvalidExemption)
			return
		}
		operator := c.GetInt("id")
		owner := operator
		var body struct {
			Reason string `json:"reason"`
		}
		if admin {
			owner = 0
			if err = common.DecodeJson(http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10), &body); err != nil {
				filterResult(c, nil, model.ErrInvalidExemption)
				return
			}
		}
		err = model.EndFilterExemption(model.DB.WithContext(c.Request.Context()), id, owner, operator, strings.TrimSpace(body.Reason))
		if err == nil && admin {
			recordManageAudit(c, "input_audit.exemption_revoked", map[string]any{"record_id": id})
		}
		filterResult(c, nil, err)
	}
}

func DeleteExemptionRecord(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		filterResult(c, nil, model.ErrInvalidExemption)
		return
	}
	result := model.DB.WithContext(c.Request.Context()).Where("state <> ? OR expires_at <= ?", "active", time.Now().Unix()).Delete(&model.FilterExemption{}, id)
	if result.Error != nil {
		filterResult(c, nil, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("No completed exemption to delete"))
		return
	}
	recordManageAudit(c, "input_audit.exemption_deleted", map[string]any{"record_id": id})
	filterResult(c, nil, nil)
}

func ManageExemptionBans(c *gin.Context) {
	db := model.DB.WithContext(c.Request.Context())
	if c.Request.Method == http.MethodGet {
		page := common.GetPageQuery(c)
		if page.Page < 1 || page.Page > 1000000 || page.PageSize < 1 {
			filterResult(c, nil, model.ErrInvalidExemption)
			return
		}
		query := db.Model(&model.FilterExemptionBan{}).Where("expires_at = 0 OR expires_at > ?", time.Now().Unix())
		var count int64
		rows := []model.FilterExemptionBan{}
		err := query.Count(&count).Error
		if err == nil {
			err = query.Order("user_id").Offset(page.GetStartIdx()).Limit(page.PageSize).Find(&rows).Error
		}
		page.Total, page.Items = int(count), rows
		filterResult(c, page, err)
		return
	}
	var ban model.FilterExemptionBan
	var err error
	if c.Request.Method == http.MethodDelete {
		ban.UserID, err = strconv.Atoi(c.Param("id"))
		if err != nil || ban.UserID <= 0 {
			filterResult(c, nil, model.ErrInvalidExemption)
			return
		}
		err = db.Delete(&model.FilterExemptionBan{}, ban.UserID).Error
	} else {
		if err = common.DecodeJson(http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10), &ban); err != nil {
			filterResult(c, nil, model.ErrInvalidExemption)
			return
		}
		ban.CreatedBy = c.GetInt("id")
		ban.Reason = strings.TrimSpace(ban.Reason)
		err = model.BanFilterExemptions(db, ban)
	}
	if err == nil {
		recordManageAudit(c, "input_audit.exemption_ban", map[string]any{"user_id": ban.UserID, "removed": c.Request.Method == http.MethodDelete, "expires_at": ban.ExpiresAt})
	}
	filterResult(c, nil, err)
}
