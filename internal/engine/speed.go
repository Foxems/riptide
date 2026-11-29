package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

const (
	// Public Fast.com client token bundled in fast.com's web app.
	defaultConfigURL = "https://api.fast.com/netflix/speedtest/v2?https=true&token=YXNkZmFzZGxmbnNkYWZoYXNkZmhrYWxm&urlCount=%d"

	DefaultConnections = 5
	DefaultDuration    = 10 * time.Second

	uploadChunkSize   = 256 * 1024
	sampleInterval    = 100 * time.Millisecond
	connectedPause    = 650 * time.Millisecond
	latencyProbeCount = 4
)

// Config controls a speed test run. Zero values use package defaults.
type Config struct {
	Connections int
	Duration    time.Duration
	ConfigURL   string       // overrides discovery endpoint (used in tests)
	SkipPause   bool         // skip brief connected beat (used in tests)
	testClient  *http.Client // private, for same-origin TLS fixtures
}

type target struct {
	URL  string `json:"url"`
	Name string `json:"name"`
}

type configResponse struct {
	Client struct {
		IP       string `json:"ip"`
		ASN      string `json:"asn"`
		Location struct {
			City    string `json:"city"`
			Country string `json:"country"`
		} `json:"location"`
	} `json:"client"`
	Targets []target `json:"targets"`
}

// Phase marks a stage in the speed test or monitor lifecycle.
type Phase int

const (
	PhaseInit Phase = iota
	PhaseFinding
	PhaseConnected
	PhaseDownload
	PhaseUpload
	PhaseLatency
	PhaseDone
)

func (p Phase) String() string {
	switch p {
	case PhaseFinding:
		return "finding servers"
	case PhaseConnected:
		return "connected"
	case PhaseDownload:
		return "download"
	case PhaseUpload:
		return "upload"
	case PhaseLatency:
		return "measuring latency"
	case PhaseDone:
		return "done"
	default:
		return "starting"
	}
}

// Sample is one instantaneous throughput reading emitted to the UI.
type Sample struct {
	Unavailable bool
	Phase       Phase
	Bytes       uint64  // cumulative bytes for the current phase or monitor session
	Rate        float64 // instantaneous bytes/sec
	At          time.Time
}

// Result is the final measurement summary emitted when a speed test ends.
type Result struct {
	DownloadMbps float64
	UploadMbps   float64
	PingMs       float64
	DownloadPeak float64
	UploadPeak   float64
	Server       string
	Err          error
}

// Progress carries live engine events to the UI without shared unsynchronized state.
type Progress struct {
	Phases  chan Phase
	Samples chan Sample
	Result  chan Result

	mu         sync.RWMutex
	serverName string
	err        error
}

// NewProgress allocates a buffered Progress suitable for Run or RunMonitor.
func NewProgress() *Progress {
	return &Progress{
		Phases:  make(chan Phase, 16),
		Samples: make(chan Sample, 256),
		Result:  make(chan Result, 1),
	}
}

func (p *Progress) SetServerName(name string) {
	p.mu.Lock()
	p.serverName = name
	p.mu.Unlock()
}

func (p *Progress) GetServerName() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.serverName
}

func (p *Progress) SetErr(err error) {
	p.mu.Lock()
	p.err = err
	p.mu.Unlock()
}

func (p *Progress) GetErr() error {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.err
}

func newTransferClient(connections int) *http.Client {
	pool := max(connections*2, 16)
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.MaxIdleConns, tr.MaxIdleConnsPerHost, tr.MaxConnsPerHost = pool, pool, pool
	tr.DisableCompression = true
	return &http.Client{
		Transport: tr,
		Timeout:   20 * time.Second,
	}
}

func allowedURL(raw, fixtureHost string) bool {
	if len(raw) > 4096 {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.Host == "" {
		return false
	}
	if fixtureHost != "" {
		return u.Host == fixtureHost
	}
	h := strings.ToLower(u.Host)
	return h == "fast.com" || strings.HasSuffix(h, ".fast.com") || strings.HasSuffix(h, ".nflxvideo.net")
}

func cleanLabel(s string) string {
	var b strings.Builder
	for _, r := range s {
		if b.Len() >= 120 {
			break
		}
		if unicode.IsPrint(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func fetchTargets(ctx context.Context, client *http.Client, endpoint, fixtureHost string) ([]string, []string, string, error) {
	if !allowedURL(endpoint, fixtureHost) {
		return nil, nil, "", fmt.Errorf("invalid discovery URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, nil, "", fmt.Errorf("build server request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, "", fmt.Errorf("could not reach speed-test servers: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, nil, "", fmt.Errorf("speed-test server returned status %d", resp.StatusCode)
	}

	var cr configResponse
	const limit = 256 << 10
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(body) > limit {
		return nil, nil, "", fmt.Errorf("invalid discovery response")
	}
	if err := json.Unmarshal(body, &cr); err != nil {
		return nil, nil, "", fmt.Errorf("could not parse server list: %w", err)
	}
	if len(cr.Targets) == 0 || len(cr.Targets) > 32 {
		return nil, nil, "", fmt.Errorf("no speed-test servers available")
	}

	urls := make([]string, len(cr.Targets))
	names := make([]string, len(cr.Targets))
	for i, t := range cr.Targets {
		if !allowedURL(t.URL, fixtureHost) {
			return nil, nil, "", fmt.Errorf("invalid transfer destination")
		}
		urls[i] = t.URL
		names[i] = cleanLabel(t.Name)
	}

	loc := cr.Client.Location
	region := strings.TrimSpace(loc.City)
	if loc.Country != "" {
		if region != "" {
			region += ", "
		}
		region += loc.Country
	}
	return urls, names, cleanLabel(region), nil
}

type byteCounter struct {
	n atomic.Uint64
}

func (c *byteCounter) add(n int) {
	if n > 0 {
		c.n.Add(uint64(n))
	}
}

func (c *byteCounter) load() uint64 {
	return c.n.Load()
}

type countingReader struct {
	r io.Reader
	c *byteCounter
}

func (cr *countingReader) Read(p []byte) (int, error) {
	n, err := cr.r.Read(p)
	if n > 0 {
		cr.c.add(n)
	}
	return n, err
}

func makeUploadPayload(size int) []byte {
	buf := make([]byte, size)
	// Fast non-crypto PRNG is enough to defeat transparent compression.
	rng := rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 0x9e3779b97f4a7c15))
	for i := 0; i < len(buf); i += 8 {
		v := rng.Uint64()
		for j := 0; j < 8 && i+j < len(buf); j++ {
			buf[i+j] = byte(v >> (j * 8))
		}
	}
	return buf
}

func runWorkers(ctx context.Context, client *http.Client, urls []string, connections int, duration time.Duration, live *byteCounter, payload []byte) (uint64, time.Duration, error) {
	start := time.Now()
	phaseCtx, cancel := context.WithTimeout(ctx, duration)
	defer cancel()

	var wg sync.WaitGroup
	var accepted atomic.Uint64
	var lastErr error
	var mu sync.Mutex
	for i := range connections {
		targetURL := urls[i%len(urls)]
		wg.Add(1)
		go func(u string) {
			defer wg.Done()
			buf := make([]byte, 32*1024)
			for phaseCtx.Err() == nil {
				n, err := transfer(phaseCtx, client, u, buf, payload, live)
				if err == nil && n > 0 {
					accepted.Add(n)
					continue
				}
				if err != nil {
					mu.Lock()
					lastErr = err
					mu.Unlock()
				}
				select {
				case <-phaseCtx.Done():
					return
				case <-time.After(150 * time.Millisecond):
				}
			}
		}(targetURL)
	}
	wg.Wait()
	elapsed := time.Since(start)
	if ctx.Err() != nil {
		return 0, elapsed, ctx.Err()
	}
	if accepted.Load() == 0 {
		if lastErr == nil {
			lastErr = fmt.Errorf("no valid transfer")
		}
		return 0, elapsed, lastErr
	}
	return accepted.Load(), elapsed, nil
}

func transfer(ctx context.Context, client *http.Client, url string, buf, payload []byte, live *byteCounter) (uint64, error) {
	method := http.MethodGet
	var body io.Reader
	var sent byteCounter
	if payload != nil {
		method = http.MethodPost
		body = &countingReader{bytes.NewReader(payload), &sent}
	}
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return 0, err
	}
	if payload != nil {
		req.ContentLength = int64(len(payload))
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, fmt.Errorf("transfer returned HTTP %d", resp.StatusCode)
	}
	if payload != nil {
		n := sent.load()
		if n != uint64(len(payload)) {
			return 0, fmt.Errorf("incomplete upload")
		}
		live.n.Add(n)
		// Consume ordinary short acknowledgements for keep-alive without
		// counting their bodies as transferred upload data.
		_, _ = io.CopyN(io.Discard, resp.Body, 64<<10)
		return n, nil
	}
	var received uint64
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			live.add(n)
			received += uint64(n)
		}
		if err != nil {
			// A 2xx body streamed up to our phase deadline is a valid sample;
			// a server-side truncation or parent cancellation isn't.
			if err == io.EOF || (ctx.Err() == context.DeadlineExceeded && received > 0) {
				return received, nil
			}
			return 0, err
		}
	}
}

// measureLatency probes HTTP header RTT without draining the response body.
func measureLatency(ctx context.Context, client *http.Client, url string) (float64, error) {
	if url == "" {
		return 0, fmt.Errorf("no target for latency probe")
	}

	probe := func() (float64, error) {
		pctx, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()

		req, err := http.NewRequestWithContext(pctx, http.MethodHead, url, nil)
		if err != nil {
			return 0, err
		}
		start := time.Now()
		resp, err := client.Do(req)
		if err != nil || resp.StatusCode == http.StatusMethodNotAllowed || resp.StatusCode == http.StatusNotImplemented {
			if resp != nil {
				resp.Body.Close()
			}
			req, err = http.NewRequestWithContext(pctx, http.MethodGet, url, nil)
			if err != nil {
				return 0, err
			}
			req.Header.Set("Range", "bytes=0-0")
			start = time.Now()
			resp, err = client.Do(req)
			if err != nil {
				return 0, err
			}
		}
		ms := float64(time.Since(start).Nanoseconds()) / 1e6
		resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return 0, fmt.Errorf("latency probe returned HTTP %d", resp.StatusCode)
		}
		return ms, nil
	}

	// Discard one warm-up probe so TLS handshake doesn't skew the median.
	if _, err := probe(); err != nil && ctx.Err() != nil {
		return 0, err
	}

	samples := make([]float64, 0, latencyProbeCount)
	for range latencyProbeCount {
		if ctx.Err() != nil {
			break
		}
		if ms, err := probe(); err == nil && ms >= 0 {
			samples = append(samples, ms)
		}
	}
	if len(samples) == 0 {
		return 0, fmt.Errorf("latency probe failed")
	}
	slices.Sort(samples)
	return samples[len(samples)/2], nil
}

// ProbeLatency measures lightweight TCP handshake RTT to well-known anycast
// resolvers without transferring payload data. Used by the bandwidth monitor.
func ProbeLatency(ctx context.Context) (float64, error) {
	dialer := net.Dialer{Timeout: 2500 * time.Millisecond}
	hosts := []string{"1.1.1.1:443", "8.8.8.8:443"}

	var samples []float64
	for _, addr := range hosts {
		for range 3 {
			if ctx.Err() != nil {
				return 0, ctx.Err()
			}
			start := time.Now()
			conn, err := dialer.DialContext(ctx, "tcp", addr)
			if err != nil {
				break
			}
			ms := float64(time.Since(start).Microseconds()) / 1000.0
			conn.Close()
			if ms > 0 {
				samples = append(samples, ms)
			}
		}
		if len(samples) > 0 {
			break
		}
	}
	if len(samples) == 0 {
		return 0, fmt.Errorf("network unreachable")
	}
	slices.Sort(samples)
	return samples[len(samples)/2], nil
}

// Run executes a full speed test with the given connections and phase duration.
func Run(ctx context.Context, p *Progress, connections int, duration time.Duration) {
	RunWithConfig(ctx, p, Config{
		Connections: connections,
		Duration:    duration,
	})
}

// RunWithConfig executes a speed test using cfg and streams progress to p.
func RunWithConfig(ctx context.Context, p *Progress, cfg Config) {
	if cfg.Connections <= 0 {
		cfg.Connections = DefaultConnections
	}
	cfg.Connections = min(cfg.Connections, 32)
	if cfg.Duration <= 0 {
		cfg.Duration = DefaultDuration
	}
	endpoint := cfg.ConfigURL
	if endpoint == "" {
		endpoint = fmt.Sprintf(defaultConfigURL, cfg.Connections)
	}

	client := newTransferClient(cfg.Connections)
	fixtureHost := ""
	if cfg.testClient != nil {
		copy := *cfg.testClient
		client = &copy
		if u, err := url.Parse(endpoint); err == nil {
			fixtureHost = u.Host
		}
	}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || req.Method != via[0].Method || !allowedURL(req.URL.String(), fixtureHost) {
			return fmt.Errorf("invalid redirect")
		}
		return nil
	}
	defer client.CloseIdleConnections()

	var (
		dlBytes, ulBytes uint64
		dlDur, ulDur     time.Duration
		dlPeak, ulPeak   float64
		ping             float64
		serverName       string
		runErr           error
	)

	defer func() {
		if ctx.Err() != nil {
			runErr = ctx.Err()
		}
		if runErr != nil {
			p.SetErr(runErr)
		}
		if runErr == nil {
			sendPhase(p, PhaseDone)
		}
		select {
		case p.Result <- Result{
			DownloadMbps: bytesToMbps(dlBytes, dlDur),
			UploadMbps:   bytesToMbps(ulBytes, ulDur),
			PingMs:       ping,
			DownloadPeak: dlPeak,
			UploadPeak:   ulPeak,
			Server:       serverName,
			Err:          runErr,
		}:
		default:
		}
	}()

	sendPhase(p, PhaseFinding)
	urls, names, region, err := fetchTargets(ctx, client, endpoint, fixtureHost)
	if err != nil {
		runErr = err
		return
	}
	if region != "" {
		serverName = region
	} else if len(names) > 0 {
		serverName = names[0]
	}
	p.SetServerName(serverName)

	sendPhase(p, PhaseConnected)
	if !cfg.SkipPause {
		select {
		case <-time.After(connectedPause):
		case <-ctx.Done():
			return
		}
	}

	sendPhase(p, PhaseDownload)
	dlBytes, dlPeak, dlDur, runErr = runTimedPhase(ctx, client, urls, cfg.Connections, cfg.Duration, nil, p, PhaseDownload)
	if runErr != nil {
		runErr = fmt.Errorf("download: %w", runErr)
		return
	}

	sendPhase(p, PhaseUpload)
	payload := makeUploadPayload(uploadChunkSize)
	ulBytes, ulPeak, ulDur, runErr = runTimedPhase(ctx, client, urls, cfg.Connections, cfg.Duration, payload, p, PhaseUpload)
	if runErr != nil {
		runErr = fmt.Errorf("upload: %w", runErr)
		return
	}

	sendPhase(p, PhaseLatency)
	ping, runErr = measureLatency(ctx, client, urls[0])
}

func runTimedPhase(
	ctx context.Context,
	client *http.Client,
	urls []string,
	connections int,
	duration time.Duration,
	payload []byte,
	p *Progress,
	ph Phase,
) (uint64, float64, time.Duration, error) {
	c := &byteCounter{}
	sctx, cancel := context.WithCancel(ctx)
	peakCh := make(chan float64, 1)

	go func() {
		peakCh <- sampleLoop(sctx, c, p.Samples, ph)
	}()

	n, elapsed, err := runWorkers(ctx, client, urls, connections, duration, c, payload)
	cancel()

	peak := <-peakCh
	return n, peak, elapsed, err
}

func sampleLoop(ctx context.Context, c *byteCounter, live chan<- Sample, ph Phase) float64 {
	ticker := time.NewTicker(sampleInterval)
	defer ticker.Stop()

	var (
		last  uint64
		lastT = time.Now()
		peak  float64
	)

	for {
		select {
		case <-ctx.Done():
			return peak
		case now := <-ticker.C:
			cur := c.load()
			dt := now.Sub(lastT).Seconds()
			var rate float64
			if dt > 0 && cur >= last {
				rate = float64(cur-last) / dt
			}
			last, lastT = cur, now

			if mbps := BytesPerSecToMbps(rate); mbps > peak {
				peak = mbps
			}
			sendSample(live, Sample{Phase: ph, Bytes: cur, Rate: rate, At: now})
		}
	}
}

func sendPhase(p *Progress, ph Phase) {
	select {
	case p.Phases <- ph:
	default:
	}
}

func sendSample(ch chan<- Sample, s Sample) bool {
	select {
	case ch <- s:
		return true
	default:
		return false
	}
}

func bytesToMbps(n uint64, d time.Duration) float64 {
	if d <= 0 || n == 0 {
		return 0
	}
	return BytesPerSecToMbps(float64(n) / d.Seconds())
}

// BytesPerSecToMbps converts bytes/sec to megabits/sec.
func BytesPerSecToMbps(bps float64) float64 {
	return (bps * 8) / 1_000_000
}
