package sync

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func TestNewHTTPNetworkDetector(t *testing.T) {
	logger := newTestLogger()
	nd := NewHTTPNetworkDetector("https://example.com/ping", logger)

	assert.NotNil(t, nd)
	assert.Equal(t, "https://example.com/ping", nd.pingURL)
	assert.Equal(t, 10*time.Second, nd.interval)
	assert.NotNil(t, nd.client)
	assert.False(t, nd.IsOnline())
}

func TestNewDefaultNetworkDetector(t *testing.T) {
	logger := newTestLogger()
	nd := NewDefaultNetworkDetector(logger)

	assert.NotNil(t, nd)
	assert.Equal(t, "https://www.google.com/generate_204", nd.pingURL)
	assert.Equal(t, 10*time.Second, nd.interval)
}

func TestHTTPNetworkDetector_IsOnline(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	nd := &HTTPNetworkDetector{
		online:    true,
		logger:    logger,
		interval:  10 * time.Second,
		callbacks: make([]func(online bool), 0),
		client: &http.Client{
			Timeout: 5 * time.Second,
		},
	}

	assert.True(t, nd.IsOnline())

	nd.online = false
	assert.False(t, nd.IsOnline())
}

func TestMockNetworkDetector(t *testing.T) {
	detector := NewMockNetworkDetector(false)
	assert.False(t, detector.IsOnline())
	assert.False(t, detector.monitoring)

	// Set online
	detector.SetOnline(true)
	assert.True(t, detector.IsOnline())

	// Set offline
	detector.SetOnline(false)
	assert.False(t, detector.IsOnline())

	// Test callback
	callbackCalled := make(chan bool, 1)
	detector.OnStatusChange(func(online bool) {
		callbackCalled <- online
	})

	detector.SetOnline(true)
	select {
	case result := <-callbackCalled:
		assert.True(t, result)
	case <-time.After(2 * time.Second):
		t.Fatal("callback was not called")
	}

	// Start/stop monitoring
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	detector.StartMonitoring(ctx)

	detector.StopMonitoring()
	// monitoring flag is set to false in StopMonitoring
}

func TestMockNetworkDetector_SetOnline_NoChange(t *testing.T) {
	detector := NewMockNetworkDetector(true)

	// Setting same value should not trigger callback
	callbackCalled := make(chan bool, 1)
	detector.OnStatusChange(func(online bool) {
		callbackCalled <- online
	})

	detector.SetOnline(true) // Already true

	select {
	case <-callbackCalled:
		t.Fatal("callback should not be called when status doesn't change")
	case <-time.After(500 * time.Millisecond):
		// Expected - no callback
	}
}

func TestHTTPNetworkDetector_SetPingURL(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	nd := &HTTPNetworkDetector{
		logger:    logger,
		pingURL:   "https://old.example.com",
		interval:  10 * time.Second,
		callbacks: make([]func(online bool), 0),
		client:    &http.Client{Timeout: 5 * time.Second},
	}

	nd.SetPingURL("https://new.example.com")
	assert.Equal(t, "https://new.example.com", nd.pingURL)
}

func TestHTTPNetworkDetector_SetInterval(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	nd := &HTTPNetworkDetector{
		logger:    logger,
		pingURL:   "https://example.com",
		interval:  10 * time.Second,
		callbacks: make([]func(online bool), 0),
		client:    &http.Client{Timeout: 5 * time.Second},
	}

	nd.SetInterval(5 * time.Second)
	assert.Equal(t, 5*time.Second, nd.interval)
}

func TestHTTPNetworkDetector_ReportClientStatus(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	nd := &HTTPNetworkDetector{
		logger:    logger,
		online:    false,
		pingURL:   "https://example.com",
		interval:  10 * time.Second,
		callbacks: make([]func(online bool), 0),
		client:    &http.Client{Timeout: 5 * time.Second},
	}

	// Report online
	callbackCalled := make(chan bool, 1)
	nd.OnStatusChange(func(online bool) {
		callbackCalled <- online
	})

	nd.ReportClientStatus(true)
	assert.True(t, nd.IsOnline())

	select {
	case result := <-callbackCalled:
		assert.True(t, result)
	case <-time.After(2 * time.Second):
		t.Fatal("callback was not called")
	}

	// Report same status - no callback
	nd.ReportClientStatus(true)

	// Report offline
	nd.ReportClientStatus(false)
	assert.False(t, nd.IsOnline())
}

func TestHTTPNetworkDetector_StartMonitoring_AlreadyRunning(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	nd := &HTTPNetworkDetector{
		logger:    logger,
		cancel:    func() {}, // Simulate already running
		interval:  10 * time.Second,
		callbacks: make([]func(online bool), 0),
		client:    &http.Client{Timeout: 5 * time.Second},
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	// Should not panic or error
	nd.StartMonitoring(ctx)
}

func TestHTTPNetworkDetector_StopMonitoring_NotRunning(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	nd := &HTTPNetworkDetector{
		logger:    logger,
		interval:  10 * time.Second,
		callbacks: make([]func(online bool), 0),
		client:    &http.Client{Timeout: 5 * time.Second},
	}

	// Should not panic when monitoring was never started
	nd.StopMonitoring()
}
