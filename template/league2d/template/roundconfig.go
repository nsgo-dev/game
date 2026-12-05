package main

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"time"

	"go.yaml.in/yaml/v3"
)

// roundYAML is the round's length and difficulty curve, which the binary embeds so every target plays the same round.
//
//go:embed data/round.yaml
var roundYAML []byte

// roundConfig is data/round.yaml: how long a round lasts, how fast the marker sweeps and how wide the zone is at the start, how each hit changes them, and what a hit scores.
type roundConfig struct {
	// Length is how long a round lasts once the first press starts it.
	Length time.Duration
	// StartSpeed is how many track lengths the marker sweeps a second at the start; each hit adds SpeedStep, up to MaxSpeed.
	StartSpeed, SpeedStep, MaxSpeed float64
	// StartZone is the zone's width as a share of the track at the start; each hit takes ZoneStep off it, down to MinZone.
	StartZone, ZoneStep, MinZone float64
	// HitPoints is what a hit scores, times the combo, which counts hits in a row up to ComboCap.
	HitPoints, ComboCap int
}

type roundFile struct {
	Version int `yaml:"version"`
	Seconds int `yaml:"seconds"`
	Speed   struct {
		Start float64 `yaml:"start"`
		Step  float64 `yaml:"step"`
		Max   float64 `yaml:"max"`
	} `yaml:"speed"`
	Zone struct {
		Start float64 `yaml:"start"`
		Step  float64 `yaml:"step"`
		Min   float64 `yaml:"min"`
	} `yaml:"zone"`
	Points struct {
		Hit      int `yaml:"hit"`
		ComboCap int `yaml:"comboCap"`
	} `yaml:"points"`
}

// parseRoundConfig reads a version 1 data/round.yaml, refusing unknown fields, a second document and values the round cannot play with.
func parseRoundConfig(data []byte) (roundConfig, error) {
	var f roundFile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		return roundConfig{}, fmt.Errorf("round: %w", err)
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return roundConfig{}, errors.New("round: data/round.yaml holds more than one document")
	}
	if f.Version != 1 {
		return roundConfig{}, fmt.Errorf("round: unsupported version %d", f.Version)
	}
	switch {
	case f.Seconds < 1:
		return roundConfig{}, errors.New("round: seconds must be at least 1")
	case f.Speed.Start <= 0 || f.Speed.Step < 0 || f.Speed.Max < f.Speed.Start:
		return roundConfig{}, errors.New("round: speed needs start above zero, step not below zero and max not below start")
	case f.Zone.Min <= 0 || f.Zone.Step < 0 || f.Zone.Start < f.Zone.Min || f.Zone.Start > 1:
		return roundConfig{}, errors.New("round: zone needs min above zero, step not below zero and start from min to 1")
	case f.Points.Hit < 1 || f.Points.ComboCap < 1:
		return roundConfig{}, errors.New("round: points.hit and points.comboCap must be at least 1")
	}
	return roundConfig{
		Length:     time.Duration(f.Seconds) * time.Second,
		StartSpeed: f.Speed.Start, SpeedStep: f.Speed.Step, MaxSpeed: f.Speed.Max,
		StartZone: f.Zone.Start, ZoneStep: f.Zone.Step, MinZone: f.Zone.Min,
		HitPoints: f.Points.Hit, ComboCap: f.Points.ComboCap,
	}, nil
}

// mustRoundConfig is the embedded data/round.yaml, which the tests check parses.
func mustRoundConfig() roundConfig {
	cfg, err := parseRoundConfig(roundYAML)
	if err != nil {
		panic(err)
	}
	return cfg
}
