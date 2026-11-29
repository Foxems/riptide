package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestBytesPerSecToMbps(t *testing.T) {
	if got := BytesPerSecToMbps(125_000); got != 1.0 {
		t.Fatalf("got %v, want 1.0", got)
	}
	if got := bytesToMbps(1_250_000, time.Second); got != 10.0 {
		t.Fatalf("got %v, want 10.0", got)
	}
	if got := bytesToMbps(1000, 0); got != 0 {
		t.Fatalf("zero duration should yield 0, got %v", got)
	}
}

func TestCountingReader(t *testing.T) {
	data := make([]byte, 4096)
	c := &byteCounter{}
	cr := &countingReader{r: bytes.NewReader(data), c: c}
	n, err := io.Copy(io.Discard, cr)
	if err != nil {
		t.Fatal(err)
	}
	if n != 4096 || c.load() != 4096 {
		t.Fatalf("copied=%d counter=%d, want 4096", n, c.load())
	}
}

func TestRunWithConfigLocalServer(t *testing.T) {
	payload := bytes.Repeat([]byte("a"), 64*1024)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/config":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"client": map[string]any{
					"location": map[string]string{"city": "Prague", "country": "CZ"},
				},
				"targets": []map[string]string{
					{"url": "https://" + r.Host + "/transfer", "name": "local-1"},
				},
			})
		case "/transfer":
			switch r.Method {
			case http.MethodHead:
				time.Sleep(2 * time.Millisecond)
				w.WriteHeader(http.StatusOK)
			case http.MethodPost:
				_, _ = io.Copy(io.Discard, r.Body)
				w.WriteHeader(http.StatusOK)
			default:
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(payload)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := NewProgress()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	go RunWithConfig(ctx, p, Config{
		Connections: 2,
		Duration:    250 * time.Millisecond,
		ConfigURL:   srv.URL + "/config",
		testClient:  srv.Client(),
		SkipPause:   true,
	})

	var phases []Phase
	var sampleCount int
	var res Result
	done := false

	for !done {
		select {
		case ph := <-p.Phases:
			phases = append(phases, ph)
		case <-p.Samples:
			sampleCount++
		case r := <-p.Result:
			res = r
			done = true
		case <-ctx.Done():
			t.Fatal("timed out waiting for speed test result")
		}
	}

	if res.Err != nil {
		t.Fatalf("unexpected error: %v", res.Err)
	}
	if res.Server != "Prague, CZ" {
		t.Fatalf("server = %q, want %q", res.Server, "Prague, CZ")
	}
	if res.DownloadMbps <= 0 {
		t.Fatalf("expected positive download speed, got %v", res.DownloadMbps)
	}
	if res.UploadMbps <= 0 {
		t.Fatalf("expected positive upload speed, got %v", res.UploadMbps)
	}
	if res.PingMs <= 0 {
		t.Fatalf("expected positive ping, got %v", res.PingMs)
	}
	if sampleCount == 0 {
		t.Fatal("expected live samples to be emitted")
	}
	if len(phases) < 4 {
		t.Fatalf("expected phase transitions, got %v", phases)
	}
}

func TestRunWithConfigDiscoveryError(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	p := NewProgress()
	RunWithConfig(context.Background(), p, Config{
		Connections: 1,
		Duration:    100 * time.Millisecond,
		ConfigURL:   srv.URL,
		testClient:  srv.Client(),
		SkipPause:   true,
	})

	res := <-p.Result
	if res.Err == nil || p.GetErr() == nil {
		t.Fatal("expected error from failing discovery endpoint")
	}
}

func TestRunWithConfigCancel(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(80 * time.Millisecond)
		cancel()
	}()

	p := NewProgress()
	RunWithConfig(ctx, p, Config{
		Connections: 1,
		Duration:    5 * time.Second,
		ConfigURL:   srv.URL,
		testClient:  srv.Client(),
		SkipPause:   true,
	})

	res := <-p.Result
	if !errors.Is(res.Err, context.Canceled) {
		t.Fatal("expected context cancellation error")
	}
}

func TestRejectedTransfers(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodHead} {
		t.Run(method, func(t *testing.T) {
			var rejects atomic.Int32
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/config" {
					fmt.Fprintf(w, `{"targets":[{"url":"https://%s/test"}]}`, r.Host)
					return
				}
				if r.Method == method {
					rejects.Add(1)
					http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
					return
				}
				_, _ = io.Copy(io.Discard, r.Body)
				_, _ = io.WriteString(w, "data")
			}))
			defer srv.Close()
			p := NewProgress()
			RunWithConfig(context.Background(), p, Config{Connections: 1, Duration: 320 * time.Millisecond, ConfigURL: srv.URL + "/config", SkipPause: true, testClient: srv.Client()})
			r := <-p.Result
			if r.Err == nil || rejects.Load() == 0 {
				t.Fatalf("unexpected result: %+v", r)
			}
			if method != http.MethodHead && rejects.Load() > 4 {
				t.Fatalf("unbounded retry: %d requests", rejects.Load())
			}
			if method == http.MethodPost && r.UploadMbps != 0 || method == http.MethodGet && r.DownloadMbps != 0 {
				t.Fatalf("counted an HTTP error: %+v", r)
			}
		})
	}
}

func TestDeadlineWhileStreaming(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, strings.Repeat("x", 4096))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	n, _, err := runWorkers(context.Background(), srv.Client(), []string{srv.URL}, 1, 400*time.Millisecond, &byteCounter{}, nil)
	if err != nil || n != 4096 {
		t.Fatalf("valid timed stream: bytes=%d err=%v", n, err)
	}
}

func TestDiscoveryPolicy(t *testing.T) {
	for _, raw := range []string{"http://api.fast.com/x", "https://example.org/test", "https://localhost/test", strings.Repeat("a", 4100)} {
		if allowedURL(raw, "") {
			t.Errorf("accepted %q", raw[:min(len(raw), 80)])
		}
	}
	if !allowedURL("https://edge.oca.nflxvideo.net/test", "") {
		t.Fatal("valid CDN target rejected")
	}
	for _, kind := range []string{"size", "count", "redirect"} {
		t.Run(kind, func(t *testing.T) {
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch kind {
				case "size":
					_, _ = io.WriteString(w, strings.Repeat(" ", 256<<10)+`{}`)
				case "count":
					targets := make([]target, 33)
					for i := range targets {
						targets[i].URL = "https://" + r.Host
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"targets": targets})
				case "redirect":
					http.Redirect(w, r, "http://"+r.Host+"/", http.StatusFound)
				}
			}))
			defer srv.Close()
			p := NewProgress()
			RunWithConfig(context.Background(), p, Config{testClient: srv.Client(), ConfigURL: srv.URL})
			if r := <-p.Result; r.Err == nil {
				t.Fatalf("accepted %s", kind)
			}
		})
	}
}
