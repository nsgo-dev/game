package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	transcriptMaxEntryBytes = 16 << 10
	transcriptMaxTotalBytes = 256 << 10
	redactedPlaceholder     = "[REDACTED]"
)

// TranscriptEntry records one turn message, tool call, tool result, or error inside a trial transcript.
type TranscriptEntry struct {
	Turn       int    `json:"turn"`
	Kind       string `json:"kind"` // "assistant", "tool_call", "tool_result", "error"
	ToolCallID string `json:"tool_call_id,omitempty"`
	ToolName   string `json:"tool_name,omitempty"`
	Arguments  string `json:"arguments,omitempty"`
	Result     string `json:"result,omitempty"`
	IsError    bool   `json:"is_error,omitempty"`
	Text       string `json:"text,omitempty"`
}

// Transcript captures a trial's tool calls, tool results, and command output with secrets scrubbed.
type Transcript struct {
	TaskID        string            `json:"task_id"`
	Trial         int               `json:"trial"`
	Mode          string            `json:"mode"`
	Provider      string            `json:"provider,omitempty"`
	Model         string            `json:"model,omitempty"`
	Score         int               `json:"score"`
	Passed        bool              `json:"passed"`
	AgentTimedOut bool              `json:"agent_timed_out,omitempty"`
	AgentError    string            `json:"agent_error,omitempty"`
	Criteria      []CriterionResult `json:"criteria,omitempty"`
	Entries       []TranscriptEntry `json:"entries,omitempty"`
	CommandOutput string            `json:"command_output,omitempty"`
	Truncated     bool              `json:"truncated,omitempty"`
}

// WriteJSON writes t as deterministic indented JSON to path.
func (t Transcript) WriteJSON(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create transcript directory: %w", err)
	}
	data, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal transcript JSON: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write transcript %s: %w", path, err)
	}
	return nil
}

type transcriptBuilder struct {
	transcript Transcript
	secrets    []string
	totalBytes int
}

func newTranscriptBuilder(taskID string, trial int, mode, provider, model string, secrets []string) *transcriptBuilder {
	return &transcriptBuilder{
		transcript: Transcript{
			TaskID:   taskID,
			Trial:    trial,
			Mode:     mode,
			Provider: provider,
			Model:    model,
		},
		secrets: normalizeSecrets(secrets),
	}
}

func (b *transcriptBuilder) addEntry(entry TranscriptEntry) {
	if b == nil {
		return
	}
	entry.Text = truncateUTF8(scrubSecrets(entry.Text, b.secrets), transcriptMaxEntryBytes)
	entry.Arguments = truncateUTF8(scrubSecrets(entry.Arguments, b.secrets), transcriptMaxEntryBytes)
	entry.Result = truncateUTF8(scrubSecrets(entry.Result, b.secrets), transcriptMaxEntryBytes)

	size := len(entry.Text) + len(entry.Arguments) + len(entry.Result) + len(entry.ToolName) + len(entry.ToolCallID) + 32
	if b.totalBytes+size > transcriptMaxTotalBytes {
		b.transcript.Truncated = true
		return
	}
	b.totalBytes += size
	b.transcript.Entries = append(b.transcript.Entries, entry)
}

func (b *transcriptBuilder) build() *Transcript {
	if b == nil {
		return nil
	}
	cp := b.transcript
	return &cp
}

var secretPatterns = []*regexp.Regexp{
	// PEM private key blocks.
	regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`),
	// Anthropic API keys.
	regexp.MustCompile(`sk-ant-[A-Za-z0-9_-]{10,}`),
	// OpenAI API keys (standard, project, service account).
	regexp.MustCompile(`sk-(?:proj-|svcacct-)?[A-Za-z0-9_-]{20,}`),
	// GitHub personal access tokens, OAuth, installation, refresh, and fine-grained tokens.
	regexp.MustCompile(`(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9_]{20,}`),
	regexp.MustCompile(`github_pat_[A-Za-z0-9_]{20,}`),
	// Bearer authorization headers and inline bearer tokens.
	regexp.MustCompile(`(?i)\b(bearer\s+)[A-Za-z0-9._~+/=-]{12,}`),
	// Basic authorization headers.
	regexp.MustCompile(`(?i)\b(authorization\s*:\s*basic\s+)[A-Za-z0-9._~+/=-]{8,}`),
	// Explicit API key HTTP headers.
	regexp.MustCompile(`(?i)\b(x-api-key\s*:\s*)\S+`),
}

// scrubSecrets replaces exact known secret values and common credential patterns with [REDACTED].
func scrubSecrets(text string, knownSecrets []string) string {
	if text == "" {
		return ""
	}
	out := text
	for _, secret := range normalizeSecrets(knownSecrets) {
		out = strings.ReplaceAll(out, secret, redactedPlaceholder)
	}
	for i, re := range secretPatterns {
		if i >= 5 {
			out = re.ReplaceAllString(out, "${1}"+redactedPlaceholder)
			continue
		}
		out = re.ReplaceAllString(out, redactedPlaceholder)
	}
	return out
}

func normalizeSecrets(secrets []string) []string {
	seen := make(map[string]bool, len(secrets))
	out := make([]string, 0, len(secrets))
	for _, raw := range secrets {
		s := strings.TrimSpace(raw)
		if len(s) < 6 || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	// Replace longer secrets first so a shorter substring does not partially mask a longer token.
	slices.SortFunc(out, func(a, b string) int {
		if len(a) != len(b) {
			return cmp.Compare(len(b), len(a))
		}
		return cmp.Compare(a, b)
	})
	return out
}

func collectKnownSecrets(apiKey string, getenv func(string) string) []string {
	var secrets []string
	if strings.TrimSpace(apiKey) != "" {
		secrets = append(secrets, apiKey)
	}
	if getenv != nil {
		for k := range scrubbedAgentEnvKeys {
			if v := strings.TrimSpace(getenv(k)); v != "" {
				secrets = append(secrets, v)
			}
		}
		return normalizeSecrets(secrets)
	}
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || strings.TrimSpace(v) == "" {
			continue
		}
		upper := strings.ToUpper(k)
		if scrubbedAgentEnvKeys[k] ||
			(len(v) >= 8 && (strings.HasSuffix(upper, "_TOKEN") ||
				strings.HasSuffix(upper, "_API_KEY") ||
				strings.HasSuffix(upper, "_SECRET") ||
				strings.HasSuffix(upper, "_PASSWORD"))) {
			secrets = append(secrets, v)
		}
	}
	return normalizeSecrets(secrets)
}

func truncateUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "\n... [truncated]"
}
