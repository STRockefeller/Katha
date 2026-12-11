package debuglog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExclusiveCreationAndNestedSecretRedaction(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "trace.jsonl")
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	secret := "api-secret-\"quoted"
	l.SetSecrets([]string{secret})
	body, _ := json.Marshal(map[string]string{"echo": secret})
	if err = l.Record("test", map[string]any{"secret": secret, "http_body": string(body), "seed": int64(9223372036854775807)}); err != nil {
		t.Fatal(err)
	}
	if err = l.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "api-secret") || !strings.Contains(string(b), "REDACTED") || !strings.Contains(string(b), "9223372036854775807") {
		t.Fatal("redaction or number precision failed", string(b))
	}
	var entry map[string]any
	if err = json.Unmarshal(b, &entry); err != nil {
		t.Fatal("invalid JSONL after redaction", err)
	}
	if _, err = Open(path); err == nil {
		t.Fatal("existing trace was overwritten")
	}
	after, _ := os.ReadFile(path)
	if string(after) != string(b) {
		t.Fatal("existing contents changed")
	}
}

func TestWriteFailureIsLatched(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "trace.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	l.file.Close()
	first := l.Record("event", nil)
	second := l.Record("event", nil)
	if first == nil || first != second {
		t.Fatal("write failure was not latched")
	}
}

func TestAutomaticLogNamesAreUnique(t *testing.T) {
	t.Chdir(t.TempDir())
	first, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if first.Path() == second.Path() || !strings.HasPrefix(filepath.ToSlash(first.Path()), "logs/katha-") || !strings.HasSuffix(first.Path(), ".jsonl") {
		t.Fatal("automatic filename not unique or outside logs")
	}
}
