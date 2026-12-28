package main

import (
	"context"
	_ "embed"
	"fmt"
	"time"
	"unsafe"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
)

//go:embed icon.ico
var icon []byte

const hasTray = true

var (
	user32        = windows.NewLazySystemDLL("user32.dll")
	findWindow    = user32.NewProc("FindWindowW")
	showWindow    = user32.NewProc("ShowWindow")
	setForeground = user32.NewProc("SetForegroundWindow")
)

// tray keeps an icon by the clock until the agent stops; it must run on the main thread.
func tray(ctx context.Context, a *agent, open, quit func()) {
	systray.Run(func() {
		systray.SetIcon(icon)
		systray.SetOnTapped(func() { go open() })
		status := systray.AddMenuItem("Starting", "")
		status.Disable()
		systray.AddSeparator()
		openItem := systray.AddMenuItem("Open", "")
		pauseItem := systray.AddMenuItem("Pause", "")
		quitItem := systray.AddMenuItem("Quit", "")
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		var shown string
		for {
			s := a.snapshot()
			if text := trayText(s); text != shown {
				shown = text
				status.SetTitle(text)
				systray.SetTooltip(windowTitle + "\n" + text)
				if s.Paused {
					pauseItem.SetTitle("Resume")
				} else {
					pauseItem.SetTitle("Pause")
				}
			}
			select {
			case <-ctx.Done():
				systray.Quit()
				return
			case <-openItem.ClickedCh:
				open()
			case <-pauseItem.ClickedCh:
				a.pause(!s.Paused)
			case <-quitItem.ClickedCh:
				quit()
			case <-tick.C:
			}
		}
	}, func() {})
}

// focusWindow brings the window forward when it is already open.
func focusWindow() bool {
	title, err := windows.UTF16PtrFromString(windowTitle)
	if err != nil {
		return false
	}
	w, _, _ := findWindow.Call(0, uintptr(unsafe.Pointer(title)))
	if w == 0 {
		return false
	}
	const restore = 9
	_, _, _ = showWindow.Call(w, restore)
	_, _, _ = setForeground.Call(w)
	return true
}

func trayText(s State) string {
	switch {
	case s.Paused:
		return "Paused"
	case s.Key == "none" || s.Key == "refused":
		return "Needs your key"
	case s.ClockWrong:
		return "This computer's clock is wrong"
	case !s.Radio:
		return "Looking for your radio"
	default:
		return fmt.Sprintf("Listening, %d heard today", s.Today)
	}
}
