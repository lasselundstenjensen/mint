package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/rs/zerolog"
)

// Log files, relative to the directory mint runs in (R-CLI-10).
const (
	logFile     = api.LogFile
	testLogFile = api.TestLogFile
)

// openLog opens the log file at path for appending, creating it if it does
// not exist.
func openLog(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
}

// levels are the values MINT_LOG accepts (R-CLI-10).
var levels = map[string]zerolog.Level{
	"debug": zerolog.DebugLevel,
	"info":  zerolog.InfoLevel,
	"warn":  zerolog.WarnLevel,
	"error": zerolog.ErrorLevel,
}

// newLogger returns a logger that writes JSON lines to w at the named
// level: info when level is empty, nothing when it is "off".
func newLogger(level string, w io.Writer) (zerolog.Logger, error) {
	level = strings.ToLower(strings.TrimSpace(level))
	switch level {
	case "":
		level = "info"
	case "off":
		return zerolog.Nop(), nil
	}
	l, ok := levels[level]
	if !ok {
		return zerolog.Nop(), fmt.Errorf("MINT_LOG=%q is not a log level: set it to debug, info, warn, error or off", level)
	}
	return zerolog.New(w).Level(l).With().Timestamp().Logger(), nil
}
