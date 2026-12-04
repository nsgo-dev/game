// Package testwait holds the deadline tests give the nsgotest waits (App.WaitUntil, App.WaitFor and App.WaitForGone) that poll for something to happen.
package testwait

import "time"

// Deadline is how long a test waits for a condition it polls before failing. A passing wait returns as soon as its condition holds, so the deadline only bounds how long a broken test takes to fail; it is long enough that a loaded CI runner, under the race detector or on a slow shard, never fails a wait that would have passed. A test that asserts a latency, such as a reload landing within a second, keeps its own bound instead.
const Deadline = 5 * time.Second
