package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/avast/retry-go/v4"
	"github.com/sony/gobreaker"
	"golang.org/x/time/rate"
)

type ResilientHTTPConfig struct {
	Timeout        time.Duration
	RetryAttempts  uint
	RetryDelay     time.Duration
	RetryStrategy  string
	RetryableCodes []uint32
	CircuitBreaker CircuitBreakerConfig
	RateLimit      RateLimitConfig
}

type CircuitBreakerConfig struct {
	Enabled     bool
	Timeout     time.Duration
	Interval    time.Duration
	Threshold   float64
	MinRequests uint32
}

type RateLimitConfig struct {
	Enabled bool
	Rate    float64
	Burst   int
}

type ResilientHTTPClient struct {
	client      *http.Client
	config      ResilientHTTPConfig
	breaker     *gobreaker.CircuitBreaker
	rateLimiter *rate.Limiter
}

const circuitBreakerNameHTTP = "http"

func NewResilientHTTPClient(config ResilientHTTPConfig) *ResilientHTTPClient {
	client := &ResilientHTTPClient{
		client: &http.Client{
			Timeout: config.Timeout,
		},
		config: config,
	}

	if config.CircuitBreaker.Enabled {
		client.breaker = gobreaker.NewCircuitBreaker(gobreaker.Settings{
			Name:        circuitBreakerNameHTTP,
			Timeout:     config.CircuitBreaker.Timeout,
			Interval:    config.CircuitBreaker.Interval,
			ReadyToTrip: client.readyToTrip,
		})
	}

	if config.RateLimit.Enabled {
		client.rateLimiter = rate.NewLimiter(rate.Limit(config.RateLimit.Rate), config.RateLimit.Burst)
	}

	return client
}

func (c *ResilientHTTPClient) Do(req *http.Request) (*http.Response, error) {
	if c.rateLimiter != nil {
		if !c.rateLimiter.Allow() {
			return nil, errors.New("rate limit exceeded")
		}
	}

	if c.breaker != nil {
		result, err := c.breaker.Execute(func() (interface{}, error) {
			resp, err := c.doWithRetry(req)
			if err != nil {
				return resp, err
			}
			return resp, nil
		})
		if err != nil {
			return nil, fmt.Errorf("circuit breaker: %w", err)
		}
		if result == nil {
			return nil, errors.New("nil result from circuit breaker")
		}
		resp, ok := result.(*http.Response)
		if !ok {
			return nil, errors.New("invalid result type from circuit breaker")
		}
		return resp, nil
	}

	return c.doWithRetry(req)
}

func (c *ResilientHTTPClient) readyToTrip(counts gobreaker.Counts) bool {
	if counts.Requests < c.config.CircuitBreaker.MinRequests {
		return false
	}
	failureRatio := float64(counts.TotalFailures) / float64(counts.Requests)
	return failureRatio >= c.config.CircuitBreaker.Threshold
}

func (c *ResilientHTTPClient) doWithRetry(req *http.Request) (*http.Response, error) {
	var resp *http.Response
	var lastErr error

	retryOpts := []retry.Option{
		retry.Attempts(c.config.RetryAttempts),
		retry.Delay(c.config.RetryDelay),
		retry.DelayType(resolveRetryDelayType(c.config.RetryStrategy)),
		retry.LastErrorOnly(true),
	}

	err := retry.Do(func() error {
		ctx, cancel := context.WithTimeout(req.Context(), c.config.Timeout)
		defer cancel()

		attemptReq, cloneErr := cloneRequest(ctx, req)
		if cloneErr != nil {
			lastErr = fmt.Errorf("clone request: %w", cloneErr)
			return lastErr
		}

		r, err := c.client.Do(attemptReq)
		if err != nil {
			lastErr = fmt.Errorf("http request: %w", err)
			return lastErr
		}

		if c.isRetryableStatus(r.StatusCode) {
			lastErr = fmt.Errorf("retryable status: %d", r.StatusCode)
			_ = r.Body.Close()
			return lastErr
		}

		resp = r
		return nil
	}, retryOpts...)

	if err != nil {
		return nil, lastErr
	}

	return resp, nil
}

func cloneRequest(ctx context.Context, req *http.Request) (*http.Request, error) {
	clone := req.Clone(ctx)
	if req.Body != nil && req.GetBody != nil {
		body, err := req.GetBody()
		if err != nil {
			return nil, fmt.Errorf("get body: %w", err)
		}
		clone.Body = body
		return clone, nil
	}
	if req.Body != nil && req.GetBody == nil {
		// Non-replayable body. Use the original body as best effort.
		clone.Body = req.Body
		return clone, nil
	}
	clone.Body = http.NoBody
	return clone, nil
}

func (c *ResilientHTTPClient) isRetryableStatus(code int) bool {
	for _, rc := range c.config.RetryableCodes {
		if uint32(code) == rc {
			return true
		}
	}
	return false
}

func resolveRetryDelayType(strategy string) retry.DelayTypeFunc {
	switch strings.ToLower(strings.TrimSpace(strategy)) {
	case "exponential":
		return retry.BackOffDelay
	default:
		return retry.FixedDelay
	}
}
