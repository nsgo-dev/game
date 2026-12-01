// Package lan is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package lan describes multiplayer games advertised on the local network, with the validation and deterministic TXT metadata a discovery protocol such as mDNS carries.
package lan

import "fmt"

// Game describes a discovered LAN game advertisement.
type Game struct {
	Name, Type, Address, Version string
	Port                         int
	Players, Capacity            int
	Password                     bool
	Info                         map[string]string
}

// Validate checks a game advertisement.
func (g Game) Validate() error {
	if g.Name == "" || g.Type == "" || g.Port < 0 || g.Port > 65535 {
		return fmt.Errorf("lan: invalid game advertisement")
	}
	if g.Players < 0 || g.Capacity < 0 || g.Players > g.Capacity && g.Capacity > 0 {
		return fmt.Errorf("lan: invalid player counts")
	}
	return nil
}

// TXT returns deterministic discovery metadata.
func (g Game) TXT() map[string]string {
	return map[string]string{"name": g.Name, "version": g.Version, "players": fmt.Sprintf("%d/%d", g.Players, g.Capacity), "password": fmt.Sprintf("%t", g.Password)}
}
