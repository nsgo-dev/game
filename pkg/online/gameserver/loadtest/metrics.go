package loadtest

import (
	"bufio"
	"cmp"
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

type histogramBucket struct {
	le    float64 // math.Inf(1) for "+Inf"
	count uint64
}

type parsedMatchMetrics struct {
	buckets     []histogramBucket
	tickSum     float64
	tickCount   uint64
	overruns    uint64
	missedTicks uint64
}

// ParseMetrics parses Prometheus text exposition output from a gameserver.Health
// /metrics endpoint into a ServerMetricsSample. Unrecognized series are ignored
// so game-specific collectors never break scraping.
func ParseMetrics(r io.Reader) (ServerMetricsSample, error) {
	var sample ServerMetricsSample
	matches := make(map[string]*parsedMatchMetrics)
	getMatch := func(name string) *parsedMatchMetrics {
		m := matches[name]
		if m == nil {
			m = &parsedMatchMetrics{}
			matches[name] = m
		}
		return m
	}

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, labels, val, ok := parsePromLine(line)
		if !ok {
			continue
		}
		switch name {
		case "nsgo_server_peers":
			sample.Peers = floatToNonNegInt(val)
		case "nsgo_server_rooms":
			sample.Rooms = floatToNonNegInt(val)
		case "nsgo_server_tick_duration_seconds":
			sample.TickDuration = secondsToDuration(val)
		case "nsgo_server_bytes_in_total":
			sample.BytesIn = floatToUint64(val)
		case "nsgo_server_bytes_out_total":
			sample.BytesOut = floatToUint64(val)
		case "nsgo_server_guard_packets_total":
			sample.GuardPackets += floatToUint64(val)
		case "nsgo_server_guard_bytes_total":
			sample.GuardBytes += floatToUint64(val)
		case "nsgo_server_guard_dropped_total":
			sample.GuardDropped += floatToUint64(val)
		case "nsgo_server_guard_violations_total":
			sample.GuardViolations += floatToUint64(val)
		case "nsgo_net_inbox_unreliable_dropped_total":
			sample.InboxUnreliableDropped += floatToUint64(val)
		case "nsgo_net_inbox_reliable_refused_total":
			sample.InboxReliableRefused += floatToUint64(val)
		case "nsgo_net_inbox_reliable_warnings_total":
			sample.InboxReliableWarnings += floatToUint64(val)
		case "nsgo_server_match_tick_seconds_bucket":
			matchName := labels["match"]
			leStr, hasLE := labels["le"]
			if matchName == "" || !hasLE {
				continue
			}
			le, err := parseBound(leStr)
			if err != nil {
				continue
			}
			m := getMatch(matchName)
			m.buckets = append(m.buckets, histogramBucket{le: le, count: floatToUint64(val)})
		case "nsgo_server_match_tick_seconds_sum":
			if matchName := labels["match"]; matchName != "" {
				getMatch(matchName).tickSum = val
			}
		case "nsgo_server_match_tick_seconds_count":
			if matchName := labels["match"]; matchName != "" {
				getMatch(matchName).tickCount = floatToUint64(val)
			}
		case "nsgo_server_match_overruns_total":
			if matchName := labels["match"]; matchName != "" {
				getMatch(matchName).overruns = floatToUint64(val)
			}
		case "nsgo_server_match_missed_ticks_total":
			if matchName := labels["match"]; matchName != "" {
				getMatch(matchName).missedTicks = floatToUint64(val)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return ServerMetricsSample{}, err
	}

	if len(matches) > 0 {
		sample.Matches = make([]MatchMetricsSample, 0, len(matches))
		for name, m := range matches {
			ms := MatchMetricsSample{
				Match:       name,
				TickCount:   m.tickCount,
				Overruns:    m.overruns,
				MissedTicks: m.missedTicks,
			}
			if m.tickCount > 0 {
				ms.TickMean = secondsToDuration(m.tickSum / float64(m.tickCount))
				ms.TickP95 = secondsToDuration(histogramQuantile(0.95, m.buckets))
				ms.TickP99 = secondsToDuration(histogramQuantile(0.99, m.buckets))
			}
			sample.Matches = append(sample.Matches, ms)
		}
		slices.SortFunc(sample.Matches, func(a, b MatchMetricsSample) int {
			return cmp.Compare(a.Match, b.Match)
		})
	}
	return sample, nil
}

func scrapeMetrics(ctx context.Context, client *http.Client, rawURL string) (ServerMetricsSample, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return ServerMetricsSample{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return ServerMetricsSample{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return ServerMetricsSample{}, fmt.Errorf("metrics HTTP %d", resp.StatusCode)
	}
	return ParseMetrics(resp.Body)
}

func parsePromLine(line string) (name string, labels map[string]string, val float64, ok bool) {
	var rest string
	if idx := strings.IndexByte(line, '{'); idx >= 0 {
		name = strings.TrimSpace(line[:idx])
		end := findClosingBrace(line, idx+1)
		if end < 0 {
			return "", nil, 0, false
		}
		labels = parsePromLabels(line[idx+1 : end])
		rest = strings.TrimSpace(line[end+1:])
	} else {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return "", nil, 0, false
		}
		name = fields[0]
		rest = fields[1]
	}
	if name == "" || rest == "" {
		return "", nil, 0, false
	}
	valToken := strings.Fields(rest)[0]
	v, err := strconv.ParseFloat(valToken, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return "", nil, 0, false
	}
	return name, labels, v, true
}

func findClosingBrace(s string, start int) int {
	inQuote := false
	escaped := false
	for i := start; i < len(s); i++ {
		c := s[i]
		if escaped {
			escaped = false
			continue
		}
		if inQuote {
			if c == '\\' {
				escaped = true
			} else if c == '"' {
				inQuote = false
			}
			continue
		}
		if c == '"' {
			inQuote = true
		} else if c == '}' {
			return i
		}
	}
	return -1
}

func parsePromLabels(s string) map[string]string {
	out := make(map[string]string)
	i := 0
	for i < len(s) {
		for i < len(s) && (s[i] == ',' || s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) {
			break
		}
		eq := strings.IndexByte(s[i:], '=')
		if eq < 0 {
			break
		}
		key := strings.TrimSpace(s[i : i+eq])
		i += eq + 1
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) || s[i] != '"' {
			break
		}
		i++
		var val strings.Builder
		for i < len(s) && s[i] != '"' {
			if s[i] == '\\' && i+1 < len(s) {
				i++
				switch s[i] {
				case 'n':
					val.WriteByte('\n')
				case '\\':
					val.WriteByte('\\')
				case '"':
					val.WriteByte('"')
				default:
					val.WriteByte(s[i])
				}
			} else {
				val.WriteByte(s[i])
			}
			i++
		}
		if i < len(s) && s[i] == '"' {
			i++
		}
		out[key] = val.String()
	}
	return out
}

func parseBound(s string) (float64, error) {
	if s == "+Inf" || s == "Inf" {
		return math.Inf(1), nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, -1) {
		return 0, fmt.Errorf("invalid histogram bound %q", s)
	}
	return v, nil
}

func histogramQuantile(q float64, raw []histogramBucket) float64 {
	if len(raw) == 0 {
		return 0
	}
	buckets := slices.Clone(raw)
	slices.SortFunc(buckets, func(a, b histogramBucket) int {
		return cmp.Compare(a.le, b.le)
	})
	total := buckets[len(buckets)-1].count
	if total == 0 {
		return 0
	}
	rank := q * float64(total)
	var prevUpper float64
	var prevCount uint64
	for i, b := range buckets {
		if float64(b.count) >= rank {
			if math.IsInf(b.le, 1) {
				if i > 0 {
					return buckets[i-1].le
				}
				return 0
			}
			if b.count <= prevCount {
				return b.le
			}
			delta := b.count - prevCount
			frac := (rank - float64(prevCount)) / float64(delta)
			if frac < 0 {
				frac = 0
			}
			if frac > 1 {
				frac = 1
			}
			return prevUpper + (b.le-prevUpper)*frac
		}
		if !math.IsInf(b.le, 1) {
			prevUpper = b.le
		}
		prevCount = b.count
	}
	for i := len(buckets) - 1; i >= 0; i-- {
		if !math.IsInf(buckets[i].le, 1) {
			return buckets[i].le
		}
	}
	return 0
}

func secondsToDuration(sec float64) time.Duration {
	if sec <= 0 || math.IsNaN(sec) || math.IsInf(sec, 0) {
		return 0
	}
	return time.Duration(math.Round(sec * float64(time.Second)))
}

func floatToUint64(v float64) uint64 {
	if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return uint64(math.Round(v))
}

func floatToNonNegInt(v float64) int {
	if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	r := math.Round(v)
	if r >= float64(math.MaxInt) {
		return math.MaxInt
	}
	return int(r)
}
