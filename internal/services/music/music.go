package music

import (
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ulm0/argus/internal/config"
)

const MusicFolder = "Music"

type FileInfo struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

type DirInfo struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type ListResult struct {
	CurrentPath string     `json:"current_path"`
	Dirs        []DirInfo  `json:"dirs"`
	Files       []FileInfo `json:"files"`
	UsedBytes   int64      `json:"used_bytes"`
	FreeBytes   int64      `json:"free_bytes"`
	TotalBytes  int64      `json:"total_bytes"`
}

type Service struct {
	cfg *config.Config
	mu  sync.Mutex
}

func NewService(cfg *config.Config) *Service {
	return &Service{cfg: cfg}
}

// confine returns target if it is base itself or a path nested under it.
// Using base+separator guards against sibling-directory escapes that a plain
// strings.HasPrefix allows (e.g. base="/x/Music" target="/x/Music-evil").
// It returns the checked path rather than a bool so callers use only the
// value that passed the check, which also lets CodeQL see the guard.
func confine(target, base string) (string, bool) {
	if target == base {
		return base, true
	}
	if strings.HasPrefix(target, base+string(filepath.Separator)) {
		return target, true
	}
	return "", false
}

// ListFiles returns directory contents at the given relative path.
func (s *Service) ListFiles(mountPath, relPath string) (*ListResult, error) {
	musicDir := filepath.Join(mountPath, MusicFolder)
	// Path traversal protection
	targetDir, ok := confine(filepath.Join(musicDir, filepath.Clean(relPath)), musicDir)
	if !ok {
		return nil, fmt.Errorf("path traversal detected")
	}

	entries, err := os.ReadDir(targetDir)
	if err != nil {
		return nil, fmt.Errorf("read directory: %w", err)
	}

	result := &ListResult{
		CurrentPath: relPath,
	}

	result.UsedBytes, result.FreeBytes, result.TotalBytes = getDiskUsage(musicDir)

	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if e.IsDir() {
			result.Dirs = append(result.Dirs, DirInfo{
				Name: e.Name(),
				Path: filepath.Join(relPath, e.Name()),
			})
		} else {
			info, _ := e.Info()
			var size int64
			if info != nil {
				size = info.Size()
			}
			result.Files = append(result.Files, FileInfo{
				Name: e.Name(),
				Path: filepath.Join(relPath, e.Name()),
				Size: size,
			})
		}
	}

	sort.Slice(result.Dirs, func(i, j int) bool { return result.Dirs[i].Name < result.Dirs[j].Name })
	sort.Slice(result.Files, func(i, j int) bool { return result.Files[i].Name < result.Files[j].Name })

	return result, nil
}

// SaveFile saves an uploaded file to the music directory.
func (s *Service) SaveFile(data io.Reader, filename, mountPath, relPath string) error {
	musicDir := filepath.Join(mountPath, MusicFolder)
	targetDir, ok := confine(filepath.Join(musicDir, filepath.Clean(relPath)), musicDir)
	if !ok {
		return fmt.Errorf("path traversal detected")
	}

	destPath, ok := confine(filepath.Join(targetDir, filepath.Base(filename)), musicDir)
	if !ok {
		return fmt.Errorf("path traversal detected")
	}

	os.MkdirAll(targetDir, 0755)

	// Atomic write: write to temp, fsync, rename. tmpPath is a raw string
	// append, so re-check it stays within musicDir: a filename that collapses
	// destPath to musicDir itself (".", "..", "/") would otherwise land the temp
	// file in a sibling directory outside the root.
	tmpPath, ok := confine(destPath+".tmp", musicDir)
	if !ok {
		return fmt.Errorf("path traversal detected")
	}
	f, err := os.Create(tmpPath)
	if err != nil {
		return fmt.Errorf("create temp: %w", err)
	}

	if _, err := io.Copy(f, data); err != nil {
		f.Close()
		os.Remove(tmpPath)
		return fmt.Errorf("write: %w", err)
	}

	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmpPath)
		return fmt.Errorf("fsync: %w", err)
	}
	f.Close()

	return os.Rename(tmpPath, destPath)
}

// HandleChunk handles a chunked upload for large files.
func (s *Service) HandleChunk(uploadID, filename string, chunkIndex, totalChunks int,
	data io.Reader, mountPath, relPath string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	musicDir := filepath.Join(mountPath, MusicFolder)

	// Unlike multipart filenames (which the stdlib runs through filepath.Base),
	// uploadID/filename/relPath arrive here as raw form values, so a value like
	// "../../etc/cron.d/evil" would escape musicDir and give an arbitrary-write
	// primitive. Constrain every component to the music directory before use.
	if uploadID != filepath.Base(uploadID) || uploadID == "." || uploadID == ".." || strings.ContainsAny(uploadID, `/\`) {
		return false, fmt.Errorf("invalid upload id")
	}
	filename = filepath.Base(filename)
	if filename == "." || filename == ".." {
		return false, fmt.Errorf("invalid filename")
	}
	targetDir, ok := confine(filepath.Join(musicDir, filepath.Clean(relPath)), musicDir)
	if !ok {
		return false, fmt.Errorf("path traversal detected")
	}
	destPath, ok := confine(filepath.Join(targetDir, filename), musicDir)
	if !ok {
		return false, fmt.Errorf("path traversal detected")
	}

	uploadDir, ok := confine(filepath.Join(musicDir, ".uploads", uploadID), musicDir)
	if !ok {
		return false, fmt.Errorf("path traversal detected")
	}
	pruneStaleUploads(filepath.Join(musicDir, ".uploads"))
	os.MkdirAll(uploadDir, 0755)

	// Save chunk
	chunkPath := filepath.Join(uploadDir, fmt.Sprintf("chunk_%05d.part", chunkIndex))
	f, err := os.Create(chunkPath)
	if err != nil {
		return false, err
	}
	if _, err := io.Copy(f, data); err != nil {
		f.Close()
		return false, err
	}
	f.Close()

	// Check if all chunks received
	entries, _ := os.ReadDir(uploadDir)
	if len(entries) < totalChunks {
		return false, nil
	}

	// Assemble final file (targetDir/destPath were validated above).
	os.MkdirAll(targetDir, 0755)
	// tmpPath is a raw string append; re-check it stays within musicDir so a
	// filename collapsing destPath to musicDir (e.g. "/") can't escape to a
	// sibling directory outside the root.
	tmpPath, ok := confine(destPath+".assembling", musicDir)
	if !ok {
		return false, fmt.Errorf("path traversal detected")
	}

	assembled, err := os.Create(tmpPath)
	if err != nil {
		return false, err
	}

	for i := 0; i < totalChunks; i++ {
		cp := filepath.Join(uploadDir, fmt.Sprintf("chunk_%05d.part", i))
		chunk, err := os.Open(cp)
		if err != nil {
			assembled.Close()
			os.Remove(tmpPath)
			return false, fmt.Errorf("open chunk %d: %w", i, err)
		}
		if _, err := io.Copy(assembled, chunk); err != nil {
			chunk.Close()
			assembled.Close()
			os.Remove(tmpPath)
			return false, fmt.Errorf("assemble chunk %d: %w", i, err)
		}
		chunk.Close()
	}

	assembled.Sync()
	assembled.Close()

	if err := os.Rename(tmpPath, destPath); err != nil {
		os.Remove(tmpPath)
		return false, err
	}

	// Cleanup chunks
	os.RemoveAll(uploadDir)

	return true, nil
}

// pruneStaleUploads removes chunk directories from abandoned chunked uploads
// (client sent some chunks then vanished). An in-progress upload's dir keeps a
// fresh mtime as chunks are written, so anything untouched for a day is dead.
// ponytail: 24h TTL, swept opportunistically on each new upload; a dedicated
// janitor goroutine only if uploads ever churn hard enough to matter.
func pruneStaleUploads(uploadsDir string) {
	entries, err := os.ReadDir(uploadsDir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-24 * time.Hour)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.ModTime().Before(cutoff) {
			continue
		}
		os.RemoveAll(filepath.Join(uploadsDir, e.Name()))
	}
}

// DeleteFile removes a music file.
func (s *Service) DeleteFile(mountPath, relPath string) error {
	musicDir := filepath.Join(mountPath, MusicFolder)
	targetPath, ok := confine(filepath.Join(musicDir, filepath.Clean(relPath)), musicDir)
	if !ok {
		return fmt.Errorf("path traversal detected")
	}
	return os.Remove(targetPath)
}

// DeleteDirectory removes a music directory and its contents.
func (s *Service) DeleteDirectory(mountPath, relPath string) error {
	musicDir := filepath.Join(mountPath, MusicFolder)
	targetPath, ok := confine(filepath.Join(musicDir, filepath.Clean(relPath)), musicDir)
	if !ok {
		return fmt.Errorf("path traversal detected")
	}
	if targetPath == musicDir {
		return fmt.Errorf("cannot delete root music directory")
	}
	return os.RemoveAll(targetPath)
}

// CreateDirectory creates a new folder in the music directory.
func (s *Service) CreateDirectory(mountPath, relPath, name string) error {
	musicDir := filepath.Join(mountPath, MusicFolder)
	targetDir, ok := confine(filepath.Join(musicDir, filepath.Clean(relPath), name), musicDir)
	if !ok {
		return fmt.Errorf("path traversal detected")
	}
	return os.MkdirAll(targetDir, 0755)
}

// MoveFile moves or renames a music file.
func (s *Service) MoveFile(mountPath, srcRel, destRel, newName string) error {
	musicDir := filepath.Join(mountPath, MusicFolder)
	srcPath, ok1 := confine(filepath.Join(musicDir, filepath.Clean(srcRel)), musicDir)
	destDir, ok2 := confine(filepath.Join(musicDir, filepath.Clean(destRel)), musicDir)
	if !ok1 || !ok2 {
		return fmt.Errorf("path traversal detected")
	}
	destPath, ok := confine(filepath.Join(destDir, newName), musicDir)
	if !ok {
		return fmt.Errorf("path traversal detected")
	}

	os.MkdirAll(destDir, 0755)
	return os.Rename(srcPath, destPath)
}

// ResolvePath returns the full filesystem path for a music file.
func (s *Service) ResolvePath(mountPath, relPath string) (string, error) {
	musicDir := filepath.Join(mountPath, MusicFolder)
	fullPath, ok := confine(filepath.Join(musicDir, filepath.Clean(relPath)), musicDir)
	if !ok {
		return "", fmt.Errorf("path traversal detected")
	}

	if _, err := os.Stat(fullPath); err != nil {
		return "", fmt.Errorf("file not found: %w", err)
	}
	return fullPath, nil
}

// GenerateUploadID creates a unique upload ID for chunked uploads.
func GenerateUploadID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return fmt.Sprintf("%x", b)
}
