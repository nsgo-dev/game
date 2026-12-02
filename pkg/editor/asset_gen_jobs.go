package editor

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/game/pkg/tooling/genjob"
	"github.com/nsgo-dev/nsgo/core"
)

// assetGenJobsDir is deliberately below .game, which is ignored by generated
// projects. A job never writes into the authored project tree before Pick.
func assetGenJobsDir(root string) string {
	return filepath.Join(root, ".game", "generated")
}

func assetGenJobDir(root, id string) string { return filepath.Join(assetGenJobsDir(root), id) }

func assetGenFingerprint(args map[string]any, referenceHashes map[string]string) string {
	// JSON sorts map keys and gives us a stable representation of the request
	// contract. Reference bytes are represented by their hashes, never paths.
	v := struct {
		Args       map[string]any    `json:"args"`
		References map[string]string `json:"references"`
	}{Args: args, References: referenceHashes}
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func assetGenRequestID(fingerprint string) string {
	if len(fingerprint) > 48 {
		fingerprint = fingerprint[:48]
	}
	return "gen-" + fingerprint
}

func writeAssetGenFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".job-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func persistAssetGenJob(root string, req *AssetGenerationRequest, state genjob.State, phase, failure string) error {
	if strings.TrimSpace(root) == "" || req == nil || req.ID == "" {
		return nil
	}
	fingerprint := req.fingerprint
	if fingerprint == "" {
		fingerprint = reqFingerprint(req)
	}
	job := &genjob.Job{
		Version: genjob.Version, RequestID: req.ID, Generator: req.Generator, Tool: "generate_asset",
		Kind: string(req.Kind), Target: req.TargetPath, Parameters: map[string]string{
			"model": req.Model, "prompt": req.Prompt, "references": strings.Join(req.References, "\n"),
		}, Fingerprint: fingerprint, State: state, Phase: phase, RemoteTask: req.RemoteTask, Error: failure,
	}
	for i, c := range req.Candidates {
		ext := ".bin"
		switch c.MimeType {
		case "image/png":
			ext = ".png"
		case "audio/wav":
			ext = ".wav"
		case "model/gltf-binary":
			ext = ".glb"
		}
		name := fmt.Sprintf("candidate-%s%s", c.ID, ext)
		job.Candidates = append(job.Candidates, genjob.Candidate{FileName: name, MediaType: c.MimeType, Bytes: int64(len(c.CleanBytes)), SHA256: sha256Hex(c.CleanBytes)})
		if len(c.CleanBytes) > 0 {
			if err := writeAssetGenFile(filepath.Join(assetGenJobDir(root, req.ID), name), c.CleanBytes); err != nil {
				return err
			}
		}
		_ = i
	}
	encoded, err := genjob.Encode(job)
	if err != nil {
		return err
	}
	return writeAssetGenFile(filepath.Join(assetGenJobDir(root, req.ID), "job.yaml"), encoded)
}

func reqFingerprint(req *AssetGenerationRequest) string {
	if req == nil {
		return ""
	}
	args := map[string]any{"target": req.TargetPath, "kind": string(req.Kind), "prompt": req.Prompt, "model": req.Model, "count": req.Count}
	return assetGenFingerprint(args, req.ReferenceHashes)
}

func (e *Editor) loadAssetGenJobsForProject() {
	if e == nil || e.ProjectPath == "" {
		return
	}
	root := filepath.Dir(e.ProjectPath)
	entries, err := os.ReadDir(assetGenJobsDir(root))
	if err != nil {
		return
	}
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, entry.Name())
		}
	}
	sort.Strings(dirs)
	for _, id := range dirs {
		jobData, err := os.ReadFile(filepath.Join(assetGenJobDir(root, id), "job.yaml"))
		if err != nil {
			continue
		}
		job, err := genjob.Parse(jobData)
		if err != nil {
			continue
		}
		if job.State == genjob.StateRunning || job.State == genjob.StateQueued {
			job.State, job.Phase, job.Error = genjob.StateFailed, "interrupted", "editor restarted before generation completed"
			if b, encErr := genjob.Encode(job); encErr == nil {
				_ = writeAssetGenFile(filepath.Join(assetGenJobDir(root, id), "job.yaml"), b)
			}
			continue
		}
		if job.State != genjob.StateCompleted {
			continue
		}
		req, ok := e.assetGenRequestFromJob(root, job)
		if !ok {
			continue
		}
		e.assetGen.mu.Lock()
		e.ensureAssetGenLocked()
		e.assetGen.requests = append(e.assetGen.requests, req)
		e.assetGen.nextSeq++
		e.assetGen.mu.Unlock()
	}
	if len(dirs) > 0 {
		e.notify()
	}
}

func (e *Editor) assetGenRequestFromJob(root string, job *genjob.Job) (*AssetGenerationRequest, bool) {
	if job == nil {
		return nil, false
	}
	req := &AssetGenerationRequest{ID: job.RequestID, TargetPath: job.Target, Kind: AssetGeneratorKind(job.Kind), Generator: job.Generator, Model: job.Parameters["model"], Prompt: job.Parameters["prompt"], RemoteTask: job.RemoteTask, Status: AssetGenPending, ReferenceHashes: map[string]string{}, fingerprint: job.Fingerprint}
	if refs := job.Parameters["references"]; refs != "" {
		req.References = strings.Split(refs, "\n")
	}
	for i, c := range job.Candidates {
		data, err := os.ReadFile(filepath.Join(assetGenJobDir(root, job.RequestID), c.FileName))
		if err != nil || int64(len(data)) != c.Bytes || sha256Hex(data) != c.SHA256 {
			return nil, false
		}
		cand := GeneratedCandidate{ID: candidateLetter(i), MimeType: c.MediaType, CleanBytes: data}
		switch req.Kind {
		case AssetGenImages, AssetGenTextures, AssetGenTiles:
			decoded, err := decodeUntrustedImage(data)
			if err != nil {
				return nil, false
			}
			cand.Width, cand.Height, cand.Pixels, cand.Image = decoded.width, decoded.height, decoded.rgba, imageToSource(decoded.rgba)
		case AssetGenModels:
			decoded, err := decodeUntrustedModelCandidate(data, false)
			if err != nil {
				return nil, false
			}
			cand.Width, cand.Height, cand.Pixels, cand.Image = decoded.previewRGBA.Bounds().Dx(), decoded.previewRGBA.Bounds().Dy(), decoded.previewRGBA, imageToSource(decoded.previewRGBA)
			cand.ModelTriangles, cand.ModelVertices, cand.ModelTextures, cand.ModelMaxTextureDim = decoded.triangles, decoded.vertices, decoded.textures, decoded.maxTextureDim
			cand.ModelBoundsMin = [3]float32{decoded.bounds.Min.X, decoded.bounds.Min.Y, decoded.bounds.Min.Z}
			cand.ModelBoundsMax = [3]float32{decoded.bounds.Max.X, decoded.bounds.Max.Y, decoded.bounds.Max.Z}
			cand.ModelAnimations, cand.ModelDoc = decoded.animations, decoded.doc
		case AssetGenAnimation:
			if isGLBPayload(data) {
				decoded, err := decodeUntrustedModelCandidate(data, true)
				if err != nil {
					return nil, false
				}
				cand.Width, cand.Height, cand.Pixels, cand.Image = decoded.previewRGBA.Bounds().Dx(), decoded.previewRGBA.Bounds().Dy(), decoded.previewRGBA, imageToSource(decoded.previewRGBA)
				cand.ModelTriangles, cand.ModelVertices, cand.ModelTextures, cand.ModelMaxTextureDim = decoded.triangles, decoded.vertices, decoded.textures, decoded.maxTextureDim
				cand.ModelBoundsMin = [3]float32{decoded.bounds.Min.X, decoded.bounds.Min.Y, decoded.bounds.Min.Z}
				cand.ModelBoundsMax = [3]float32{decoded.bounds.Max.X, decoded.bounds.Max.Y, decoded.bounds.Max.Z}
				cand.ModelAnimations, cand.ModelDoc = decoded.animations, decoded.doc
			} else {
				decoded, err := decodeUntrustedImage(data)
				if err != nil {
					return nil, false
				}
				cand.Width, cand.Height, cand.Pixels, cand.Image = decoded.width, decoded.height, decoded.rgba, imageToSource(decoded.rgba)
			}
		}
		req.Candidates = append(req.Candidates, cand)
	}
	if len(req.Candidates) > 0 {
		req.SelectedCandidateID = req.Candidates[0].ID
	}
	return req, true
}

func imageToSource(img *image.RGBA) core.ImageSource { return core.ImageSource{Pixels: img} }

var errAssetGenJobFingerprint = errors.New("editor: generation request already exists with different inputs")

func loadAssetGenCompleted(root, id, fingerprint string) (*genjob.Job, error) {
	data, err := os.ReadFile(filepath.Join(assetGenJobDir(root, id), "job.yaml"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	job, err := genjob.Parse(data)
	if err != nil {
		return nil, err
	}
	if job.Fingerprint != fingerprint {
		return nil, errAssetGenJobFingerprint
	}
	return job, nil
}
