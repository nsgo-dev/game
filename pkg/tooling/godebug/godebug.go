// Package godebug is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package godebug holds the pieces of running a game under the Go debugger: parsing Delve's listen announcement from nsgo dev -debug output and building the IDE attach configuration for it. Both game dev and the editor use it, so the configuration a CLI session prints and the one the editor copies or writes to .vscode/launch.json are the same.
package godebug

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// AttachConfigName is the name of the VS Code launch configuration, and the suggested GoLand Go Remote configuration, that attaches Delve to a running game.
const AttachConfigName = "Attach to game"

// listenPhrase starts Delve's announcement of its API server address: "API server listening at: 127.0.0.1:40000", printed on every build of nsgo dev -debug.
const listenPhrase = "API server listening at"

// ParseListenAddress extracts the host and port from Delve's listen announcement line. ok is false for any other line.
func ParseListenAddress(line string) (host string, port int, ok bool) {
	i := strings.Index(line, listenPhrase)
	if i < 0 {
		return "", 0, false
	}
	rest := strings.TrimSpace(line[i+len(listenPhrase):])
	rest = strings.TrimSpace(strings.TrimPrefix(rest, ":"))
	rest = strings.TrimRight(rest, ".,;\"'")
	address := rest
	if i := strings.IndexByte(rest, ' '); i >= 0 {
		address = rest[:i]
	}
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		return "", 0, false
	}
	port, err = strconv.Atoi(portText)
	if err != nil || port <= 0 {
		return "", 0, false
	}
	return host, port, true
}

// attachConfig is one VS Code launch configuration attaching the Go extension's Delve DAP adapter to a running debug server.
type attachConfig struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	Request      string `json:"request"`
	Mode         string `json:"mode"`
	DebugAdapter string `json:"debugAdapter"`
	Host         string `json:"host"`
	Port         int    `json:"port"`
}

// AttachConfig returns the attach configuration for the Delve server at host:port, named AttachConfigName. GoLand's equivalent is a Go Remote configuration with the same host and port.
func AttachConfig(host string, port int) attachConfig {
	return attachConfig{
		Name:         AttachConfigName,
		Type:         "go",
		Request:      "attach",
		Mode:         "remote",
		DebugAdapter: "dlv-dap",
		Host:         host,
		Port:         port,
	}
}

// AttachConfigJSON returns AttachConfig as an indented JSON object, ready to paste into a .vscode/launch.json configurations array.
func AttachConfigJSON(host string, port int) string {
	data, err := json.MarshalIndent(AttachConfig(host, port), "", "  ")
	if err != nil {
		return ""
	}
	return string(data)
}

// launchFile is the parts of a .vscode/launch.json UpsertVSCodeLaunchConfig reads and writes; any other top-level members are preserved.
type launchFile struct {
	Version        string           `json:"version"`
	Configurations []map[string]any `json:"configurations"`
}

// UpsertVSCodeLaunchConfig writes the AttachConfigName configuration for the Delve server at host:port into projectDir/.vscode/launch.json, creating .vscode and the file when they are missing and replacing the entry of the same name when one is there. Other configurations and top-level members are preserved. A launch.json with comments or trailing commas (VS Code allows them) cannot be parsed and is reported as an error rather than rewritten.
func UpsertVSCodeLaunchConfig(projectDir, host string, port int) error {
	if port <= 0 {
		return fmt.Errorf("godebug: no Delve port to write")
	}
	dir := filepath.Join(projectDir, ".vscode")
	path := filepath.Join(dir, "launch.json")

	file := launchFile{Version: "0.2.0"}
	other := map[string]json.RawMessage{}
	data, err := os.ReadFile(path)
	switch {
	case err != nil && !os.IsNotExist(err):
		return err
	case err == nil:
		if err := json.Unmarshal(data, &other); err != nil {
			return fmt.Errorf("godebug: parse %s: %w", path, err)
		}
		if v, ok := other["version"]; ok {
			if err := json.Unmarshal(v, &file.Version); err != nil {
				return fmt.Errorf("godebug: parse %s version: %w", path, err)
			}
			delete(other, "version")
		}
		if c, ok := other["configurations"]; ok {
			if err := json.Unmarshal(c, &file.Configurations); err != nil {
				return fmt.Errorf("godebug: parse %s configurations: %w", path, err)
			}
			delete(other, "configurations")
		}
	}

	attach, err := json.Marshal(AttachConfig(host, port))
	if err != nil {
		return err
	}
	var entry map[string]any
	if err := json.Unmarshal(attach, &entry); err != nil {
		return err
	}
	replaced := false
	for i, cfg := range file.Configurations {
		if cfg["name"] == AttachConfigName {
			file.Configurations[i] = entry
			replaced = true
			break
		}
	}
	if !replaced {
		file.Configurations = append(file.Configurations, entry)
	}

	// Write version and configurations first, then any other members, so the output is deterministic.
	var buf bytes.Buffer
	buf.WriteString("{\n")
	fmt.Fprintf(&buf, "  \"version\": %s", strconv.Quote(file.Version))
	buf.WriteString(",\n  \"configurations\": ")
	configs, err := json.MarshalIndent(file.Configurations, "  ", "  ")
	if err != nil {
		return err
	}
	buf.Write(configs)
	keys := make([]string, 0, len(other))
	for k := range other {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		v, err := json.MarshalIndent(json.RawMessage(other[k]), "  ", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintf(&buf, ",\n  %s: %s", strconv.Quote(k), v)
	}
	buf.WriteString("\n}\n")

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
