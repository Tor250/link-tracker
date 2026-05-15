package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResilientHTTP_Timeout(t *testing.T) {
	// Сервер, который отвечает дольше timeout
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(500 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewResilientHTTPClient(ResilientHTTPConfig{
		Timeout:        50 * time.Millisecond,
		RetryAttempts:  1,
		RetryDelay:     10 * time.Millisecond,
		RetryableCodes: []uint32{500, 502, 503},
	})

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	require.NoError(t, err)

	resp, err := client.Do(req)
	require.Error(t, err)
	assert.Nil(t, resp)
}

func TestResilientHTTP_RetryOn5xx(t *testing.T) {
	var attempts int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		count := atomic.AddInt32(&attempts, 1)
		if count < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewResilientHTTPClient(ResilientHTTPConfig{
		Timeout:        1 * time.Second,
		RetryAttempts:  5,
		RetryDelay:     10 * time.Millisecond,
		RetryableCodes: []uint32{500, 502, 503, 504},
	})

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	require.NoError(t, err)

	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, int32(3), atomic.LoadInt32(&attempts))
}

func TestResilientHTTP_NoRetryOn4xx(t *testing.T) {
	var attempts int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&attempts, 1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	client := NewResilientHTTPClient(ResilientHTTPConfig{
		Timeout:        1 * time.Second,
		RetryAttempts:  5,
		RetryDelay:     10 * time.Millisecond,
		RetryableCodes: []uint32{500, 502, 503, 504},
	})

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	require.NoError(t, err)

	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Equal(t, int32(1), atomic.LoadInt32(&attempts))
}

func TestResilientHTTP_CircuitBreaker(t *testing.T) {
	var attempts int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&attempts, 1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	client := NewResilientHTTPClient(ResilientHTTPConfig{
		Timeout:        1 * time.Second,
		RetryAttempts:  1,
		RetryDelay:     10 * time.Millisecond,
		RetryableCodes: []uint32{500, 502, 503, 504},
		CircuitBreaker: CircuitBreakerConfig{
			Enabled:     true,
			Timeout:     30 * time.Second,
			Interval:    30 * time.Second,
			Threshold:   0.5,
			MinRequests: 3,
		},
	})

	// Делаем несколько запросов, чтобы circuit breaker открылся
	for range 5 {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
		_, _ = client.Do(req)
	}

	// Circuit breaker должен открыться, и следующие запросы должны завершаться сразу
	startAttempts := atomic.LoadInt32(&attempts)

	for range 3 {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
		_, _ = client.Do(req)
	}

	// Количество попыток не должно увеличиться (circuit breaker открыт)
	assert.Equal(t, startAttempts, atomic.LoadInt32(&attempts))
}

func TestResilientHTTP_CircuitBreaker_HalfOpenToClosed(t *testing.T) {
	var attempts int32
	var shouldFail int32 = 1

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&attempts, 1)
		if atomic.LoadInt32(&shouldFail) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewResilientHTTPClient(ResilientHTTPConfig{
		Timeout:        1 * time.Second,
		RetryAttempts:  1,
		RetryDelay:     5 * time.Millisecond,
		RetryableCodes: []uint32{500, 502, 503, 504},
		CircuitBreaker: CircuitBreakerConfig{
			Enabled:     true,
			Timeout:     60 * time.Millisecond,
			Interval:    30 * time.Second,
			Threshold:   1.0,
			MinRequests: 1,
		},
	})

	req1, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	_, err := client.Do(req1)
	require.Error(t, err)
	require.Equal(t, int32(1), atomic.LoadInt32(&attempts))

	req2, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	_, err = client.Do(req2)
	require.Error(t, err)
	require.Equal(t, int32(1), atomic.LoadInt32(&attempts), "open state should short-circuit request")

	time.Sleep(70 * time.Millisecond)
	atomic.StoreInt32(&shouldFail, 0)

	req3, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	resp, err := client.Do(req3)
	require.NoError(t, err)
	require.NotNil(t, resp)
	_ = resp.Body.Close()
	require.Equal(t, int32(2), atomic.LoadInt32(&attempts))

	req4, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	resp, err = client.Do(req4)
	require.NoError(t, err)
	require.NotNil(t, resp)
	_ = resp.Body.Close()
	require.Equal(t, int32(3), atomic.LoadInt32(&attempts))
}

func TestResilientHTTP_CircuitBreaker_HalfOpenBackToOpen(t *testing.T) {
	var attempts int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&attempts, 1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	client := NewResilientHTTPClient(ResilientHTTPConfig{
		Timeout:        1 * time.Second,
		RetryAttempts:  1,
		RetryDelay:     5 * time.Millisecond,
		RetryableCodes: []uint32{500, 502, 503, 504},
		CircuitBreaker: CircuitBreakerConfig{
			Enabled:     true,
			Timeout:     60 * time.Millisecond,
			Interval:    30 * time.Second,
			Threshold:   1.0,
			MinRequests: 1,
		},
	})

	req1, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	_, err := client.Do(req1)
	require.Error(t, err)
	require.Equal(t, int32(1), atomic.LoadInt32(&attempts))

	time.Sleep(70 * time.Millisecond)

	req2, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	_, err = client.Do(req2)
	require.Error(t, err)
	require.Equal(t, int32(2), atomic.LoadInt32(&attempts), "half-open probe should hit server once")

	req3, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	_, err = client.Do(req3)
	require.Error(t, err)
	require.Equal(t, int32(2), atomic.LoadInt32(&attempts), "state should be OPEN again after failed probe")
}

func TestResilientHTTP_RateLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewResilientHTTPClient(ResilientHTTPConfig{
		Timeout:        1 * time.Second,
		RetryAttempts:  1,
		RetryDelay:     10 * time.Millisecond,
		RetryableCodes: []uint32{},
		RateLimit: RateLimitConfig{
			Enabled: true,
			Rate:    2.0, // 2 запроса в секунду
			Burst:   2,   // максимум 2 запроса подряд
		},
	})

	// Первые 2 запроса должны пройти
	for range 2 {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
		resp, err := client.Do(req)
		require.NoError(t, err)
		resp.Body.Close()
	}

	// Третий запрос должен получить rate limit error
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	_, err := client.Do(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "rate limit")
}

func TestResilientHTTP_RetryInterval(t *testing.T) {
	var attempts []time.Time

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts = append(attempts, time.Now())
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	delay := 100 * time.Millisecond
	client := NewResilientHTTPClient(ResilientHTTPConfig{
		Timeout:        1 * time.Second,
		RetryAttempts:  3,
		RetryDelay:     delay,
		RetryStrategy:  "constant",
		RetryableCodes: []uint32{500, 502, 503, 504},
	})

	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	_, _ = client.Do(req)

	// Проверяем интервалы между попытками
	require.GreaterOrEqual(t, len(attempts), 2)
	for i := 1; i < len(attempts); i++ {
		interval := attempts[i].Sub(attempts[i-1])
		assert.GreaterOrEqual(t, interval, delay-time.Millisecond*20, "interval %d should be >= %v", i, delay)
	}
}

func TestResilientHTTP_ExponentialBackoff(t *testing.T) {
	var attempts []time.Time

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts = append(attempts, time.Now())
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	baseDelay := 40 * time.Millisecond
	client := NewResilientHTTPClient(ResilientHTTPConfig{
		Timeout:        1 * time.Second,
		RetryAttempts:  4,
		RetryDelay:     baseDelay,
		RetryStrategy:  "exponential",
		RetryableCodes: []uint32{500},
	})

	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	_, _ = client.Do(req)

	require.GreaterOrEqual(t, len(attempts), 3)
	first := attempts[1].Sub(attempts[0])
	second := attempts[2].Sub(attempts[1])

	assert.GreaterOrEqual(t, first, baseDelay-time.Millisecond*20)
	assert.GreaterOrEqual(t, second, first+time.Millisecond*10)
}
