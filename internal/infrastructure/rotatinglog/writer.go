package rotatinglog

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

type Writer struct {
	path       string
	maxBytes   int64
	maxBackups int

	mu   sync.Mutex
	file *os.File
	size int64
}

func New(path string, maxBytes int64, maxBackups int) (*Writer, error) {
	if path == "" {
		return nil, fmt.Errorf("rotating log path is empty")
	}
	if maxBytes <= 0 {
		maxBytes = 20 * 1024 * 1024
	}
	if maxBackups <= 0 {
		maxBackups = 7
	}

	writer := &Writer{
		path:       path,
		maxBytes:   maxBytes,
		maxBackups: maxBackups,
	}
	if err := writer.openOrCreate(); err != nil {
		return nil, err
	}
	return writer, nil
}

func (w *Writer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.file == nil {
		if err := w.openOrCreate(); err != nil {
			return 0, err
		}
	}

	if w.size+int64(len(p)) > w.maxBytes && w.size > 0 {
		if err := w.rotateLocked(); err != nil {
			return 0, err
		}
	}

	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.file == nil {
		return nil
	}

	err := w.file.Close()
	w.file = nil
	w.size = 0
	return err
}

func (w *Writer) openOrCreate() error {
	if err := os.MkdirAll(filepath.Dir(w.path), 0o755); err != nil {
		return fmt.Errorf("create log dir: %w", err)
	}

	file, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open log file %s: %w", w.path, err)
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return fmt.Errorf("stat log file %s: %w", w.path, err)
	}

	w.file = file
	w.size = info.Size()
	return nil
}

func (w *Writer) rotateLocked() error {
	if w.file != nil {
		if err := w.file.Close(); err != nil {
			return fmt.Errorf("close log file before rotate: %w", err)
		}
		w.file = nil
	}

	if err := w.rotateBackupsLocked(); err != nil {
		return err
	}
	if err := os.Rename(w.path, backupPath(w.path, 1)); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("rotate current log: %w", err)
	}

	w.size = 0
	return w.openOrCreate()
}

func (w *Writer) rotateBackupsLocked() error {
	if w.maxBackups <= 0 {
		return nil
	}

	oldest := backupPath(w.path, w.maxBackups)
	if err := os.Remove(oldest); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove oldest backup %s: %w", oldest, err)
	}

	for i := w.maxBackups - 1; i >= 1; i-- {
		source := backupPath(w.path, i)
		target := backupPath(w.path, i+1)
		if err := os.Rename(source, target); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("rotate backup %s -> %s: %w", source, target, err)
		}
	}

	return nil
}

func backupPath(path string, index int) string {
	return fmt.Sprintf("%s.%d", path, index)
}
