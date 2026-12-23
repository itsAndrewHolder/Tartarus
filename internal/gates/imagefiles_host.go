package gates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/docker"
)

// The host's side of CP 9.13e: the content of an image by part, read once per
// image ID in a sandbox of that image and kept beside the gate cache.

// imageFilesSchema changes when WalkImage or the record changes.
const imageFilesSchema = 2

type imageFilesRecord struct {
	Schema int        `json:"schema"`
	Image  string     `json:"image"`
	Table  string     `json:"table"`
	Files  ImageFiles `json:"files"`
}

// imagePartsDigest is the table the record was made with.
func imagePartsDigest() string {
	h := sha256.New()
	for _, p := range imageParts {
		fmt.Fprintf(h, "%s %q\n", p.name, p.paths)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ImageFilesStore keeps one record per image ID.
type ImageFilesStore struct{ Dir string }

// Sweep removes the records (and partial writes) older than maxAge.
func (s ImageFilesStore) Sweep(maxAge time.Duration, now time.Time) TidyResult {
	return GateCache{Dir: s.Dir}.Sweep(maxAge, now)
}

// DefaultImageFilesStore is images/ beside the gate cache's directory, so a
// verification with a fresh cache reads the image itself.
func DefaultImageFilesStore() ImageFilesStore {
	dir := DefaultGateCache().Dir
	if dir == "" {
		return ImageFilesStore{}
	}
	return ImageFilesStore{Dir: filepath.Join(filepath.Dir(dir), "images")}
}

// Load returns the content of image id, reading it with walk (the runner's
// image-files output) and config (the image's configuration) when the store
// has no record. An error means that no gate is narrowed: every key holds the
// image's ID.
func (s ImageFilesStore) Load(ctx context.Context, id string, walk, config func(context.Context) ([]byte, error)) (*ImageFiles, error) {
	hexID := strings.TrimPrefix(id, "sha256:")
	if s.Dir == "" || !isSHA256(hexID) {
		return nil, fmt.Errorf("image files: no store for image %q", id)
	}
	path := filepath.Join(s.Dir, hexID+".json")
	if f := s.read(path, id); f != nil {
		return f, nil
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return nil, err
	}
	// Checks that start together read a new image once.
	if release, err := docker.LockFile(ctx, filepath.Join(s.Dir, ".lock")); err == nil {
		defer release()
		if f := s.read(path, id); f != nil {
			return f, nil
		}
	}
	raw, err := walk(ctx)
	if err != nil {
		return nil, fmt.Errorf("image files: %w", err)
	}
	var files ImageFiles
	if err := json.Unmarshal(raw, &files); err != nil {
		return nil, fmt.Errorf("image files: %w", err)
	}
	conf, err := config(ctx)
	if err != nil {
		return nil, fmt.Errorf("image files: %w", err)
	}
	sum := sha256.Sum256(conf)
	files.Config = hex.EncodeToString(sum[:])
	if !files.Valid() {
		return nil, fmt.Errorf("image files: the image's runner returned an incomplete list")
	}
	record, err := json.Marshal(imageFilesRecord{Schema: imageFilesSchema, Image: id, Table: imagePartsDigest(), Files: files})
	if err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(s.Dir, ".gate-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.Write(record)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Rename(tmp.Name(), path)
	}
	if werr != nil {
		return nil, fmt.Errorf("image files: %w", werr)
	}
	return &files, nil
}

func (s ImageFilesStore) read(path, id string) *ImageFiles {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil
	}
	raw, err := os.ReadFile(path)
	var rec imageFilesRecord
	if err != nil || json.Unmarshal(raw, &rec) != nil || rec.Schema != imageFilesSchema || rec.Image != id || rec.Table != imagePartsDigest() || !rec.Files.Valid() {
		return nil
	}
	return &rec.Files
}
