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

// gameYAML is Cave Run's project file, which holds its settings: window, virtual resolution, input map, audio buses, autoloaded level and export presets.
//
//go:embed game.yaml
var gameYAML []byte

// touchLayoutYAML is Cave Run's on-screen touch controls: a d-pad at the bottom left and a large jump button at the bottom right.
//
//go:embed controls.touch.yaml
var touchLayoutYAML []byte

// varsYAML holds Cave Run's editable gameplay tuning values (hearts, movement physics, slime speed scale, clear bonus).
//
//go:embed vars.yaml
var varsYAML []byte

type caveRunConfig struct {
	project     *project.File
	viewport    screen.Viewport
	touchLayout input.TouchLayout
	varsDoc     *flow.VarsDoc
	vars        *flow.Vars

	maxHearts       int
	playerMoveSpeed float32
	playerGroundAcc float32
	playerAirAcc    float32
	playerFriction  float32
	playerGravity   float32
	playerMaxFall   float32
	playerJumpVel   float32
	slimeSpeedScale float32
	heartClearBonus int
}

// playgroundOverlay holds any edited files injected by the website playground before startup.
var playgroundOverlay = assets.WebOverlay("caverun")

var activeConfig = mustLoadInitialConfig()

// gameProject is the parsed game.yaml (with any playground overlay applied).
var gameProject = activeConfig.project

// gameViewport maps the window onto the virtual resolution game.yaml sets.
var gameViewport = activeConfig.viewport

// virtualWidth and virtualHeight are the virtual canvas size in game points.
var (
	virtualWidth  = gameViewport.Width
	virtualHeight = gameViewport.Height
)

// touchLayout is the parsed controls.touch.yaml (with any playground overlay applied).
var touchLayout = activeConfig.touchLayout

// Gameplay tuning values loaded from vars.yaml (with any playground overlay applied).
var (
	maxHearts       = activeConfig.maxHearts
	playerMoveSpeed = activeConfig.playerMoveSpeed
	playerGroundAcc = activeConfig.playerGroundAcc
	playerAirAcc    = activeConfig.playerAirAcc
	playerFriction  = activeConfig.playerFriction
	playerGravity   = activeConfig.playerGravity
	playerMaxFall   = activeConfig.playerMaxFall
	playerJumpVel   = activeConfig.playerJumpVel
	slimeSpeedScale = activeConfig.slimeSpeedScale
	heartClearBonus = activeConfig.heartClearBonus
)

func mustLoadInitialConfig() caveRunConfig {
	cfg, applied, err := loadCaveRunConfig(playgroundOverlay)
	if err != nil && playgroundOverlay != nil {
		// Report the overlay load error to the host page and fall back to embedded defaults so the build never panics.
		assets.ReportWebOverlay("caverun", nil, err)
		cfg, _, err = loadCaveRunConfig(nil)
		if err != nil {
			panic(fmt.Sprintf("caverun: embedded config invalid: %v", err))
		}
		return cfg
	}
	if err != nil {
		panic(fmt.Sprintf("caverun: config invalid: %v", err))
	}
	assets.ReportWebOverlay("caverun", applied, nil)
	return cfg
}

func loadCaveRunConfig(overlay fs.FS) (caveRunConfig, []string, error) {
	var applied []string

	projBytes, ok := assets.ReadOverlayFile(overlay, project.FileName, gameYAML)
	if ok {
		applied = append(applied, project.FileName)
	}
	proj, err := project.Parse(projBytes)
	if err != nil {
		return caveRunConfig{}, nil, loaderr.WithFile(err, project.FileName)
	}
	vp, _ := proj.Viewport()

	touchBytes, ok := assets.ReadOverlayFile(overlay, "controls.touch.yaml", touchLayoutYAML)
	if ok {
		applied = append(applied, "controls.touch.yaml")
	}
	layout, err := input.ParseTouchLayout(touchBytes)
	if err != nil {
		return caveRunConfig{}, nil, loaderr.WithFile(err, "controls.touch.yaml")
	}

	varsBytes, ok := assets.ReadOverlayFile(overlay, flow.VarsFileName, varsYAML)
	if ok {
		applied = append(applied, flow.VarsFileName)
	}
	varsDoc, err := flow.ParseVars(varsBytes)
	if err != nil {
		return caveRunConfig{}, nil, loaderr.WithFile(err, flow.VarsFileName)
	}
	varsStore, err := flow.NewVars(varsDoc)
	if err != nil {
		return caveRunConfig{}, nil, loaderr.WithFile(err, flow.VarsFileName)
	}

	cfg := caveRunConfig{
		project:         proj,
		viewport:        vp,
		touchLayout:     layout,
		varsDoc:         varsDoc,
		vars:            varsStore,
		maxHearts:       varInt(varsStore, "max_hearts", 3),
		playerMoveSpeed: varFloat32(varsStore, "player_move_speed", 98),
		playerGroundAcc: varFloat32(varsStore, "player_ground_acc", 960),
		playerAirAcc:    varFloat32(varsStore, "player_air_acc", 680),
		playerFriction:  varFloat32(varsStore, "player_friction", 1150),
		playerGravity:   varFloat32(varsStore, "player_gravity", 720),
		playerMaxFall:   varFloat32(varsStore, "player_max_fall", 320),
		playerJumpVel:   varFloat32(varsStore, "player_jump_vel", -284),
		slimeSpeedScale: varFloat32(varsStore, "slime_speed_scale", 1),
		heartClearBonus: varInt(varsStore, "heart_clear_bonus", 50),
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
