package utils

import (
	"sync"
	"time"
)

type CooldownManager struct {
	sync.Mutex
	m map[string]time.Time
}

func NewCooldownManager() *CooldownManager { return &CooldownManager{m: make(map[string]time.Time)} }

func (c *CooldownManager) setLocked(key string, dur time.Duration) {
	deadline := time.Now().Add(dur)
	c.m[key] = deadline
	time.AfterFunc(dur, func() {
		c.Lock()
		defer c.Unlock()
		if c.m[key] == deadline {
			delete(c.m, key)
		}
	})
}
func (c *CooldownManager) Set(key string, dur time.Duration) {
	if dur <= 0 {
		return
	}
	c.Lock()
	defer c.Unlock()
	c.setLocked(key, dur)
}
func (c *CooldownManager) Check(key string) (time.Duration, bool) {
	c.Lock()
	defer c.Unlock()
	remaining := time.Until(c.m[key])
	if remaining <= 0 {
		delete(c.m, key)
		return 0, false
	}
	return remaining, true
}

// TryAcquire atomically reserves an available cooldown. A rejected reservation
// returns the remaining duration and false. Empty keys and nonpositive durations
// disable the cooldown.
func (c *CooldownManager) TryAcquire(key string, dur time.Duration) (time.Duration, bool) {
	if key == "" || dur <= 0 {
		return 0, true
	}
	c.Lock()
	defer c.Unlock()
	if remaining := time.Until(c.m[key]); remaining > 0 {
		return remaining, false
	}
	c.setLocked(key, dur)
	return 0, true
}
func (c *CooldownManager) Remove(key string) { c.Lock(); defer c.Unlock(); delete(c.m, key) }
