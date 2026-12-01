// Package expr is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package expr parses and evaluates a small, deterministic expression language with named variables and game functions, for data-driven conditions, formulas, cheat codes and console commands.
package expr

import (
	"errors"
	"fmt"
)

// Kind is the type of a Value, and of a variable, function parameter or result.
type Kind uint8

const (
	// KindNumber is a float64.
	KindNumber Kind = iota
	// KindBool is true or false.
	KindBool
	// KindString is text.
	KindString
)

// String returns the kind's name.
func (k Kind) String() string {
	switch k {
	case KindNumber:
		return "number"
	case KindBool:
		return "bool"
	case KindString:
		return "string"
	default:
		return "unknown"
	}
}

// Value is one typed value the language evaluates to.
type Value struct {
	Kind  Kind
	num   float64
	bool_ bool
	str   string
}

// Number returns a numeric value.
func Number(v float64) Value { return Value{Kind: KindNumber, num: v} }

// Bool returns a boolean value.
func Bool(v bool) Value { return Value{Kind: KindBool, bool_: v} }

// String returns a string value.
func String(v string) Value { return Value{Kind: KindString, str: v} }

// AsNumber returns the number v holds, and false for any other kind.
func (v Value) AsNumber() (float64, bool) { return v.num, v.Kind == KindNumber }

// AsBool returns the boolean v holds, and false for any other kind.
func (v Value) AsBool() (bool, bool) { return v.bool_, v.Kind == KindBool }

// AsString returns the text v holds, and false for any other kind.
func (v Value) AsString() (string, bool) { return v.str, v.Kind == KindString }

// Func is a function an expression may call. The parser checks its arity and parameter kinds, so Call can assume them.
type Func struct {
	// Params are the parameter kinds, in order.
	Params []Kind
	// Result is the kind Call returns.
	Result Kind
	// Call runs the function; an error stops the evaluation and is returned as is.
	Call func(args []Value) (Value, error)
}

// Env is what an expression evaluates against: the variables it may read and the functions it may call.
type Env struct {
	// Vars returns a variable's value. A missing variable makes the evaluation fail with ErrUnknownVariable.
	Vars func(name string) (Value, bool)
	// Funcs are the callable functions; a function the parser knew but this Env lacks fails with ErrUnknownFunction.
	Funcs map[string]Func
}

var (
	// ErrUnknownVariable reports a name the Env.Vars does not return.
	ErrUnknownVariable = errors.New("expr: unknown variable")
	// ErrUnknownFunction reports a function the Env.Funcs lacks.
	ErrUnknownFunction = errors.New("expr: unknown function")
	// ErrDivisionByZero reports a division or remainder by zero.
	ErrDivisionByZero = errors.New("expr: division by zero")
	// ErrCostLimit reports an expression longer than MaxNodes or nested deeper than MaxDepth.
	ErrCostLimit = errors.New("expr: expression too large")
)

// MaxNodes is the most syntax nodes one expression may hold, so a mod's formula cannot make the game parse or evaluate an unbounded tree.
const MaxNodes = 4096

// MaxDepth is the deepest nesting one expression may hold, bounding recursion in Parse and Eval.
const MaxDepth = 128

// ParseError is a syntax or type error with its position in the source.
type ParseError struct {
	// Pos is the 1-based column of the offending token.
	Pos int
	// Msg says what is wrong.
	Msg string
}

// Error returns the error with its position.
func (e *ParseError) Error() string { return fmt.Sprintf("expr: %s at column %d", e.Msg, e.Pos) }
