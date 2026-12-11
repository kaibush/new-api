package controller

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const maxPortraitSeconds = int64(366 * 24 * time.Hour / time.Second)

func GetUserPortraitCandidates(c *gin.Context) {
	days, daysErr := strconv.Atoi(c.DefaultQuery("days", "7"))
	limit, limitErr := strconv.Atoi(c.DefaultQuery("limit", "12"))
	if daysErr != nil || limitErr != nil || days < 1 || days > 30 || limit < 1 || limit > 50 {
		portraitError(c, http.StatusBadRequest, "PORTRAIT_INVALID_CANDIDATES", i18n.MsgInvalidParams)
		return
	}
	now := time.Now().Unix()
	data, err := model.GetUserPortraitCandidates(c.Request.Context(), now-int64(days)*86400, now, limit)
	if err != nil {
		portraitReadError(c, err)
		return
	}
	common.ApiSuccess(c, data)
}

func GetUserPortraitSummary(c *gin.Context) {
	userID, err := strconv.Atoi(c.Param("id"))
	if err != nil || userID <= 0 {
		portraitError(c, http.StatusBadRequest, "PORTRAIT_INVALID_USER", i18n.MsgInvalidId)
		return
	}
	data, err := model.GetUserPortraitSummary(c.Request.Context(), userID, time.Now().Unix())
	if err != nil {
		portraitReadError(c, err)
		return
	}
	common.ApiSuccess(c, data)
}

func GetUserPortraitAnalytics(c *gin.Context) {
	userID, err := strconv.Atoi(c.Param("id"))
	if err != nil || userID <= 0 {
		portraitError(c, http.StatusBadRequest, "PORTRAIT_INVALID_USER", i18n.MsgInvalidId)
		return
	}
	now := time.Now().Unix() + 1
	start, startErr := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	end, endErr := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	if startErr != nil || endErr != nil || start <= 0 || start >= end || end-start > maxPortraitSeconds || end > now+60 || start >= now {
		portraitError(c, http.StatusBadRequest, "PORTRAIT_INVALID_RANGE", i18n.MsgUserPortraitInvalidRange)
		return
	}
	end = min(end, now)
	loc := time.UTC
	if zone := c.Query("tz"); zone != "" && zone != "Local" && len(zone) <= 128 {
		if location, err := time.LoadLocation(zone); err == nil {
			loc = location
		}
	}
	granularity := c.Query("granularity")
	if granularity == "" {
		switch duration := end - start; {
		case duration <= 2*86400:
			granularity = "hour"
		case duration <= 90*86400:
			granularity = "day"
		default:
			granularity = "week"
		}
	}
	switch granularity {
	case "hour", "day", "week", "month":
	default:
		portraitError(c, http.StatusBadRequest, "PORTRAIT_INVALID_GRANULARITY", i18n.MsgInvalidParams)
		return
	}
	query := model.UserPortraitQuery{
		Window: model.UserPortraitWindow{Start: start, End: end}, Location: loc, Granularity: granularity,
		Now: now, IncludeNodes: c.GetInt("role") >= common.RoleRootUser,
	}
	compare, err := strconv.ParseBool(c.DefaultQuery("compare", "true"))
	if err != nil {
		portraitError(c, http.StatusBadRequest, "PORTRAIT_INVALID_COMPARISON", i18n.MsgInvalidParams)
		return
	}
	if compare {
		var previous model.UserPortraitWindow
		prevStart, prevEnd := c.Query("prev_start_timestamp"), c.Query("prev_end_timestamp")
		if prevStart == "" && prevEnd == "" {
			previous = previousPortraitWindow(query.Window, loc, c.Query("preset"))
		} else {
			prevStartAt, startErr := strconv.ParseInt(prevStart, 10, 64)
			prevEndAt, endErr := strconv.ParseInt(prevEnd, 10, 64)
			if startErr != nil || endErr != nil || prevStartAt <= 0 || prevStartAt >= prevEndAt || prevEndAt > start || prevEndAt-prevStartAt > maxPortraitSeconds {
				portraitError(c, http.StatusBadRequest, "PORTRAIT_INVALID_COMPARISON", i18n.MsgUserPortraitInvalidRange)
				return
			}
			previous = model.UserPortraitWindow{Start: prevStartAt, End: prevEndAt}
		}
		if previous.Start < previous.End {
			query.Previous = &previous
		}
	}
	data, err := model.GetUserPortraitAnalytics(c.Request.Context(), userID, query)
	if err != nil {
		portraitReadError(c, err)
		return
	}
	common.ApiSuccess(c, data)
}

func previousPortraitWindow(window model.UserPortraitWindow, loc *time.Location, preset string) model.UserPortraitWindow {
	start, end := time.Unix(window.Start, 0).In(loc), time.Unix(window.End, 0).In(loc)
	var previous model.UserPortraitWindow
	switch preset {
	case "today", "yesterday":
		previous = model.UserPortraitWindow{Start: start.AddDate(0, 0, -1).Unix(), End: end.AddDate(0, 0, -1).Unix()}
	case "7d", "this_week":
		previous = model.UserPortraitWindow{Start: start.AddDate(0, 0, -7).Unix(), End: end.AddDate(0, 0, -7).Unix()}
	case "30d":
		previous = model.UserPortraitWindow{Start: start.AddDate(0, 0, -30).Unix(), End: end.AddDate(0, 0, -30).Unix()}
	case "this_month", "last_month":
		previousMonth := time.Date(start.Year(), start.Month()-1, 1, 0, 0, 0, 0, loc)
		previous = model.UserPortraitWindow{Start: previousMonth.Unix(), End: window.Start}
		if preset == "this_month" && start.Month() == end.Month() && start.Year() == end.Year() {
			previousEnd := time.Date(previousMonth.Year(), previousMonth.Month(), end.Day(), end.Hour(), end.Minute(), end.Second(), 0, loc)
			previous.End = min(previous.End, previousEnd.Unix())
		}
	default:
		previous = model.UserPortraitWindow{Start: window.Start - (window.End - window.Start), End: window.Start}
	}
	previous.Start = max(previous.Start, 1)
	previous.End = min(previous.End, window.Start)
	return previous
}

func portraitError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"success": false, "code": code, "message": common.TranslateMessage(c, message)})
}

func portraitReadError(c *gin.Context, err error) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		portraitError(c, http.StatusNotFound, "PORTRAIT_USER_NOT_FOUND", i18n.MsgUserNotExists)
		return
	}
	common.SysError("failed to read user portrait: " + err.Error())
	portraitError(c, http.StatusInternalServerError, "PORTRAIT_READ_FAILED", i18n.MsgDatabaseError)
}
