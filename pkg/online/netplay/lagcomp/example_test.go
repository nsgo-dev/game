package lagcomp

import "fmt"

func ExampleLagCompensator() {
	history := NewLagCompensator(LagCompensationConfig{})
	fmt.Println(history.MaxTicks())
	// Output:
	// 32
}
