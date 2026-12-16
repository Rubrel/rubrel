package main

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
)

// logSettings reads the format and the level of the logs. A setting that is wrong is an error, and the
// default is returned with it.
func logSettings(getenv func(string) string) (format string, level slog.Level, err error) {
	var formatErr, levelErr error
	format = getenv(logFormatEnv)
	switch format {
	case "json", "text":
	case "":
		format = "json"
		if info, statErr := os.Stderr.Stat(); statErr == nil && info.Mode()&os.ModeCharDevice != 0 {
			format = "text" // a person reads a terminal
		}
	default:
		formatErr = fmt.Errorf("%s must be json or text, not %q", logFormatEnv, format)
		format = "json"
	}
	if raw := getenv(logLevelEnv); raw != "" {
		if parseErr := level.UnmarshalText([]byte(raw)); parseErr != nil {
			levelErr = fmt.Errorf("%s must be debug, info, warn or error, not %q", logLevelEnv, raw)
			level = slog.LevelInfo
		}
	}
	return format, level, errors.Join(formatErr, levelErr)
}

// setupLogging makes the default logger write to w: structured lines, one per event, on the stream a
// container platform collects (ADR 0083). A setting that is wrong is reported by checkConfig; here it
// falls back to the defaults, so that the very error that reports it is readable.
func setupLogging(getenv func(string) string, w io.Writer) {
	format, level, _ := logSettings(getenv)
	opts := &slog.HandlerOptions{Level: level}
	if format == "text" {
		slog.SetDefault(slog.New(slog.NewTextHandler(w, opts)))
		return
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(w, opts)))
}
