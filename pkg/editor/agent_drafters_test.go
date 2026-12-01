package editor_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nsgo-dev/game/pkg/editor"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func openTestMergeDocs(t *testing.T) (*sceneformat.SceneDoc, *sceneformat.SceneDoc, *sceneformat.SceneDoc) {
	t.Helper()
	baseDoc, err := sceneformat.Parse([]byte(macosMergeBaseScene))
	if err != nil {
		t.Fatal(err)
	}
	mineDoc, err := sceneformat.Parse([]byte(macosMergeMineScene))
	if err != nil {
		t.Fatal(err)
	}
	theirsDoc, err := sceneformat.Parse([]byte(macosMergeTheirsScene))
	if err != nil {
		t.Fatal(err)
	}
	return baseDoc, mineDoc, theirsDoc
}

func makeTestChangesRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	repoDir := filepath.Join(t.TempDir(), "dungeon-run")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	runMacOSTestGit(t, repoDir, "init", "-b", "main")
	runMacOSTestGit(t, repoDir, "config", "user.name", "you")
	runMacOSTestGit(t, repoDir, "config", "user.email", "you@example.com")

	writeMacOSFixtureFile(t, filepath.Join(repoDir, "game.yaml"), "version: 1\nname: dungeon-run\nid: dev.example.dungeonrun\nappVersion: 0.1.0\nwindow:\n  width: 640\n  height: 360\nautoload:\n  mainScene: level_01\n  scenes:\n    - name: level_01\n      path: scenes/level_01.scene.yaml\n")
	writeMacOSFixtureFile(t, filepath.Join(repoDir, "scenes", "level_01.scene.yaml"), macosMergeBaseScene)
	writeMacOSFixtureFile(t, filepath.Join(repoDir, "scripts", "slime.go"), "package scripts\n\nfunc PatrolUpdate(x, dir, speed, dt float64) float64 {\n\treturn x + dir*speed*dt\n}\n")
	runMacOSTestGit(t, repoDir, "add", ".")
	runMacOSTestGit(t, repoDir, "commit", "-m", "Initial dungeon-run")
	runMacOSTestGit(t, repoDir, "checkout", "-b", "feat/slime-patrol")

	writeMacOSFixtureFile(t, filepath.Join(repoDir, "scenes", "level_01.scene.yaml"), macosMergeMineScene)
	writeMacOSFixtureFile(t, filepath.Join(repoDir, "scripts", "slime.go"), "package scripts\n\nfunc PatrolUpdate(x, dir, speed, dt float64) float64 {\n\t// Turn at ledges.\n\treturn x + dir*speed*dt\n}\n")
	return repoDir
}

func TestAgentDraftersScriptedAgentAllThreePlaces(t *testing.T) {
	t.Run("merge_suggestion", func(t *testing.T) {
		baseDoc, mineDoc, theirsDoc := openTestMergeDocs(t)
		ed, err := editor.New(mineDoc.Clone(), nil)
		if err != nil {
			t.Fatal(err)
		}
		ed.WireDefaultAgentDrafters()

		var prompts []string
		ed.AgentRunner = editor.AgentRunnerFunc(func(ctx context.Context, req editor.AgentRequest, emit func(editor.AgentEvent)) error {
			prompts = append(prompts, req.Prompt)
			switch {
			case strings.Contains(req.Prompt, `"objectId":"door"`):
				emit(editor.AgentEvent{
					Kind: editor.AgentEventMessage,
					Text: "```json\n" + `{
						"meta": "agent merged door",
						"yaml": "id: door\nname: Door\nprefab: prefabs/door.prefab.yaml\nx: 580\ny: 260\ncomponents:\n  trigger:\n    kind: exit\nproperties:\n  open_sfx: audio/door_creak.ogg\n  locked_by: lever_01\n",
						"reason": "Keeps Mia's lever lock and your creak sound while centering the door at x 580.",
						"deleted": false
					}` + "\n```",
				})
			case strings.Contains(req.Prompt, `"objectId":"slime_02"`):
				emit(editor.AgentEvent{
					Kind: editor.AgentEventMessage,
					Text: `{"meta":"deleted","yaml":"","reason":"Main removed slime_02 to clear room for the lever puzzle.","deleted":true}`,
				})
			default:
				emit(editor.AgentEvent{
					Kind: editor.AgentEventMessage,
					Text: `{"meta":"keep higher z","yaml":"id: knight\nname: Knight\nx: 400\ny: 222\nz: 12\n","reason":"z 12 keeps the Knight in front of both layers.","deleted":false}`,
				})
			}
			emit(editor.AgentEvent{Kind: editor.AgentEventDone})
			return nil
		})

		if err := ed.OpenMergeConflictSession(editor.MergeConflictSessionConfig{
			ScenePath:   "scenes/level_01.scene.yaml",
			ProjectName: "dungeon-run",
			SceneName:   "level_01",
			Mine:        editor.MergeSideMeta{Branch: "feat/slime-patrol", Author: "you", Commit: "9f3c2d1"},
			Theirs:      editor.MergeSideMeta{Branch: "origin/main", Author: "mia", Commit: "7c21f0e"},
			BaseDoc:     baseDoc,
			MineDoc:     mineDoc,
			TheirsDoc:   theirsDoc,
		}); err != nil {
			t.Fatalf("OpenMergeConflictSession: %v", err)
		}

		sess := ed.MergeSession()
		if len(prompts) != len(sess.Conflicts) {
			t.Fatalf("agent prompts = %d, want %d", len(prompts), len(sess.Conflicts))
		}
		var doorItem *editor.MergeConflictItem
		for i := range sess.Conflicts {
			item := &sess.Conflicts[i]
			if item.Agent.Source != "agent" {
				t.Fatalf("conflict %s Agent.Source = %q, want agent", item.ID, item.Agent.Source)
			}
			if item.Agent.Title != "Agent's suggestion" {
				t.Fatalf("conflict %s Agent.Title = %q, want Agent's suggestion", item.ID, item.Agent.Title)
			}
			if item.Agent.FallbackNote != "" {
				t.Fatalf("conflict %s unexpected FallbackNote = %q", item.ID, item.Agent.FallbackNote)
			}
			if item.ObjectID == "door" {
				doorItem = item
			}
		}
		if doorItem == nil || doorItem.Agent.Object == nil || doorItem.Agent.Object.X != 580 {
			t.Fatalf("door agent suggestion not parsed: %+v", doorItem)
		}
		if !strings.Contains(doorItem.Agent.Reason, "centering the door at x 580") {
			t.Fatalf("door Agent.Reason = %q", doorItem.Agent.Reason)
		}

		if err := ed.FocusMergeConflict(doorItem.ID); err != nil {
			t.Fatal(err)
		}
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return editor.EditorView(cx, ed)
		}, nsgotest.Size(1440, 900), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Dark: true, Locale: "en-US"}))

		if !app.Exists("Take the agent's suggestion for all 3") {
			t.Fatal("expected take-all button to show Take the agent's suggestion for all 3")
		}
		if app.Exists("id:merge-option-agent-fallback-note") {
			t.Fatal("unexpected fallback note on valid agent merge suggestion")
		}
		app.Press("id:merge-take-all-agent")
		app.Settle()
		if got := app.Find("id:merge-chip-" + doorItem.ID).Text; got != "Agent" {
			t.Fatalf("resolved chip text = %q, want Agent", got)
		}
	})

	t.Run("commit_message_and_redraft", func(t *testing.T) {
		repoDir := makeTestChangesRepo(t)
		ed, err := editor.New(editor.DefaultSceneDoc(), nil)
		if err != nil {
			t.Fatal(err)
		}
		ed.WireDefaultAgentDrafters()

		var callCount atomic.Int32
		var lastPrompt string
		ed.AgentRunner = editor.AgentRunnerFunc(func(ctx context.Context, req editor.AgentRequest, emit func(editor.AgentEvent)) error {
			n := callCount.Add(1)
			lastPrompt = req.Prompt
			if n == 1 {
				emit(editor.AgentEvent{
					Kind: editor.AgentEventMessage,
					Text: `{"summary":"Add plank guard and ledge turn to level_01","description":"- slime_03 patrols the plank\n- slimes turn at ledges"}`,
				})
			} else {
				emit(editor.AgentEvent{
					Kind: editor.AgentEventMessage,
					Text: `{"summary":"Tune level_01 patrol and coin trail","description":"- Refined after redraft\n- Verified with 3 reviews","provenance":"Drafted from 3 reviews and a playtest"}`,
				})
			}
			emit(editor.AgentEvent{Kind: editor.AgentEventDone})
			return nil
		})

		if err := ed.OpenProject(filepath.Join(repoDir, "game.yaml")); err != nil {
			t.Fatalf("OpenProject: %v", err)
		}
		ed.NotifyAgentMCPConnected(editor.AgentClientInfo{Name: "claude-code", DisplayName: "Claude Code"})
		if err := ed.OpenChangesPanel(); err != nil {
			t.Fatalf("OpenChangesPanel: %v", err)
		}
		sess := ed.ChangesSession()
		if sess.DraftSource != "agent" {
			t.Fatalf("DraftSource = %q, want agent", sess.DraftSource)
		}
		if sess.DraftSummary != "Add plank guard and ledge turn to level_01" {
			t.Fatalf("DraftSummary = %q", sess.DraftSummary)
		}
		if sess.DraftProvenance != "Drafted by Claude Code" {
			t.Fatalf("DraftProvenance = %q, want Drafted by Claude Code", sess.DraftProvenance)
		}
		if sess.DraftFallbackNote != "" {
			t.Fatalf("unexpected DraftFallbackNote = %q", sess.DraftFallbackNote)
		}
		if !strings.Contains(lastPrompt, "scripts/slime.go") {
			t.Fatalf("commit prompt missing changed file path:\n%s", lastPrompt)
		}

		// Redraft asks the agent again and produces a new draft with review/playtest context.
		ed.SetChangesContext(3, "10 s, 0 falls, 3 of 3 coins reachable", 2)
		if err := ed.RedraftCommitMessage(); err != nil {
			t.Fatalf("RedraftCommitMessage: %v", err)
		}
		if callCount.Load() < 2 {
			t.Fatalf("expected agent to be called again on Redraft, got %d calls", callCount.Load())
		}
		if sess.DraftSummary != "Tune level_01 patrol and coin trail" {
			t.Fatalf("redrafted DraftSummary = %q", sess.DraftSummary)
		}
		if sess.DraftProvenance != "Drafted from 3 reviews and a playtest" {
			t.Fatalf("redrafted DraftProvenance = %q", sess.DraftProvenance)
		}
		if sess.DraftAttribution != "Made from 2 agent requests, reviewed and kept" {
			t.Fatalf("redrafted DraftAttribution = %q", sess.DraftAttribution)
		}

		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return editor.EditorView(cx, ed)
		}, nsgotest.Size(1440, 900), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Dark: true, Locale: "en-US"}))
		if got := app.Find("id:changes-draft-provenance").Text; got != "Drafted from 3 reviews and a playtest" {
			t.Fatalf("changes-draft-provenance = %q", got)
		}
		if app.Exists("id:changes-draft-fallback-note") {
			t.Fatal("unexpected changes-draft-fallback-note for valid agent commit draft")
		}
	})

	t.Run("automation_draft", func(t *testing.T) {
		dir := writeAutomationsProjectFixture(t)
		ed, err := editor.New(nil, testResolver())
		if err != nil {
			t.Fatal(err)
		}
		ed.WireDefaultAgentDrafters()
		if err := ed.OpenProject(dir); err != nil {
			t.Fatal(err)
		}

		var gotPrompt string
		ed.AgentRunner = editor.AgentRunnerFunc(func(ctx context.Context, req editor.AgentRequest, emit func(editor.AgentEvent)) error {
			gotPrompt = req.Prompt
			emit(editor.AgentEvent{
				Kind: editor.AgentEventMessage,
				Text: `{"id":"ios-frame-budget","name":"Before iOS export","enabled":true,"trigger":{"event":"before_export","platform":"ios"},"instruction":"runs a 60 fps mobile profile check and flags memory spikes"}`,
			})
			emit(editor.AgentEvent{Kind: editor.AgentEventDone})
			return nil
		})

		draft, err := ed.DraftAutomationFromWords("Before shipping to iPhone, verify 60 fps and watch memory")
		if err != nil {
			t.Fatalf("DraftAutomationFromWords: %v", err)
		}
		if !strings.Contains(gotPrompt, "Before shipping to iPhone, verify 60 fps and watch memory") {
			t.Fatalf("automation prompt missing user words:\n%s", gotPrompt)
		}
		if draft.Source != "agent" {
			t.Fatalf("draft.Source = %q, want agent", draft.Source)
		}
		if draft.FallbackNote != "" {
			t.Fatalf("unexpected draft.FallbackNote = %q", draft.FallbackNote)
		}
		if draft.Rule.ID != "ios-frame-budget" || draft.Rule.Trigger.Event != editor.AutomationTriggerBeforeExport || draft.Rule.Trigger.Platform != "ios" {
			t.Fatalf("unexpected agent rule: %+v", draft.Rule)
		}

		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return editor.EditorView(cx, ed)
		}, nsgotest.Size(1440, 900), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Dark: true, Locale: "en-US"}))
		app.Post(func() { ed.OpenSettingsPage(editor.SettingsPageAutomations) })
		app.Settle()

		if got := app.Find("id:automations-draft-source").Text; got != "Drafted by agent" {
			t.Fatalf("automations-draft-source = %q, want Drafted by agent", got)
		}
		if app.Exists("id:automations-draft-fallback-note") {
			t.Fatal("unexpected automations-draft-fallback-note for valid agent automation draft")
		}
	})
}

func TestAgentDraftersNoAgentConnectedUsesRuleLabels(t *testing.T) {
	t.Run("merge_rule_labels", func(t *testing.T) {
		baseDoc, mineDoc, theirsDoc := openTestMergeDocs(t)
		ed, err := editor.New(mineDoc.Clone(), nil)
		if err != nil {
			t.Fatal(err)
		}
		ed.WireDefaultAgentDrafters()

		if err := ed.OpenMergeConflictSession(editor.MergeConflictSessionConfig{
			ScenePath:   "scenes/level_01.scene.yaml",
			ProjectName: "dungeon-run",
			SceneName:   "level_01",
			Mine:        editor.MergeSideMeta{Branch: "feat/slime-patrol", Author: "you", Commit: "9f3c2d1"},
			Theirs:      editor.MergeSideMeta{Branch: "origin/main", Author: "mia", Commit: "7c21f0e"},
			BaseDoc:     baseDoc,
			MineDoc:     mineDoc,
			TheirsDoc:   theirsDoc,
		}); err != nil {
			t.Fatalf("OpenMergeConflictSession: %v", err)
		}
		if ed.ConnectDialogOpen() {
			t.Fatal("no-agent fallback must not open the Connect dialog")
		}
		sess := ed.MergeSession()
		for _, item := range sess.Conflicts {
			if item.Agent.Source != "rule" || item.Agent.Title != "Suggested by rule" {
				t.Fatalf("conflict %s = (%q, %q), want (rule, Suggested by rule)", item.ID, item.Agent.Source, item.Agent.Title)
			}
			if item.Agent.FallbackNote != "" {
				t.Fatalf("conflict %s unexpected FallbackNote = %q when no agent connected", item.ID, item.Agent.FallbackNote)
			}
		}

		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return editor.EditorView(cx, ed)
		}, nsgotest.Size(1440, 900), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Dark: true, Locale: "en-US"}))
		if !app.Exists("Take the rule's suggestion for all 3") {
			t.Fatal("expected take-all button to show Take the rule's suggestion for all 3")
		}
		if !app.Exists("Suggested by rule") {
			t.Fatal("expected Suggested by rule text in merge option card")
		}
		if app.Exists("id:merge-option-agent-fallback-note") {
			t.Fatal("unexpected fallback note when no agent is connected")
		}
		app.Press("id:merge-take-all-agent")
		app.Settle()
		firstID := sess.Conflicts[0].ID
		if got := app.Find("id:merge-chip-" + firstID).Text; got != "Rule" {
			t.Fatalf("resolved chip text = %q, want Rule", got)
		}
	})

	t.Run("commit_rule_label", func(t *testing.T) {
		repoDir := makeTestChangesRepo(t)
		ed, err := editor.New(editor.DefaultSceneDoc(), nil)
		if err != nil {
			t.Fatal(err)
		}
		ed.WireDefaultAgentDrafters()

		if err := ed.OpenProject(filepath.Join(repoDir, "game.yaml")); err != nil {
			t.Fatal(err)
		}
		if err := ed.OpenChangesPanel(); err != nil {
			t.Fatal(err)
		}
		ed.SetChangesContext(3, "10 s, 0 falls, 3 of 3 coins reachable", 2)
		if err := ed.RedraftCommitMessage(); err != nil {
			t.Fatal(err)
		}
		if ed.ConnectDialogOpen() {
			t.Fatal("no-agent commit fallback must not open the Connect dialog")
		}
		sess := ed.ChangesSession()
		if sess.DraftSource != "rule" {
			t.Fatalf("DraftSource = %q, want rule", sess.DraftSource)
		}
		if sess.DraftProvenance != "Drafted from files" {
			t.Fatalf("DraftProvenance = %q, want Drafted from files", sess.DraftProvenance)
		}
		if sess.DraftFallbackNote != "" {
			t.Fatalf("unexpected DraftFallbackNote = %q", sess.DraftFallbackNote)
		}

		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return editor.EditorView(cx, ed)
		}, nsgotest.Size(1440, 900), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Dark: true, Locale: "en-US"}))
		if got := app.Find("id:changes-draft-provenance").Text; got != "Drafted from files" {
			t.Fatalf("changes-draft-provenance = %q, want Drafted from files", got)
		}
		if app.Exists("id:changes-draft-fallback-note") {
			t.Fatal("unexpected fallback note when no agent is connected")
		}
	})

	t.Run("automation_rule_label", func(t *testing.T) {
		dir := writeAutomationsProjectFixture(t)
		ed, err := editor.New(nil, testResolver())
		if err != nil {
			t.Fatal(err)
		}
		ed.WireDefaultAgentDrafters()
		if err := ed.OpenProject(dir); err != nil {
			t.Fatal(err)
		}

		draft, err := ed.DraftAutomationFromWords("Before iOS export, check frame time on a phone profile")
		if err != nil {
			t.Fatalf("DraftAutomationFromWords: %v", err)
		}
		if ed.ConnectDialogOpen() {
			t.Fatal("no-agent automation fallback must not open the Connect dialog")
		}
		if draft.Source != "rule" {
			t.Fatalf("draft.Source = %q, want rule", draft.Source)
		}
		if draft.FallbackNote != "" {
			t.Fatalf("unexpected draft.FallbackNote = %q", draft.FallbackNote)
		}

		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return editor.EditorView(cx, ed)
		}, nsgotest.Size(1440, 900), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Dark: true, Locale: "en-US"}))
		app.Post(func() { ed.OpenSettingsPage(editor.SettingsPageAutomations) })
		app.Settle()

		if got := app.Find("id:automations-draft-source").Text; got != "Suggested by rule" {
			t.Fatalf("automations-draft-source = %q, want Suggested by rule", got)
		}
		if app.Exists("id:automations-draft-fallback-note") {
			t.Fatal("unexpected fallback note when no agent is connected")
		}
	})
}

func TestAgentDraftersMalformedAnswerFallsBackWithVisibleNote(t *testing.T) {
	t.Run("merge_malformed_and_mixed", func(t *testing.T) {
		baseDoc, mineDoc, theirsDoc := openTestMergeDocs(t)
		ed, err := editor.New(mineDoc.Clone(), nil)
		if err != nil {
			t.Fatal(err)
		}
		ed.WireDefaultAgentDrafters()

		// Door returns malformed prose/invalid JSON, Knight returns unknown JSON field, slime_02 returns valid JSON.
		ed.AgentRunner = editor.AgentRunnerFunc(func(ctx context.Context, req editor.AgentRequest, emit func(editor.AgentEvent)) error {
			switch {
			case strings.Contains(req.Prompt, `"objectId":"door"`):
				emit(editor.AgentEvent{Kind: editor.AgentEventMessage, Text: "Sure! Pick Mine for the door."})
			case strings.Contains(req.Prompt, `"objectId":"knight"`):
				emit(editor.AgentEvent{Kind: editor.AgentEventMessage, Text: `{"meta":"ok","yaml":"id: wrong_id\nx: 1","reason":"bad id","extra":1}`})
			default:
				emit(editor.AgentEvent{Kind: editor.AgentEventMessage, Text: `{"meta":"deleted","yaml":"","reason":"Keep main's deletion of slime_02.","deleted":true}`})
			}
			emit(editor.AgentEvent{Kind: editor.AgentEventDone})
			return nil
		})

		if err := ed.OpenMergeConflictSession(editor.MergeConflictSessionConfig{
			ScenePath:   "scenes/level_01.scene.yaml",
			ProjectName: "dungeon-run",
			SceneName:   "level_01",
			Mine:        editor.MergeSideMeta{Branch: "feat/slime-patrol", Author: "you", Commit: "9f3c2d1"},
			Theirs:      editor.MergeSideMeta{Branch: "origin/main", Author: "mia", Commit: "7c21f0e"},
			BaseDoc:     baseDoc,
			MineDoc:     mineDoc,
			TheirsDoc:   theirsDoc,
		}); err != nil {
			t.Fatal(err)
		}

		sess := ed.MergeSession()
		var doorItem *editor.MergeConflictItem
		for i := range sess.Conflicts {
			item := &sess.Conflicts[i]
			switch item.ObjectID {
			case "door", "knight":
				if item.Agent.Source != "rule" || item.Agent.Title != "Suggested by rule" {
					t.Fatalf("%s expected rule fallback, got (%q, %q)", item.ObjectID, item.Agent.Source, item.Agent.Title)
				}
				if !strings.Contains(item.Agent.FallbackNote, "malformed") {
					t.Fatalf("%s FallbackNote = %q, want malformed note", item.ObjectID, item.Agent.FallbackNote)
				}
				if item.ObjectID == "door" {
					doorItem = item
				}
			case "slime_02":
				if item.Agent.Source != "agent" || item.Agent.FallbackNote != "" {
					t.Fatalf("slime_02 expected valid agent answer, got (%q, %q)", item.Agent.Source, item.Agent.FallbackNote)
				}
			}
		}

		if err := ed.FocusMergeConflict(doorItem.ID); err != nil {
			t.Fatal(err)
		}
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return editor.EditorView(cx, ed)
		}, nsgotest.Size(1440, 900), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Dark: true, Locale: "en-US"}))

		if !app.Exists("id:merge-option-agent-fallback-note") {
			t.Fatal("expected visible merge-option-agent-fallback-note for malformed agent answer")
		}
		if !app.Exists("Take all 3 suggestions") {
			t.Fatal("expected mixed take-all button to show Take all 3 suggestions")
		}
	})

	t.Run("commit_malformed_and_failed", func(t *testing.T) {
		repoDir := makeTestChangesRepo(t)
		ed, err := editor.New(editor.DefaultSceneDoc(), nil)
		if err != nil {
			t.Fatal(err)
		}
		ed.WireDefaultAgentDrafters()

		// Return invalid JSON (multiline summary fails validation).
		ed.AgentRunner = editor.AgentRunnerFunc(func(ctx context.Context, req editor.AgentRequest, emit func(editor.AgentEvent)) error {
			emit(editor.AgentEvent{Kind: editor.AgentEventMessage, Text: `{"summary":"Line one\nLine two","description":"bad"}`})
			emit(editor.AgentEvent{Kind: editor.AgentEventDone})
			return nil
		})

		if err := ed.OpenProject(filepath.Join(repoDir, "game.yaml")); err != nil {
			t.Fatal(err)
		}
		if err := ed.OpenChangesPanel(); err != nil {
			t.Fatal(err)
		}
		sess := ed.ChangesSession()
		if sess.DraftSource != "rule" || sess.DraftProvenance != "Drafted from files" {
			t.Fatalf("malformed commit fallback = (%q, %q), want (rule, Drafted from files)", sess.DraftSource, sess.DraftProvenance)
		}
		if !strings.Contains(sess.DraftFallbackNote, "malformed") {
			t.Fatalf("DraftFallbackNote = %q, want malformed note", sess.DraftFallbackNote)
		}

		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return editor.EditorView(cx, ed)
		}, nsgotest.Size(1440, 900), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Dark: true, Locale: "en-US"}))
		if !app.Exists("id:changes-draft-fallback-note") {
			t.Fatal("expected visible changes-draft-fallback-note")
		}
		if got := app.Find("id:changes-draft-provenance").Text; got != "Drafted from files" {
			t.Fatalf("changes-draft-provenance = %q, want Drafted from files", got)
		}

		// Runner transport failure also falls back with a visible failure note.
		ed.AgentRunner = editor.AgentRunnerFunc(func(ctx context.Context, req editor.AgentRequest, emit func(editor.AgentEvent)) error {
			return errors.New("upstream 503")
		})
		app.Post(func() { _ = ed.RedraftCommitMessage() })
		app.Settle()
		if !strings.Contains(ed.ChangesSession().DraftFallbackNote, "failed") {
			t.Fatalf("failed DraftFallbackNote = %q, want failed note", ed.ChangesSession().DraftFallbackNote)
		}
	})

	t.Run("automation_malformed", func(t *testing.T) {
		dir := writeAutomationsProjectFixture(t)
		ed, err := editor.New(nil, testResolver())
		if err != nil {
			t.Fatal(err)
		}
		ed.WireDefaultAgentDrafters()
		if err := ed.OpenProject(dir); err != nil {
			t.Fatal(err)
		}

		// Return JSON with an invalid trigger.event.
		ed.AgentRunner = editor.AgentRunnerFunc(func(ctx context.Context, req editor.AgentRequest, emit func(editor.AgentEvent)) error {
			emit(editor.AgentEvent{
				Kind: editor.AgentEventMessage,
				Text: `{"id":"bad-auto","name":"Bad","trigger":{"event":"whenever_i_blink"},"instruction":"do stuff"}`,
			})
			emit(editor.AgentEvent{Kind: editor.AgentEventDone})
			return nil
		})

		draft, err := ed.DraftAutomationFromWords("Before iOS export, check frame time on a phone profile")
		if err != nil {
			t.Fatalf("DraftAutomationFromWords should fall back to rule, got err: %v", err)
		}
		if draft.Source != "rule" {
			t.Fatalf("draft.Source = %q, want rule", draft.Source)
		}
		if !strings.Contains(draft.FallbackNote, "malformed") {
			t.Fatalf("draft.FallbackNote = %q, want malformed note", draft.FallbackNote)
		}
		if draft.Rule.Trigger.Event != editor.AutomationTriggerBeforeExport || draft.Rule.Trigger.Platform != "ios" {
			t.Fatalf("expected keyword fallback rule, got %+v", draft.Rule)
		}

		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return editor.EditorView(cx, ed)
		}, nsgotest.Size(1440, 900), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Dark: true, Locale: "en-US"}))
		app.Post(func() { ed.OpenSettingsPage(editor.SettingsPageAutomations) })
		app.Settle()

		if got := app.Find("id:automations-draft-source").Text; got != "Suggested by rule" {
			t.Fatalf("automations-draft-source = %q, want Suggested by rule", got)
		}
		if !app.Exists("id:automations-draft-fallback-note") {
			t.Fatal("expected visible automations-draft-fallback-note")
		}
	})
}

func TestAgentDraftersBuiltInRouteLoopbackServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":    "chatcmpl-test",
			"model": "qwen2.5-coder",
			"choices": []map[string]any{
				{
					"index": 0,
					"message": map[string]any{
						"role":    "assistant",
						"content": `{"id":"nightly-playtest","name":"Every night","enabled":true,"trigger":{"event":"daily","time":"02:30"},"instruction":"runs 20 headless playtests on all floors"}`,
					},
					"finish_reason": "stop",
				},
			},
		})
	}))
	defer srv.Close()

	dir := writeAutomationsProjectFixture(t)
	ed, err := editor.New(nil, testResolver())
	if err != nil {
		t.Fatal(err)
	}
	ed.WireDefaultAgentDrafters()
	if err := ed.OpenProject(dir); err != nil {
		t.Fatal(err)
	}
	ed.BuiltInHTTPClient = srv.Client()
	if err := ed.SetBuiltInConnectionConfig(editor.BuiltInConnectionConfig{
		Provider:  "Local model",
		Format:    editor.BuiltInFormatOpenAI,
		Endpoint:  srv.URL,
		Model:     "qwen2.5-coder",
		FastModel: "qwen2.5-coder",
	}); err != nil {
		t.Fatalf("SetBuiltInConnectionConfig: %v", err)
	}

	draft, err := ed.DraftAutomationFromWords("Every night at 2:30, run 20 playtests across all floors")
	if err != nil {
		t.Fatalf("DraftAutomationFromWords via built-in route: %v", err)
	}
	if draft.Source != "agent" {
		t.Fatalf("draft.Source = %q, want agent", draft.Source)
	}
	if draft.Rule.ID != "nightly-playtest" || draft.Rule.Trigger.Event != editor.AutomationTriggerDaily || draft.Rule.Trigger.Time != "02:30" {
		t.Fatalf("unexpected built-in drafted rule: %+v", draft.Rule)
	}
}
