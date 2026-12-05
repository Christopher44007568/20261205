package orientation

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// OperationLog is an append-only audit log. Every orientation response
// operation records its input version (content hash) and, on failure, the
// structured error location. Entries are optionally mirrored as JSONL so the
// provenance trail survives process restarts.
type OperationLog struct {
	mu      sync.Mutex
	path    string
	file    *os.File
	entries []LogEntry
	seq     int64
}

// NewOperationLog opens (or creates) the JSONL log at dataDir/operation-log.jsonl.
// An empty dataDir keeps the log in memory only.
func NewOperationLog(dataDir string) (*OperationLog, error) {
	l := &OperationLog{}
	if dataDir == "" {
		return l, nil
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	path := filepath.Join(dataDir, "operation-log.jsonl")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open operation log: %w", err)
	}
	l.path = path
	l.file = f
	if err := l.loadExisting(); err != nil {
		_ = f.Close()
		return nil, err
	}
	return l, nil
}

func (l *OperationLog) loadExisting() error {
	if l.file == nil {
		return nil
	}
	if _, err := l.file.Seek(0, 0); err != nil {
		return err
	}
	scanner := bufio.NewScanner(l.file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var entry LogEntry
		if err := json.Unmarshal(line, &entry); err != nil {
			continue // skip corrupt tail lines rather than blocking startup
		}
		l.entries = append(l.entries, entry)
		if entry.Seq > l.seq {
			l.seq = entry.Seq
		}
	}
	return scanner.Err()
}

// Append records a new entry, assigning seq/id/timestamp when missing.
func (l *OperationLog) Append(entry LogEntry) LogEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seq++
	entry.Seq = l.seq
	if entry.ID == "" {
		entry.ID = fmt.Sprintf("log-%06d", l.seq)
	}
	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now().UTC()
	}
	l.entries = append(l.entries, entry)
	if l.file != nil {
		if raw, err := json.Marshal(entry); err == nil {
			raw = append(raw, '\n')
			_, _ = l.file.Write(raw)
			_ = l.file.Sync()
		}
	}
	return entry
}

// All returns a defensive copy of every entry in append order.
func (l *OperationLog) All() []LogEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]LogEntry, len(l.entries))
	copy(out, l.entries)
	return out
}

// ForRecord returns entries tagged with the given record id.
func (l *OperationLog) ForRecord(recordID string) []LogEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []LogEntry
	for _, e := range l.entries {
		if e.RecordID == recordID {
			out = append(out, e)
		}
	}
	return out
}

// Reset clears all entries and truncates the JSONL mirror. It is used by the
// repeatable-verification reset endpoint.
func (l *OperationLog) Reset() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = nil
	l.seq = 0
	if l.file != nil {
		if err := l.file.Truncate(0); err != nil {
			return err
		}
		if _, err := l.file.Seek(0, 0); err != nil {
			return err
		}
	}
	return nil
}

// Close releases the JSONL file.
func (l *OperationLog) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		return l.file.Close()
	}
	return nil
}
