package main

import (
	"testing"
	"time"
)

func TestParseKeySettings(t *testing.T) {
	for _, test := range []struct {
		name         string
		milliseconds string
		keys         keySelection
		want         time.Duration
	}{
		{"minimum", "20", 1, 20 * time.Millisecond},
		{"maximum", "60000", allFunctionKeys, time.Minute},
		{"whitespace", " 125 ", 1 << 8, 125 * time.Millisecond},
		{"missing interval", "", 1, 0},
		{"negative", "-100", 1, 0},
		{"fractional", "20.5", 1, 0},
		{"too small", "19", 1, 0},
		{"too large", "60001", 1, 0},
		{"overflow", "4294967296", 1, 0},
		{"no keys selected", "100", 0, 0},
		{"unknown key", "100", 1 | 1<<9, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			settings, err := parseKeySettings(test.milliseconds, test.keys)
			if test.want == 0 {
				if err == nil {
					t.Fatalf("expected an error, got %+v", settings)
				}
				return
			}
			if err != nil || settings.interval != test.want || settings.keys != test.keys {
				t.Fatalf("got (%+v, %v), want interval %s and keys %09b", settings, err, test.want, test.keys)
			}
		})
	}
}

func TestKeySessionPacingAndOrder(t *testing.T) {
	var session keySession
	start := time.Unix(100, 0)
	const selected keySelection = 1<<1 | 1<<4 | 1<<8 // F2, F5, F9
	settings := keySettings{interval: 100 * time.Millisecond, keys: selected}
	const target = 42

	if !session.Start(start, target, settings) {
		t.Fatal("could not start a valid session")
	}
	if session.Start(start, 84, settings) {
		t.Fatal("replaced an active session")
	}
	for _, tick := range []struct {
		elapsed time.Duration
		outcome pressOutcome
		key     functionKey
	}{
		{0, noPress, 0},
		{99 * time.Millisecond, noPress, 0},
		{100 * time.Millisecond, pressDue, 2},
		{100 * time.Millisecond, noPress, 0},
		{time.Second, pressDue, 5},
		{time.Second + time.Millisecond, noPress, 0},
		{time.Second + 100*time.Millisecond, pressDue, 9},
		{time.Second + 200*time.Millisecond, pressDue, 2},
	} {
		if outcome, key := session.Tick(start.Add(tick.elapsed), target); outcome != tick.outcome || key != tick.key {
			t.Fatalf("tick at %s = (%d, %d), want (%d, %d)", tick.elapsed, outcome, key, tick.outcome, tick.key)
		}
	}
}

func TestKeySessionStopsOnFocusLoss(t *testing.T) {
	var session keySession
	start := time.Unix(100, 0)
	settings := keySettings{interval: 100 * time.Millisecond, keys: 1 | 1<<2}

	if session.Start(start, 0, settings) || session.Start(start, 42, keySettings{interval: settings.interval}) {
		t.Fatal("started a session with missing input")
	}
	if !session.Start(start, 42, settings) {
		t.Fatal("could not start a valid session")
	}
	if outcome, key := session.Tick(start.Add(100*time.Millisecond), 42); outcome != pressDue || key != 1 {
		t.Fatalf("first press = (%d, %d), want press of F1", outcome, key)
	}
	if outcome, key := session.Tick(start.Add(200*time.Millisecond), 84); outcome != focusLost || key != 0 || session.Active() {
		t.Fatalf("focus loss gave (%d, %d), active = %t", outcome, key, session.Active())
	}
	if outcome, key := session.Tick(start.Add(time.Second), 42); outcome != noPress || key != 0 {
		t.Fatalf("returning to the target produced (%d, %d)", outcome, key)
	}
	if !session.Start(start.Add(time.Second), 84, settings) {
		t.Fatal("could not restart after focus loss")
	}
	if outcome, key := session.Tick(start.Add(time.Second+100*time.Millisecond), 84); outcome != pressDue || key != 1 {
		t.Fatalf("press after restart = (%d, %d), want press of F1", outcome, key)
	}
	session.Stop()
	if outcome, key := session.Tick(start.Add(2*time.Second), 84); outcome != noPress || key != 0 || session.Active() {
		t.Fatalf("manual stop gave (%d, %d), active = %t", outcome, key, session.Active())
	}
}

func TestKeySessionFollowsForeground(t *testing.T) {
	var session keySession
	start := time.Unix(100, 0)
	settings := keySettings{
		interval:         100 * time.Millisecond,
		keys:             1 | 1<<2,
		followForeground: true,
	}
	if !session.Start(start, 42, settings) {
		t.Fatal("could not start a valid session")
	}

	for _, tick := range []struct {
		elapsed    time.Duration
		foreground uintptr
		outcome    pressOutcome
		key        functionKey
	}{
		{100 * time.Millisecond, 42, pressDue, 1},
		{150 * time.Millisecond, 84, noPress, 0},
		{250 * time.Millisecond, 0, noPress, 0},
		{300 * time.Millisecond, 84, pressDue, 3},
		{400 * time.Millisecond, 96, pressDue, 1},
	} {
		outcome, key := session.Tick(start.Add(tick.elapsed), tick.foreground)
		if outcome != tick.outcome || key != tick.key || !session.Active() {
			t.Fatalf("tick at %s in window %d = (%d, %d), active = %t, want (%d, %d) and active",
				tick.elapsed, tick.foreground, outcome, key, session.Active(), tick.outcome, tick.key)
		}
	}
	session.Stop()
	if outcome, key := session.Tick(start.Add(time.Second), 96); outcome != noPress || key != 0 || session.Active() {
		t.Fatalf("manual stop gave (%d, %d), active = %t", outcome, key, session.Active())
	}
}
