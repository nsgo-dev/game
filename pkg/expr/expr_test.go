package expr_test

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"

	"github.com/nsgo-dev/game/pkg/expr"
)

func evalNumber(t *testing.T, src string, vars map[string]float64, funcs map[string]expr.Func) float64 {
	t.Helper()
	names := make([]string, 0, len(vars))
	for name := range vars {
		names = append(names, name)
	}
	e, err := expr.Parse(src, names, funcs)
	if err != nil {
		t.Fatalf("Parse(%q): %v", src, err)
	}
	v, err := e.Number(&expr.Env{Vars: func(name string) (expr.Value, bool) {
		n, ok := vars[name]
		return expr.Number(n), ok
	}, Funcs: funcs})
	if err != nil {
		t.Fatalf("Eval(%q): %v", src, err)
	}
	return v
}

func TestArithmeticAndPrecedence(t *testing.T) {
	for src, want := range map[string]float64{
		"1 + 2 * 3":         7,
		"(1 + 2) * 3":       9,
		"10 - 4 - 3":        3,
		"-2 * -3":           6,
		"7 % 4":             3,
		"1.5 + .5":          2,
		"2 + 3 * 4 - 5 / 5": 13,
		"min(3, 5)":         3,
		"max(3, 5)":         5,
		"clamp(12, 0, 10)":  10,
		"floor(2.9)":        2,
		"round(2.5)":        3,
		"round(-2.5)":       -3,
		"abs(-4)":           4,
		"2 > 1 ? 10 : 20":   10,
		"true ? 1 : 2":      1,
	} {
		if got := evalNumber(t, src, nil, nil); got != want {
			t.Errorf("%s = %v, want %v", src, got, want)
		}
	}
}

func TestVariablesAndFunctions(t *testing.T) {
	vars := map[string]float64{"hp": 10, "max_hp": 20}
	funcs := map[string]expr.Func{
		"level": {Result: expr.KindNumber, Call: func([]expr.Value) (expr.Value, error) { return expr.Number(3), nil }},
		"half":  {Params: []expr.Kind{expr.KindNumber}, Result: expr.KindNumber, Call: func(a []expr.Value) (expr.Value, error) { n, _ := a[0].AsNumber(); return expr.Number(n / 2), nil }},
	}
	if got := evalNumber(t, "hp + max_hp", vars, funcs); got != 30 {
		t.Fatalf("hp + max_hp = %v", got)
	}
	if got := evalNumber(t, "level() * 2", vars, funcs); got != 6 {
		t.Fatalf("level() * 2 = %v", got)
	}
}

func TestBuiltinsCannotBeOverriddenAtEvaluation(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		want float64
	}{
		{"floor", "floor(1.9)", 1},
		{"round", "round(1.9)", 2},
		{"abs", "abs(-3)", 3},
		{"min", "min(4, 5)", 4},
		{"max", "max(4, 5)", 5},
		{"clamp", "clamp(7, 0, 6)", 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, err := expr.Parse(tc.src, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			env := &expr.Env{Funcs: map[string]expr.Func{
				tc.name: {Call: func([]expr.Value) (expr.Value, error) {
					return expr.Value{}, errors.New("called the environment implementation of " + tc.name)
				}},
			}}
			if got, err := e.Number(env); err != nil || got != tc.want {
				t.Fatalf("%s = %v, %v, want %v", tc.src, got, err, tc.want)
			}
		})
	}
}

func TestCustomFunctionEnvironmentOverride(t *testing.T) {
	custom := expr.Func{
		Result: expr.KindNumber,
		Call:   func([]expr.Value) (expr.Value, error) { return expr.Number(1), nil },
	}
	e, err := expr.Parse("level()", nil, map[string]expr.Func{"level": custom})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := e.Number(nil); err != nil || got != 1 {
		t.Fatalf("level() with the parsed function = %v, %v, want 1", got, err)
	}
	custom.Call = func([]expr.Value) (expr.Value, error) { return expr.Number(2), nil }
	env := &expr.Env{Funcs: map[string]expr.Func{"level": custom}}
	if got, err := e.Number(env); err != nil || got != 2 {
		t.Fatalf("level() with the environment function = %v, %v, want 2", got, err)
	}
}

func TestConcurrentEvaluationKeepsBuiltinRegistryStable(t *testing.T) {
	parsed, err := expr.Parse("floor(1.9) + round(1.9) + abs(-3) + min(4, 5) + max(4, 5) + clamp(7, 0, 6) + level()", nil, map[string]expr.Func{
		"level": {Result: expr.KindNumber, Call: func([]expr.Value) (expr.Value, error) { return expr.Number(1), nil }},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Keep one shared environment and expression to exercise the immutable
	// parsed registry under concurrent evaluation. Every builtin entry is an
	// intentionally wrong runtime shadow; custom functions remain overridable.
	env := &expr.Env{Funcs: map[string]expr.Func{
		"floor": {Call: func([]expr.Value) (expr.Value, error) { return expr.Number(100), nil }},
		"round": {Call: func([]expr.Value) (expr.Value, error) { return expr.Number(100), nil }},
		"abs":   {Call: func([]expr.Value) (expr.Value, error) { return expr.Number(100), nil }},
		"min":   {Call: func([]expr.Value) (expr.Value, error) { return expr.Number(100), nil }},
		"max":   {Call: func([]expr.Value) (expr.Value, error) { return expr.Number(100), nil }},
		"clamp": {Call: func([]expr.Value) (expr.Value, error) { return expr.Number(100), nil }},
		"level": {Call: func([]expr.Value) (expr.Value, error) { return expr.Number(2), nil }},
	}}
	const want = 23.0
	const workers = 16
	const iterations = 100
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				got, err := parsed.Number(env)
				if err != nil {
					errs <- err
					return
				}
				if got != want {
					errs <- fmt.Errorf("got %v, want %v", got, want)
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

func TestBoolAndStringResults(t *testing.T) {
	e, err := expr.Parse("hp > 0 && hp < max", []string{"hp", "max"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ok, err := e.Bool(&expr.Env{Vars: func(name string) (expr.Value, bool) {
		switch name {
		case "hp":
			return expr.Number(5), true
		case "max":
			return expr.Number(10), true
		}
		return expr.Value{}, false
	}})
	if err != nil || !ok {
		t.Fatalf("hp > 0 && hp < max = %v, %v", ok, err)
	}

	if _, err := expr.Parse(`"a" + "b"`, nil, nil); err == nil {
		t.Fatal("string concatenation was accepted")
	}

	e2, err := expr.Parse(`"player"`, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := e2.String(nil)
	if err != nil || got != "player" {
		t.Fatalf(`"player" = %q, %v`, got, err)
	}

	e3, err := expr.Parse(`"abc" == "abc"`, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := e3.Bool(nil); err != nil || !b {
		t.Fatalf(`string equality = %v, %v`, b, err)
	}
}

func TestParseErrorsNameTheColumn(t *testing.T) {
	for name, tc := range map[string]struct {
		src   string
		names []string
		want  string
	}{
		"unclosed paren":   {"(1 + 2", nil, "expected ')'"},
		"missing colon":    {"1 ? 2 3", nil, "expected ':'"},
		"unknown variable": {"hp + 1", nil, "unknown variable"},
		"unknown function": {"nope(1)", nil, "unknown function"},
		"number plus bool": {"1 + true", nil, "numbers"},
		"bool made number": {"!1", nil, "needs a bool"},
		"mixed branches":   {"true ? 1 : \"x\"", nil, "same kind"},
		"trailing token":   {"1 2", nil, "after the expression"},
		"single equals":    {"1 = 2", nil, "expected '=='"},
		"empty":            {"", nil, "unexpected"},
		"builtin shadow":   {"1", nil, ""},
	} {
		_, err := expr.Parse(tc.src, tc.names, nil)
		if name == "builtin shadow" {
			if err != nil {
				t.Fatalf("%s: a valid expression failed: %v", name, err)
			}
			if _, err := expr.Parse("1", nil, map[string]expr.Func{"min": {}}); err == nil {
				t.Fatal("replacing a builtin was accepted")
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: Parse(%q) accepted", name, tc.src)
			continue
		}
		var pe *expr.ParseError
		if !errors.As(err, &pe) {
			t.Errorf("%s: error %v is not a *ParseError", name, err)
			continue
		}
		if !strings.Contains(pe.Msg, tc.want) {
			t.Errorf("%s: error %q does not say %q", name, pe.Msg, tc.want)
		}
		if pe.Pos < 1 {
			t.Errorf("%s: column %d", name, pe.Pos)
		}
	}
}

func TestEvalErrors(t *testing.T) {
	e, err := expr.Parse("1 / 0", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Number(nil); !errors.Is(err, expr.ErrDivisionByZero) {
		t.Fatalf("1 / 0 = %v", err)
	}

	v, err := expr.Parse("hp + 1", []string{"hp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Number(nil); !errors.Is(err, expr.ErrUnknownVariable) {
		t.Fatalf("a missing variable = %v", err)
	}

	f, err := expr.Parse("mine()", nil, map[string]expr.Func{"mine": {Result: expr.KindNumber}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Number(nil); !errors.Is(err, expr.ErrUnknownFunction) {
		t.Fatalf("a missing function = %v", err)
	}

	boom := errors.New("boom")
	b, err := expr.Parse("fail()", nil, map[string]expr.Func{"fail": {Result: expr.KindNumber, Call: func([]expr.Value) (expr.Value, error) { return expr.Value{}, boom }}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Number(nil); !errors.Is(err, boom) || !strings.Contains(err.Error(), "fail") {
		t.Fatalf("a failing function = %v", err)
	}
}

func TestDivergentClampIsAnError(t *testing.T) {
	e, err := expr.Parse("clamp(5, 10, 0)", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Number(nil); err == nil {
		t.Fatal("clamp with a low bound above its high bound succeeded")
	}
}

func TestCostAndDepthLimits(t *testing.T) {
	long := strings.Repeat("1 + ", expr.MaxNodes) + "1"
	if _, err := expr.Parse(long, nil, nil); !errors.Is(err, expr.ErrCostLimit) {
		t.Fatalf("a %d-node expression = %v, want ErrCostLimit", expr.MaxNodes+1, err)
	}
	deep := strings.Repeat("(", expr.MaxDepth+1) + "1" + strings.Repeat(")", expr.MaxDepth+1)
	if _, err := expr.Parse(deep, nil, nil); !errors.Is(err, expr.ErrCostLimit) {
		t.Fatalf("a %d-deep expression = %v, want ErrCostLimit", expr.MaxDepth+1, err)
	}
	e, err := expr.Parse("1 + 2", nil, nil)
	if err != nil || e.NodeCount() != 3 {
		t.Fatalf("node count = %v, %v, want 3", e != nil && e.NodeCount() > 0, err)
	}
}

func TestDeterministicAndConcurrent(t *testing.T) {
	e, err := expr.Parse("(hp * 1.5 + level()) / 3 - abs(-2) * min(4, hp)", []string{"hp"}, map[string]expr.Func{
		"level": {Result: expr.KindNumber, Call: func([]expr.Value) (expr.Value, error) { return expr.Number(7), nil }},
	})
	if err != nil {
		t.Fatal(err)
	}
	env := &expr.Env{Vars: func(string) (expr.Value, bool) { return expr.Number(11), true }}
	want, err := e.Number(env)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make([]float64, 8)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], _ = e.Number(env)
		}(i)
	}
	wg.Wait()
	for i, got := range results {
		if got != want {
			t.Fatalf("goroutine %d = %v, want %v", i, got, want)
		}
	}
	if math.IsNaN(want) || math.IsInf(want, 0) {
		t.Fatalf("the corpus evaluated to %v", want)
	}
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{"1 + 2", "hp > 0 ? 3 : 4", "min(2, 3) * -1", `"a" == "a"`, "clamp(1, 0, 2)", "((()))"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, src string) {
		e, err := expr.Parse(src, []string{"hp"}, nil)
		if err != nil {
			var pe *expr.ParseError
			if !errors.As(err, &pe) && !errors.Is(err, expr.ErrCostLimit) {
				t.Fatalf("Parse(%q) = %T %v, want a *ParseError or ErrCostLimit", src, err, err)
			}
			return
		}
		if e.NodeCount() > expr.MaxNodes {
			t.Fatalf("Parse(%q) produced %d nodes", src, e.NodeCount())
		}
		_, _ = e.Number(&expr.Env{Vars: func(string) (expr.Value, bool) { return expr.Number(1), true }})
	})
}

func ExampleParse() {
	e, err := expr.Parse(`hp < 20 ? "wounded" : "ready"`, []string{"hp"}, nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	text, err := e.String(&expr.Env{Vars: func(string) (expr.Value, bool) { return expr.Number(12), true }})
	fmt.Println(text, err)
	// Output:
	// wounded <nil>
}
