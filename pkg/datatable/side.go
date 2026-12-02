package datatable

import (
	"fmt"
	"strings"
)

// Side identifies which side of a game reads a data table column.
// The zero value (Both) means both client and server read the column.
type Side uint8

const (
	// Both means both client and server read the column.
	Both Side = iota
	// Client means only the client reads the column.
	Client
	// Server means only the server reads the column.
	Server
)

// String returns the canonical name of s ("both", "client", or "server").
func (s Side) String() string {
	switch s {
	case Both:
		return "both"
	case Client:
		return "client"
	case Server:
		return "server"
	default:
		return fmt.Sprintf("Side(%d)", int(s))
	}
}

// ParseSide parses "both", "client", or "server" into a Side.
func ParseSide(s string) (Side, error) {
	switch strings.TrimSpace(s) {
	case "both":
		return Both, nil
	case "client":
		return Client, nil
	case "server":
		return Server, nil
	default:
		return Both, fmt.Errorf("datatable: unknown side %q (want both, client, or server)", s)
	}
}

func (s Side) valid() bool {
	return s == Both || s == Client || s == Server
}

// Includes reports whether a table built for target side s includes a column
// declared for column side.
func (s Side) Includes(column Side) bool {
	if !s.valid() || !column.valid() {
		return false
	}
	return s == Both || column == Both || s == column
}
