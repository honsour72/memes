// Package storage abstracts where uploaded meme files live on disk.
// Today we only support the local filesystem (LocalDisk); the interface is
// here so switching to S3/MinIO later is a drop-in replacement without
// changing the admin handler.
package storage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Storage persists binary blobs and returns a stable public path that the
// frontend can load via <img src>. Implementations must be safe for
// concurrent use.
type Storage interface {
	// Save writes `src` under a new unique name with the given extension
	// (including the leading dot, e.g. ".jpg"), returning the public URL path
	// that the HTTP server can serve it under (e.g. "/static/uploads/memes/...").
	Save(ctx context.Context, src io.Reader, ext string) (publicURL string, err error)

	// Delete removes the object identified by its public URL (as returned by Save).
	// Missing objects are not an error.
	Delete(ctx context.Context, publicURL string) error
}

// LocalDisk stores files under a directory on the local filesystem.
// Intended for single-VPS deployments where the backend and frontend share
// a host and static files can be served directly.
type LocalDisk struct {
	// Dir is the filesystem root. All files live under Dir.
	Dir string
	// PublicBase is the URL prefix under which Dir is served.
	// Example: "/static/uploads/memes" — must match the http.FileServer
	// mount in httpapi.
	PublicBase string
}

// NewLocalDisk creates the target directory if it's missing.
func NewLocalDisk(dir, publicBase string) (*LocalDisk, error) {
	if dir == "" {
		return nil, errors.New("storage: dir required")
	}
	if !strings.HasPrefix(publicBase, "/") {
		return nil, errors.New("storage: publicBase must start with '/'")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("storage: mkdir %s: %w", dir, err)
	}
	return &LocalDisk{Dir: dir, PublicBase: strings.TrimRight(publicBase, "/")}, nil
}

func (l *LocalDisk) Save(_ context.Context, src io.Reader, ext string) (string, error) {
	if ext == "" {
		ext = ".bin"
	}
	name, err := randomName(ext)
	if err != nil {
		return "", err
	}
	path := filepath.Join(l.Dir, name)
	f, err := os.Create(path)
	if err != nil {
		return "", fmt.Errorf("storage: create: %w", err)
	}
	defer f.Close()
	if _, err := io.Copy(f, src); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("storage: copy: %w", err)
	}
	return l.PublicBase + "/" + name, nil
}

func (l *LocalDisk) Delete(_ context.Context, publicURL string) error {
	if !strings.HasPrefix(publicURL, l.PublicBase+"/") {
		// The URL is outside this storage namespace, so there is no local object
		// this implementation may safely remove.
		return nil
	}
	name := strings.TrimPrefix(publicURL, l.PublicBase+"/")
	// Defence-in-depth: reject anything that tries to escape via "..".
	if strings.ContainsAny(name, `/\`) {
		return errors.New("storage: invalid name")
	}
	path := filepath.Join(l.Dir, name)
	err := os.Remove(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func randomName(ext string) (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b) + ext, nil
}
