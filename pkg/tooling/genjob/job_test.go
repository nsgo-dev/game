package genjob

import (
	"bytes"
	"strings"
	"testing"
)

func validJob() *Job {
	return &Job{
		Version: CurrentVersion, RequestID: "req_123", Generator: "pixel-gen", Tool: "generate", Kind: "images", Target: "art/slime.png",
		Parameters: map[string]string{"prompt": "a slime", "count": "2"}, Fingerprint: strings.Repeat("a", 64), State: StateCompleted, Phase: "downloaded",
		Candidates: []Candidate{{FileName: "candidate-02.png", MediaType: "image/png", Bytes: 12, SHA256: strings.Repeat("b", 64)}, {FileName: "candidate-01.png", MediaType: "image/png", Bytes: 10, SHA256: strings.Repeat("c", 64)}},
	}
}

func TestRoundTripCanonicalAndSorted(t *testing.T) {
	got, err := Encode(validJob())
	if err != nil {
		t.Fatal(err)
	}
	want := "version: 2\nrequestId: req_123\ngenerator: pixel-gen\ntool: generate\nkind: images\ntarget: art/slime.png\nparameters:\n  count: \"2\"\n  prompt: a slime\nfingerprint: " + strings.Repeat("a", 64) + "\nstate: completed\nphase: downloaded\ncandidates:\n  - file: candidate-01.png\n    mediaType: image/png\n    bytes: 10\n    sha256: " + strings.Repeat("c", 64) + "\n  - file: candidate-02.png\n    mediaType: image/png\n    bytes: 12\n    sha256: " + strings.Repeat("b", 64) + "\n"
	if !bytes.Equal(got, []byte(want)) {
		t.Fatalf("Encode =\n%s\nwant\n%s", got, want)
	}
	parsed, err := Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Encode(parsed)
	if err != nil || !bytes.Equal(again, got) {
		t.Fatalf("round trip changed bytes: err=%v\n%s", err, again)
	}
}

func TestParseRejectsUnknownDuplicateTrailingAndBadVersion(t *testing.T) {
	base, err := Encode(validJob())
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"unknown":   append(base, []byte("unknown: true\n")...),
		"duplicate": append(base, []byte("version: 2\n")...),
		"trailing":  append(base, []byte("---\nversion: 1\n")...),
		"version":   []byte(strings.Replace(string(base), "version: 2", "version: 3", 1)),
		"version0":  []byte(strings.Replace(string(base), "version: 2", "version: 0", 1)),
	} {
		if _, err := Parse(data); err == nil {
			t.Errorf("Parse(%s) succeeded", name)
		}
	}
}

func TestValidateCandidateHashAndPath(t *testing.T) {
	job := validJob()
	job.Fingerprint = "not-a-hash"
	if err := Validate(job); err == nil {
		t.Fatal("invalid fingerprint accepted")
	}
	job = validJob()
	job.Candidates[0].SHA256 = strings.Repeat("A", 64)
	if err := Validate(job); err == nil {
		t.Fatal("uppercase hash accepted")
	}
	job = validJob()
	job.Candidates[0].FileName = "../candidate.png"
	if err := Validate(job); err == nil {
		t.Fatal("path traversal candidate accepted")
	}
	job = validJob()
	job.Candidates[1].FileName = job.Candidates[0].FileName
	if err := Validate(job); err == nil {
		t.Fatal("duplicate candidate file accepted")
	}
}

func TestValidateRejectsCaseInsensitiveCandidateCollisions(t *testing.T) {
	job := validJob()
	job.Candidates[1].FileName = "CANDIDATE-02.PNG"
	if err := Validate(job); err == nil {
		t.Fatal("case-insensitive candidate collision accepted")
	}
}

func TestVersion1StillParses(t *testing.T) {
	job := validJob()
	job.Version = 1
	data, err := Encode(job)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "version: 1\n") {
		t.Fatalf("Encode rewrote the version:\n%s", data)
	}
	if _, err := Parse(data); err != nil {
		t.Fatalf("Parse(version 1) = %v", err)
	}
}

func withFiles() *Job {
	job := validJob()
	job.Kind = "textures"
	job.Candidates[0].Files = []File{
		{FileName: "candidate-02-2.yaml", Path: "art/slime.material.yaml", MediaType: "application/yaml", Bytes: 40, SHA256: strings.Repeat("d", 64)},
		{FileName: "candidate-02-1.png", Path: "art/slime_normal.png", MediaType: "image/png", Bytes: 30, SHA256: strings.Repeat("e", 64)},
	}
	return job
}

func TestSecondaryFilesRoundTripSorted(t *testing.T) {
	got, err := Encode(withFiles())
	if err != nil {
		t.Fatal(err)
	}
	if i, j := strings.Index(string(got), "candidate-02-1.png"), strings.Index(string(got), "candidate-02-2.yaml"); i < 0 || j < 0 || i > j {
		t.Fatalf("secondary files not sorted by file:\n%s", got)
	}
	parsed, err := Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Candidates[1].Files) != 2 || parsed.Candidates[1].Files[0].Path != "art/slime_normal.png" {
		t.Fatalf("files = %+v", parsed.Candidates[1].Files)
	}
	again, err := Encode(parsed)
	if err != nil || !bytes.Equal(again, got) {
		t.Fatalf("round trip changed bytes: err=%v\n%s", err, again)
	}
}

func TestSecondaryFilesValidation(t *testing.T) {
	for name, mutate := range map[string]func(*Job){
		"version 1":         func(j *Job) { j.Version = 1 },
		"absolute path":     func(j *Job) { j.Candidates[0].Files[0].Path = "/etc/passwd" },
		"escaping path":     func(j *Job) { j.Candidates[0].Files[0].Path = "../outside.png" },
		"unclean path":      func(j *Job) { j.Candidates[0].Files[0].Path = "art//slime.png" },
		"backslash path":    func(j *Job) { j.Candidates[0].Files[0].Path = `art\slime.png` },
		"duplicate path":    func(j *Job) { j.Candidates[0].Files[1].Path = "ART/slime.material.yaml" },
		"file collision":    func(j *Job) { j.Candidates[0].Files[0].FileName = "candidate-01.png" },
		"job.yaml":          func(j *Job) { j.Candidates[0].Files[0].FileName = "job.yaml" },
		"directory in file": func(j *Job) { j.Candidates[0].Files[0].FileName = "sub/x.png" },
		"bad hash":          func(j *Job) { j.Candidates[0].Files[0].SHA256 = "x" },
		"no media type":     func(j *Job) { j.Candidates[0].Files[0].MediaType = "" },
	} {
		job := withFiles()
		mutate(job)
		if err := Validate(job); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if err := Validate(withFiles()); err != nil {
		t.Fatalf("valid secondary files refused: %v", err)
	}
}
