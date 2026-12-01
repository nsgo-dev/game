package main

import (
	_ "embed"
	"fmt"
	"io/fs"

	"github.com/nsgo-dev/game/pkg/assets"
	"github.com/nsgo-dev/game/pkg/flow"
	"github.com/nsgo-dev/game/pkg/input"
	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/project"
	"github.com/nsgo-dev/game/pkg/screen"
)

// gameYAML is Starburst's project file, which holds its settings: window, virtual resolution, input map and export presets.
//
//go:embed game.yaml
var gameYAML []byte

// touchLayoutYAML is Starburst's on-screen touch controls: floating twin sticks for movement and aim/fire, and a round Nova button above the aim stick.
//
//go:embed controls.touch.yaml
var touchLayoutYAML []byte

// varsYAML holds Starburst's editable gameplay tuning values (ship HP, speed, fire rate, Nova blast, spawn and enemy scales).
//
//go:embed vars.yaml
var varsYAML []byte

type starburstConfig struct {
	project     *project.File
	viewport    screen.Viewport
	touchLayout input.TouchLayout
	varsDoc     *flow.VarsDoc

	playerMaxHP     int
	playerAccel     float32
	playerMaxSpeed  float32
	playerFireRate  float32
	novaCooldownSec float32
	novaBlastRadius float32
	orbMagnetRadius float32
	spawnRateScale  float32
	enemySpeedScale float32
}

var playgroundOverlay = assets.WebOverlay("starburst")

var activeConfig = mustLoadInitialConfig()

// gameProject is the parsed game.yaml (with any playground overlay applied).
var gameProject = activeConfig.project

// gameViewport maps the window onto the virtual resolution game.yaml sets.
var gameViewport = activeConfig.viewport

// VirtualWidth and VirtualHeight define Starburst's crisp 16:9 pixel-art canvas, as game.yaml sets it.
var (
	VirtualWidth  = gameViewport.Width
	VirtualHeight = gameViewport.Height
)

// touchLayout is the parsed controls.touch.yaml (with any playground overlay applied).
var touchLayout = activeConfig.touchLayout

// Gameplay tuning values loaded from vars.yaml (with any playground overlay applied).
var (
	playerMaxHP     = activeConfig.playerMaxHP
	playerAccel     = activeConfig.playerAccel
	playerMaxSpeed  = activeConfig.playerMaxSpeed
	playerFireRate  = activeConfig.playerFireRate
	novaCooldownSec = activeConfig.novaCooldownSec
	novaBlastRadius = activeConfig.novaBlastRadius
	orbMagnetRadius = activeConfig.orbMagnetRadius
	spawnRateScale  = activeConfig.spawnRateScale
	enemySpeedScale = activeConfig.enemySpeedScale
)

func mustLoadInitialConfig() starburstConfig {
	cfg, applied, err := loadStarburstConfig(playgroundOverlay)
	if err != nil && playgroundOverlay != nil {
		assets.ReportWebOverlay("starburst", nil, err)
		cfg, _, err = loadStarburstConfig(nil)
		if err != nil {
			panic(fmt.Sprintf("starburst: embedded config invalid: %v", err))
		}
		return cfg
	}
	if err != nil {
		panic(fmt.Sprintf("starburst: config invalid: %v", err))
	}
	assets.ReportWebOverlay("starburst", applied, nil)
	return cfg
}

func loadStarburstConfig(overlay fs.FS) (starburstConfig, []string, error) {
	var applied []string

	projBytes, ok := assets.ReadOverlayFile(overlay, project.FileName, gameYAML)
	if ok {
		applied = append(applied, project.FileName)
	}
	proj, err := project.Parse(projBytes)
	if err != nil {
		return starburstConfig{}, nil, loaderr.WithFile(err, project.FileName)
	}
	vp, _ := proj.Viewport()

	touchBytes, ok := assets.ReadOverlayFile(overlay, "controls.touch.yaml", touchLayoutYAML)
	if ok {
		applied = append(applied, "controls.touch.yaml")
	}
	layout, err := input.ParseTouchLayout(touchBytes)
	if err != nil {
		return starburstConfig{}, nil, loaderr.WithFile(err, "controls.touch.yaml")
	}

	varsBytes, ok := assets.ReadOverlayFile(overlay, flow.VarsFileName, varsYAML)
	if ok {
		applied = append(applied, flow.VarsFileName)
	}
	varsDoc, err := flow.ParseVars(varsBytes)
	if err != nil {
		return starburstConfig{}, nil, loaderr.WithFile(err, flow.VarsFileName)
	}
	varsStore, err := flow.NewVars(varsDoc)
	if err != nil {
		return starburstConfig{}, nil, loaderr.WithFile(err, flow.VarsFileName)
	}

	cfg := starburstConfig{
		project:         proj,
		viewport:        vp,
		touchLayout:     layout,
		varsDoc:         varsDoc,
		playerMaxHP:     varInt(varsStore, "player_max_hp", 5),
		playerAccel:     varFloat32(varsStore, "player_accel", 840),
		playerMaxSpeed:  varFloat32(varsStore, "player_max_speed", 168),
		playerFireRate:  varFloat32(varsStore, "player_fire_rate", 0.11),
		novaCooldownSec: varFloat32(varsStore, "nova_cooldown_sec", 3.5),
		novaBlastRadius: varFloat32(varsStore, "nova_blast_radius", 92),
		orbMagnetRadius: varFloat32(varsStore, "orb_magnet_radius", 68),
		spawnRateScale:  varFloat32(varsStore, "spawn_rate_scale", 1),
		enemySpeedScale: varFloat32(varsStore, "enemy_speed_scale", 1),
	}
	return cfg, applied, nil
}

func varInt(v *flow.Vars, name string, fallback int) int {
	if v == nil {
		return fallback
	}
	if n, err := v.Int(name); err == nil {
		return n
	}
	return fallback
}

func varFloat32(v *flow.Vars, name string, fallback float32) float32 {
	if v == nil {
		return fallback
	}
	if f, err := v.Float(name); err == nil {
		return float32(f)
	}
	return fallback
}
