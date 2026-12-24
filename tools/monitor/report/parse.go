// Package report turns two scrapes of kaikid's metrics into a report of what
// it did in between.
package report

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var errScrape = errors.New("scrape kaikid")

// Snapshot holds the value of every series at one moment.
type Snapshot map[series]float64

type series struct{ name, labels string }

// Parse reads the Prometheus text format as internal/metrics writes it.
func Parse(text string) Snapshot {
	out := Snapshot{}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		cut := strings.LastIndexByte(line, ' ')
		if cut < 0 || strings.HasPrefix(line, "#") {
			continue
		}
		v, err := strconv.ParseFloat(line[cut+1:], 64)
		if err != nil {
			continue
		}
		name, labels, _ := strings.Cut(line[:cut], "{")
		out[series{name, strings.TrimSuffix(labels, "}")}] = v
	}
	return out
}

func (s series) label(name string) string {
	m := regexp.MustCompile(`(?:^|,)` + name + `="((?:[^"\\]|\\.)*)"`).FindStringSubmatch(s.labels)
	if m == nil {
		return ""
	}
	return m[1]
}

// Scrape reads the metrics kaikid serves on a Unix socket.
func Scrape(ctx context.Context, sock string) (Snapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	client := &http.Client{Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "unix", sock)
		},
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://kaikid/metrics", nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: %s", errScrape, resp.Status)
	}
	return Parse(string(body)), nil
}
