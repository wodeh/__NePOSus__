// Package sync provides offline synchronization queue and conflict resolution.
package sync

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"go.uber.org/zap"
)

// NetworkDetector defines the interface for network connectivity detection.
type NetworkDetector interface {
	IsOnline() bool
	StartMonitoring(ctx context.Context)
	StopMonitoring()
	OnStatusChange(callback func(online bool))
}

// HTTPNetworkDetector detects network connectivity via HTTP heartbeat pings.
type HTTPNetworkDetector struct {
	mu         sync.RWMutex
	online     bool
	logger     *zap.Logger
	pingURL    string
	interval   time.Duration
	client     *http.Client
	cancel     context.CancelFunc
	wg         sync.WaitGroup
	callbacks  []func(online bool)
}

// NewHTTPNetworkDetector creates a new HTTP-based network detector.
func NewHTTPNetworkDetector(pingURL string, logger *zap.Logger) *HTTPNetworkDetector {
	return &HTTPNetworkDetector{
		online:    false,
		logger:    logger.With(zap.String("component", "network_detector")),
		pingURL:   pingURL,
		interval:  10 * time.Second,
		client: &http.Client{
			Timeout: 5 * time.Second,
			Transport: &http.Transport{
				DisableKeepAlives: true, // Fresh connection each time
			},
		},
		callbacks: make([]func(online bool), 0),
	}
}

// NewDefaultNetworkDetector creates a network detector with default settings.
func NewDefaultNetworkDetector(logger *zap.Logger) *HTTPNetworkDetector {
	return NewHTTPNetworkDetector("https://www.google.com/generate_204", logger)
}

// IsOnline returns the current network connectivity status.
func (nd *HTTPNetworkDetector) IsOnline() bool {
	nd.mu.RLock()
	defer nd.mu.RUnlock()
	return nd.online
}

// StartMonitoring starts a goroutine that periodically checks network connectivity.
func (nd *HTTPNetworkDetector) StartMonitoring(ctx context.Context) {
	nd.mu.Lock()
	if nd.cancel != nil {
		nd.mu.Unlock()
		nd.logger.Warn("network monitoring already running")
		return
	}

	ctx, nd.cancel = context.WithCancel(ctx)
	nd.mu.Unlock()

	// Perform initial check
	nd.checkConnectivity()

	nd.wg.Add(1)
	go nd.monitoringLoop(ctx)

	nd.logger.Info("network monitoring started",
		zap.String("ping_url", nd.pingURL),
		zap.Duration("interval", nd.interval),
	)
}

// StopMonitoring stops the network monitoring goroutine.
func (nd *HTTPNetworkDetector) StopMonitoring() {
	nd.mu.Lock()
	if nd.cancel != nil {
		nd.cancel()
		nd.cancel = nil
	}
	nd.mu.Unlock()

	done := make(chan struct{})
	go func() {
		nd.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		nd.logger.Info("network monitoring stopped")
	case <-time.After(5 * time.Second):
		nd.logger.Warn("network monitoring did not stop in time")
	}
}

// OnStatusChange registers a callback to be called when network status changes.
func (nd *HTTPNetworkDetector) OnStatusChange(callback func(online bool)) {
	nd.mu.Lock()
	defer nd.mu.Unlock()
	nd.callbacks = append(nd.callbacks, callback)
}

// monitoringLoop runs the periodic connectivity check.
func (nd *HTTPNetworkDetector) monitoringLoop(ctx context.Context) {
	defer nd.wg.Done()

	ticker := time.NewTicker(nd.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		nd.checkConnectivity()
	}
}

// checkConnectivity performs an HTTP ping and updates the online status.
func (nd *HTTPNetworkDetector) checkConnectivity() {
	wasOnline := nd.IsOnline()
	nowOnline := nd.ping()

	nd.mu.Lock()
	nd.online = nowOnline
	callbacks := make([]func(online bool), len(nd.callbacks))
	copy(callbacks, nd.callbacks)
	nd.mu.Unlock()

	// Emit status change event if status changed
	if wasOnline != nowOnline {
		if nowOnline {
			nd.logger.Info("network connectivity restored")
		} else {
			nd.logger.Warn("network connectivity lost")
		}

		for _, cb := range callbacks {
			go cb(nowOnline)
		}
	}
}

// ping performs an HTTP GET request to the ping URL.
// Returns true if the request succeeds (any 2xx or 3xx response).
func (nd *HTTPNetworkDetector) ping() bool {
	req, err := http.NewRequest(http.MethodGet, nd.pingURL, nil)
	if err != nil {
		nd.logger.Debug("failed to create ping request", zap.Error(err))
		return false
	}

	resp, err := nd.client.Do(req)
	if err != nil {
		nd.logger.Debug("ping failed", zap.Error(err))
		return false
	}
	defer resp.Body.Close()

	// Any successful response (2xx or 3xx) means we're online
	success := resp.StatusCode >= 200 && resp.StatusCode < 400
	nd.logger.Debug("ping result",
		zap.Int("status_code", resp.StatusCode),
		zap.Bool("online", success),
	)

	return success
}

// SetPingURL changes the ping URL at runtime.
func (nd *HTTPNetworkDetector) SetPingURL(url string) {
	nd.mu.Lock()
	defer nd.mu.Unlock()
	nd.pingURL = url
	nd.logger.Info("ping URL updated", zap.String("url", url))
}

// SetInterval changes the check interval at runtime.
func (nd *HTTPNetworkDetector) SetInterval(interval time.Duration) {
	nd.mu.Lock()
	defer nd.mu.Unlock()
	nd.interval = interval
	nd.logger.Info("check interval updated", zap.Duration("interval", interval))
}

// ReportClientStatus allows the client to report its online status.
// This is the "navigator.onLine" equivalent mentioned in the spec.
func (nd *HTTPNetworkDetector) ReportClientStatus(online bool) {
	nd.mu.Lock()
	wasOnline := nd.online
	nd.online = online
	nd.mu.Unlock()

	if wasOnline != online {
		if online {
			nd.logger.Info("client reports network connectivity restored")
		} else {
			nd.logger.Warn("client reports network connectivity lost")
		}

		// Notify callbacks
		nd.mu.RLock()
		callbacks := make([]func(online bool), len(nd.callbacks))
		copy(callbacks, nd.callbacks)
		nd.mu.RUnlock()

		for _, cb := range callbacks {
			go cb(online)
		}
	}
}

// MockNetworkDetector is a mock implementation for testing.
type MockNetworkDetector struct {
	mu       sync.RWMutex
	online   bool
	monitoring bool
	cancel   context.CancelFunc
	callbacks []func(online bool)
}

// NewMockNetworkDetector creates a new MockNetworkDetector.
func NewMockNetworkDetector(initialOnline bool) *MockNetworkDetector {
	return &MockNetworkDetector{
		online: initialOnline,
	}
}

// IsOnline returns the mock online status.
func (m *MockNetworkDetector) IsOnline() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.online
}

// StartMonitoring starts the mock monitoring.
func (m *MockNetworkDetector) StartMonitoring(ctx context.Context) {
	m.mu.Lock()
	ctx, m.cancel = context.WithCancel(ctx)
	m.monitoring = true
	m.mu.Unlock()
}

// StopMonitoring stops the mock monitoring.
func (m *MockNetworkDetector) StopMonitoring() {
	m.mu.Lock()
	if m.cancel != nil {
		m.cancel()
	}
	m.monitoring = false
	m.mu.Unlock()
}

// OnStatusChange registers a callback.
func (m *MockNetworkDetector) OnStatusChange(callback func(online bool)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.callbacks = append(m.callbacks, callback)
}

// SetOnline sets the mock online status.
func (m *MockNetworkDetector) SetOnline(online bool) {
	m.mu.Lock()
	wasOnline := m.online
	m.online = online
	callbacks := make([]func(online bool), len(m.callbacks))
	copy(callbacks, m.callbacks)
	m.mu.Unlock()

	if wasOnline != online {
		for _, cb := range callbacks {
			go cb(online)
		}
	}
}
