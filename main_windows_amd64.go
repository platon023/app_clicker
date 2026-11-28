package main

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

const (
	appTitle       = "Автокликер"
	appClass       = "AppClickerWindow"
	windowStyle    = wsCaption | wsSystemMenu | wsMinimizeBox
	clientWidth    = 474
	clientHeight   = 362
	toggleHotkey   = 1
	stopHotkey     = 2
	clickTimer     = 1
	timerPeriodMS  = 10
	intervalEditID = 101
	allWindowsID   = 102
	firstKeyID     = 110
)

type clickerApp struct {
	window         uintptr
	instance       uintptr
	processID      uintptr
	dpi            int
	bodyFont       uintptr
	labelFont      uintptr
	intervalEdit   uintptr
	keys           [functionKeyCount]uintptr
	allWindows     uintptr
	statusLabel    uintptr
	foregroundHook uintptr
	foregroundProc uintptr
	hotkeysReady   bool
	session        keySession
}

func main() {
	runtime.LockOSThread()

	app := &clickerApp{}
	if err := app.run(); err != nil {
		messageBox.Call(0, uintptr(unsafe.Pointer(wide(err.Error()))),
			uintptr(unsafe.Pointer(wide(appTitle))), mbIconError)
	}
}

func (app *clickerApp) run() error {
	setProcessDPIAware.Call()
	app.instance, _, _ = getModuleHandle.Call(0)
	app.processID, _, _ = getCurrentProcessID.Call()
	app.dpi = 96
	if dc, _, _ := getDC.Call(0); dc != 0 {
		if dpi, _, _ := getDeviceCaps.Call(dc, logPixelsY); dpi != 0 {
			app.dpi = int(dpi)
		}
		releaseDC.Call(0, dc)
	}
	app.bodyFont = app.makeFont(400)
	app.labelFont = app.makeFont(600)
	defer app.deleteFonts()

	icon, _, _ := loadIcon.Call(0, idiApplication)
	cursor, _, _ := loadCursor.Call(0, idcArrow)
	class := windowClass{
		windowProc: syscall.NewCallback(app.windowProc),
		instance:   app.instance,
		icon:       icon,
		cursor:     cursor,
		background: colorButtonFace + 1,
		className:  wide(appClass),
	}
	if atom, _, _ := registerClass.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		return errors.New("Не удалось зарегистрировать окно приложения.")
	}

	bounds := winRect{right: int32(app.scale(clientWidth)), bottom: int32(app.scale(clientHeight))}
	if ok, _, _ := adjustWindowRectEx.Call(uintptr(unsafe.Pointer(&bounds)), windowStyle, 0, 0); ok == 0 {
		return errors.New("Не удалось рассчитать размеры окна приложения.")
	}
	app.window, _, _ = createWindowEx.Call(0, uintptr(unsafe.Pointer(wide(appClass))),
		uintptr(unsafe.Pointer(wide(appTitle))), windowStyle, cwUseDefault, cwUseDefault,
		uintptr(bounds.right-bounds.left), uintptr(bounds.bottom-bounds.top), 0, 0, app.instance, 0)
	if app.window == 0 {
		return errors.New("Не удалось открыть окно приложения.")
	}
	defer func() {
		if app.window != 0 {
			destroyWindow.Call(app.window)
		}
	}()

	if !app.createControls() {
		return errors.New("Не удалось создать элементы управления.")
	}
	app.foregroundProc = syscall.NewCallback(app.foregroundChanged)
	app.registerHotkeys()
	showWindow.Call(app.window, swShow)
	setFocus.Call(app.intervalEdit)
	sendMessage.Call(app.intervalEdit, emSetSel, 0, ^uintptr(0))

	return app.messageLoop()
}

func (app *clickerApp) messageLoop() error {
	var msg winMessage
	for {
		result, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		switch int32(result) {
		case 0:
			return nil
		case -1:
			return errors.New("Не удалось получить сообщение Windows.")
		}
		if handled, _, _ := isDialogMessage.Call(app.window, uintptr(unsafe.Pointer(&msg))); handled == 0 {
			translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}
}

func (app *clickerApp) scale(px int) int {
	return (px*app.dpi + 48) / 96
}

func (app *clickerApp) makeFont(weight uintptr) uintptr {
	height := app.scale(15)
	font, _, _ := createFont.Call(uintptr(-height), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(wide("Segoe UI"))))
	return font
}

func (app *clickerApp) deleteFonts() {
	for _, font := range []uintptr{app.bodyFont, app.labelFont} {
		if font != 0 {
			deleteObject.Call(font)
		}
	}
}

func (app *clickerApp) control(class, text string, style, exStyle, id, font uintptr, x, y, w, h int) uintptr {
	window, _, _ := createWindowEx.Call(exStyle, uintptr(unsafe.Pointer(wide(class))),
		uintptr(unsafe.Pointer(wide(text))), wsChild|wsVisible|style,
		uintptr(app.scale(x)), uintptr(app.scale(y)), uintptr(app.scale(w)), uintptr(app.scale(h)),
		app.window, id, app.instance, 0)
	if window != 0 {
		if font == 0 {
			font, _, _ = getStockObject.Call(defaultGUIFont)
		}
		sendMessage.Call(window, wmSetFont, font, 1)
	}
	return window
}

func (app *clickerApp) createControls() bool {
	rangeHint := fmt.Sprintf("от %d до %d мс", minIntervalMS, maxIntervalMS)
	app.control("STATIC", "Интервал, мс", 0, 0, 0, app.labelFont, 24, 20, 196, 20)
	app.intervalEdit = app.control("EDIT", fmt.Sprint(defaultIntervalMS), wsTabStop|esAutoHScroll|esNumber,
		wsExClientEdge, intervalEditID, app.bodyFont, 24, 44, 132, 26)
	app.control("STATIC", rangeHint, 0, 0, 0, app.bodyFont, 170, 48, 196, 20)
	app.control("STATIC", "Клавиши для повторения", 0, 0, 0, app.labelFont, 24, 91, 426, 20)
	for i := range app.keys {
		column, row := i%3, i/3
		label := fmt.Sprintf("F%d", i+1)
		app.keys[i] = app.control("BUTTON", label, wsTabStop|bsAutoCheckbox, 0, uintptr(firstKeyID+i),
			app.bodyFont, 24+column*144, 116+row*24, 115, 22)
		if app.keys[i] == 0 {
			return false
		}
	}
	app.control("STATIC", "", ssEtchedHorz, 0, 0, app.bodyFont, 24, 197, 426, 2)
	app.allWindows = app.control("BUTTON", "Работать на всех окнах", wsTabStop|bsAutoCheckbox,
		0, allWindowsID, app.bodyFont, 24, 207, 426, 24)
	app.control("STATIC", "F10   Запуск и остановка", 0, 0, 0, app.labelFont, 24, 246, 213, 23)
	app.control("STATIC", "F11   Остановка", 0, 0, 0, app.labelFont, 240, 246, 210, 23)
	app.control("STATIC", "Перейдите в нужное окно и нажмите F10. С галочкой повтор продолжится в новом активном окне.",
		0, 0, 0, app.bodyFont, 24, 273, 426, 39)
	app.control("STATIC", "", ssEtchedHorz, 0, 0, app.bodyFont, 24, 315, 426, 2)
	app.statusLabel = app.control("STATIC", "Готов к запуску.", 0, 0, 0, app.labelFont, 24, 330, 426, 28)
	if app.intervalEdit == 0 || app.allWindows == 0 || app.statusLabel == 0 {
		return false
	}
	sendMessage.Call(app.intervalEdit, emSetLimit, 24, 0)
	sendMessage.Call(app.keys[0], bmSetCheck, bstChecked, 0)
	return true
}

func (app *clickerApp) registerHotkeys() {
	if ok, _, _ := registerHotKey.Call(app.window, toggleHotkey, modNoRepeat, vkF10); ok == 0 {
		setText(app.statusLabel, "F10 занята. Освободите её и перезапустите кликер.")
		return
	}
	if ok, _, _ := registerHotKey.Call(app.window, stopHotkey, modNoRepeat, vkF11); ok == 0 {
		unregisterHotKey.Call(app.window, toggleHotkey)
		setText(app.statusLabel, "F11 занята. Освободите её и перезапустите кликер.")
		return
	}
	app.hotkeysReady = true
}

func (app *clickerApp) windowProc(window uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmHotkey:
		if app.hotkeysReady {
			switch wParam {
			case toggleHotkey:
				app.toggle()
			case stopHotkey:
				app.stop("Нажатия остановлены.")
			}
		}
		return 0
	case wmTimer:
		if wParam == clickTimer {
			app.tick()
		}
		return 0
	case wmDestroy:
		app.stop("")
		if app.hotkeysReady {
			unregisterHotKey.Call(window, toggleHotkey)
			unregisterHotKey.Call(window, stopHotkey)
		}
		app.window = 0
		postQuitMessage.Call(0)
		return 0
	default:
		result, _, _ := defWindowProc.Call(window, uintptr(msg), wParam, lParam)
		return result
	}
}

func (app *clickerApp) toggle() {
	if app.session.Active() {
		app.stop("Нажатия остановлены.")
		return
	}

	var selected keySelection
	for i, control := range app.keys {
		if checked, _, _ := sendMessage.Call(control, bmGetCheck, 0, 0); checked == bstChecked {
			selected |= 1 << i
		}
	}
	settings, err := parseKeySettings(windowText(app.intervalEdit), selected)
	if err != nil {
		setText(app.statusLabel, err.Error())
		return
	}
	checked, _, _ := sendMessage.Call(app.allWindows, bmGetCheck, 0, 0)
	settings.followForeground = checked == bstChecked

	target := foregroundWindow()
	if !app.isTargetWindow(target) {
		setText(app.statusLabel, "Перейдите в окно, где нужны нажатия.")
		return
	}

	if !settings.followForeground {
		app.foregroundHook, _, _ = setWinEventHook.Call(eventSystemForeground, eventSystemForeground,
			0, app.foregroundProc, 0, 0, winEventOutOfContext)
		if app.foregroundHook == 0 {
			setText(app.statusLabel, "Не удалось включить отслеживание активного окна.")
			return
		}
	}
	if target != foregroundWindow() || !app.session.Start(time.Now(), target, settings) {
		app.stop("Активное окно сменилось. Нажмите F10 снова.")
		return
	}
	if timer, _, _ := setTimer.Call(app.window, clickTimer, timerPeriodMS, 0); timer == 0 {
		app.stop("Не удалось запустить таймер Windows.")
		return
	}
	app.enableSettings(0)
	setText(app.statusLabel, "Нажатия выполняются. Остановка по F10 или F11.")
}

func (app *clickerApp) isTargetWindow(window uintptr) bool {
	if window == 0 {
		return false
	}
	shell, _, _ := getShellWindow.Call()
	if window == shell {
		return false
	}
	var processID uint32
	threadID, _, _ := getWindowThreadProcessID.Call(window, uintptr(unsafe.Pointer(&processID)))
	return threadID != 0 && uintptr(processID) != app.processID
}

func (app *clickerApp) foregroundChanged(hook uintptr, _ uint32, window uintptr, _, _ int32, _, _ uint32) uintptr {
	if hook == app.foregroundHook && app.session.Active() && window != app.session.target {
		app.stop("Активное окно сменилось. Нажатия остановлены.")
	}
	return 0
}

func (app *clickerApp) tick() {
	if !app.session.Active() {
		return
	}
	target := foregroundWindow()
	followForeground := app.session.settings.followForeground
	if followForeground && !app.isTargetWindow(target) {
		target = 0
	}
	outcome, key := app.session.Tick(time.Now(), target)
	switch outcome {
	case focusLost:
		app.stop("Активное окно сменилось. Нажатия остановлены.")
	case pressDue:
		if foregroundWindow() != target {
			if !followForeground {
				app.stop("Активное окно сменилось. Нажатия остановлены.")
			}
			return
		}
		if !app.session.Active() {
			return
		}
		if !injectKey(key) {
			app.stop("Windows отклонила нажатие. Повтор остановлен.")
		}
	}
}

func (app *clickerApp) stop(status string) {
	app.session.Stop()
	killTimer.Call(app.window, clickTimer)
	if app.foregroundHook != 0 {
		hook := app.foregroundHook
		app.foregroundHook = 0
		unhookWinEvent.Call(hook)
	}
	if status != "" {
		app.enableSettings(1)
		setText(app.statusLabel, status)
	}
}

func (app *clickerApp) enableSettings(enabled uintptr) {
	enableWindow.Call(app.intervalEdit, enabled)
	enableWindow.Call(app.allWindows, enabled)
	for _, control := range app.keys {
		enableWindow.Call(control, enabled)
	}
}
