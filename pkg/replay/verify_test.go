package replay

import (
	"errors"
	"testing"
)

func verificationRecording() *Recording {
	return &Recording{Version: FormatVersion, Seed: 7, Rate: 60, TotalSteps: 2, Result: map[string]string{"score": "42", "state_hash": "ok"}}
}

func TestVerifyRequiresClaimsAndConsumesRecording(t *testing.T) {
	rec := verificationRecording()
	if err := Verify(rec, func(_ uint64, src ActionSource) (int64, string) {
		for !src.(*Player).Done() {
			src.Step()
		}
		return 42, "ok"
	}); err != nil {
		t.Fatal(err)
	}
	if err := Verify(rec, func(_ uint64, _ ActionSource) (int64, string) { return 42, "ok" }); err == nil {
		t.Fatal("Verify accepted a simulation that did not consume all steps")
	}
}

func TestVerifyRejectsChangedResult(t *testing.T) {
	rec := verificationRecording()
	rec.Result["score"] = "41"
	err := Verify(rec, func(_ uint64, src ActionSource) (int64, string) {
		for !src.(*Player).Done() {
			src.Step()
		}
		return 42, "ok"
	})
	if err == nil {
		t.Fatal("Verify accepted a changed score")
	}
}

func TestVerifyFailuresWrapErrVerification(t *testing.T) {
	consume := func(_ uint64, src ActionSource) (int64, string) {
		for !src.(*Player).Done() {
			src.Step()
		}
		return 42, "ok"
	}
	noHash := verificationRecording()
	delete(noHash.Result, "state_hash")
	badHash := verificationRecording()
	badHash.Result["state_hash"] = "other"
	for name, rec := range map[string]*Recording{"no state_hash": noHash, "changed state_hash": badHash} {
		if err := Verify(rec, consume); !errors.Is(err, ErrVerification) {
			t.Errorf("%s: err = %v, want ErrVerification", name, err)
		}
	}
}
