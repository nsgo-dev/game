// Package spawn is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package spawn schedules deterministic enemy spawn events from versioned YAML.
package spawn

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"sort"

	"github.com/nsgo-dev/game/internal/detmath"
	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/random"
	"go.yaml.in/yaml/v3"
)

const fixDocument = "fix the spawn YAML: version 1, a positive maxLive, and waves whose groups name an enemy with a positive count"

// CurrentVersion is the YAML spawn document version.
const CurrentVersion = 1

// Vec2 is a 2D position.
type Vec2 struct{ X, Y float64 }

// Rect is an axis-aligned view rectangle.
type Rect struct{ Min, Max Vec2 }

// Contains reports whether p lies inside r.
func (r Rect) Contains(p Vec2) bool {
	return p.X >= r.Min.X && p.X <= r.Max.X && p.Y >= r.Min.Y && p.Y <= r.Max.Y
}

// Document defines waves and the live-spawn cap.
type Document struct {
	Version int    `yaml:"version"`
	MaxLive int    `yaml:"maxLive"`
	Waves   []Wave `yaml:"waves"`
}

// Wave schedules groups at elapsed time At.
type Wave struct {
	At     float64 `yaml:"at"`
	Groups []Group `yaml:"groups"`
}

// Group describes repeated enemy spawns: Count spawns of Enemy, the first when its wave starts and one more every Interval seconds, or all at once when Interval is 0, each placed RingRadius beyond the view.
type Group struct {
	Enemy      string  `yaml:"enemy"`
	Count      int     `yaml:"count"`
	Interval   float64 `yaml:"interval,omitempty"`
	RingRadius float64 `yaml:"ringRadius,omitempty"`
}

// Spawn is one emitted enemy event.
type Spawn struct {
	// Enemy is the group's enemy name.
	Enemy string
	// Position is where to place the enemy, from RingPosition.
	Position Vec2
	// Wave is the index of the group's wave in Document.Waves as written.
	Wave int
}

// Parse decodes and validates one versioned spawn document. It refuses unknown fields and a second YAML document, and returns a *loaderr.Error.
func Parse(data []byte) (*Document, error) {
	var d Document
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&d); err != nil {
		return nil, loaderr.Locate(fmt.Errorf("spawn: decode: %w", err), "", data, fixDocument)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			err = loaderr.Errorf("", "keep one YAML document in the spawn file; remove the trailing --- document", "spawn: unexpected trailing YAML document")
		}
		return nil, loaderr.Locate(err, "", data, fixDocument)
	}
	if err := Validate(&d); err != nil {
		return nil, loaderr.Locate(err, "", data, fixDocument)
	}
	return &d, nil
}

// Encode validates and writes a deterministic spawn document.
func (d *Document) Encode() ([]byte, error) {
	if err := Validate(d); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	e := yaml.NewEncoder(&b)
	e.SetIndent(2)
	if err := e.Encode(d); err != nil {
		_ = e.Close()
		return nil, err
	}
	if err := e.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Validate reports a wrong version, a maxLive below 1, and a wave or group value that is negative, NaN or infinite, a group without an enemy, or a group count below 1.
func Validate(d *Document) error {
	if d == nil {
		return loaderr.Errorf("", "pass a non-nil *spawn.Document", "spawn: nil document")
	}
	if d.Version != CurrentVersion {
		return loaderr.Errorf("version", fmt.Sprintf("set version: %d", CurrentVersion), "spawn: unsupported version %d", d.Version)
	}
	if d.MaxLive < 1 {
		return loaderr.Errorf("maxLive", "set maxLive to the most enemies alive at once, 1 or more", "spawn: maxLive %d must be positive", d.MaxLive)
	}
	for wi, w := range d.Waves {
		if !nonNegative(w.At) {
			return loaderr.Errorf(fmt.Sprintf("waves[%d].at", wi), "set at to the wave's start in seconds, 0 or more", "spawn: wave %d at %v must be finite and non-negative", wi, w.At)
		}
		for gi, g := range w.Groups {
			path := fmt.Sprintf("waves[%d].groups[%d]", wi, gi)
			switch {
			case g.Enemy == "":
				return loaderr.Errorf(path+".enemy", "name the enemy the group spawns", "spawn: wave %d group %d has no enemy", wi, gi)
			case g.Count < 1:
				return loaderr.Errorf(path+".count", "set count to 1 or more", "spawn: wave %d group %d count %d must be positive", wi, gi, g.Count)
			case !nonNegative(g.Interval):
				return loaderr.Errorf(path+".interval", "set interval to the seconds between spawns, 0 or more", "spawn: wave %d group %d interval %v must be finite and non-negative", wi, gi, g.Interval)
			case !nonNegative(g.RingRadius):
				return loaderr.Errorf(path+".ringRadius", "set ringRadius to a distance beyond the view, 0 or more", "spawn: wave %d group %d ringRadius %v must be finite and non-negative", wi, gi, g.RingRadius)
			}
		}
	}
	return nil
}

func nonNegative(v float64) bool { return v >= 0 && !math.IsInf(v, 0) }

// Director advances waves and emits events without creating game entities.
type Director struct {
	doc     *Document
	stream  *random.Stream
	elapsed float64
	// order lists wave indexes by start time; first[w] is the index in next of wave w's first group, in document order.
	order []int
	first []int
	next  []int
	live  int
	// maxPerStep caps how many spawns one step emits, 0 when unbounded.
	maxPerStep int
	// maxLive overrides the document's maxLive, 0 when the document's value applies.
	maxLive int
}

// NewDirector returns a deterministic director for a copy of doc and stream. It panics if doc or stream is nil.
func NewDirector(doc *Document, stream *random.Stream) *Director {
	if doc == nil || stream == nil {
		panic("spawn: nil document or stream")
	}
	copyDoc := *doc
	copyDoc.Waves = make([]Wave, len(doc.Waves))
	first := make([]int, len(doc.Waves))
	order := make([]int, len(doc.Waves))
	n := 0
	for i, w := range doc.Waves {
		copyDoc.Waves[i] = Wave{At: w.At, Groups: append([]Group(nil), w.Groups...)}
		first[i] = n
		order[i] = i
		n += len(w.Groups)
	}
	sort.SliceStable(order, func(i, j int) bool { return copyDoc.Waves[order[i]].At < copyDoc.Waves[order[j]].At })
	return &Director{doc: &copyDoc, stream: stream, order: order, first: first, next: make([]int, n)}
}

// Live returns the number of live entities the cap counts: the last SetLive value plus every spawn Step has emitted since.
func (d *Director) Live() int { return d.live }

// SetLive sets the live-entity count used by the cap, such as after enemies die. Negative values count as 0.
func (d *Director) SetLive(n int) {
	if n < 0 {
		n = 0
	}
	d.live = n
}

// SetMaxPerStep caps how many spawns one step emits, so a refill of the live cap spreads over several steps instead of arriving as one burst on the same ring at the same instant; 0 or less removes the cap. The spawns a step holds back stay due, so later steps emit them as room opens. The cap is runtime state, like the director's other settings, and is not part of State.
func (d *Director) SetMaxPerStep(n int) {
	if n < 0 {
		n = 0
	}
	d.maxPerStep = n
}

// MaxPerStep returns the per-step spawn cap, 0 when one step may emit as many spawns as the live cap allows.
func (d *Director) MaxPerStep() int { return d.maxPerStep }

// SetMaxLive replaces the document's maxLive while the director runs, so a game can grow or shrink the live cap with difficulty, time or the number of players; 0 or less restores the document's value. Lowering it below Live emits nothing until enough enemies die, and the spawns the cap holds back stay due. Like MaxPerStep it is runtime configuration and is not part of State.
func (d *Director) SetMaxLive(n int) {
	if n < 0 {
		n = 0
	}
	d.maxLive = n
}

// MaxLive returns the live cap a step applies: the SetMaxLive value when one is set, else the document's maxLive.
func (d *Director) MaxLive() int {
	if d.maxLive > 0 {
		return d.maxLive
	}
	return d.doc.MaxLive
}

// Step advances elapsed time by dt seconds and emits the spawns that are due, earlier waves first, placed around target outside view. It never lets Live exceed MaxLive, and emits at most MaxPerStep per step when that is set: it counts each emitted spawn in Live and holds back the spawns the cap or the per-step limit blocks until a later step. A dt that is not positive and finite emits nothing. A game that steps every frame should call AppendStep with a reused buffer instead.
func (d *Director) Step(dt float64, view Rect, target Vec2) []Spawn {
	return d.AppendStep(nil, dt, view, target)
}

// AppendStep is Step writing into dst instead of a new slice, and returns the extended slice, so a game can reuse one buffer and allocate nothing while it emits spawns. Pass nil to start a new slice, as Step does.
func (d *Director) AppendStep(dst []Spawn, dt float64, view Rect, target Vec2) []Spawn {
	if !(dt > 0) || math.IsInf(dt, 0) {
		return dst
	}
	d.elapsed += dt
	limit := d.MaxLive() - d.live
	if limit < 0 {
		limit = 0
	}
	if d.maxPerStep > 0 && limit > d.maxPerStep {
		limit = d.maxPerStep
	}
	emitted := 0
	for _, wi := range d.order {
		w := d.doc.Waves[wi]
		if d.elapsed < w.At {
			continue
		}
		for gi, g := range w.Groups {
			idx := d.first[wi] + gi
			k := d.next[idx]
			due := d.dueCount(g, w.At)
			for k < due && emitted < limit {
				dst = append(dst, Spawn{Enemy: g.Enemy, Position: RingPosition(d.stream, target, view, g.RingRadius), Wave: wi})
				k++
				emitted++
			}
			d.next[idx] = k
		}
	}
	d.live += emitted
	return dst
}

// SkipDue marks every spawn that is due at the current elapsed time as done, including the spawns the cap or the per-step limit held back, so a director that kept stepping while the game wanted no spawns does not release its whole backlog later. It returns how many spawns it dropped. Spawns that come due afterwards are emitted as usual.
func (d *Director) SkipDue() int {
	dropped := 0
	for _, wi := range d.order {
		w := d.doc.Waves[wi]
		if d.elapsed < w.At {
			continue
		}
		for gi, g := range w.Groups {
			idx := d.first[wi] + gi
			due := d.dueCount(g, w.At)
			if k := d.next[idx]; k < due {
				dropped += due - k
				d.next[idx] = due
			}
		}
	}
	return dropped
}

// dueCount returns how many spawns of g have come due since the wave started at at, by elapsed time: the whole count when the group has no interval, else one more than the intervals that have passed, capped at the count.
func (d *Director) dueCount(g Group, at float64) int {
	if g.Interval <= 0 {
		return g.Count
	}
	if n := math.Floor((d.elapsed-at)/g.Interval) + 1; n < float64(g.Count) {
		return int(n)
	}
	return g.Count
}

// RingPosition chooses a deterministic point on a circle around target that lies outside view: its radius is the distance from target to view's farthest corner plus margin, so a margin above 0 keeps the point off view's edge. A negative margin counts as 0. It draws one value from s.
func RingPosition(s *random.Stream, target Vec2, view Rect, margin float64) Vec2 {
	if margin < 0 {
		margin = 0
	}
	far := math.Max(math.Abs(view.Min.X-target.X), math.Abs(view.Max.X-target.X))
	farY := math.Max(math.Abs(view.Min.Y-target.Y), math.Abs(view.Max.Y-target.Y))
	r := detmath.Hypot(far, farY) + margin
	a := s.Range(0, 2*math.Pi)
	return Vec2{detmath.MulAdd64(detmath.Cos(a), r, target.X), detmath.MulAdd64(detmath.Sin(a), r, target.Y)}
}

// State returns replay-safe director state.
func (d *Director) State() State {
	return State{Elapsed: d.elapsed, Next: append([]int(nil), d.next...), Live: d.live, Random: d.stream.State()}
}

// State is a serializable director snapshot.
type State struct {
	Elapsed float64      `yaml:"elapsed"`
	Next    []int        `yaml:"next"`
	Live    int          `yaml:"live"`
	Random  random.State `yaml:"random"`
}

// SetState restores a director snapshot taken from a director of the same document.
func (d *Director) SetState(s State) {
	d.elapsed = s.Elapsed
	d.next = make([]int, len(d.next))
	copy(d.next, s.Next)
	d.live = s.Live
	d.stream.SetState(s.Random)
}
