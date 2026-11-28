package main

import (
	"errors"
	"fmt"
	"math/bits"
	"strconv"
	"strings"
	"time"
)

const (
	defaultIntervalMS = 100
	minIntervalMS     = 20
	maxIntervalMS     = 60_000
	functionKeyCount  = 9
)

// functionKey identifies F1 through F9 by number.
type functionKey uint8

// keySelection represents F1 at bit 0 through F9 at bit 8.
type keySelection uint16

const allFunctionKeys keySelection = 1<<functionKeyCount - 1

func (keys keySelection) valid() bool {
	return keys != 0 && keys&^allFunctionKeys == 0
}

type keySettings struct {
	interval         time.Duration
	keys             keySelection
	followForeground bool
}

func parseKeySettings(milliseconds string, keys keySelection) (keySettings, error) {
	value, err := strconv.ParseUint(strings.TrimSpace(milliseconds), 10, 32)
	if err != nil || value < minIntervalMS || value > maxIntervalMS {
		return keySettings{}, fmt.Errorf("Интервал должен быть целым числом от %d до %d мс.", minIntervalMS, maxIntervalMS)
	}
	if !keys.valid() {
		return keySettings{}, errors.New("Выберите хотя бы одну клавишу F1–F9.")
	}
	return keySettings{interval: time.Duration(value) * time.Millisecond, keys: keys}, nil
}

type pressOutcome uint8

const (
	noPress pressOutcome = iota
	pressDue
	focusLost
)

type keySession struct {
	target    uintptr
	settings  keySettings
	remaining keySelection
	next      time.Time
}

func (session *keySession) Active() bool {
	return session.target != 0
}

func (session *keySession) Start(now time.Time, target uintptr, settings keySettings) bool {
	if session.Active() || target == 0 || settings.interval < minIntervalMS*time.Millisecond ||
		settings.interval > maxIntervalMS*time.Millisecond || !settings.keys.valid() {
		return false
	}
	*session = keySession{
		target:    target,
		settings:  settings,
		remaining: settings.keys,
		next:      now.Add(settings.interval),
	}
	return true
}

func (session *keySession) Stop() {
	*session = keySession{}
}

func (session *keySession) Tick(now time.Time, foreground uintptr) (pressOutcome, functionKey) {
	if !session.Active() {
		return noPress, 0
	}
	if !session.settings.followForeground && session.target != foreground {
		session.Stop()
		return focusLost, 0
	}
	if foreground == 0 || now.Before(session.next) {
		return noPress, 0
	}
	index := bits.TrailingZeros16(uint16(session.remaining))
	session.remaining &^= 1 << index
	if session.remaining == 0 {
		session.remaining = session.settings.keys
	}
	// Schedule from the actual tick to avoid bursts after a stall in the message loop.
	session.next = now.Add(session.settings.interval)
	return pressDue, functionKey(index + 1)
}
