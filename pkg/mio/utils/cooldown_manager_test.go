package utils

import (
	"testing"
	"time"
)

func TestCooldownManager_Set(t *testing.T) {
	handler := NewCooldownManager()
	key := "testKey"
	dur := 5 * time.Second

	handler.Set(key, dur)
	if _, ok := handler.m[key]; !ok {
		t.Errorf("Expected the key to be set with a cooldown")
	}

	handler.Set("zeroDurKey", 0)
	if _, ok := handler.m["zeroDurKey"]; ok {
		t.Errorf("Expected the key with zero duration not to be set")
	}
}

func TestCooldownManager_Check(t *testing.T) {
	handler := NewCooldownManager()
	key := "testKey"
	dur := time.Millisecond * 25

	handler.Set(key, dur)
	_, ok := handler.Check(key)
	if !ok {
		t.Errorf("Expected the key to be on cooldown")
	}
	time.Sleep(time.Millisecond * 50)
	_, ok = handler.Check(key)
	if ok {
		t.Errorf("Expected the key to not be on cooldown")
	}
}

func TestCooldownManager_Remove(t *testing.T) {
	handler := NewCooldownManager()
	key := "testKey"

	handler.Set(key, 5*time.Second)
	handler.Remove(key)
	if _, ok := handler.m[key]; ok {
		t.Errorf("Expected the key to be removed from cooldown")
	}
}

func TestCooldownTryAcquireConcurrent(t *testing.T) {
	c := NewCooldownManager()
	results := make(chan bool, 32)
	for i := 0; i < 32; i++ {
		go func() { _, ok := c.TryAcquire("same", time.Minute); results <- ok }()
	}
	accepted := 0
	for i := 0; i < 32; i++ {
		if <-results {
			accepted++
		}
	}
	if accepted != 1 {
		t.Fatalf("accepted %d reservations", accepted)
	}
	if _, ok := c.TryAcquire("", time.Minute); !ok {
		t.Fatal("empty key should disable cooldown")
	}
	if _, ok := c.TryAcquire("same", 0); !ok {
		t.Fatal("zero duration should disable cooldown")
	}
}

func TestCooldownRefreshSurvivesOldExpiry(t *testing.T) {
	c := NewCooldownManager()
	c.Set("key", 10*time.Millisecond)
	c.Set("key", time.Minute)
	time.Sleep(30 * time.Millisecond)
	if _, ok := c.Check("key"); !ok {
		t.Fatal("old expiry removed refreshed reservation")
	}
	c.Remove("key")
}
