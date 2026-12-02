package model

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	FrontendReleaseOptionKey        = "FrontendRelease"
	FrontendReleaseHistoryOptionKey = "FrontendReleaseHistory"
	maxFrontendReleaseHistory       = 100
)

var (
	ErrFrontendReleaseInvalid  = errors.New("version must contain 1–80 characters and notes at most 2000 characters")
	ErrFrontendReleaseNotFound = errors.New("frontend release not found")
)

type FrontendRelease struct {
	Revision    int64  `json:"revision"`
	Version     string `json:"version"`
	Notes       string `json:"notes"`
	PublishedAt int64  `json:"published_at"`
}

type FrontendReleaseList struct {
	Current      FrontendRelease   `json:"current"`
	LastRevision int64             `json:"last_revision"`
	Items        []FrontendRelease `json:"items"`
}

type frontendReleaseRecord struct {
	Revision     int64  `json:"revision"`
	Version      string `json:"version"`
	Notes        string `json:"notes"`
	PublishedAt  int64  `json:"published_at"`
	LastRevision int64  `json:"last_revision,omitempty"`
}

func (r frontendReleaseRecord) activeRelease() FrontendRelease {
	return FrontendRelease{
		Revision:    r.Revision,
		Version:     r.Version,
		Notes:       r.Notes,
		PublishedAt: r.PublishedAt,
	}
}

func normalizeFrontendReleaseHistory(record frontendReleaseRecord, history []FrontendRelease, hasHistoryRow bool) FrontendReleaseList {
	active := record.activeRelease()
	lastRevision := max(record.LastRevision, record.Revision)

	seen := make(map[int64]struct{}, len(history)+1)
	items := make([]FrontendRelease, 0, len(history)+1)
	if !hasHistoryRow && active.Revision > 0 {
		seen[active.Revision] = struct{}{}
		items = append(items, active)
	}
	for _, item := range history {
		if item.Revision <= 0 {
			continue
		}
		if _, exists := seen[item.Revision]; exists {
			continue
		}
		seen[item.Revision] = struct{}{}
		items = append(items, item)
		lastRevision = max(lastRevision, item.Revision)
	}
	if active.Revision > 0 {
		if _, exists := seen[active.Revision]; !exists {
			items = append(items, active)
		}
	}

	slices.SortFunc(items, func(a, b FrontendRelease) int {
		return cmp.Compare(b.Revision, a.Revision)
	})
	if len(items) > maxFrontendReleaseHistory {
		items = items[:maxFrontendReleaseHistory]
	}

	return FrontendReleaseList{
		Current:      active,
		LastRevision: lastRevision,
		Items:        items,
	}
}

func loadFrontendReleaseState(db *gorm.DB) (FrontendReleaseList, error) {
	var options []Option
	if err := db.Clauses(clause.IN{
		Column: clause.Column{Name: "key"},
		Values: []any{FrontendReleaseOptionKey, FrontendReleaseHistoryOptionKey},
	}).Find(&options).Error; err != nil {
		return FrontendReleaseList{}, err
	}

	var record frontendReleaseRecord
	var history []FrontendRelease
	var hasHistoryRow bool
	for _, opt := range options {
		switch opt.Key {
		case FrontendReleaseOptionKey:
			if strings.TrimSpace(opt.Value) == "" {
				continue
			}
			if err := common.UnmarshalJsonStr(opt.Value, &record); err != nil {
				return FrontendReleaseList{}, err
			}
		case FrontendReleaseHistoryOptionKey:
			hasHistoryRow = true
			if strings.TrimSpace(opt.Value) == "" {
				continue
			}
			if err := common.UnmarshalJsonStr(opt.Value, &history); err != nil {
				return FrontendReleaseList{}, err
			}
		}
	}

	return normalizeFrontendReleaseHistory(record, history, hasHistoryRow), nil
}

func saveFrontendReleaseStateTx(tx *gorm.DB, state FrontendReleaseList) error {
	record := frontendReleaseRecord{
		Revision:     state.Current.Revision,
		Version:      state.Current.Version,
		Notes:        state.Current.Notes,
		PublishedAt:  state.Current.PublishedAt,
		LastRevision: max(state.LastRevision, state.Current.Revision),
	}
	recordData, err := common.Marshal(record)
	if err != nil {
		return err
	}
	if err := tx.Model(&Option{}).Where(&Option{Key: FrontendReleaseOptionKey}).Update("value", string(recordData)).Error; err != nil {
		return err
	}

	items := state.Items
	if items == nil {
		items = []FrontendRelease{}
	}
	historyData, err := common.Marshal(items)
	if err != nil {
		return err
	}
	historyOption := Option{Key: FrontendReleaseHistoryOptionKey, Value: `[]`}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&historyOption).Error; err != nil {
		return err
	}
	return tx.Model(&Option{}).Where(&Option{Key: FrontendReleaseHistoryOptionKey}).Update("value", string(historyData)).Error
}

// Read the shared database rather than the process-local option cache so all
// websocket servers see a publication even without Redis.
func GetFrontendRelease() (FrontendRelease, error) {
	var option Option
	err := DB.Where(&Option{Key: FrontendReleaseOptionKey}).First(&option).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return FrontendRelease{}, nil
	}
	if err != nil {
		return FrontendRelease{}, err
	}
	var release FrontendRelease
	err = common.UnmarshalJsonStr(option.Value, &release)
	return release, err
}

func ListFrontendReleases() (FrontendReleaseList, error) {
	return loadFrontendReleaseState(DB)
}

func PublishFrontendRelease(version, notes string) (FrontendRelease, error) {
	release := FrontendRelease{Version: strings.TrimSpace(version), Notes: strings.TrimSpace(notes)}
	if release.Version == "" || utf8.RuneCountInString(release.Version) > 80 || utf8.RuneCountInString(release.Notes) > 2000 {
		return release, ErrFrontendReleaseInvalid
	}
	err := DB.Transaction(func(tx *gorm.DB) error {
		option := Option{Key: FrontendReleaseOptionKey, Value: `{}`}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&option).Error; err != nil {
			return err
		}
		if err := lockForUpdate(tx).Where(&Option{Key: FrontendReleaseOptionKey}).First(&option).Error; err != nil {
			return err
		}
		state, err := loadFrontendReleaseState(tx)
		if err != nil {
			return err
		}
		release.Revision = max(state.LastRevision, state.Current.Revision) + 1
		release.PublishedAt = time.Now().Unix()

		nextItems := make([]FrontendRelease, 0, min(len(state.Items)+1, maxFrontendReleaseHistory))
		nextItems = append(nextItems, release)
		for _, item := range state.Items {
			if len(nextItems) >= maxFrontendReleaseHistory {
				break
			}
			if item.Revision == release.Revision {
				continue
			}
			nextItems = append(nextItems, item)
		}

		nextState := FrontendReleaseList{
			Current:      release,
			LastRevision: release.Revision,
			Items:        nextItems,
		}
		return saveFrontendReleaseStateTx(tx, nextState)
	})
	return release, err
}

func DeleteFrontendReleases(revisions []int64) (FrontendReleaseList, int, error) {
	targetSet := make(map[int64]struct{}, len(revisions))
	for _, rev := range revisions {
		if rev > 0 {
			targetSet[rev] = struct{}{}
		}
	}
	if len(targetSet) == 0 {
		return FrontendReleaseList{}, 0, errors.New("at least one valid revision is required")
	}

	var result FrontendReleaseList
	var deletedCount int
	err := DB.Transaction(func(tx *gorm.DB) error {
		option := Option{Key: FrontendReleaseOptionKey, Value: `{}`}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&option).Error; err != nil {
			return err
		}
		if err := lockForUpdate(tx).Where(&Option{Key: FrontendReleaseOptionKey}).First(&option).Error; err != nil {
			return err
		}
		state, err := loadFrontendReleaseState(tx)
		if err != nil {
			return err
		}

		remaining := make([]FrontendRelease, 0, len(state.Items))
		for _, item := range state.Items {
			if _, shouldDelete := targetSet[item.Revision]; shouldDelete {
				deletedCount++
				continue
			}
			remaining = append(remaining, item)
		}
		if deletedCount == 0 {
			return ErrFrontendReleaseNotFound
		}

		nextCurrent := state.Current
		if _, currentDeleted := targetSet[state.Current.Revision]; currentDeleted {
			if len(remaining) > 0 {
				nextCurrent = remaining[0]
			} else {
				nextCurrent = FrontendRelease{}
			}
		}

		result = FrontendReleaseList{
			Current:      nextCurrent,
			LastRevision: max(state.LastRevision, state.Current.Revision),
			Items:        remaining,
		}
		return saveFrontendReleaseStateTx(tx, result)
	})
	return result, deletedCount, err
}
