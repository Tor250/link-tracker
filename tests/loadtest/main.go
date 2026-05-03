package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math/rand"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultDuration = 5 * time.Minute
	defaultThreads  = 8
	defaultTimeout  = 10 * time.Second
	tickerInterval  = 500 * time.Millisecond
	maxChatID       = 1000
)

var (
	addr     = flag.String("addr", "http://localhost:8080", "Scrapper API address")
	duration = flag.Duration("duration", defaultDuration, "Test duration")
	threads  = flag.Int("threads", defaultThreads, "Number of concurrent threads")
)

type stats struct {
	totalRequests int64
	successCount  int64
	errorCount    int64
	totalLatency  int64
	minLatency    int64
	maxLatency    int64
	mu            sync.Mutex
}

func (s *stats) record(latency int64, success bool) {
	atomic.AddInt64(&s.totalRequests, 1)
	if success {
		atomic.AddInt64(&s.successCount, 1)
	} else {
		atomic.AddInt64(&s.errorCount, 1)
	}
	atomic.AddInt64(&s.totalLatency, latency)

	s.mu.Lock()
	if latency < s.minLatency || s.minLatency == 0 {
		s.minLatency = latency
	}
	if latency > s.maxLatency {
		s.maxLatency = latency
	}
	s.mu.Unlock()
}

func worker(ctx context.Context, id int, st *stats, wg *sync.WaitGroup) {
	defer wg.Done()

	client := &http.Client{Timeout: defaultTimeout}
	ticker := time.NewTicker(tickerInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// 99% GET /list, 1% POST /links
			if rand.Intn(100) < 99 { // 99% GET, 1% POST
				st.doGetRequest(client)
			} else {
				st.doPostRequest(client)
			}
		}
	}
}

func (s *stats) doGetRequest(client *http.Client) {
	chatID := rand.Int63n(maxChatID) + 1
	req, err := http.NewRequest("GET", *addr+"/list", nil)
	if err != nil {
		s.record(0, false)
		return
	}
	req.Header.Set("Tg-Chat-Id", fmt.Sprintf("%d", chatID))

	start := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(start).Milliseconds()

	if err != nil {
		s.record(latency, false)
		return
	}
	defer resp.Body.Close()

	success := resp.StatusCode == http.StatusOK
	s.record(latency, success)
}

func (s *stats) doPostRequest(client *http.Client) {
	chatID := rand.Int63n(1000) + 1
	payload := map[string]interface{}{
		"link":   fmt.Sprintf("https://github.com/example/repo-%d", rand.Intn(10000)),
		"chatId": chatID,
		"tags":   []string{"test"},
	}
	body, _ := json.Marshal(payload)

	start := time.Now()
	resp, err := client.Post(*addr+"/links", "application/json", bytes.NewReader(body))
	latency := time.Since(start).Milliseconds()

	if err != nil {
		s.record(latency, false)
		return
	}
	defer resp.Body.Close()

	success := resp.StatusCode == http.StatusOK
	s.record(latency, success)
}

func main() {
	flag.Parse()

	fmt.Printf("Starting load test:\n")
	fmt.Printf("  Address: %s\n", *addr)
	fmt.Printf("  Duration: %s\n", *duration)
	fmt.Printf("  Threads: %d\n", *threads)
	fmt.Println()

	ctx, cancel := context.WithTimeout(context.Background(), *duration)
	defer cancel()

	var wg sync.WaitGroup
	st := &stats{}

	// Start workers
	for i := range *threads {
		wg.Add(1)
		go worker(ctx, i, st, &wg)
	}

	// Print progress
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				total := atomic.LoadInt64(&st.totalRequests)
				success := atomic.LoadInt64(&st.successCount)
				fmt.Printf("[%s] Requests: %d, Success: %d, Errors: %d\n",
					time.Now().Format("15:04:05"), total, success, total-success)
			}
		}
	}()

	wg.Wait()

	// Print results
	fmt.Println("\n=== Load Test Results ===")
	fmt.Printf("Total Requests: %d\n", st.totalRequests)
	fmt.Printf("Successful: %d (%.1f%%)\n", st.successCount, float64(st.successCount)/float64(st.totalRequests)*100)
	fmt.Printf("Failed: %d (%.1f%%)\n", st.errorCount, float64(st.errorCount)/float64(st.totalRequests)*100)
	if st.totalRequests > 0 {
		fmt.Printf("Average Latency: %dms\n", st.totalLatency/st.totalRequests)
		fmt.Printf("Min Latency: %dms\n", st.minLatency)
		fmt.Printf("Max Latency: %dms\n", st.maxLatency)
		fmt.Printf("RPS: %.1f\n", float64(st.totalRequests)/duration.Seconds())
	}
}
