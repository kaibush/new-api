package middleware

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting"
	"github.com/gin-gonic/gin"
)

type userConcurrencySlot struct {
	active  int
	waiters []chan struct{}
}

// userConcurrencyLimiter enforces independent per-user in-flight concurrency
// limits purely in memory without Redis. Each user ID owns an independent slot
// counter and FIFO wait queue.
type userConcurrencyLimiter struct {
	mu    sync.Mutex
	slots map[int]*userConcurrencySlot
}

var defaultUserConcurrencyLimiter = newUserConcurrencyLimiter()

func newUserConcurrencyLimiter() *userConcurrencyLimiter {
	return &userConcurrencyLimiter{
		slots: make(map[int]*userConcurrencySlot),
	}
}

func (l *userConcurrencyLimiter) Acquire(ctx context.Context, userID int, limit int, waitTimeout time.Duration) (func(), bool) {
	if userID <= 0 || limit <= 0 {
		return func() {}, true
	}

	l.mu.Lock()
	slot := l.slots[userID]
	if slot == nil {
		slot = &userConcurrencySlot{}
		l.slots[userID] = slot
	}
	if slot.active < limit && len(slot.waiters) == 0 {
		slot.active++
		l.mu.Unlock()
		return l.makeRelease(userID), true
	}
	if waitTimeout <= 0 {
		if slot.active == 0 && len(slot.waiters) == 0 {
			delete(l.slots, userID)
		}
		l.mu.Unlock()
		return nil, false
	}

	deadline := time.Now().Add(waitTimeout)
	timer := time.NewTimer(waitTimeout)
	defer timer.Stop()

	for {
		if slot.active < limit {
			slot.active++
			l.mu.Unlock()
			return l.makeRelease(userID), true
		}
		if time.Until(deadline) <= 0 {
			if slot.active == 0 && len(slot.waiters) == 0 {
				delete(l.slots, userID)
			}
			l.mu.Unlock()
			return nil, false
		}

		ch := make(chan struct{}, 1)
		slot.waiters = append(slot.waiters, ch)
		l.mu.Unlock()

		select {
		case <-ch:
			l.mu.Lock()
			slot = l.slots[userID]
			if slot == nil {
				slot = &userConcurrencySlot{}
				l.slots[userID] = slot
			}
		case <-ctx.Done():
			l.cancelWaiter(userID, ch)
			return nil, false
		case <-timer.C:
			l.cancelWaiter(userID, ch)
			return nil, false
		}
	}
}

func (l *userConcurrencyLimiter) makeRelease(userID int) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			l.release(userID)
		})
	}
}

func (l *userConcurrencyLimiter) release(userID int) {
	l.mu.Lock()
	defer l.mu.Unlock()

	slot := l.slots[userID]
	if slot == nil {
		return
	}
	if slot.active > 0 {
		slot.active--
	}
	if len(slot.waiters) > 0 {
		next := slot.waiters[0]
		slot.waiters = slot.waiters[1:]
		select {
		case next <- struct{}{}:
		default:
		}
		return
	}
	if slot.active == 0 {
		delete(l.slots, userID)
	}
}

func (l *userConcurrencyLimiter) cancelWaiter(userID int, ch chan struct{}) {
	l.mu.Lock()
	defer l.mu.Unlock()

	slot := l.slots[userID]
	if slot == nil {
		return
	}
	removed := false
	for i := range slot.waiters {
		if slot.waiters[i] == ch {
			slot.waiters = append(slot.waiters[:i], slot.waiters[i+1:]...)
			removed = true
			break
		}
	}
	// If release already popped and signaled ch while this waiter was exiting,
	// forward the wakeup to the next waiter so no freed slot goes unnoticed.
	if !removed && len(slot.waiters) > 0 {
		next := slot.waiters[0]
		slot.waiters = slot.waiters[1:]
		select {
		case next <- struct{}{}:
		default:
		}
		return
	}
	if slot.active == 0 && len(slot.waiters) == 0 {
		delete(l.slots, userID)
	}
}

func (l *userConcurrencyLimiter) ActiveCount(userID int) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if slot := l.slots[userID]; slot != nil {
		return slot.active
	}
	return 0
}

func GetActiveUserConcurrency(userID int) int {
	return defaultUserConcurrencyLimiter.ActiveCount(userID)
}

func acquireUserConcurrencySlot(c *gin.Context) (func(), bool) {
	userID := c.GetInt("id")
	if userID <= 0 {
		return func() {}, true
	}

	group := common.GetContextKeyString(c, constant.ContextKeyTokenGroup)
	if group == "" {
		group = common.GetContextKeyString(c, constant.ContextKeyUserGroup)
	}
	userMaxConcurrency := common.GetContextKeyInt(c, constant.ContextKeyUserMaxConcurrency)
	limit := setting.ResolveUserConcurrencyLimit(userMaxConcurrency, group)
	if limit <= 0 {
		return func() {}, true
	}

	waitTimeout := time.Duration(setting.GetUserConcurrencyWaitSeconds()) * time.Second
	reqCtx := context.Background()
	if c.Request != nil {
		reqCtx = c.Request.Context()
	}

	release, ok := defaultUserConcurrencyLimiter.Acquire(reqCtx, userID, limit, waitTimeout)
	if ok {
		return release, true
	}
	if reqCtx.Err() != nil {
		c.Abort()
		return nil, false
	}

	c.Header("Retry-After", "1")
	abortWithOpenAiMessage(
		c,
		http.StatusTooManyRequests,
		fmt.Sprintf("您已达到并发请求数限制：最多同时处理 %d 个请求，请稍后重试", limit),
		types.ErrorCode("user_concurrency_limit_exceeded"),
	)
	return nil, false
}
