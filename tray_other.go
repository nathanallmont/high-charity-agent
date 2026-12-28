//go:build !windows

package main

import "context"

const hasTray = false

func tray(context.Context, *agent, func(), func()) {}

func focusWindow() bool { return false }
