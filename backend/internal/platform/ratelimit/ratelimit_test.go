package ratelimit

import (
	"net/netip"
	"strconv"
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	l := New(1, 2)
	now := time.Unix(1_800_000_000, 0)
	for i := range 2 {
		if _, ok := l.Allow("a", now); !ok {
			t.Fatalf("request %d inside the burst was refused", i)
		}
	}
	wait, ok := l.Allow("a", now)
	if ok || wait <= 0 || wait > time.Second {
		t.Fatalf("third request: ok=%v wait=%v", ok, wait)
	}
	if _, ok := l.Allow("b", now); !ok {
		t.Error("another client was limited")
	}
	if _, ok := l.Allow("a", now.Add(time.Second)); !ok {
		t.Error("the limit did not recover after a second")
	}
	l.Allow("c", now.Add(time.Hour))
	if len(l.tracked) != 1 {
		t.Errorf("%d clients tracked after an idle hour, want 1", len(l.tracked))
	}
}

func TestSlowLimitsAreRemembered(t *testing.T) {
	l := New(1.0/3600, 1)
	now := time.Unix(1_800_000_000, 0)
	l.Allow("a", now)
	for minutes := 12; minutes < 60; minutes += 12 {
		if _, ok := l.Allow("a", now.Add(time.Duration(minutes)*time.Minute)); ok {
			t.Errorf("a second event after %d minutes", minutes)
		}
	}
	if _, ok := l.Allow("a", now.Add(time.Hour+time.Second)); !ok {
		t.Error("no event after an hour")
	}
}

func TestFullMapKeepsActiveLimits(t *testing.T) {
	const burst = 4
	l, now := New(100, burst), time.Unix(1_800_000_000, 0)
	allowed := func(key string, times int, at time.Time) (count int) {
		for range times {
			if _, ok := l.Allow(key, at); ok {
				count++
			}
		}
		return count
	}
	allowed("exhausted", burst, now)
	allowed("half", burst/2, now)
	for i := range maxTracked - 2 {
		l.Allow(strconv.Itoa(i), now)
	}
	overflow := 0
	for i := range 20_000 {
		overflow += allowed("new "+strconv.Itoa(i), 1, now)
	}
	if overflow != burst {
		t.Errorf("%d requests of new clients passed while no place was free, want %d", overflow, burst)
	}
	if count := allowed("exhausted", burst, now); count != 0 {
		t.Errorf("an exhausted client got %d more requests after the map was full", count)
	}
	if count := allowed("half", burst, now); count != burst/2 {
		t.Errorf("a client with %d requests left got %d", burst/2, count)
	}
	if len(l.tracked) > maxTracked {
		t.Errorf("%d clients tracked, want at most %d", len(l.tracked), maxTracked)
	}
	scanned := l.swept
	if l.Allow("another", now.Add(time.Millisecond)); l.swept != scanned {
		t.Error("a request scans the full map again")
	}
	later := now.Add(2 * time.Second)
	if count := allowed("late", burst, later); count != burst || l.tracked["late"] == nil {
		t.Errorf("a new client got %d requests after the others recovered, want %d and a place of its own", count, burst)
	}
}

func TestClientKeyGroupsIPv6Networks(t *testing.T) {
	key := func(s string) string { return ClientKey(netip.MustParseAddr(s)) }
	if key("2001:db8:1:2::1") != key("2001:db8:1:2:ffff::9") {
		t.Error("addresses in one /64 must share a limit")
	}
	if key("2001:db8:1:2::1") == key("2001:db8:1:3::1") {
		t.Error("different /64 networks must not share a limit")
	}
	if key("::ffff:192.0.2.1") != key("192.0.2.1") {
		t.Error("mapped IPv4 must equal IPv4")
	}
}
