package gameserver

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func waitRunning(t *testing.T, r *Runner) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		running := r.running
		r.mu.Unlock()
		if running {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("Run did not start")
}

func TestRunnerStartRunsAndStopsARuntimeMatch(t *testing.T) {
	r := &Runner{}
	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() { runDone <- r.Run(ctx) }()
	waitRunning(t, r)

	var ticks atomic.Int64
	stopped := make(chan struct{})
	var once sync.Once
	stop := r.Start(&Match{Name: "late", Rate: 200, Update: func(time.Duration) { ticks.Add(1) }, OnStop: func() { once.Do(func() { close(stopped) }) }})
	deadline := time.Now().Add(2 * time.Second)
	for ticks.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if ticks.Load() == 0 {
		t.Fatal("a match started at run time never ticked")
	}
	stop()
	select {
	case <-stopped:
	default:
		t.Fatal("stop returned before the match's OnStop ran")
	}
	cancel()
	if err := <-runDone; err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestRunnerStopWaitsForTheCurrentTick(t *testing.T) {
	r := &Runner{}
	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() { runDone <- r.Run(ctx) }()
	waitRunning(t, r)

	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	m := &Match{Name: "slow", Rate: 200, Update: func(time.Duration) {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-release
	}}
	stop := r.Start(m)
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("the match never entered its tick")
	}
	stopDone := make(chan struct{})
	go func() { stop(); close(stopDone) }()
	select {
	case <-stopDone:
		t.Fatal("stop returned while the tick was still running")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	select {
	case <-stopDone:
	case <-time.After(2 * time.Second):
		t.Fatal("stop did not return after the tick finished")
	}
	cancel()
	<-runDone
}

func TestRunnerStartOutsideRunIsANoOp(t *testing.T) {
	r := &Runner{}
	var called atomic.Bool
	stop := r.Start(&Match{Update: func(time.Duration) { called.Store(true) }})
	stop()
	if called.Load() {
		t.Fatal("Start ran a match before Run")
	}
	if stop2 := r.Start(nil); stop2 != nil {
		stop2()
	}
}

func TestRunnerStopAfterRunReturns(t *testing.T) {
	r := &Runner{}
	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() { runDone <- r.Run(ctx) }()
	waitRunning(t, r)
	stop := r.Start(&Match{Update: func(time.Duration) {}})
	cancel()
	<-runDone
	finished := make(chan struct{})
	go func() { stop(); close(finished) }()
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("a stop captured before Run returned blocked afterwards")
	}
}
