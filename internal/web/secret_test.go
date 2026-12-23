package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadSecretRefusesAnEmptyKey(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secret.key")
	for _, content := range []string{"", " \n"} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if b, err := LoadSecret(func(string) string { return "" }, dir); err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("content %q: key %q, err %v", content, b, err)
		}
		if after, err := os.ReadFile(path); err != nil || string(after) != content {
			t.Errorf("the file was changed: %q %v", after, err)
		}
	}
	if b, err := LoadSecret(func(string) string { return "  " }, dir); err == nil {
		t.Errorf("blank SECRET_KEY gave the key %q", b)
	}
}
