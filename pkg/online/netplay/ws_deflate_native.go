//go:build !js

package netplay

import (
	"errors"
	"fmt"
	"strings"
)

const (
	// wsPerMessageDeflateOffer is the RFC 7692 Sec-WebSocket-Extensions offer sent by native WebSocketTransport clients when DialOptions.Compression.Enabled is true. Both no_context_takeover parameters bound per-connection memory.
	wsPerMessageDeflateOffer = "permessage-deflate; client_no_context_takeover; server_no_context_takeover"
)

type wsExtElement struct {
	name   string
	params []wsExtParam
}

type wsExtParam struct {
	key      string
	val      string
	hasValue bool
}

// isHTTPToken reports whether s is a non-empty RFC 7230 tchar token (RFC 6455 §9.1 extension-token).
func isHTTPToken(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			continue
		}
		switch c {
		case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
			continue
		default:
			return false
		}
	}
	return true
}

// splitWSExtUnquoted splits s on sep outside double-quoted strings (honoring backslash escapes inside quotes). It returns an error if a quoted string is not closed.
func splitWSExtUnquoted(s string, sep byte) ([]string, error) {
	var parts []string
	start := 0
	inQuote := false
	escaped := false
	for i := range len(s) {
		c := s[i]
		if inQuote {
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == '"' {
				inQuote = false
			}
			continue
		}
		if c == '"' {
			inQuote = true
			continue
		}
		if c == sep {
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	if inQuote {
		return nil, errors.New("net: unclosed quote in Sec-WebSocket-Extensions header")
	}
	parts = append(parts, s[start:])
	return parts, nil
}

// parseWSExtParamValue parses an RFC 6455 §9.1 extension parameter value (either token or quoted-string).
func parseWSExtParamValue(v string) (string, error) {
	if v == "" {
		return "", errors.New("net: malformed Sec-WebSocket-Extensions parameter")
	}
	if v[0] != '"' {
		if !isHTTPToken(v) {
			return "", errors.New("net: malformed Sec-WebSocket-Extensions parameter value")
		}
		return v, nil
	}
	if len(v) < 2 {
		return "", errors.New("net: unclosed quote in Sec-WebSocket-Extensions parameter")
	}
	var out strings.Builder
	out.Grow(len(v) - 2)
	escaped := false
	closedAt := -1
	for i := 1; i < len(v); i++ {
		c := v[i]
		if escaped {
			out.WriteByte(c)
			escaped = false
			continue
		}
		if c == '\\' {
			escaped = true
			continue
		}
		if c == '"' {
			closedAt = i
			break
		}
		out.WriteByte(c)
	}
	if escaped || closedAt != len(v)-1 {
		return "", errors.New("net: malformed quoted Sec-WebSocket-Extensions parameter")
	}
	return out.String(), nil
}

// parseWSExtensions parses one or more Sec-WebSocket-Extensions header values into comma-separated extension elements with semicolon-separated parameters (RFC 6455 §9.1 / RFC 7692 §7.1).
func parseWSExtensions(headers []string) ([]wsExtElement, error) {
	var out []wsExtElement
	for _, hdr := range headers {
		if strings.TrimSpace(hdr) == "" {
			continue
		}
		parts, err := splitWSExtUnquoted(hdr, ',')
		if err != nil {
			return nil, err
		}
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			segs, err := splitWSExtUnquoted(part, ';')
			if err != nil {
				return nil, err
			}
			name := strings.TrimSpace(segs[0])
			if !isHTTPToken(name) {
				return nil, errors.New("net: malformed Sec-WebSocket-Extensions header")
			}
			elem := wsExtElement{name: name}
			for _, rawParam := range segs[1:] {
				rawParam = strings.TrimSpace(rawParam)
				if rawParam == "" {
					return nil, errors.New("net: empty Sec-WebSocket-Extensions parameter")
				}
				if k, v, ok := strings.Cut(rawParam, "="); ok {
					k = strings.TrimSpace(k)
					v = strings.TrimSpace(v)
					if !isHTTPToken(k) {
						return nil, errors.New("net: malformed Sec-WebSocket-Extensions parameter")
					}
					val, err := parseWSExtParamValue(v)
					if err != nil {
						return nil, err
					}
					elem.params = append(elem.params, wsExtParam{key: strings.ToLower(k), val: val, hasValue: true})
				} else {
					if !isHTTPToken(rawParam) {
						return nil, errors.New("net: malformed Sec-WebSocket-Extensions parameter")
					}
					elem.params = append(elem.params, wsExtParam{key: strings.ToLower(rawParam)})
				}
			}
			out = append(out, elem)
		}
	}
	return out, nil
}

// parseWindowBits parses an RFC 7692 §7.1.2 window-bits decimal integer in [8, 15] without sign or leading zeros.
func parseWindowBits(s string) (int, bool) {
	if len(s) == 1 && s[0] >= '8' && s[0] <= '9' {
		return int(s[0] - '0'), true
	}
	if len(s) == 2 && s[0] == '1' && s[1] >= '0' && s[1] <= '5' {
		return 10 + int(s[1]-'0'), true
	}
	return 0, false
}

// negotiateServerWSDeflate inspects the client's Sec-WebSocket-Extensions header values and returns the server's Sec-WebSocket-Extensions response header value when an RFC 7692 permessage-deflate offer can be accepted. It returns ("", false) when compression should not be enabled.
func negotiateServerWSDeflate(headers []string) (string, bool) {
	elems, err := parseWSExtensions(headers)
	if err != nil {
		return "", false
	}
	for _, elem := range elems {
		if elem.name != "permessage-deflate" {
			continue
		}
		seen := make(map[string]bool, len(elem.params))
		echoServerMaxBits := false
		ok := true
		for _, p := range elem.params {
			if seen[p.key] {
				ok = false
				break
			}
			seen[p.key] = true
			switch p.key {
			case "client_no_context_takeover", "server_no_context_takeover":
				if p.hasValue {
					ok = false
				}
			case "client_max_window_bits":
				if p.hasValue {
					if _, valid := parseWindowBits(p.val); !valid {
						ok = false
					}
				}
			case "server_max_window_bits":
				if !p.hasValue {
					ok = false
					break
				}
				bits, valid := parseWindowBits(p.val)
				// compress/flate always uses a 15-bit (32 KiB) LZ77 window, so the server can only satisfy server_max_window_bits=15.
				if !valid || bits != 15 {
					ok = false
					break
				}
				echoServerMaxBits = true
			default:
				ok = false
			}
			if !ok {
				break
			}
		}
		if !ok {
			continue
		}
		resp := "permessage-deflate; server_no_context_takeover; client_no_context_takeover"
		if echoServerMaxBits {
			resp += "; server_max_window_bits=15"
		}
		return resp, true
	}
	return "", false
}

// acceptClientWSDeflate validates the server's Sec-WebSocket-Extensions response headers against wsPerMessageDeflateOffer. It returns (false, nil) when the server declined compression, (true, nil) when permessage-deflate was negotiated, or an error on an invalid or unrequested extension response.
func acceptClientWSDeflate(offered bool, headers []string) (bool, error) {
	elems, err := parseWSExtensions(headers)
	if err != nil {
		return false, err
	}
	if len(elems) == 0 {
		return false, nil
	}
	if !offered {
		return false, fmt.Errorf("net: websocket server returned unrequested extension %q", elems[0].name)
	}
	if len(elems) != 1 || elems[0].name != "permessage-deflate" {
		return false, fmt.Errorf("net: websocket server returned unsupported extensions")
	}
	seen := make(map[string]bool, len(elems[0].params))
	sawServerNoContext := false
	for _, p := range elems[0].params {
		if seen[p.key] {
			return false, fmt.Errorf("net: websocket duplicate permessage-deflate parameter %q", p.key)
		}
		seen[p.key] = true
		switch p.key {
		case "server_no_context_takeover":
			if p.hasValue {
				return false, errors.New("net: websocket server_no_context_takeover must not carry a value")
			}
			sawServerNoContext = true
		case "client_no_context_takeover":
			if p.hasValue {
				return false, errors.New("net: websocket client_no_context_takeover must not carry a value")
			}
		case "server_max_window_bits":
			if !p.hasValue {
				return false, errors.New("net: websocket server_max_window_bits requires a value")
			}
			if _, valid := parseWindowBits(p.val); !valid {
				return false, fmt.Errorf("net: websocket invalid server_max_window_bits %q", p.val)
			}
		case "client_max_window_bits":
			// RFC 7692 §7.1.2.2: wsPerMessageDeflateOffer does not include client_max_window_bits, so the server MUST NOT include it in the response.
			return false, errors.New("net: websocket server returned unrequested client_max_window_bits")
		default:
			return false, fmt.Errorf("net: websocket unknown permessage-deflate parameter %q", p.key)
		}
	}
	if !sawServerNoContext {
		return false, errors.New("net: websocket server omitted requested server_no_context_takeover")
	}
	return true, nil
}
