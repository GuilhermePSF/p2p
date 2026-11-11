package p2p

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

type StatsTracker struct {
	mu              sync.RWMutex
	upstreamBytes   atomic.Uint64
	downstreamBytes atomic.Uint64
	activeConns     atomic.Int64
	totalConns      atomic.Uint64
	pingMs          atomic.Int64

	lastUpstream   uint64
	lastDownstream uint64
	lastTickTime   time.Time
	upstreamRate   float64
	downstreamRate float64
	startedAt      time.Time
	status         string
}

type StatsSnapshot struct {
	UpstreamBytes   uint64        `json:"upstream_bytes"`
	DownstreamBytes uint64        `json:"downstream_bytes"`
	ActiveConns     int64         `json:"active_conns"`
	TotalConns      uint64        `json:"total_conns"`
	PingMs          int64         `json:"ping_ms"`
	UpstreamRate    float64       `json:"upstream_rate"`
	DownstreamRate  float64       `json:"downstream_rate"`
	StartedAt       time.Time     `json:"started_at"`
	Uptime          time.Duration `json:"uptime"`
	Status          string        `json:"status"`
}

func NewStatsTracker() *StatsTracker {
	now := time.Now()
	return &StatsTracker{
		lastTickTime: now,
		startedAt:    now,
		status:       "INITIALIZING",
	}
}

func (s *StatsTracker) AddUpstream(n int) {
	if n > 0 {
		s.upstreamBytes.Add(uint64(n))
	}
}

func (s *StatsTracker) AddDownstream(n int) {
	if n > 0 {
		s.downstreamBytes.Add(uint64(n))
	}
}

func (s *StatsTracker) ConnOpened() {
	s.activeConns.Add(1)
	s.totalConns.Add(1)
}

func (s *StatsTracker) ConnClosed() {
	s.activeConns.Add(-1)
}

func (s *StatsTracker) SetPing(ms int64) {
	s.pingMs.Store(ms)
}

func (s *StatsTracker) SetStatus(status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = status
}

func (s *StatsTracker) ResetCounters() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.upstreamBytes.Store(0)
	s.downstreamBytes.Store(0)
	s.lastUpstream = 0
	s.lastDownstream = 0
	s.upstreamRate = 0
	s.downstreamRate = 0
	s.lastTickTime = time.Now()
}

func (s *StatsTracker) Tick() {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(s.lastTickTime).Seconds()
	if elapsed <= 0 {
		return
	}

	currUp := s.upstreamBytes.Load()
	currDown := s.downstreamBytes.Load()

	s.upstreamRate = float64(currUp-s.lastUpstream) / elapsed
	s.downstreamRate = float64(currDown-s.lastDownstream) / elapsed

	s.lastUpstream = currUp
	s.lastDownstream = currDown
	s.lastTickTime = now
}

func (s *StatsTracker) Snapshot() StatsSnapshot {
	s.mu.RLock()
	upRate := s.upstreamRate
	downRate := s.downstreamRate
	st := s.status
	s.mu.RUnlock()

	return StatsSnapshot{
		UpstreamBytes:   s.upstreamBytes.Load(),
		DownstreamBytes: s.downstreamBytes.Load(),
		ActiveConns:     s.activeConns.Load(),
		TotalConns:      s.totalConns.Load(),
		PingMs:          s.pingMs.Load(),
		UpstreamRate:    upRate,
		DownstreamRate:  downRate,
		StartedAt:       s.startedAt,
		Uptime:          time.Since(s.startedAt),
		Status:          st,
	}
}

func FormatBytes(b uint64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := uint64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	units := []string{"KB", "MB", "GB", "TB"}
	return fmt.Sprintf("%.2f %s", float64(b)/float64(div), units[exp])
}

func FormatRate(rate float64) string {
	if rate < 1024 {
		return fmt.Sprintf("%.0f B/s", rate)
	} else if rate < 1024*1024 {
		return fmt.Sprintf("%.1f KB/s", rate/1024)
	}
	return fmt.Sprintf("%.2f MB/s", rate/(1024*1024))
}
