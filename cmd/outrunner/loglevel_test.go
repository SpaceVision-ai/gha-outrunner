package main

import (
	"log/slog"
	"testing"
)

func TestParseLogLevel(t *testing.T) {
	tests := []struct {
		in      string
		want    slog.Level
		wantErr bool
	}{
		{"debug", slog.LevelDebug, false},
		{"info", slog.LevelInfo, false},
		{"warn", slog.LevelWarn, false},
		{"error", slog.LevelError, false},
		{"DEBUG", slog.LevelDebug, false},
		{"", 0, true},
		{"verbose", 0, true},
	}
	for _, tt := range tests {
		got, err := parseLogLevel(tt.in)
		if (err != nil) != tt.wantErr {
			t.Errorf("parseLogLevel(%q) err = %v, wantErr %v", tt.in, err, tt.wantErr)
			continue
		}
		if !tt.wantErr && got != tt.want {
			t.Errorf("parseLogLevel(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestListenerLogLevel(t *testing.T) {
	tests := []struct {
		in, want slog.Level
	}{
		{slog.LevelDebug, slog.LevelDebug},
		{slog.LevelInfo, slog.LevelWarn},
		{slog.LevelWarn, slog.LevelWarn},
		{slog.LevelError, slog.LevelError},
	}
	for _, tt := range tests {
		if got := listenerLogLevel(tt.in); got != tt.want {
			t.Errorf("listenerLogLevel(%v) = %v, want %v", tt.in, got, tt.want)
		}
	}
}
