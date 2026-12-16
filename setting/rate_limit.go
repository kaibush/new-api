package setting

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
)

const (
	UserConcurrencyInherit        = 0
	UserConcurrencyUnlimited      = -1
	MaxUserConcurrencyLimit       = 100000
	MaxUserConcurrencyWaitSeconds = 60
)

var UserConcurrencyLimitEnabled = false
var UserConcurrencyDefaultLimit = 0
var UserConcurrencyWaitSeconds = 0
var UserConcurrencyGroupLimit = map[string]int{}
var UserConcurrencyMutex sync.RWMutex

// maxRateLimitDurationSeconds is the largest window the count cap is computed
// against (24h). Token-bucket capacity is count*duration; this keeps that
// product inside int64 when the window is at most a day.
const maxRateLimitDurationSeconds = 24 * 60 * 60

// maxModelRequestRateLimitCount is math.MaxInt64 / maxRateLimitDurationSeconds.
// It is the largest count that cannot overflow int64(count)*duration for a
// window of at most 24 hours.
const maxModelRequestRateLimitCount int64 = math.MaxInt64 / maxRateLimitDurationSeconds

var ModelRequestRateLimitEnabled = false
var ModelRequestRateLimitDurationMinutes = 1
var ModelRequestRateLimitCount = 0
var ModelRequestRateLimitSuccessCount = 1000
var ModelRequestRateLimitGroup = map[string][2]int{}
var ModelRequestRateLimitMutex sync.RWMutex

func ModelRequestRateLimitGroup2JSONString() string {
	ModelRequestRateLimitMutex.RLock()
	defer ModelRequestRateLimitMutex.RUnlock()

	jsonBytes, err := common.Marshal(ModelRequestRateLimitGroup)
	if err != nil {
		common.SysLog("error marshalling model ratio: " + err.Error())
	}
	return string(jsonBytes)
}

func UpdateModelRequestRateLimitGroupByJSONString(jsonStr string) error {
	ModelRequestRateLimitMutex.RLock()
	defer ModelRequestRateLimitMutex.RUnlock()

	ModelRequestRateLimitGroup = make(map[string][2]int)
	return common.Unmarshal([]byte(jsonStr), &ModelRequestRateLimitGroup)
}

func GetGroupRateLimit(group string) (totalCount, successCount int, found bool) {
	ModelRequestRateLimitMutex.RLock()
	defer ModelRequestRateLimitMutex.RUnlock()

	if ModelRequestRateLimitGroup == nil {
		return 0, 0, false
	}

	limits, found := ModelRequestRateLimitGroup[group]
	if !found {
		return 0, 0, false
	}
	return limits[0], limits[1], true
}

func CheckModelRequestRateLimitGroup(jsonStr string) error {
	checkModelRequestRateLimitGroup := make(map[string][2]int)
	err := common.Unmarshal([]byte(jsonStr), &checkModelRequestRateLimitGroup)
	if err != nil {
		return err
	}
	for group, limits := range checkModelRequestRateLimitGroup {
		if limits[0] < 0 || limits[1] < 1 {
			return fmt.Errorf("group %s has negative rate limit values: [%d, %d]", group, limits[0], limits[1])
		}
		if int64(limits[0]) > maxModelRequestRateLimitCount || int64(limits[1]) > maxModelRequestRateLimitCount {
			return fmt.Errorf("group %s [%d, %d] exceeds max rate limit %d", group, limits[0], limits[1], maxModelRequestRateLimitCount)
		}
	}

	return nil
}

func IsUserConcurrencyLimitEnabled() bool {
	UserConcurrencyMutex.RLock()
	defer UserConcurrencyMutex.RUnlock()
	return UserConcurrencyLimitEnabled
}

func SetUserConcurrencyLimitEnabled(enabled bool) {
	UserConcurrencyMutex.Lock()
	defer UserConcurrencyMutex.Unlock()
	UserConcurrencyLimitEnabled = enabled
}

func GetUserConcurrencyDefaultLimit() int {
	UserConcurrencyMutex.RLock()
	defer UserConcurrencyMutex.RUnlock()
	return UserConcurrencyDefaultLimit
}

func SetUserConcurrencyDefaultLimit(limit int) {
	UserConcurrencyMutex.Lock()
	defer UserConcurrencyMutex.Unlock()
	UserConcurrencyDefaultLimit = limit
}

func GetUserConcurrencyWaitSeconds() int {
	UserConcurrencyMutex.RLock()
	defer UserConcurrencyMutex.RUnlock()
	return UserConcurrencyWaitSeconds
}

func SetUserConcurrencyWaitSeconds(seconds int) {
	UserConcurrencyMutex.Lock()
	defer UserConcurrencyMutex.Unlock()
	UserConcurrencyWaitSeconds = seconds
}

func UserConcurrencyGroupLimit2JSONString() string {
	UserConcurrencyMutex.RLock()
	defer UserConcurrencyMutex.RUnlock()

	if len(UserConcurrencyGroupLimit) == 0 {
		return "{}"
	}
	jsonBytes, err := common.Marshal(UserConcurrencyGroupLimit)
	if err != nil {
		common.SysLog("error marshalling user concurrency group limit: " + err.Error())
		return "{}"
	}
	return string(jsonBytes)
}

func UpdateUserConcurrencyGroupLimitByJSONString(jsonStr string) error {
	parsed, err := parseUserConcurrencyGroupLimit(jsonStr)
	if err != nil {
		return err
	}
	UserConcurrencyMutex.Lock()
	defer UserConcurrencyMutex.Unlock()
	UserConcurrencyGroupLimit = parsed
	return nil
}

func CheckUserConcurrencyGroupLimit(jsonStr string) error {
	_, err := parseUserConcurrencyGroupLimit(jsonStr)
	return err
}

func parseUserConcurrencyGroupLimit(jsonStr string) (map[string]int, error) {
	trimmed := strings.TrimSpace(jsonStr)
	if trimmed == "" {
		return map[string]int{}, nil
	}
	parsed := make(map[string]int)
	if err := common.Unmarshal([]byte(trimmed), &parsed); err != nil {
		return nil, err
	}
	for group, limit := range parsed {
		if strings.TrimSpace(group) == "" {
			return nil, fmt.Errorf("group name cannot be empty")
		}
		if err := ValidateUserConcurrencyLimit(limit); err != nil {
			return nil, fmt.Errorf("group %s: %w", group, err)
		}
	}
	return parsed, nil
}

func ValidateUserConcurrencyLimit(limit int) error {
	if limit < UserConcurrencyUnlimited || limit > MaxUserConcurrencyLimit {
		return fmt.Errorf("max concurrency must be between %d and %d", UserConcurrencyUnlimited, MaxUserConcurrencyLimit)
	}
	return nil
}

func ValidateUserConcurrencyDefaultLimit(value string) (int, error) {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0, fmt.Errorf("default user concurrency limit must be an integer")
	}
	if parsed < 0 || parsed > MaxUserConcurrencyLimit {
		return 0, fmt.Errorf("default user concurrency limit must be between 0 and %d", MaxUserConcurrencyLimit)
	}
	return parsed, nil
}

func ValidateUserConcurrencyWaitSeconds(value string) (int, error) {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0, fmt.Errorf("user concurrency wait seconds must be an integer")
	}
	if parsed < 0 || parsed > MaxUserConcurrencyWaitSeconds {
		return 0, fmt.Errorf("user concurrency wait seconds must be between 0 and %d", MaxUserConcurrencyWaitSeconds)
	}
	return parsed, nil
}

// ResolveUserConcurrencyLimit returns the effective per-user concurrency limit
// for a single user (0 means unlimited). Each user's in-flight requests are
// counted independently against this limit.
func ResolveUserConcurrencyLimit(userMaxConcurrency int, group string) int {
	UserConcurrencyMutex.RLock()
	enabled := UserConcurrencyLimitEnabled
	defaultLimit := UserConcurrencyDefaultLimit
	groupLimit, hasGroupLimit := UserConcurrencyGroupLimit[group]
	UserConcurrencyMutex.RUnlock()

	if !enabled {
		return 0
	}
	if userMaxConcurrency == UserConcurrencyUnlimited {
		return 0
	}
	if userMaxConcurrency > 0 {
		return userMaxConcurrency
	}
	if hasGroupLimit {
		if groupLimit == UserConcurrencyUnlimited {
			return 0
		}
		if groupLimit > 0 {
			return groupLimit
		}
	}
	if defaultLimit > 0 {
		return defaultLimit
	}
	return 0
}
