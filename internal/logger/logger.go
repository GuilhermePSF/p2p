package logger

import (
	"fmt"
	"sync"
	"time"
)

type Level string

const (
	LevelDebug Level = "DEBUG"
	LevelInfo  Level = "INFO"
	LevelConn  Level = "CONN"
	LevelData  Level = "DATA"
	LevelWarn  Level = "WARN"
	LevelError Level = "ERROR"
	LevelP2P   Level = "P2P"
)

type LogEntry struct {
	Timestamp time.Time `json:"timestamp"`
	Level     Level     `json:"level"`
	Message   string    `json:"message"`
}

func (e LogEntry) String() string {
	return fmt.Sprintf("%s [%s] %s", e.Timestamp.Format("15:04:05"), e.Level, e.Message)
}

type Logger struct {
	mu          sync.RWMutex
	maxEntries  int
	entries     []LogEntry
	subscribers []func(LogEntry)
}

var DefaultLogger = NewLogger(500)

func NewLogger(maxEntries int) *Logger {
	if maxEntries <= 0 {
		maxEntries = 500
	}
	return &Logger{
		maxEntries: maxEntries,
		entries:    make([]LogEntry, 0, maxEntries),
	}
}

func (l *Logger) Subscribe(fn func(LogEntry)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.subscribers = append(l.subscribers, fn)
}

func (l *Logger) Log(lvl Level, format string, args ...any) {
	entry := LogEntry{
		Timestamp: time.Now(),
		Level:     lvl,
		Message:   fmt.Sprintf(format, args...),
	}

	l.mu.Lock()
	if len(l.entries) >= l.maxEntries {
		l.entries = l.entries[1:]
	}
	l.entries = append(l.entries, entry)
	subs := make([]func(LogEntry), len(l.subscribers))
	copy(subs, l.subscribers)
	l.mu.Unlock()

	for _, sub := range subs {
		sub(entry)
	}
}

func (l *Logger) Debug(format string, args ...any) {
	l.Log(LevelDebug, format, args...)
}

func (l *Logger) Info(format string, args ...any) {
	l.Log(LevelInfo, format, args...)
}

func (l *Logger) Conn(format string, args ...any) {
	l.Log(LevelConn, format, args...)
}

func (l *Logger) Data(format string, args ...any) {
	l.Log(LevelData, format, args...)
}

func (l *Logger) Warn(format string, args ...any) {
	l.Log(LevelWarn, format, args...)
}

func (l *Logger) Error(format string, args ...any) {
	l.Log(LevelError, format, args...)
}

func (l *Logger) P2P(format string, args ...any) {
	l.Log(LevelP2P, format, args...)
}

func (l *Logger) Entries() []LogEntry {
	l.mu.RLock()
	defer l.mu.RUnlock()
	res := make([]LogEntry, len(l.entries))
	copy(res, l.entries)
	return res
}
