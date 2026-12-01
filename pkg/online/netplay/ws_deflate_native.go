//go:build !js

package netplay

import (
	"errors"
	"fmt"
	"strconv"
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

// parseWSExtensions parses one or more Sec-WebSocket-Extensions header values into comma-separated extension elements with semicolon-separated parameters (RFC 6455 §9.1 / RFC 7692 §7.1).
func parseWSExtensions(headers []string) ([]wsExtElement, error) {
	var out []wsExtElement
	for _, hdr := range headers {
		if strings.TrimSpace(hdr) == "" {
			continue
		}
		for part := range strings.SplitSeq(hdr, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			segs := strings.Split(part, ";")
			name := strings.TrimSpace(segs[0])
			if name == "" {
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
					if k == "" || v == "" {
						return nil, errors.New("net: malformed Sec-WebSocket-Extensions parameter")
					}
					if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
						v = v[1 : len(v)-1]
					}
					elem.params = append(elem.params, wsExtParam{key: strings.ToLower(k), val: v, hasValue: true})
				} else {
					elem.params = append(elem.params, wsExtParam{key: strings.ToLower(rawParam)})
				}
			}
			out = append(out, elem)
		}
	}
	return out, nil
}

// parseWindowBits parses an RFC 7692 §7.1.2 window-bits integer in [8, 15] without leading zeros.
func parseWindowBits(s string) (int, bool) {
	if s == "" || (len(s) > 1 && s[0] == '0') {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 8 || n > 15 {
		return 0, false
	}
	return n, true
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
			if !p.hasValue {
				return false, errors.New("net: websocket client_max_window_bits requires a value")
			}
			bits, valid := parseWindowBits(p.val)
			if !valid || bits != 15 {
				return false, fmt.Errorf("net: websocket unsupported client_max_window_bits %q", p.val)
			}
		default:
			return false, fmt.Errorf("net: websocket unknown permessage-deflate parameter %q", p.key)
		}
	}
	if !sawServerNoContext {
		return false, errors.New("net: websocket server omitted requested server_no_context_takeover")
	}
	return true, nil
}
