//go:build !release

package entities_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/entities"
)

func TestParQueryRefusesStructuralMutationsDev(t *testing.T) {
	type extraComp struct{ V int }
	type unseenComp struct{ V int }

	for _, workers := range []int{1, 4} {
		cases := []struct {
			name string
			op   func(w *entities.World, e entities.Entity, h *entities.Hierarchy2D, cmds *entities.Commands, snap entities.WorldSnapshot)
		}{
			{"World.Spawn", func(w *entities.World, _ entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				w.Spawn()
			}},
			{"World.Destroy", func(w *entities.World, e entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				w.Destroy(e)
			}},
			{"World.Clear", func(w *entities.World, _ entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				w.Clear()
			}},
			{"World.Reset", func(w *entities.World, _ entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				w.Reset()
			}},
			{"World.Dispose", func(w *entities.World, _ entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				w.Dispose()
			}},
			{"World.Restore", func(w *entities.World, _ entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, snap entities.WorldSnapshot) {
				_ = w.Restore(snap)
			}},
			{"World.ApplyCommands", func(w *entities.World, _ entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				w.ApplyCommands()
			}},
			{"Set", func(w *entities.World, e entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				entities.Set(w, e, extraComp{V: 7})
			}},
			{"Remove", func(w *entities.World, e entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				entities.Remove[parPos](w, e)
			}},
			{"Store.Set", func(w *entities.World, e entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				entities.Component[parPos](w).Set(e, parPos{X: 99})
			}},
			{"Store.Remove", func(w *entities.World, e entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				entities.Component[parPos](w).Remove(e)
			}},
			{"Component.NewStore", func(w *entities.World, _ entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				_ = entities.Component[unseenComp](w)
			}},
			{"Commands.Spawn", func(_ *entities.World, _ entities.Entity, _ *entities.Hierarchy2D, cmds *entities.Commands, _ entities.WorldSnapshot) {
				cmds.Spawn(nil)
			}},
			{"Commands.Destroy", func(_ *entities.World, e entities.Entity, _ *entities.Hierarchy2D, cmds *entities.Commands, _ entities.WorldSnapshot) {
				cmds.Destroy(e)
			}},
			{"Commands.Defer", func(_ *entities.World, _ entities.Entity, _ *entities.Hierarchy2D, cmds *entities.Commands, _ entities.WorldSnapshot) {
				cmds.Defer(func(*entities.World) {})
			}},
			{"SetLater", func(_ *entities.World, e entities.Entity, _ *entities.Hierarchy2D, cmds *entities.Commands, _ entities.WorldSnapshot) {
				entities.SetLater(cmds, e, extraComp{V: 1})
			}},
			{"RemoveLater", func(_ *entities.World, e entities.Entity, _ *entities.Hierarchy2D, cmds *entities.Commands, _ entities.WorldSnapshot) {
				entities.RemoveLater[parPos](cmds, e)
			}},
			{"World.OnSpawn", func(w *entities.World, _ entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				w.OnSpawn(func(entities.Entity) {})
			}},
			{"World.OnDestroy", func(w *entities.World, _ entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				w.OnDestroy(func(entities.Entity) {})
			}},
			{"OnAdd", func(w *entities.World, _ entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				entities.OnAdd[parPos](w, func(entities.Entity, *parPos) {})
			}},
			{"OnRemove", func(w *entities.World, _ entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				entities.OnRemove[parPos](w, func(entities.Entity, *parPos) {})
			}},
			{"MarkChanged", func(w *entities.World, e entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				entities.MarkChanged[parPos](w, e)
			}},
			{"Mut", func(w *entities.World, e entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				entities.Mut[parPos](w, e)
			}},
			{"World.ChangeTick", func(w *entities.World, _ entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				w.ChangeTick()
			}},
			{"RegisterCodec", func(w *entities.World, _ entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				_ = entities.RegisterCodec[extraComp](w, "extra")
			}},
			{"DecodeComponent", func(w *entities.World, e entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				_ = w.DecodeComponent(e, "pos", json.RawMessage(`{"X":1,"Y":2}`))
			}},
			{"RemoveComponent", func(w *entities.World, e entities.Entity, _ *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				_, _ = w.RemoveComponent(e, "pos")
			}},
			{"Hierarchy2D.SetLocal", func(_ *entities.World, e entities.Entity, h *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				h.SetLocal(e, entities.IdentityTransform2D())
			}},
			{"Hierarchy2D.SetParent", func(_ *entities.World, e entities.Entity, h *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				_ = h.SetParent(e, entities.Zero, false)
			}},
			{"Hierarchy2D.Sync", func(_ *entities.World, _ entities.Entity, h *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				h.Sync()
			}},
			{"Hierarchy2D.DestroyWithPolicy", func(_ *entities.World, e entities.Entity, h *entities.Hierarchy2D, _ *entities.Commands, _ entities.WorldSnapshot) {
				h.DestroyWithPolicy(e, entities.RemoveDetach)
			}},
		}

		for _, tc := range cases {
			t.Run(fmt.Sprintf("workers=%d/%s", workers, tc.name), func(t *testing.T) {
				w, all := makeParWorld(128)
				_ = entities.RegisterCodec[parPos](w, "pos")
				h := w.Hierarchy2D()
				cmds := w.Commands()
				snap, err := w.Snapshot()
				if err != nil {
					t.Fatal(err)
				}
				target := all[64] // even index -> has both parPos and parVel
				countBefore := w.Count()

				var recovered any
				func() {
					defer func() { recovered = recover() }()
					entities.ParEach2(w, entities.ParOptions{Workers: workers, ChunkSize: 16}, func(e entities.Entity, _ *parPos, _ *parVel) {
						if e == target {
							tc.op(w, e, h, cmds, snap)
						}
					})
				}()
				if recovered == nil {
					t.Fatalf("expected panic for %s during ParEach2(workers=%d)", tc.name, workers)
				}
				msg := fmt.Sprint(recovered)
				if !strings.Contains(msg, "forbidden during parallel query") {
					t.Fatalf("unexpected panic message for %s: %q", tc.name, msg)
				}
				if w.Disposed() {
					t.Fatalf("world was disposed despite refused %s", tc.name)
				}
				if w.Count() != countBefore || !w.Alive(target) {
					t.Fatalf("world state mutated by refused %s: count=%d (want %d), alive=%v", tc.name, w.Count(), countBefore, w.Alive(target))
				}
				// Verify the world is cleanly unlocked after panic recovery.
				fresh := w.Spawn()
				if fresh == entities.Zero {
					t.Fatalf("world remained locked after recovered %s panic", tc.name)
				}
			})
		}
	}
}
