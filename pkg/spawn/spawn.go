// Package spawn is experimental: its API and documented formats may change in a minor release. See the API stability policy.
// schedules deterministic enemy spawn events from versioned YAML.
package spawn

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"sort"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/random"
	"go.yaml.in/yaml/v3"
)

const fixDocument = "fix the spawn YAML: version 1, a positive maxLive, maxPerStep 0 or more, and waves whose groups name an enemy with a positive count"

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

// Document defines waves, the live-spawn cap and the per-step spawn limit.
type Document struct {
	Version int `yaml:"version"`
	MaxLive int `yaml:"maxLive"`
	// MaxPerStep is the most spawns one Step emits; spawns past it stay due for later steps. 0 means no limit. Because it counts per Step call, the spawn rate it allows depends on how often the game steps the director.
	MaxPerStep int    `yaml:"maxPerStep,omitempty"`
	Waves      []Wave `yaml:"waves"`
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

// Validate reports a wrong version, a maxLive below 1, a negative maxPerStep, and a wave or group value that is negative, NaN or infinite, a group without an enemy, or a group count below 1.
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
	if d.MaxPerStep < 0 {
		return loaderr.Errorf("maxPerStep", "set maxPerStep to the most spawns one step emits, or 0 for no limit", "spawn: maxPerStep %d must not be negative", d.MaxPerStep)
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

// Step advances elapsed time by dt seconds and emits the spawns that are due, earlier waves first, placed around target outside view. It never lets Live exceed maxLive and never emits more than maxPerStep when that is set: it counts each emitted spawn in Live and holds back the spawns either limit blocks until a later step. A dt that is not positive and finite emits nothing. Step returns a new slice; AppendStep reuses one.
func (d *Director) Step(dt float64, view Rect, target Vec2) []Spawn {
	if !(dt > 0) || math.IsInf(dt, 0) {
		return nil
	}
	return d.AppendStep([]Spawn{}, dt, view, target)
}

// AppendStep is Step appending the emitted spawns to dst and returning the extended slice, so a game that steps every frame can reuse one buffer (dst[:0]) and allocate nothing once it has grown. A dt that is not positive and finite emits nothing and returns dst unchanged.
func (d *Director) AppendStep(dst []Spawn, dt float64, view Rect, target Vec2) []Spawn {
	if !(dt > 0) || math.IsInf(dt, 0) {
		return dst
	}
	d.elapsed += dt
	start := len(dst)
	for _, wi := range d.order {
		w := d.doc.Waves[wi]
		if d.elapsed < w.At {
			continue
		}
		for gi, g := range w.Groups {
			idx := d.first[wi] + gi
			k := d.next[idx]
			due := d.dueCount(w, g)
			for k < due && d.live+len(dst)-start < d.doc.MaxLive && (d.doc.MaxPerStep == 0 || len(dst)-start < d.doc.MaxPerStep) {
				dst = append(dst, Spawn{Enemy: g.Enemy, Position: RingPosition(d.stream, target, view, g.RingRadius), Wave: wi})
				k++
			}
			d.next[idx] = k
		}
	}
	d.live += len(dst) - start
	return dst
}

// SkipDue marks every spawn that is due at the current elapsed time as done without emitting it, so spawns held back by maxLive or maxPerStep, or that came due while the game did not want this director to spawn, are dropped instead of arriving on a later step. Spawns that come due afterwards are unaffected. It draws nothing from the stream and leaves Live unchanged.
func (d *Director) SkipDue() {
	for _, wi := range d.order {
		w := d.doc.Waves[wi]
		if d.elapsed < w.At {
			continue
		}
		for gi, g := range w.Groups {
			idx := d.first[wi] + gi
			if due := d.dueCount(w, g); d.next[idx] < due {
				d.next[idx] = due
			}
		}
	}
}

// dueCount is how many of g's spawns are due by the current elapsed time, for a wave that has started.
func (d *Director) dueCount(w Wave, g Group) int {
	if g.Interval > 0 {
		if n := math.Floor((d.elapsed-w.At)/g.Interval) + 1; n < float64(g.Count) {
			return int(n)
		}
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
	r := math.Hypot(far, farY) + margin
	a := s.Range(0, 2*math.Pi)
	return Vec2{target.X + math.Cos(a)*r, target.Y + math.Sin(a)*r}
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
