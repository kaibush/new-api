package middleware

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestModelRedisRateLimitUsesUTCRegardlessOfLocalTimezone(t *testing.T) {
	redisServer, redisClient := useRateLimitMiniRedis(t)
	previousLocation := time.Local
	time.Local = time.FixedZone("test-utc-plus-eight", 8*60*60)
	t.Cleanup(func() { time.Local = previousLocation })

	ctx := context.Background()
	recordKey := "rateLimit:model-utc-record"
	recordRedisRequest(ctx, redisClient, recordKey, 2)
	recorded, err := redisClient.LIndex(ctx, recordKey, 0).Result()
	require.NoError(t, err)
	recordedAt, err := time.Parse(modelRateLimitTimeFormat, recorded)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().UTC(), recordedAt, 2*time.Second)

	checkKey := "rateLimit:model-utc-check"
	withinWindow := time.Now().UTC().Add(-30 * time.Second).Format(modelRateLimitTimeFormat)
	_, err = redisServer.Push(checkKey, withinWindow, withinWindow)
	require.NoError(t, err)
	allowed, err := checkRedisRateLimit(ctx, redisClient, checkKey, 2, 60)
	require.NoError(t, err)
	assert.False(t, allowed, "an existing UTC timestamp inside the window must remain limited on a non-UTC host")
}

var modelRateLimitTestUsers atomic.Int64

func TestModelRateLimitStreamFailuresDoNotConsumeSuccessLimit(t *testing.T) {
	for _, backend := range []string{"memory", "redis"} {
		for _, totalLimit := range []int{0, 2} {
			t.Run(fmt.Sprintf("%s/total=%d", backend, totalLimit), func(t *testing.T) {
				userID := 7200000 + int(modelRateLimitTestUsers.Add(1))
				handler := memoryRateLimitHandler(60, totalLimit, 1)
				if backend == "redis" {
					useRateLimitMiniRedis(t)
					handler = redisRateLimitHandler(60, totalLimit, 1)
				}
				router := gin.New()
				router.GET("/:outcome", func(c *gin.Context) { c.Set("id", userID) }, handler, func(c *gin.Context) {
					status := relaycommon.NewStreamStatus()
					if c.Param("outcome") == "failed" {
						status.MarkFailed("server_error", "", 0)
					} else {
						status.MarkCompleted()
					}
					common.SetContextKey(c, constant.ContextKeyResponseStreamStatus, status)
					c.Status(http.StatusOK)
				})
				assert.Equal(t, http.StatusOK, performRateLimitRequest(router, "/failed", "127.0.0.1:1000").Code)
				if totalLimit > 0 {
					assert.Equal(t, http.StatusOK, performRateLimitRequest(router, "/failed", "127.0.0.1:1000").Code)
				} else {
					assert.Equal(t, http.StatusOK, performRateLimitRequest(router, "/completed", "127.0.0.1:1000").Code)
				}
				assert.Equal(t, http.StatusTooManyRequests, performRateLimitRequest(router, "/completed", "127.0.0.1:1000").Code)
			})
		}
	}
}

func TestModelMemoryRateLimitReservesConcurrentSuccessAdmission(t *testing.T) {
	userID := 7200000 + int(modelRateLimitTestUsers.Add(1))
	entered, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	router := gin.New()
	router.GET("/:outcome", func(c *gin.Context) { c.Set("id", userID) }, memoryRateLimitHandler(60, 0, 1), func(c *gin.Context) {
		if c.Param("outcome") == "failed" {
			close(entered)
			<-release
			status := relaycommon.NewStreamStatus()
			status.MarkFailed("server_error", "", 0)
			common.SetContextKey(c, constant.ContextKeyResponseStreamStatus, status)
		}
		c.Status(http.StatusOK)
	})
	go func() {
		defer close(finished)
		assert.Equal(t, http.StatusOK, performRateLimitRequest(router, "/failed", "127.0.0.1:1000").Code)
	}()
	<-entered
	assert.Equal(t, http.StatusTooManyRequests, performRateLimitRequest(router, "/completed", "127.0.0.1:1000").Code)
	close(release)
	<-finished
	assert.Equal(t, http.StatusOK, performRateLimitRequest(router, "/completed", "127.0.0.1:1000").Code)
	assert.Equal(t, http.StatusTooManyRequests, performRateLimitRequest(router, "/completed", "127.0.0.1:1000").Code)
}

func resetUserConcurrencySettings(t *testing.T) {
	t.Helper()
	prevEnabled := setting.IsUserConcurrencyLimitEnabled()
	prevDefault := setting.GetUserConcurrencyDefaultLimit()
	prevWait := setting.GetUserConcurrencyWaitSeconds()
	prevGroupJSON := setting.UserConcurrencyGroupLimit2JSONString()
	prevRateLimitEnabled := setting.ModelRequestRateLimitEnabled
	prevRedisEnabled := common.RedisEnabled

	setting.SetUserConcurrencyLimitEnabled(false)
	setting.SetUserConcurrencyDefaultLimit(0)
	setting.SetUserConcurrencyWaitSeconds(0)
	require.NoError(t, setting.UpdateUserConcurrencyGroupLimitByJSONString("{}"))
	setting.ModelRequestRateLimitEnabled = false
	common.RedisEnabled = false

	t.Cleanup(func() {
		setting.SetUserConcurrencyLimitEnabled(prevEnabled)
		setting.SetUserConcurrencyDefaultLimit(prevDefault)
		setting.SetUserConcurrencyWaitSeconds(prevWait)
		_ = setting.UpdateUserConcurrencyGroupLimitByJSONString(prevGroupJSON)
		setting.ModelRequestRateLimitEnabled = prevRateLimitEnabled
		common.RedisEnabled = prevRedisEnabled
	})
}

func TestUserConcurrencyResolutionAndValidation(t *testing.T) {
	resetUserConcurrencySettings(t)

	setting.SetUserConcurrencyLimitEnabled(true)
	setting.SetUserConcurrencyDefaultLimit(5)
	require.NoError(t, setting.UpdateUserConcurrencyGroupLimitByJSONString(`{"vip":15,"free":-1}`))

	cases := []struct {
		name               string
		userMaxConcurrency int
		group              string
		expected           int
	}{
		{name: "inherit global default", userMaxConcurrency: 0, group: "default", expected: 5},
		{name: "inherit group override", userMaxConcurrency: 0, group: "vip", expected: 15},
		{name: "inherit group unlimited", userMaxConcurrency: 0, group: "free", expected: 0},
		{name: "user override beats global", userMaxConcurrency: 2, group: "default", expected: 2},
		{name: "user override beats group", userMaxConcurrency: 3, group: "vip", expected: 3},
		{name: "user unlimited beats global and group", userMaxConcurrency: -1, group: "vip", expected: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, setting.ResolveUserConcurrencyLimit(tc.userMaxConcurrency, tc.group))
		})
	}

	setting.SetUserConcurrencyLimitEnabled(false)
	assert.Equal(t, 0, setting.ResolveUserConcurrencyLimit(2, "default"))

	require.Error(t, setting.ValidateUserConcurrencyLimit(-2))
	require.Error(t, setting.ValidateUserConcurrencyLimit(setting.MaxUserConcurrencyLimit+1))
	require.NoError(t, setting.ValidateUserConcurrencyLimit(-1))
	require.NoError(t, setting.ValidateUserConcurrencyLimit(0))
	require.NoError(t, setting.ValidateUserConcurrencyLimit(10))
}

func TestUserConcurrencyLimitIsIndependentPerUserWithoutRedis(t *testing.T) {
	resetUserConcurrencySettings(t)
	setting.SetUserConcurrencyLimitEnabled(true)
	setting.SetUserConcurrencyDefaultLimit(2)

	userA := 8100000 + int(modelRateLimitTestUsers.Add(1))
	userB := 8100000 + int(modelRateLimitTestUsers.Add(1))
	userUnlimited := 8100000 + int(modelRateLimitTestUsers.Add(1))

	enteredA := make(chan struct{}, 2)
	enteredB := make(chan struct{}, 2)
	releaseAll := make(chan struct{})

	router := gin.New()
	router.GET("/hold/:who", func(c *gin.Context) {
		switch c.Param("who") {
		case "a":
			c.Set("id", userA)
			common.SetContextKey(c, constant.ContextKeyUserGroup, "default")
			common.SetContextKey(c, constant.ContextKeyUserMaxConcurrency, 0)
		case "b":
			c.Set("id", userB)
			common.SetContextKey(c, constant.ContextKeyUserGroup, "default")
			common.SetContextKey(c, constant.ContextKeyUserMaxConcurrency, 0)
		case "unlimited":
			c.Set("id", userUnlimited)
			common.SetContextKey(c, constant.ContextKeyUserGroup, "default")
			common.SetContextKey(c, constant.ContextKeyUserMaxConcurrency, -1)
		}
	}, ModelRequestRateLimit(), func(c *gin.Context) {
		switch c.Param("who") {
		case "a":
			enteredA <- struct{}{}
			<-releaseAll
		case "b":
			enteredB <- struct{}{}
			<-releaseAll
		}
		c.Status(http.StatusOK)
	})

	var wg sync.WaitGroup
	// Fill user A's 2 slots.
	for range 2 {
		wg.Go(func() {
			assert.Equal(t, http.StatusOK, performRateLimitRequest(router, "/hold/a", "127.0.0.1:1000").Code)
		})
	}
	<-enteredA
	<-enteredA
	assert.Equal(t, 2, GetActiveUserConcurrency(userA))

	// User A's 3rd concurrent request must be rejected with 429.
	rejectedA := performRateLimitRequest(router, "/hold/a", "127.0.0.1:1000")
	assert.Equal(t, http.StatusTooManyRequests, rejectedA.Code)
	assert.Equal(t, "1", rejectedA.Header().Get("Retry-After"))
	assert.Contains(t, rejectedA.Body.String(), "user_concurrency_limit_exceeded")

	// User B must STILL have an independent quota of 2 slots even while User A is full.
	for range 2 {
		wg.Go(func() {
			assert.Equal(t, http.StatusOK, performRateLimitRequest(router, "/hold/b", "127.0.0.1:1000").Code)
		})
	}
	<-enteredB
	<-enteredB
	assert.Equal(t, 2, GetActiveUserConcurrency(userB))
	assert.Equal(t, http.StatusTooManyRequests, performRateLimitRequest(router, "/hold/b", "127.0.0.1:1000").Code)

	// User with -1 override bypasses the default limit.
	assert.Equal(t, http.StatusOK, performRateLimitRequest(router, "/hold/unlimited", "127.0.0.1:1000").Code)

	close(releaseAll)
	wg.Wait()

	assert.Equal(t, 0, GetActiveUserConcurrency(userA))
	assert.Equal(t, 0, GetActiveUserConcurrency(userB))
	// After release, user A can make requests again.
	assert.Equal(t, http.StatusOK, performRateLimitRequest(router, "/hold/a", "127.0.0.1:1000").Code)
}

func TestUserConcurrencyLimiterWaitAndCancelForwarding(t *testing.T) {
	limiter := newUserConcurrencyLimiter()
	const userID = 42

	releaseFirst, ok := limiter.Acquire(context.Background(), userID, 1, 0)
	require.True(t, ok)
	assert.Equal(t, 1, limiter.ActiveCount(userID))

	// Immediate rejection when waitTimeout == 0.
	_, ok = limiter.Acquire(context.Background(), userID, 1, 0)
	assert.False(t, ok)

	// Waiter 1 cancels while waiting; Waiter 2 must still receive the freed slot.
	cancelCtx, cancel := context.WithCancel(context.Background())
	waiter1Done := make(chan bool, 1)
	go func() {
		_, acquired := limiter.Acquire(cancelCtx, userID, 1, 2*time.Second)
		waiter1Done <- acquired
	}()

	// Wait until waiter 1 is queued.
	require.Eventually(t, func() bool {
		limiter.mu.Lock()
		defer limiter.mu.Unlock()
		return limiter.slots[userID] != nil && len(limiter.slots[userID].waiters) == 1
	}, time.Second, 5*time.Millisecond)

	waiter2Done := make(chan func(), 1)
	go func() {
		rel, acquired := limiter.Acquire(context.Background(), userID, 1, 2*time.Second)
		if acquired {
			waiter2Done <- rel
		} else {
			waiter2Done <- nil
		}
	}()

	require.Eventually(t, func() bool {
		limiter.mu.Lock()
		defer limiter.mu.Unlock()
		return limiter.slots[userID] != nil && len(limiter.slots[userID].waiters) == 2
	}, time.Second, 5*time.Millisecond)

	cancel()
	assert.False(t, <-waiter1Done)

	releaseFirst()
	releaseSecond := <-waiter2Done
	require.NotNil(t, releaseSecond)
	assert.Equal(t, 1, limiter.ActiveCount(userID))

	// Double release must be idempotent.
	releaseSecond()
	releaseSecond()
	assert.Equal(t, 0, limiter.ActiveCount(userID))

	// Verify canceled HTTP request during wait aborts cleanly without writing 429.
	resetUserConcurrencySettings(t)
	setting.SetUserConcurrencyLimitEnabled(true)
	setting.SetUserConcurrencyDefaultLimit(1)
	setting.SetUserConcurrencyWaitSeconds(2)

	httpUser := 8200000 + int(modelRateLimitTestUsers.Add(1))
	relHold, ok := defaultUserConcurrencyLimiter.Acquire(context.Background(), httpUser, 1, 0)
	require.True(t, ok)
	defer relHold()

	router := gin.New()
	router.GET("/wait", func(c *gin.Context) {
		c.Set("id", httpUser)
		common.SetContextKey(c, constant.ContextKeyUserGroup, "default")
		common.SetContextKey(c, constant.ContextKeyUserMaxConcurrency, 0)
	}, ModelRequestRateLimit(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	reqCtx, cancelReq := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/wait", nil).WithContext(reqCtx)
	recorder := httptest.NewRecorder()
	go func() {
		time.Sleep(30 * time.Millisecond)
		cancelReq()
	}()
	router.ServeHTTP(recorder, req)
	assert.NotEqual(t, http.StatusTooManyRequests, recorder.Code)
}
