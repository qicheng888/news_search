package crawl

import (
	"testing"
	"time"
)

func TestFrontierSchedulerPrioritizesNewHost(t *testing.T) {
	now := time.Now().UTC()
	scheduler := newFrontierScheduler(SchedulingPolicy{
		HostRecentWindow: time.Minute,
		HotHostThreshold: 5,
		HotHostPenalty:   2,
		NewHostBonus:     5,
		MaxHostInFlight:  1,
	})

	if !scheduler.Enqueue("https://a.example.com/1", nil) {
		t.Fatal("enqueue a1 failed")
	}
	if !scheduler.Enqueue("https://b.test/1", nil) {
		t.Fatal("enqueue b1 failed")
	}
	if !scheduler.Enqueue("https://a.example.com/2", nil) {
		t.Fatal("enqueue a1 failed")
	}

	first, ok := scheduler.Next(now)
	if !ok || first != "https://a.example.com/1" {
		t.Fatalf("expected first pick a1, got %q ok=%v", first, ok)
	}
	scheduler.Complete(first, true, now)

	second, ok := scheduler.Next(now.Add(time.Second))
	if !ok || second != "https://b.test/1" {
		t.Fatalf("expected new host b1 to win, got %q ok=%v", second, ok)
	}
}

func TestFrontierSchedulerDeprioritizesHotHost(t *testing.T) {
	now := time.Now().UTC()
	scheduler := newFrontierScheduler(SchedulingPolicy{
		HostRecentWindow: time.Minute,
		HotHostThreshold: 1,
		HotHostPenalty:   10,
		NewHostBonus:     1,
		MaxHostInFlight:  1,
	})

	if !scheduler.Enqueue("https://hot.example.com/1", nil) {
		t.Fatal("enqueue hot1 failed")
	}
	if !scheduler.Enqueue("https://hot.example.com/2", nil) {
		t.Fatal("enqueue hot2 failed")
	}

	first, _ := scheduler.Next(now)
	scheduler.Complete(first, true, now)
	second, _ := scheduler.Next(now.Add(time.Second))
	scheduler.Complete(second, true, now.Add(2*time.Second))

	if !scheduler.Enqueue("https://hot.example.com/3", nil) {
		t.Fatal("enqueue hot3 failed")
	}
	if !scheduler.Enqueue("https://fresh.test/1", nil) {
		t.Fatal("enqueue fresh1 failed")
	}

	next, ok := scheduler.Next(now.Add(3 * time.Second))
	if !ok || next != "https://fresh.test/1" {
		t.Fatalf("expected fresh host to beat hot host, got %q ok=%v", next, ok)
	}
}

func TestFrontierSchedulerHonorsMaxHostInFlight(t *testing.T) {
	now := time.Now().UTC()
	scheduler := newFrontierScheduler(SchedulingPolicy{
		HostRecentWindow: time.Minute,
		HotHostThreshold: 5,
		HotHostPenalty:   2,
		NewHostBonus:     5,
		MaxHostInFlight:  1,
	})

	if !scheduler.Enqueue("https://a.example.com/1", nil) {
		t.Fatal("enqueue a1 failed")
	}
	if !scheduler.Enqueue("https://a.example.com/2", nil) {
		t.Fatal("enqueue a2 failed")
	}
	if !scheduler.Enqueue("https://b.test/1", nil) {
		t.Fatal("enqueue b1 failed")
	}

	first, _ := scheduler.Next(now)
	if first != "https://a.example.com/1" {
		t.Fatalf("expected first pick a1, got %q", first)
	}

	second, ok := scheduler.Next(now.Add(time.Second))
	if !ok || second != "https://b.test/1" {
		t.Fatalf("expected host b to run while host a is inflight, got %q ok=%v", second, ok)
	}
}
