//nolint:errcheck,funlen,intrange,mnd,staticcheck,wrapcheck // benchmark utility keeps report formatting and scenario flow explicit.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"net"
	"net/http"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultAddr           = "http://localhost:8080"
	defaultStageDuration  = 5 * time.Minute
	defaultRampDuration   = 1 * time.Minute
	defaultRequestTimeout = 10 * time.Second
	defaultChatCount      = 1000
	defaultLinksPerChat   = 100
	defaultReadToWrite    = 100
	addTagsValue          = "perf"
)

const (
	opGetList     = "GET /list"
	opAddLink     = "POST /links"
	opDeleteLink  = "DELETE /links"
	opSeedAddLink = "SEED POST /links"
)

type config struct {
	addr           string
	stageDuration  time.Duration
	rampDuration   time.Duration
	requestTimeout time.Duration
	workers        int
	seedChats      int
	seedLinks      int
	readToWrite    int
	mode           string
	reportPath     string
	skipSeed       bool
}

type sample struct {
	operation string
	status    int
	latency   time.Duration
	errKind   string
}

type opMetrics struct {
	total        int64
	totalLatency time.Duration
	latenciesMS  []int64
	statuses     map[int]int64
	errors       map[string]int64
}

func newOpMetrics() *opMetrics {
	return &opMetrics{
		statuses: make(map[int]int64),
		errors:   make(map[string]int64),
	}
}

func (m *opMetrics) add(s sample) {
	m.total++
	m.totalLatency += s.latency
	m.latenciesMS = append(m.latenciesMS, s.latency.Milliseconds())
	if s.status != 0 {
		m.statuses[s.status]++
	}
	if s.errKind != "" {
		m.errors[s.errKind]++
	}
}

type collector struct {
	mu      sync.Mutex
	byOp    map[string]*opMetrics
	samples int64
}

func newCollector() *collector {
	return &collector{
		byOp: map[string]*opMetrics{
			opGetList:    newOpMetrics(),
			opAddLink:    newOpMetrics(),
			opDeleteLink: newOpMetrics(),
		},
	}
}

func (c *collector) record(s sample) {
	c.mu.Lock()
	defer c.mu.Unlock()
	metrics, ok := c.byOp[s.operation]
	if !ok {
		metrics = newOpMetrics()
		c.byOp[s.operation] = metrics
	}
	metrics.add(s)
	atomic.AddInt64(&c.samples, 1)
}

func main() {
	cfg := parseFlags()
	if err := run(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "load test failed: %v\n", err)
		os.Exit(1)
	}
}

func parseFlags() config {
	defaultWorkers := runtime.NumCPU() * 2
	if defaultWorkers < 2 {
		defaultWorkers = 2
	}

	var cfg config
	flag.StringVar(&cfg.addr, "addr", defaultAddr, "Scrapper API base URL")
	flag.DurationVar(&cfg.stageDuration, "duration", defaultStageDuration, "Stage duration (without ramp-up)")
	flag.DurationVar(&cfg.rampDuration, "ramp-up", defaultRampDuration, "Ramp-up duration")
	flag.DurationVar(&cfg.requestTimeout, "timeout", defaultRequestTimeout, "HTTP request timeout")
	flag.IntVar(&cfg.workers, "workers", defaultWorkers, "Concurrent workers (~2x CPU)")
	flag.IntVar(&cfg.seedChats, "seed-chats", defaultChatCount, "Number of chats for seed data")
	flag.IntVar(&cfg.seedLinks, "seed-links-per-chat", defaultLinksPerChat, "Links per chat for seed data")
	flag.IntVar(&cfg.readToWrite, "read-to-write", defaultReadToWrite, "Read-to-write ratio (100 means ~100 reads per 1 write)")
	flag.StringVar(&cfg.mode, "mode", "with-cache", "Scenario label for report (e.g. no-cache / with-cache / with-client-cache)")
	flag.StringVar(&cfg.reportPath, "report", "", "Optional output path for markdown report")
	flag.BoolVar(&cfg.skipSeed, "skip-seed", false, "Skip seed phase")
	flag.Parse()

	if cfg.workers < 1 {
		cfg.workers = 1
	}
	if cfg.seedChats < 1 {
		cfg.seedChats = 1
	}
	if cfg.seedLinks < 1 {
		cfg.seedLinks = 1
	}
	if cfg.readToWrite < 1 {
		cfg.readToWrite = 1
	}
	return cfg
}

func run(cfg config) error {
	client := &http.Client{Timeout: cfg.requestTimeout}
	totalSeedLinks := cfg.seedChats * cfg.seedLinks

	fmt.Println("=== Load Test Configuration ===")
	fmt.Printf("Mode: %s\n", cfg.mode)
	fmt.Printf("Address: %s\n", cfg.addr)
	fmt.Printf("Workers: %d\n", cfg.workers)
	fmt.Printf("Ramp-up: %s\n", cfg.rampDuration)
	fmt.Printf("Stage: %s\n", cfg.stageDuration)
	fmt.Printf("Request timeout: %s\n", cfg.requestTimeout)
	fmt.Printf("Seed chats: %d\n", cfg.seedChats)
	fmt.Printf("Seed links per chat: %d\n", cfg.seedLinks)
	fmt.Printf("Seed links total: %d\n", totalSeedLinks)
	fmt.Printf("Read-to-write ratio: 1:%d (write:read)\n", cfg.readToWrite)
	fmt.Println()

	if !cfg.skipSeed {
		if err := seedDataset(context.Background(), client, cfg); err != nil {
			return fmt.Errorf("seed dataset: %w", err)
		}
	}

	runCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	samples := make(chan sample, 8192)
	results := newCollector()
	var collectWG sync.WaitGroup
	collectWG.Add(1)
	go func() {
		defer collectWG.Done()
		for s := range samples {
			results.record(s)
		}
	}()

	startAt := time.Now()
	deadline := startAt.Add(cfg.rampDuration + cfg.stageDuration)

	var workersWG sync.WaitGroup
	for i := 0; i < cfg.workers; i++ {
		workersWG.Add(1)
		go func(workerID int) {
			defer workersWG.Done()
			runWorker(runCtx, client, cfg, workerID, deadline, samples)
		}(i + 1)

		if cfg.rampDuration > 0 && cfg.workers > 1 {
			time.Sleep(cfg.rampDuration / time.Duration(cfg.workers))
		}
	}

	progressTicker := time.NewTicker(30 * time.Second)
	defer progressTicker.Stop()

	for {
		now := time.Now()
		if now.After(deadline) {
			break
		}
		select {
		case <-progressTicker.C:
			total := atomic.LoadInt64(&results.samples)
			remaining := time.Until(deadline).Round(time.Second)
			fmt.Printf("[%s] samples=%d, remaining=%s\n", now.Format("15:04:05"), total, remaining)
		default:
			time.Sleep(200 * time.Millisecond)
		}
	}

	cancel()
	workersWG.Wait()
	close(samples)
	collectWG.Wait()

	report := buildReport(cfg, startAt, deadline, results)
	fmt.Println(report)
	if cfg.reportPath != "" {
		if err := os.WriteFile(cfg.reportPath, []byte(report), 0o644); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
		fmt.Printf("Report saved: %s\n", cfg.reportPath)
	}
	return nil
}

func seedDataset(ctx context.Context, client *http.Client, cfg config) error {
	fmt.Println("=== Seed phase ===")

	for chatID := 1; chatID <= cfg.seedChats; chatID++ {
		if err := registerChat(ctx, client, cfg.addr, int64(chatID)); err != nil {
			return fmt.Errorf("register chat %d: %w", chatID, err)
		}
	}

	workerCount := cfg.workers
	if workerCount > 24 {
		workerCount = 24
	}
	if workerCount < 1 {
		workerCount = 1
	}

	type seedJob struct {
		chatID int64
		link   string
	}

	jobs := make(chan seedJob, 4096)
	var success int64
	var failed int64
	var wg sync.WaitGroup

	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			localClient := &http.Client{Timeout: cfg.requestTimeout}
			for job := range jobs {
				start := time.Now()
				status, err := addLink(ctx, localClient, cfg.addr, job.chatID, job.link)
				_ = start
				if err != nil || status != http.StatusOK {
					atomic.AddInt64(&failed, 1)
					continue
				}
				atomic.AddInt64(&success, 1)
			}
		}()
	}

	for chatID := 1; chatID <= cfg.seedChats; chatID++ {
		for i := 1; i <= cfg.seedLinks; i++ {
			jobs <- seedJob{
				chatID: int64(chatID),
				link:   seedLink(int64(chatID), i),
			}
		}
	}
	close(jobs)
	wg.Wait()

	fmt.Printf("seed done: success=%d failed=%d\n\n", success, failed)
	if failed > 0 {
		return fmt.Errorf("seed has failed operations: %d", failed)
	}
	return nil
}

func runWorker(
	ctx context.Context,
	client *http.Client,
	cfg config,
	workerID int,
	deadline time.Time,
	out chan<- sample,
) {
	rng := rand.New(rand.NewSource(time.Now().UnixNano() + int64(workerID)))
	var counter int64
	for {
		if time.Now().After(deadline) {
			return
		}
		select {
		case <-ctx.Done():
			return
		default:
		}

		chatID := int64(rng.Intn(cfg.seedChats) + 1)
		if rng.Intn(cfg.readToWrite+1) == 0 {
			if rng.Intn(2) == 0 {
				counter++
				link := dynamicLink(workerID, counter)
				start := time.Now()
				status, err := addLink(ctx, client, cfg.addr, chatID, link)
				out <- makeSample(opAddLink, status, time.Since(start), err)
			} else {
				link := seedLink(chatID, rng.Intn(cfg.seedLinks)+1)
				start := time.Now()
				status, err := removeLink(ctx, client, cfg.addr, chatID, link)
				out <- makeSample(opDeleteLink, status, time.Since(start), err)
			}
			continue
		}

		start := time.Now()
		status, err := getList(ctx, client, cfg.addr, chatID)
		out <- makeSample(opGetList, status, time.Since(start), err)
	}
}

func makeSample(op string, status int, latency time.Duration, err error) sample {
	if err != nil {
		return sample{
			operation: op,
			status:    status,
			latency:   latency,
			errKind:   classifyError(err),
		}
	}
	return sample{
		operation: op,
		status:    status,
		latency:   latency,
	}
}

func classifyError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "timeout"
	}
	var urlErr *net.OpError
	if errors.As(err, &urlErr) {
		return "network"
	}
	return "request_error"
}

func buildReport(cfg config, startedAt, finishedAt time.Time, c *collector) string {
	totalDuration := finishedAt.Sub(startedAt)

	c.mu.Lock()
	defer c.mu.Unlock()

	var b strings.Builder
	b.WriteString("## Load Test Report\n\n")
	b.WriteString(fmt.Sprintf("- mode: `%s`\n", cfg.mode))
	b.WriteString(fmt.Sprintf("- started_at: `%s`\n", startedAt.Format(time.RFC3339)))
	b.WriteString(fmt.Sprintf("- total_duration: `%s`\n", totalDuration.Round(time.Second)))
	b.WriteString(fmt.Sprintf("- workers: `%d`\n", cfg.workers))
	b.WriteString(fmt.Sprintf("- ramp_up: `%s`\n", cfg.rampDuration))
	b.WriteString(fmt.Sprintf("- stage_duration: `%s`\n", cfg.stageDuration))
	b.WriteString(fmt.Sprintf("- request_timeout: `%s`\n", cfg.requestTimeout))
	b.WriteString(fmt.Sprintf("- dataset_chats: `%d`\n", cfg.seedChats))
	b.WriteString(fmt.Sprintf("- dataset_links_per_chat: `%d`\n", cfg.seedLinks))
	b.WriteString(fmt.Sprintf("- read_to_write_ratio: `1:%d`\n\n", cfg.readToWrite))

	operations := []string{opGetList, opAddLink, opDeleteLink}
	for _, op := range operations {
		m := c.byOp[op]
		if m == nil || m.total == 0 {
			b.WriteString(fmt.Sprintf("### %s\n", op))
			b.WriteString("no samples\n\n")
			continue
		}

		latency := append([]int64(nil), m.latenciesMS...)
		sort.Slice(latency, func(i, j int) bool { return latency[i] < latency[j] })

		avgMS := float64(m.totalLatency.Milliseconds()) / float64(m.total)
		p50 := percentile(latency, 0.50)
		p99 := percentile(latency, 0.99)
		rps := float64(m.total) / cfg.stageDuration.Seconds()
		ok200 := m.statuses[http.StatusOK]
		err500 := m.statuses[http.StatusInternalServerError]
		err502504 := m.statuses[http.StatusBadGateway] + m.statuses[http.StatusGatewayTimeout]

		b.WriteString(fmt.Sprintf("### %s\n", op))
		b.WriteString(fmt.Sprintf("- calls: `%d`\n", m.total))
		b.WriteString(fmt.Sprintf("- rps: `%.2f`\n", rps))
		b.WriteString(fmt.Sprintf("- avg_ms: `%.2f`\n", avgMS))
		b.WriteString(fmt.Sprintf("- p50_ms: `%d`\n", p50))
		b.WriteString(fmt.Sprintf("- p99_ms: `%d`\n", p99))
		b.WriteString(fmt.Sprintf("- status_200: `%d`\n", ok200))
		b.WriteString(fmt.Sprintf("- status_500: `%d`\n", err500))
		b.WriteString(fmt.Sprintf("- status_502_504: `%d`\n", err502504))
		b.WriteString("- frequent_errors:\n")
		for _, item := range topNMap(m.errors, 5) {
			b.WriteString(fmt.Sprintf("  - %s: %d\n", item.key, item.value))
		}
		if len(m.errors) == 0 {
			b.WriteString("  - none\n")
		}
		b.WriteString("- status_breakdown:\n")
		for _, item := range topNMapInt(m.statuses, 6) {
			b.WriteString(fmt.Sprintf("  - %d: %d\n", item.status, item.value))
		}
		b.WriteString("\n")
	}

	return b.String()
}

func percentile(sorted []int64, q float64) int64 {
	if len(sorted) == 0 {
		return 0
	}
	if q <= 0 {
		return sorted[0]
	}
	if q >= 1 {
		return sorted[len(sorted)-1]
	}
	rank := int(math.Ceil(q*float64(len(sorted)))) - 1
	if rank < 0 {
		rank = 0
	}
	if rank >= len(sorted) {
		rank = len(sorted) - 1
	}
	return sorted[rank]
}

type kv struct {
	key   string
	value int64
}

func topNMap(m map[string]int64, n int) []kv {
	items := make([]kv, 0, len(m))
	for key, value := range m {
		items = append(items, kv{key: key, value: value})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].value == items[j].value {
			return items[i].key < items[j].key
		}
		return items[i].value > items[j].value
	})
	if len(items) > n {
		return items[:n]
	}
	return items
}

type statusKV struct {
	status int
	value  int64
}

func topNMapInt(m map[int]int64, n int) []statusKV {
	items := make([]statusKV, 0, len(m))
	for status, value := range m {
		items = append(items, statusKV{status: status, value: value})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].value == items[j].value {
			return items[i].status < items[j].status
		}
		return items[i].value > items[j].value
	})
	if len(items) > n {
		return items[:n]
	}
	return items
}

func registerChat(ctx context.Context, client *http.Client, addr string, chatID int64) error {
	url := fmt.Sprintf("%s/tg-chat/%d", addr, chatID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}
	return nil
}

func addLink(ctx context.Context, client *http.Client, addr string, chatID int64, link string) (int, error) {
	payload := map[string]interface{}{
		"link":   link,
		"chatId": chatID,
		"tags":   []string{addTagsValue},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, addr+"/links", bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}

func removeLink(ctx context.Context, client *http.Client, addr string, chatID int64, link string) (int, error) {
	payload := map[string]interface{}{
		"link":   link,
		"chatId": chatID,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, addr+"/links", bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}

func getList(ctx context.Context, client *http.Client, addr string, chatID int64) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr+"/list", nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Tg-Chat-Id", strconv.FormatInt(chatID, 10))
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}

func seedLink(chatID int64, idx int) string {
	return fmt.Sprintf("https://seed.local/chat/%d/link/%d", chatID, idx)
}

func dynamicLink(workerID int, idx int64) string {
	return fmt.Sprintf("https://dynamic.local/w%d/link/%d", workerID, idx)
}
