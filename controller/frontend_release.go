package controller

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func GetFrontendRelease(c *gin.Context) {
	release, err := model.GetFrontendRelease()
	if err != nil {
		communityError(c, 500, "Could not load frontend release")
		return
	}
	c.JSON(200, gin.H{"success": true, "data": release})
}

func ListFrontendReleases(c *gin.Context) {
	releases, err := model.ListFrontendReleases()
	if err != nil {
		communityError(c, 500, "Could not load frontend releases")
		return
	}
	c.JSON(200, gin.H{"success": true, "data": releases})
}

func PublishFrontendRelease(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
	var input struct {
		Version string `json:"version"`
		Notes   string `json:"notes"`
	}
	if c.ShouldBindJSON(&input) != nil || strings.TrimSpace(input.Version) == "" || utf8.RuneCountInString(strings.TrimSpace(input.Version)) > 80 || utf8.RuneCountInString(strings.TrimSpace(input.Notes)) > 2000 {
		communityError(c, 400, "Invalid frontend release")
		return
	}
	release, err := model.PublishFrontendRelease(input.Version, input.Notes)
	if err != nil {
		communityError(c, 500, "Could not publish frontend release")
		return
	}
	recordManageAudit(c, "frontend.release.publish", map[string]any{"revision": release.Revision, "version": release.Version})
	c.JSON(200, gin.H{"success": true, "data": release})
}

func DeleteFrontendRelease(c *gin.Context) {
	revision, err := strconv.ParseInt(c.Param("revision"), 10, 64)
	if err != nil || revision <= 0 {
		communityError(c, 400, "Invalid frontend release revision")
		return
	}
	releases, deletedCount, err := model.DeleteFrontendReleases([]int64{revision})
	if errors.Is(err, model.ErrFrontendReleaseNotFound) {
		communityError(c, 404, "Frontend release not found")
		return
	}
	if err != nil {
		communityError(c, 500, "Could not delete frontend release")
		return
	}
	recordManageAudit(c, "frontend.release.delete", map[string]any{"revisions": []int64{revision}, "deleted_count": deletedCount, "current_revision": releases.Current.Revision})
	c.JSON(200, gin.H{"success": true, "data": releases, "deleted_count": deletedCount})
}

func DeleteFrontendReleases(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
	var input struct {
		Revisions []int64 `json:"revisions"`
	}
	if c.ShouldBindJSON(&input) != nil || len(input.Revisions) == 0 || len(input.Revisions) > 100 {
		communityError(c, 400, "Invalid frontend release revisions")
		return
	}
	for _, revision := range input.Revisions {
		if revision <= 0 {
			communityError(c, 400, "Invalid frontend release revisions")
			return
		}
	}
	releases, deletedCount, err := model.DeleteFrontendReleases(input.Revisions)
	if errors.Is(err, model.ErrFrontendReleaseNotFound) {
		communityError(c, 404, "Frontend release not found")
		return
	}
	if err != nil {
		communityError(c, 500, "Could not delete frontend releases")
		return
	}
	recordManageAudit(c, "frontend.release.delete", map[string]any{"revisions": input.Revisions, "deleted_count": deletedCount, "current_revision": releases.Current.Revision})
	c.JSON(200, gin.H{"success": true, "data": releases, "deleted_count": deletedCount})
}
