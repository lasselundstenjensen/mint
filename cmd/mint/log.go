package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/rs/zerolog"
)

// levels are the values MINT_LOG accepts (R-CLI-10).
var levels = map[string]zerolog.Level{
	"debug": zerolog.DebugLevel,
	"info":  zerolog.InfoLevel,
	"warn":  zerolog.WarnLevel,
	"error": zerolog.ErrorLevel,
}

// newLogger returns a logger that writes JSON lines to w at the named
// level. An empty level or "off" turns logging off.
func newLogger(level string, w io.Writer) (zerolog.Logger, error) {
	level = strings.ToLower(strings.TrimSpace(level))
	if level == "" || level == "off" {
		return zerolog.Nop(), nil
	}
	l, ok := levels[level]
	if !ok {
		return zerolog.Nop(), fmt.Errorf("MINT_LOG=%q is not a log level: set it to debug, info, warn, error or off", level)
	}
	return zerolog.New(w).Level(l).With().Timestamp().Logger(), nil
}
