//go:build !desktop && !android && !ios

package main

import (
	"io"
	"time"

	"ediary/internal/config"
)

const isDesktopBuild = false

func runDesktopGUI(_ string, _ config.Config, _ config.LoadStatus, _ func() time.Time, _ io.Writer) int {
	return 0
}
