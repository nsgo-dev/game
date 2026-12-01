package detmath_test

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"hash/fnv"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/loot"
	"github.com/nsgo-dev/game/pkg/random"
	"github.com/nsgo-dev/game/pkg/spatial"
	"github.com/nsgo-dev/game/pkg/spawn"
	"github.com/nsgo-dev/nsgo/core"
)

// TestSimulationHelpersGolden keeps the small deterministic helpers used by
// gameplay simulations stable across amd64 and arm64. The same inputs and
// seed must produce the same bits on both CI architectures.
func TestSimulationHelpersGolden(t *testing.T) {
	h := fnv.New64a()
	put64 := func(v uint64) { var b [8]byte; binary.LittleEndian.PutUint64(b[:], v); _, _ = h.Write(b[:]) }
	putFloat := func(v float64) { put64(math.Float64bits(v)) }

	s := random.New(0x2732)
	putFloat(s.Range(-17.25, 91.5))
	putFloat(float64(s.Range32(-3.5, 7.25)))
	p := spawn.RingPosition(s, spawn.Vec2{X: 3.25, Y: -8.5}, spawn.Rect{Min: spawn.Vec2{X: -20, Y: -10}, Max: spawn.Vec2{X: 40, Y: 30}}, 1.75)
	putFloat(p.X)
	putFloat(p.Y)

	doc, err := loot.Parse([]byte(`version: 1
tables:
  - name: pity
    entries:
      - item: prize
        weight: 1
      - item: filler
        weight: 99
    pity:
      - name: prize
        item: prize
        softFrom: 2
        softStep: 0.125
`))
	if err != nil {
		t.Fatal(err)
	}
	lib, err := loot.New(doc)
	if err != nil {
		t.Fatal(err)
	}
	r := loot.NewRoller(lib, s.Fork("pity"))
	for range 12 {
		drops, err := r.Roll("pity")
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range drops {
			put64(uint64(len(d.Item)))
			put64(uint64(d.Count))
			for i := range d.Item {
				put64(uint64(d.Item[i]))
			}
		}
	}

	hash := spatial.NewHash[string](8)
	hash.Insert("a", core.Bounds{Origin: core.Point{X: -2, Y: -1}, Size: core.Size{Width: 3, Height: 4}})
	hash.Insert("b", core.Bounds{Origin: core.Point{X: 5, Y: 2}, Size: core.Size{Width: 2, Height: 2}})
	for _, id := range hash.QueryCircle(core.Point{X: 1, Y: 1}, 7, nil) {
		for i := range id {
			put64(uint64(id[i]))
		}
	}
	const want = uint64(0xd87633f5dd4a5caf)
	if h.Sum64() != want {
		t.Fatalf("golden=%x, want %x", h.Sum64(), want)
	}
}

var fmaInstruction = regexp.MustCompile(`\sFN?M(ADD|SUB)[DS]\s`)
var objdumpHeader = regexp.MustCompile(`^TEXT (\S+)\(SB\) (\S+\.go)$`)
var objdumpLine = regexp.MustCompile(`^\s+\S+\.go:\d+\s`)

// TestNoFusedMultiplyAddOnArm64 checks the four gameplay helper packages and
// the shared deterministic math package in the architecture that contracts
// multiply-add expressions. It is skipped on amd64, where no contraction is
// emitted by the compiler.
func TestNoFusedMultiplyAddOnArm64(t *testing.T) {
	if runtime.GOARCH != "arm64" {
		t.Skipf("FMA contraction is checked on arm64, not %s", runtime.GOARCH)
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root = filepath.Dir(filepath.Dir(root))
	if gomod, err := exec.Command(goTool, "env", "GOMOD").Output(); err == nil {
		root = filepath.Dir(strings.TrimSpace(string(gomod)))
	}
	checks := []struct {
		pkg, symbols string
	}{
		{"internal/detmath", `^github\.com/nsgo-dev/game/internal/detmath\.(Mul(Add|Sub)|Hypot|Sin|Cos|Sincos)\(SB\)`},
		{"pkg/random", `^github\.com/nsgo-dev/game/pkg/random\.\(\*Stream\)\.(Range|Range32)\(SB\)`},
		{"pkg/spawn", `^github\.com/nsgo-dev/game/pkg/spawn\.RingPosition\(SB\)`},
		{"pkg/loot", `^github\.com/nsgo-dev/game/pkg/loot\.\(\*Roller\)\.pick\(SB\)`},
		{"pkg/spatial", `^github\.com/nsgo-dev/game/pkg/spatial\.circleIntersectsBounds\(SB\)`},
	}
	for _, check := range checks {
		pkg, symbols := check.pkg, check.symbols
		exe := filepath.Join(t.TempDir(), strings.ReplaceAll(pkg, "/", "_")+".test")
		build := exec.Command(goTool, "test", "-c", "-o", exe, "./"+pkg)
		build.Dir = root
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("go test -c %s: %v\n%s", pkg, err, out)
		}
		out, err := exec.Command(goTool, "tool", "objdump", "-s", symbols, exe).Output()
		if err != nil {
			t.Fatalf("objdump %s: %v", pkg, err)
		}
		var fn string
		var found []string
		sc := bufio.NewScanner(bytes.NewReader(out))
		for sc.Scan() {
			line := sc.Text()
			if m := objdumpHeader.FindStringSubmatch(line); m != nil {
				fn = m[1]
				continue
			}
			if !objdumpLine.MatchString(line) {
				continue
			}
			if fmaInstruction.MatchString(line) {
				found = append(found, fn+": "+strings.Join(strings.Fields(line), " "))
			}
		}
		if err := sc.Err(); err != nil {
			t.Fatal(err)
		}
		if len(found) > 0 {
			t.Fatalf("fused multiply-add instructions found in %s:\n%s", pkg, strings.Join(found, "\n"))
		}
	}
}
