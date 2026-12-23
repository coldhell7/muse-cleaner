package doctor

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/dalroot/muse-cleaner/pkg/proxy"
)

// EndpointResult holds the connectivity check result for a single Meta/Muse URL.
// Class: "ok" (reachable), "flagged" (reachable but notable, e.g. 405),
// "fail" (blocked/unreachable, incl. 403/451 and block-page markers).
type EndpointResult struct {
	URL        string
	StatusCode int
	Latency    time.Duration
	Error      string
	Class      string
	Note       string
}

// DefaultEndpoints are the hosts Muse needs.
var DefaultEndpoints = []string{
	"https://muse.ai",
	"https://auth.meta.com",
	"https://auth.muse.ai",
	"https://api.meta.ai/metaconfig/exposure",
	"https://agent.meta.ai",
	"https://hatch-api.meta.ai",
}

// blockMarkers are substrings that mark a geo-block / refusal page body.
var blockMarkers = []string{
	"not available in your region",
	"not available in your country",
	"unsupported region",
	"service is not available",
	"access denied",
}

// ProbeEndpoints probes all endpoints in parallel through proxyURL. An
// invalid proxy fails every probe; it never falls back to a direct probe.
func ProbeEndpoints(endpoints []string, proxyURL string) []EndpointResult {
	transport, err := proxy.HTTPTransportForProxy(proxyURL)
	if err != nil {
		results := make([]EndpointResult, len(endpoints))
		for i, ep := range endpoints {
			results[i] = EndpointResult{URL: ep, Error: err.Error(), Class: "fail"}
		}
		return results
	}
	return probeEndpointsWithTransport(endpoints, transport)
}

// ProbeEndpointsDirect probes all endpoints directly, without a proxy. Only
// for explicit --allow-direct opt-ins; probes leave from the real IP.
func ProbeEndpointsDirect(endpoints []string) []EndpointResult {
	return probeEndpointsWithTransport(endpoints, proxy.DirectTransport())
}

func probeEndpointsWithTransport(endpoints []string, transport *http.Transport) []EndpointResult {
	results := make([]EndpointResult, len(endpoints))
	var wg sync.WaitGroup
	for i, ep := range endpoints {
		wg.Add(1)
		go func(idx int, target string) {
			defer wg.Done()
			results[idx] = probeWithTransport(target, transport)
		}(i, ep)
	}
	wg.Wait()
	return results
}

// ProbeEndpoint checks HTTP reachability and latency to a target URL
// through proxyURL. An invalid proxy fails the probe; never direct.
func ProbeEndpoint(targetURL string, proxyURL string) EndpointResult {
	transport, err := proxy.HTTPTransportForProxy(proxyURL)
	if err != nil {
		return EndpointResult{URL: targetURL, Error: err.Error(), Class: "fail"}
	}
	return probeWithTransport(targetURL, transport)
}

func probeWithTransport(targetURL string, transport *http.Transport) EndpointResult {
	client := &http.Client{
		Timeout:   6 * time.Second,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	method := http.MethodHead
	if targetURL == "https://muse.ai" {
		method = http.MethodGet // body needed for block-page detection
	}
	start := time.Now()
	req, err := http.NewRequest(method, targetURL, nil)
	if err != nil {
		return EndpointResult{URL: targetURL, Error: err.Error(), Class: "fail"}
	}
	req.Header.Set("User-Agent", "MuseCleaner-Doctor/0.6")
	resp, err := client.Do(req)
	latency := time.Since(start)
	if err != nil {
		return EndpointResult{URL: targetURL, Latency: latency, Error: err.Error(), Class: "fail"}
	}
	defer resp.Body.Close()
	res := EndpointResult{URL: targetURL, StatusCode: resp.StatusCode, Latency: latency}
	switch {
	case resp.StatusCode == 451:
		res.Class = "fail"
		res.Note = "blocked response (451)"
	case resp.StatusCode == 403:
		res.Class = "flagged"
		res.Note = "reachable; access/auth restricted (403)"
	case resp.StatusCode == 405:
		res.Class = "flagged"
		res.Note = "reachable; method not allowed on this endpoint"
	case resp.StatusCode >= 200 && resp.StatusCode < 400:
		res.Class = "ok"
	default:
		res.Class = "flagged"
		res.Note = fmt.Sprintf("unexpected status %d", resp.StatusCode)
	}
	if method == http.MethodGet {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		lower := strings.ToLower(string(body))
		for _, marker := range blockMarkers {
			if strings.Contains(lower, marker) {
				res.Class = "fail"
				res.Note = "block-page marker in body: " + marker
				break
			}
		}
	}
	return res
}
