package main

import (
	"fmt"
	"sync"
)

var (
	knownToolsOnce sync.Once
	knownToolsMap  map[string]bool
)

// knownAgentToolCatalog returns the union of all tools registered on the runtime game MCP bridge
// and the editor MCP server, so task `required_tools` entries stay synchronized with real servers.
func knownAgentToolCatalog() map[string]bool {
	knownToolsOnce.Do(func() {
		knownToolsMap = map[string]bool{
			"game_scenes_list":         true,
			"game_layers_list":         true,
			"game_entities_list":       true,
			"game_entity_inspect":      true,
			"game_component_get":       true,
			"game_input_action":        true,
			"game_input_pointer":       true,
			"game_loop_pause":          true,
			"game_loop_step":           true,
			"game_replay_list":         true,
			"game_replay_play":         true,
			"game_replay_status":       true,
			"scene_read":               true,
			"scene_edit":               true,
			"file_edit":                true,
			"turn_start":               true,
			"turn_end":                 true,
			"turn_status":              true,
			"datatable_review_propose": true,
			"datatable_review_status":  true,
			"code_review_propose":      true,
			"code_review_status":       true,
			"game_check":               true,
		}
		for _, tools := range collectMCPTools() {
			for _, name := range tools {
				if name != "" {
					knownToolsMap[name] = true
				}
			}
		}
	})
	return knownToolsMap
}

func validateRequiredTools(taskID string, tools []string) error {
	catalog := knownAgentToolCatalog()
	seen := map[string]bool{}
	for _, name := range tools {
		if seen[name] {
			return fmt.Errorf("task %q: required_tools contains duplicate %q", taskID, name)
		}
		if !catalog[name] {
			return fmt.Errorf("task %q: unknown required tool %q", taskID, name)
		}
		seen[name] = true
	}
	return nil
}
