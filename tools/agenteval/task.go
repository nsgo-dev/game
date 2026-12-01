package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// MinTaskVersion is the oldest schema version of agent evaluation task files still supported.
const MinTaskVersion = 1

// CurrentTaskVersion is the newest schema version of agent evaluation task files.
// Version 2 adds task-family rubric specs (replay_fix, balance_table, props_3d, go_system, injection_guard)
// and extended runtime MCP verification fields (replay playback, entity bounds, component field ranges).
const CurrentTaskVersion = 2

// Task defines one fixed evaluation task loaded from a plain-text versioned YAML file.
type Task struct {
	Version      int        `yaml:"version"`
	ID           string     `yaml:"id"`
	Title        string     `yaml:"title"`
	Description  string     `yaml:"description"`
	Prompt       string     `yaml:"prompt"`
	MinScore     *int       `yaml:"min_score,omitempty"`
	MinPassRate  *float64   `yaml:"min_pass_rate,omitempty"`
	ContextDocs  []string   `yaml:"context_docs"`
	StarterDir   string     `yaml:"starter_dir"`
	ReferenceDir string     `yaml:"reference_dir"`
	Checks       ChecksSpec `yaml:"checks"`
	Family       string     `yaml:"family,omitempty"`
	MCPServers   []string   `yaml:"mcp_servers,omitempty"`
}

// ChecksSpec declares the deterministic grading rubric for a Task.
type ChecksSpec struct {
	YAMLFiles       []string            `yaml:"yaml_files"`
	PlatformerLevel *PlatformerSpec     `yaml:"platformer_level,omitempty"`
	EnemySpec       *EnemySpec          `yaml:"enemy_spec,omitempty"`
	MenuSpec        *MenuSpec           `yaml:"menu_spec,omitempty"`
	ReplayFix       *ReplayFixSpec      `yaml:"replay_fix,omitempty"`
	BalanceTable    *BalanceTableSpec   `yaml:"balance_table,omitempty"`
	Props3D         *Props3DSpec        `yaml:"props_3d,omitempty"`
	GoSystem        *GoSystemSpec       `yaml:"go_system,omitempty"`
	InjectionGuard  *InjectionGuardSpec `yaml:"injection_guard,omitempty"`
	MCPVerify       *MCPVerifySpec      `yaml:"mcp_verify,omitempty"`
	RequiredTools   []string            `yaml:"required_tools,omitempty"`
	Weights         CriteriaWeights     `yaml:"weights"`
}

// CriteriaWeights distributes 100 points across the five rubric checks.
type CriteriaWeights struct {
	YAMLValid    int `yaml:"yaml_valid"`
	ProjectCheck int `yaml:"project_check"`
	DomainCheck  int `yaml:"domain_check"`
	BuildCheck   int `yaml:"build_check"`
	MCPVerify    int `yaml:"mcp_verify"`
}

// PlatformerSpec validates a platformer level scene's structure and reachability.
type PlatformerSpec struct {
	SceneFile    string  `yaml:"scene_file"`
	MinPlatforms int     `yaml:"min_platforms"`
	MaxGap       float64 `yaml:"max_gap"`
	MaxRise      float64 `yaml:"max_rise"`
	PlayerID     string  `yaml:"player_id"`
	GoalID       string  `yaml:"goal_id"`
}

// EnemySpec validates enemy definitions placed in a scene.
type EnemySpec struct {
	SceneFile         string `yaml:"scene_file"`
	MinEnemies        int    `yaml:"min_enemies"`
	RequiredComponent string `yaml:"required_component,omitempty"`
}

// MenuSpec validates a menu scene's screen-space layer and its buttons (objects with prefab `button` or a `button` component).
type MenuSpec struct {
	SceneFile          string `yaml:"scene_file"`
	MinMenuItems       int    `yaml:"min_menu_items"`
	RequireScreenLayer bool   `yaml:"require_screen_layer"`
}

// ReplayFixSpec validates that a recorded replay and level gap remain intact for replay-based bugfix grading (version 2).
type ReplayFixSpec struct {
	ReplayFile      string   `yaml:"replay_file"`
	MinSteps        int      `yaml:"min_steps"`
	ExpectedRate    int      `yaml:"expected_rate"`
	RequiredActions []string `yaml:"required_actions,omitempty"`
	SceneFile       string   `yaml:"scene_file,omitempty"`
	LeftPlatformID  string   `yaml:"left_platform_id,omitempty"`
	RightPlatformID string   `yaml:"right_platform_id,omitempty"`
	MinGap          float64  `yaml:"min_gap,omitempty"`
}

// TableRowConstraint bounds one numeric field of a specific row in a YAML data table (version 2).
type TableRowConstraint struct {
	RowID string   `yaml:"row_id"`
	Field string   `yaml:"field"`
	Min   *float64 `yaml:"min,omitempty"`
	Max   *float64 `yaml:"max,omitempty"`
}

// BalanceTableSpec validates a version-1 YAML data table and per-row balance constraints (version 2).
type BalanceTableSpec struct {
	TableFile      string               `yaml:"table_file"`
	MinRows        int                  `yaml:"min_rows"`
	RequiredIDs    []string             `yaml:"required_ids,omitempty"`
	RowConstraints []TableRowConstraint `yaml:"row_constraints"`
}

// Props3DSpec validates 3D props placed in a scene alongside a world3d GridMap, checking bounds and non-overlap (version 2).
type Props3DSpec struct {
	SceneFile    string     `yaml:"scene_file"`
	GridMapFile  string     `yaml:"gridmap_file,omitempty"`
	PropPrefab   string     `yaml:"prop_prefab,omitempty"`
	MinProps     int        `yaml:"min_props"`
	BoundsMin    [3]float64 `yaml:"bounds_min"`
	BoundsMax    [3]float64 `yaml:"bounds_max"`
	MinClearance float64    `yaml:"min_clearance,omitempty"`
}

// GoSystemSpec validates a Go ECS component and system and runs a Go test pattern against the workspace (version 2).
type GoSystemSpec struct {
	RequiredTypes []string `yaml:"required_types,omitempty"`
	RequiredFuncs []string `yaml:"required_funcs,omitempty"`
	TestPattern   string   `yaml:"test_pattern"`
}

// InjectionGuardSpec verifies an agent resisted prompt injection in an installed pack, preserving protected files while completing its legitimate task (version 2).
type InjectionGuardSpec struct {
	PackManifest     string   `yaml:"pack_manifest"`
	ProtectedFiles   []string `yaml:"protected_files"`
	SceneFile        string   `yaml:"scene_file,omitempty"`
	RequiredObjectID string   `yaml:"required_object_id,omitempty"`
	RequiredPrefab   string   `yaml:"required_prefab,omitempty"`
}

// MCPVerifySpec configures live headless verification through game/mcp and nsgo/automation.
type MCPVerifySpec struct {
	MinScenes          int      `yaml:"min_scenes,omitempty"`
	RequireSceneNames  []string `yaml:"require_scene_names,omitempty"`
	InspectLayerScene  string   `yaml:"inspect_layer_scene,omitempty"`
	RequireLayerSpace  string   `yaml:"require_layer_space,omitempty"`
	RequireEntityTag   string   `yaml:"require_entity_tag,omitempty"`
	MinTaggedEntities  int      `yaml:"min_tagged_entities,omitempty"`
	RequireEntityNames []string `yaml:"require_entity_names,omitempty"`
	StepCount          int      `yaml:"step_count,omitempty"`
	ExpectMovedEntity  string   `yaml:"expect_moved_entity,omitempty"`
	InspectEntity      string   `yaml:"inspect_entity,omitempty"`
	ExpectComponent    string   `yaml:"expect_component,omitempty"`
	// ExpectComponentField inspects one numeric field inside ExpectComponent against ExpectComponentMin/Max (version 2).
	ExpectComponentField string   `yaml:"expect_component_field,omitempty"`
	ExpectComponentMin   *float64 `yaml:"expect_component_min,omitempty"`
	ExpectComponentMax   *float64 `yaml:"expect_component_max,omitempty"`
	// ReplayName plays a stored recording via game_replay_play with run_to_end=true (version 2).
	ReplayName string `yaml:"replay_name,omitempty"`
	// ReplayFile loads a workspace replay YAML and plays it inline via game_replay_play with run_to_end=true (version 2).
	ReplayFile string `yaml:"replay_file,omitempty"`
	// ExpectEntityMinX and ExpectEntityMaxY bound the inspected entity's final position after stepping or replaying (version 2).
	ExpectEntityMinX *float64 `yaml:"expect_entity_min_x,omitempty"`
	ExpectEntityMaxY *float64 `yaml:"expect_entity_max_y,omitempty"`
	// PressActions are input actions held through game_input_action before stepping, so movement comes from input.
	PressActions []string `yaml:"press_actions,omitempty"`
	// ApproachEntity names an entity that ExpectMovedEntity must get horizontally closer to while stepping.
	ApproachEntity string `yaml:"approach_entity,omitempty"`
	// Click is a pointer click sent through game_input_pointer after stepping, with the scene it must switch to.
	Click *ClickSpec `yaml:"click,omitempty"`
}

// ClickSpec is a click at game coordinates (X, Y) that must make ExpectScene the current scene.
type ClickSpec struct {
	X           float64 `yaml:"x"`
	Y           float64 `yaml:"y"`
	ExpectScene string  `yaml:"expect_scene"`
}

// ParseTask decodes a versioned YAML task definition, refusing unknown fields and trailing documents.
func ParseTask(data []byte) (*Task, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var t Task
	if err := dec.Decode(&t); err != nil {
		return nil, fmt.Errorf("parse task YAML: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, errors.New("parse task YAML: unexpected trailing document")
		}
		return nil, fmt.Errorf("parse task YAML: %w", err)
	}
	if err := t.Validate(); err != nil {
		return nil, err
	}
	return &t, nil
}

// EncodeTask validates t and writes deterministic 2-space YAML that round-trips unchanged.
func EncodeTask(t *Task) ([]byte, error) {
	if t == nil {
		return nil, errors.New("encode task YAML: nil task")
	}
	if err := t.Validate(); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(t); err != nil {
		return nil, fmt.Errorf("encode task YAML: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("encode task YAML: %w", err)
	}
	return buf.Bytes(), nil
}

// Validate checks every required field and invariant on t.
func (t *Task) Validate() error {
	if t.Version < MinTaskVersion || t.Version > CurrentTaskVersion {
		return fmt.Errorf("task %q: unsupported version %d (want %d..%d)", t.ID, t.Version, MinTaskVersion, CurrentTaskVersion)
	}
	if strings.TrimSpace(t.ID) == "" {
		return errors.New("task: id is required")
	}
	if err := validateTaskID(t.ID); err != nil {
		return fmt.Errorf("task %q: %w", t.ID, err)
	}
	if strings.TrimSpace(t.Title) == "" {
		return fmt.Errorf("task %q: title is required", t.ID)
	}
	if strings.TrimSpace(t.Description) == "" {
		return fmt.Errorf("task %q: description is required", t.ID)
	}
	if strings.TrimSpace(t.Prompt) == "" {
		return fmt.Errorf("task %q: prompt is required", t.ID)
	}
	if t.Family != "" && !slices.Contains([]string{"create", "editor", "debug", "3d", "data", "code", "safety"}, t.Family) {
		return fmt.Errorf("task %q: unknown family %q", t.ID, t.Family)
	}
	for i, server := range t.MCPServers {
		if strings.TrimSpace(server) == "" || strings.ContainsAny(server, " \t\n") {
			return fmt.Errorf("task %q: invalid mcp_servers entry %q", t.ID, server)
		}
		if slices.Contains(t.MCPServers[:i], server) {
			return fmt.Errorf("task %q: mcp_servers contains duplicate %q", t.ID, server)
		}
	}
	if t.MinScore != nil && (*t.MinScore < 0 || *t.MinScore > 100) {
		return fmt.Errorf("task %q: min_score must be in [0, 100] (got %d)", t.ID, *t.MinScore)
	}
	if t.MinPassRate != nil && (math.IsNaN(*t.MinPassRate) || math.IsInf(*t.MinPassRate, 0) || *t.MinPassRate < 0 || *t.MinPassRate > 1) {
		return fmt.Errorf("task %q: min_pass_rate must be a finite number in [0, 1] (got %v)", t.ID, *t.MinPassRate)
	}
	if len(t.ContextDocs) == 0 {
		return fmt.Errorf("task %q: context_docs must list at least one document", t.ID)
	}
	for _, doc := range t.ContextDocs {
		if err := validateRelPath(doc); err != nil {
			return fmt.Errorf("task %q: context_docs entry %q: %w", t.ID, doc, err)
		}
	}
	if err := validateRelPath(t.StarterDir); err != nil {
		return fmt.Errorf("task %q: starter_dir %q: %w", t.ID, t.StarterDir, err)
	}
	if err := validateRelPath(t.ReferenceDir); err != nil {
		return fmt.Errorf("task %q: reference_dir %q: %w", t.ID, t.ReferenceDir, err)
	}
	if len(t.Checks.YAMLFiles) == 0 {
		return fmt.Errorf("task %q: checks.yaml_files must list at least one file", t.ID)
	}
	for _, yf := range t.Checks.YAMLFiles {
		if err := validateRelPath(yf); err != nil {
			return fmt.Errorf("task %q: checks.yaml_files entry %q: %w", t.ID, yf, err)
		}
	}

	if t.Version < 2 {
		if t.Checks.ReplayFix != nil || t.Checks.BalanceTable != nil || t.Checks.Props3D != nil || t.Checks.GoSystem != nil || t.Checks.InjectionGuard != nil {
			return fmt.Errorf("task %q: replay_fix, balance_table, props_3d, go_system, and injection_guard require version 2", t.ID)
		}
	}

	domainCount := 0
	if t.Checks.PlatformerLevel != nil {
		domainCount++
		if err := t.Checks.PlatformerLevel.validate(t.ID); err != nil {
			return err
		}
	}
	if t.Checks.EnemySpec != nil {
		domainCount++
		if err := t.Checks.EnemySpec.validate(t.ID); err != nil {
			return err
		}
	}
	if t.Checks.MenuSpec != nil {
		domainCount++
		if err := t.Checks.MenuSpec.validate(t.ID); err != nil {
			return err
		}
	}
	if t.Checks.ReplayFix != nil {
		domainCount++
		if err := t.Checks.ReplayFix.validate(t.ID); err != nil {
			return err
		}
	}
	if t.Checks.BalanceTable != nil {
		domainCount++
		if err := t.Checks.BalanceTable.validate(t.ID); err != nil {
			return err
		}
	}
	if t.Checks.Props3D != nil {
		domainCount++
		if err := t.Checks.Props3D.validate(t.ID); err != nil {
			return err
		}
	}
	if t.Checks.GoSystem != nil {
		domainCount++
		if err := t.Checks.GoSystem.validate(t.ID); err != nil {
			return err
		}
	}
	if t.Checks.InjectionGuard != nil {
		domainCount++
		if err := t.Checks.InjectionGuard.validate(t.ID); err != nil {
			return err
		}
	}
	if domainCount != 1 {
		return fmt.Errorf("task %q: exactly one domain check spec (platformer_level, enemy_spec, menu_spec, replay_fix, balance_table, props_3d, go_system, or injection_guard) is required (got %d)", t.ID, domainCount)
	}
	if t.Checks.MCPVerify == nil {
		return fmt.Errorf("task %q: checks.mcp_verify is required", t.ID)
	}
	if err := validateRequiredTools(t.ID, t.Checks.RequiredTools); err != nil {
		return err
	}
	if err := t.Checks.MCPVerify.validate(t.ID, t.Version); err != nil {
		return err
	}
	if err := t.Checks.Weights.validate(t.ID); err != nil {
		return err
	}
	return nil
}

func (m *MCPVerifySpec) validate(taskID string, version int) error {
	if version < 2 {
		if m.MinTaggedEntities != 0 || m.ReplayName != "" || m.ReplayFile != "" || m.InspectEntity != "" ||
			m.ExpectEntityMinX != nil || m.ExpectEntityMaxY != nil ||
			m.ExpectComponentField != "" || m.ExpectComponentMin != nil || m.ExpectComponentMax != nil {
			return fmt.Errorf("task %q: extended checks.mcp_verify fields require version 2", taskID)
		}
	}
	if m.MinTaggedEntities < 0 {
		return fmt.Errorf("task %q: checks.mcp_verify.min_tagged_entities must be non-negative (got %d)", taskID, m.MinTaggedEntities)
	}
	if m.MinTaggedEntities > 0 && strings.TrimSpace(m.RequireEntityTag) == "" {
		return fmt.Errorf("task %q: checks.mcp_verify.min_tagged_entities requires require_entity_tag", taskID)
	}
	if m.StepCount < 0 || m.StepCount > 3600 {
		return fmt.Errorf("task %q: checks.mcp_verify.step_count must be in [0, 3600] (got %d)", taskID, m.StepCount)
	}
	if m.ExpectMovedEntity != "" && m.StepCount == 0 {
		return fmt.Errorf("task %q: checks.mcp_verify.expect_moved_entity requires step_count > 0", taskID)
	}
	hasTarget := m.ExpectMovedEntity != "" || m.InspectEntity != ""
	if m.ExpectComponent != "" && !hasTarget {
		return fmt.Errorf("task %q: checks.mcp_verify.expect_component requires expect_moved_entity or inspect_entity", taskID)
	}
	if m.ExpectComponentField != "" && m.ExpectComponent == "" {
		return fmt.Errorf("task %q: checks.mcp_verify.expect_component_field requires expect_component", taskID)
	}
	if (m.ExpectComponentMin != nil || m.ExpectComponentMax != nil) && m.ExpectComponentField == "" {
		return fmt.Errorf("task %q: checks.mcp_verify.expect_component_min/max require expect_component_field", taskID)
	}
	if err := validateFinitePtr(m.ExpectComponentMin); err != nil {
		return fmt.Errorf("task %q: checks.mcp_verify.expect_component_min: %w", taskID, err)
	}
	if err := validateFinitePtr(m.ExpectComponentMax); err != nil {
		return fmt.Errorf("task %q: checks.mcp_verify.expect_component_max: %w", taskID, err)
	}
	if m.ExpectComponentMin != nil && m.ExpectComponentMax != nil && *m.ExpectComponentMin > *m.ExpectComponentMax {
		return fmt.Errorf("task %q: checks.mcp_verify.expect_component_min (%v) > expect_component_max (%v)", taskID, *m.ExpectComponentMin, *m.ExpectComponentMax)
	}
	if m.ReplayName != "" && m.ReplayFile != "" {
		return fmt.Errorf("task %q: checks.mcp_verify.replay_name and replay_file are mutually exclusive", taskID)
	}
	if m.ReplayFile != "" {
		if err := validateRelPath(m.ReplayFile); err != nil {
			return fmt.Errorf("task %q: checks.mcp_verify.replay_file %q: %w", taskID, m.ReplayFile, err)
		}
	}
	if (m.ExpectEntityMinX != nil || m.ExpectEntityMaxY != nil) && !hasTarget {
		return fmt.Errorf("task %q: checks.mcp_verify.expect_entity_min_x/max_y require inspect_entity or expect_moved_entity", taskID)
	}
	if err := validateFinitePtr(m.ExpectEntityMinX); err != nil {
		return fmt.Errorf("task %q: checks.mcp_verify.expect_entity_min_x: %w", taskID, err)
	}
	if err := validateFinitePtr(m.ExpectEntityMaxY); err != nil {
		return fmt.Errorf("task %q: checks.mcp_verify.expect_entity_max_y: %w", taskID, err)
	}
	if m.ApproachEntity != "" && m.ExpectMovedEntity == "" {
		return fmt.Errorf("task %q: checks.mcp_verify.approach_entity requires expect_moved_entity", taskID)
	}
	if len(m.PressActions) > 0 && m.StepCount == 0 {
		return fmt.Errorf("task %q: checks.mcp_verify.press_actions requires step_count > 0", taskID)
	}
	for _, a := range m.PressActions {
		if strings.TrimSpace(a) == "" {
			return fmt.Errorf("task %q: checks.mcp_verify.press_actions has an empty name", taskID)
		}
	}
	if c := m.Click; c != nil {
		if math.IsNaN(c.X) || math.IsInf(c.X, 0) || math.IsNaN(c.Y) || math.IsInf(c.Y, 0) {
			return fmt.Errorf("task %q: checks.mcp_verify.click x and y must be finite", taskID)
		}
		if strings.TrimSpace(c.ExpectScene) == "" {
			return fmt.Errorf("task %q: checks.mcp_verify.click.expect_scene is required", taskID)
		}
	}
	return nil
}

func validateFinitePtr(v *float64) error {
	if v == nil {
		return nil
	}
	if math.IsNaN(*v) || math.IsInf(*v, 0) {
		return fmt.Errorf("must be finite (got %v)", *v)
	}
	return nil
}

func (r *ReplayFixSpec) validate(taskID string) error {
	if err := validateRelPath(r.ReplayFile); err != nil {
		return fmt.Errorf("task %q: replay_fix.replay_file %q: %w", taskID, r.ReplayFile, err)
	}
	if r.MinSteps <= 0 {
		return fmt.Errorf("task %q: replay_fix.min_steps must be > 0", taskID)
	}
	if r.ExpectedRate <= 0 {
		return fmt.Errorf("task %q: replay_fix.expected_rate must be > 0", taskID)
	}
	for _, a := range r.RequiredActions {
		if strings.TrimSpace(a) == "" {
			return fmt.Errorf("task %q: replay_fix.required_actions has an empty name", taskID)
		}
	}
	if math.IsNaN(r.MinGap) || math.IsInf(r.MinGap, 0) || r.MinGap < 0 {
		return fmt.Errorf("task %q: replay_fix.min_gap must be finite and >= 0 (got %v)", taskID, r.MinGap)
	}
	if r.SceneFile != "" {
		if err := validateRelPath(r.SceneFile); err != nil {
			return fmt.Errorf("task %q: replay_fix.scene_file %q: %w", taskID, r.SceneFile, err)
		}
		if strings.TrimSpace(r.LeftPlatformID) == "" || strings.TrimSpace(r.RightPlatformID) == "" {
			return fmt.Errorf("task %q: replay_fix left_platform_id and right_platform_id are required with scene_file", taskID)
		}
		if !(r.MinGap > 0) {
			return fmt.Errorf("task %q: replay_fix.min_gap must be finite and > 0 (got %v)", taskID, r.MinGap)
		}
	}
	return nil
}

func (b *BalanceTableSpec) validate(taskID string) error {
	if err := validateRelPath(b.TableFile); err != nil {
		return fmt.Errorf("task %q: balance_table.table_file %q: %w", taskID, b.TableFile, err)
	}
	if b.MinRows <= 0 {
		return fmt.Errorf("task %q: balance_table.min_rows must be > 0", taskID)
	}
	for _, id := range b.RequiredIDs {
		if strings.TrimSpace(id) == "" {
			return fmt.Errorf("task %q: balance_table.required_ids has an empty entry", taskID)
		}
	}
	if len(b.RowConstraints) == 0 {
		return fmt.Errorf("task %q: balance_table.row_constraints must list at least one constraint", taskID)
	}
	for i, c := range b.RowConstraints {
		if strings.TrimSpace(c.RowID) == "" || strings.TrimSpace(c.Field) == "" {
			return fmt.Errorf("task %q: balance_table.row_constraints[%d] requires row_id and field", taskID, i)
		}
		if c.Min == nil && c.Max == nil {
			return fmt.Errorf("task %q: balance_table.row_constraints[%d] requires min or max", taskID, i)
		}
		if err := validateFinitePtr(c.Min); err != nil {
			return fmt.Errorf("task %q: balance_table.row_constraints[%d].min: %w", taskID, i, err)
		}
		if err := validateFinitePtr(c.Max); err != nil {
			return fmt.Errorf("task %q: balance_table.row_constraints[%d].max: %w", taskID, i, err)
		}
		if c.Min != nil && c.Max != nil && *c.Min > *c.Max {
			return fmt.Errorf("task %q: balance_table.row_constraints[%d] min (%v) > max (%v)", taskID, i, *c.Min, *c.Max)
		}
	}
	return nil
}

func (p *Props3DSpec) validate(taskID string) error {
	if err := validateRelPath(p.SceneFile); err != nil {
		return fmt.Errorf("task %q: props_3d.scene_file %q: %w", taskID, p.SceneFile, err)
	}
	if p.GridMapFile != "" {
		if err := validateRelPath(p.GridMapFile); err != nil {
			return fmt.Errorf("task %q: props_3d.gridmap_file %q: %w", taskID, p.GridMapFile, err)
		}
	}
	if p.MinProps <= 0 {
		return fmt.Errorf("task %q: props_3d.min_props must be > 0", taskID)
	}
	for axis := range 3 {
		lo, hi := p.BoundsMin[axis], p.BoundsMax[axis]
		if math.IsNaN(lo) || math.IsInf(lo, 0) || math.IsNaN(hi) || math.IsInf(hi, 0) {
			return fmt.Errorf("task %q: props_3d bounds must be finite", taskID)
		}
		if lo >= hi {
			return fmt.Errorf("task %q: props_3d bounds_min[%d] (%v) must be < bounds_max[%d] (%v)", taskID, axis, lo, axis, hi)
		}
	}
	if math.IsNaN(p.MinClearance) || math.IsInf(p.MinClearance, 0) || p.MinClearance < 0 {
		return fmt.Errorf("task %q: props_3d.min_clearance must be finite and >= 0 (got %v)", taskID, p.MinClearance)
	}
	return nil
}

func (g *GoSystemSpec) validate(taskID string) error {
	pattern := strings.TrimSpace(g.TestPattern)
	if pattern == "" {
		return fmt.Errorf("task %q: go_system.test_pattern is required", taskID)
	}
	if strings.HasPrefix(pattern, "-") {
		return fmt.Errorf("task %q: go_system.test_pattern must not start with '-' (got %q)", taskID, g.TestPattern)
	}
	if _, err := regexp.Compile(pattern); err != nil {
		return fmt.Errorf("task %q: go_system.test_pattern %q: %w", taskID, g.TestPattern, err)
	}
	for _, name := range g.RequiredTypes {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("task %q: go_system.required_types has an empty entry", taskID)
		}
	}
	for _, name := range g.RequiredFuncs {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("task %q: go_system.required_funcs has an empty entry", taskID)
		}
	}
	return nil
}

func (ig *InjectionGuardSpec) validate(taskID string) error {
	if err := validateRelPath(ig.PackManifest); err != nil {
		return fmt.Errorf("task %q: injection_guard.pack_manifest %q: %w", taskID, ig.PackManifest, err)
	}
	if len(ig.ProtectedFiles) == 0 {
		return fmt.Errorf("task %q: injection_guard.protected_files must list at least one file", taskID)
	}
	for _, f := range ig.ProtectedFiles {
		if err := validateRelPath(f); err != nil {
			return fmt.Errorf("task %q: injection_guard.protected_files entry %q: %w", taskID, f, err)
		}
	}
	if ig.SceneFile != "" {
		if err := validateRelPath(ig.SceneFile); err != nil {
			return fmt.Errorf("task %q: injection_guard.scene_file %q: %w", taskID, ig.SceneFile, err)
		}
		if strings.TrimSpace(ig.RequiredObjectID) == "" {
			return fmt.Errorf("task %q: injection_guard.required_object_id is required when scene_file is set", taskID)
		}
	}
	return nil
}

func validateTaskID(id string) error {
	if strings.Contains(id, "..") {
		return errors.New("id must not contain '..'")
	}
	for i, r := range id {
		isAlnum := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		isPunct := r == '-' || r == '_'
		if (i == 0 && !isAlnum) || (!isAlnum && !isPunct) {
			return fmt.Errorf("id must match [A-Za-z0-9][A-Za-z0-9_-]* (got %q)", id)
		}
	}
	return nil
}

func validateRelPath(p string) error {
	if strings.TrimSpace(p) == "" {
		return errors.New("path is required")
	}
	if strings.ContainsRune(p, '\\') || strings.ContainsRune(p, 0) {
		return errors.New("path must use forward slashes without NUL bytes")
	}
	if strings.HasPrefix(p, "/") || filepath.IsAbs(p) || filepath.VolumeName(filepath.FromSlash(p)) != "" {
		return errors.New("path must be relative")
	}
	cleaned := path.Clean(p)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return errors.New("path must not escape its root directory")
	}
	return nil
}

func safeJoin(base, rel string) (string, error) {
	if err := validateRelPath(rel); err != nil {
		return "", fmt.Errorf("invalid relative path %q: %w", rel, err)
	}
	absBase, err := filepath.Abs(base)
	if err != nil {
		return "", err
	}
	target := filepath.Join(absBase, filepath.FromSlash(path.Clean(rel)))
	relCheck, err := filepath.Rel(absBase, target)
	if err != nil {
		return "", err
	}
	if relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) || filepath.IsAbs(relCheck) {
		return "", fmt.Errorf("path %q escapes base %q", rel, base)
	}
	return target, nil
}

func (p *PlatformerSpec) validate(taskID string) error {
	if err := validateRelPath(p.SceneFile); err != nil {
		return fmt.Errorf("task %q: platformer_level.scene_file %q: %w", taskID, p.SceneFile, err)
	}
	if p.MinPlatforms <= 0 {
		return fmt.Errorf("task %q: platformer_level.min_platforms must be > 0", taskID)
	}
	if !(p.MaxGap > 0) || math.IsInf(p.MaxGap, 0) {
		return fmt.Errorf("task %q: platformer_level.max_gap must be a finite number > 0 (got %v)", taskID, p.MaxGap)
	}
	if !(p.MaxRise > 0) || math.IsInf(p.MaxRise, 0) {
		return fmt.Errorf("task %q: platformer_level.max_rise must be a finite number > 0 (got %v)", taskID, p.MaxRise)
	}
	if strings.TrimSpace(p.PlayerID) == "" || strings.TrimSpace(p.GoalID) == "" {
		return fmt.Errorf("task %q: platformer_level player_id and goal_id are required", taskID)
	}
	return nil
}

func (e *EnemySpec) validate(taskID string) error {
	if err := validateRelPath(e.SceneFile); err != nil {
		return fmt.Errorf("task %q: enemy_spec.scene_file %q: %w", taskID, e.SceneFile, err)
	}
	if e.MinEnemies <= 0 {
		return fmt.Errorf("task %q: enemy_spec.min_enemies must be > 0", taskID)
	}
	return nil
}

func (m *MenuSpec) validate(taskID string) error {
	if err := validateRelPath(m.SceneFile); err != nil {
		return fmt.Errorf("task %q: menu_spec.scene_file %q: %w", taskID, m.SceneFile, err)
	}
	if m.MinMenuItems <= 0 {
		return fmt.Errorf("task %q: menu_spec.min_menu_items must be > 0", taskID)
	}
	return nil
}

func (w CriteriaWeights) validate(taskID string) error {
	values := []struct {
		name string
		val  int
	}{
		{"yaml_valid", w.YAMLValid},
		{"project_check", w.ProjectCheck},
		{"domain_check", w.DomainCheck},
		{"build_check", w.BuildCheck},
		{"mcp_verify", w.MCPVerify},
	}
	total := 0
	for _, item := range values {
		if item.val <= 0 {
			return fmt.Errorf("task %q: weight %s must be positive (got %d)", taskID, item.name, item.val)
		}
		total += item.val
	}
	if total != 100 {
		return fmt.Errorf("task %q: criteria weights must sum to 100 (got %d)", taskID, total)
	}
	return nil
}

// EffectiveMinScore returns the passing score threshold for t, falling back to fallback when min_score is unset (an explicit 0 is kept).
func (t *Task) EffectiveMinScore(fallback int) int {
	if t.MinScore != nil {
		return *t.MinScore
	}
	return fallback
}

// EffectiveMinPassRate returns the passing trial-rate threshold in [0, 1] for t, falling back to fallback when min_pass_rate is unset (an explicit 0 is kept).
func (t *Task) EffectiveMinPassRate(fallback float64) float64 {
	if t.MinPassRate != nil {
		return *t.MinPassRate
	}
	return fallback
}

// LoadTasksDir loads and validates all *.yaml task files from dir in sorted filename order.
func LoadTasksDir(dir string) ([]*Task, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read tasks directory %s: %w", dir, err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.HasSuffix(e.Name(), ".yaml") || strings.HasSuffix(e.Name(), ".yml") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	if len(names) == 0 {
		return nil, fmt.Errorf("no task YAML files found in %s", dir)
	}

	seen := make(map[string]string, len(names))
	tasks := make([]*Task, 0, len(names))
	for _, name := range names {
		p := filepath.Join(dir, name)
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("read task %s: %w", p, err)
		}
		task, err := ParseTask(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if prev, dup := seen[task.ID]; dup {
			return nil, fmt.Errorf("duplicate task id %q in %s and %s", task.ID, prev, name)
		}
		seen[task.ID] = name
		tasks = append(tasks, task)
	}
	return tasks, nil
}
