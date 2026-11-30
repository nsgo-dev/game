package replay

import (
	"errors"
	"fmt"
	"strconv"
)

// ErrVerification is the error every Verify failure wraps, from a missing claim to a simulation that does not reproduce the claimed result; test for it with errors.Is.
var ErrVerification = errors.New("replay: verification failed")

// Verify replays rec through sim and compares the returned score and state hash with rec.Result's "score" (a base-10 integer) and "state_hash". The simulation receives the recording's seed and a playback ActionSource, and must advance it through every recorded step. An invalid recording returns its validation error; every other failure wraps ErrVerification.
func Verify(rec *Recording, sim func(seed uint64, src ActionSource) (score int64, stateHash string)) error {
	if rec == nil || sim == nil {
		return fmt.Errorf("%w: missing recording or simulation", ErrVerification)
	}
	if err := rec.Validate(); err != nil {
		return err
	}
	wantScore, ok := rec.Result["score"]
	if !ok {
		return fmt.Errorf("%w: recording has no claimed score", ErrVerification)
	}
	wantHash, ok := rec.Result["state_hash"]
	if !ok || wantHash == "" {
		return fmt.Errorf("%w: recording has no claimed state_hash", ErrVerification)
	}
	player := NewPlayer(rec)
	score, hash := sim(rec.Seed, player)
	if !player.Done() {
		return fmt.Errorf("%w: simulation consumed %d of %d steps", ErrVerification, player.StepIndex(), rec.TotalSteps)
	}
	claimed, err := strconv.ParseInt(wantScore, 10, 64)
	if err != nil || claimed != score {
		return fmt.Errorf("%w: score is %d, recording claims %q", ErrVerification, score, wantScore)
	}
	if wantHash != hash {
		return fmt.Errorf("%w: state hash is %q, recording claims %q", ErrVerification, hash, wantHash)
	}
	return nil
}
