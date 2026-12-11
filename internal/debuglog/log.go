// Package debuglog writes opt-in, private JSONL diagnostics. It is not a
// game memory source and is never included in model prompts or public exports.
package debuglog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Log struct {
	mu      sync.Mutex
	file    *os.File
	path    string
	secrets []string
	err     error
	closed  bool
}

// Open creates a new log; an explicit existing path is never appended/replaced.
// An empty path picks a unique filename under logs/.
func Open(path string) (*Log, error) {
	dir := filepath.Dir(path)
	if path == "" {
		dir = "logs"
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	var f *os.File
	var err error
	if path == "" {
		f, err = os.CreateTemp(dir, "katha-"+time.Now().UTC().Format("20060102T150405Z")+"-*.jsonl")
	} else {
		f, err = os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	}
	if err != nil {
		return nil, err
	}
	return &Log{file: f, path: f.Name()}, nil
}
func (l *Log) Path() string { return l.path }
func (l *Log) SetSecrets(secrets []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.secrets = append([]string(nil), secrets...)
}

func (l *Log) Record(event string, data any) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.err != nil {
		return l.err
	}
	if l.closed {
		return fmt.Errorf("debug log is closed")
	}
	entry := struct {
		Time  string `json:"time_utc"`
		Event string `json:"event"`
		Data  any    `json:"data"`
	}{time.Now().UTC().Format(time.RFC3339Nano), event, data}
	b, err := json.Marshal(entry)
	if err == nil {
		if len(l.secrets) > 0 {
			var decoded any
			decoder := json.NewDecoder(bytes.NewReader(b))
			decoder.UseNumber()
			if err = decoder.Decode(&decoded); err == nil {
				b, err = json.Marshal(l.scrub(decoded))
			}
		}
		if err != nil {
			l.err = err
			return err
		}
		b = append(b, '\n')
		_, err = l.file.Write(b)
		if err == nil {
			err = l.file.Sync()
		}
	}
	if err != nil {
		l.err = err
	}
	return err
}
func (l *Log) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	return l.file.Close()
}

func (l *Log) scrub(value any) any {
	switch x := value.(type) {
	case string:
		for _, secret := range l.secrets {
			if secret == "" {
				continue
			}
			variant := secret
			for i := 0; i < 4; i++ {
				x = strings.ReplaceAll(x, variant, "[REDACTED]")
				encoded, _ := json.Marshal(variant)
				variant = string(encoded[1 : len(encoded)-1])
			}
		}
		return x
	case map[string]any:
		for key, v := range x {
			x[key] = l.scrub(v)
		}
		return x
	case []any:
		for i, v := range x {
			x[i] = l.scrub(v)
		}
		return x
	default:
		return value
	}
}
