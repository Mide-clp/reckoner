package keys

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValueRereadsTrimsAndTreatsEmptyAsAbsent(t *testing.T) {
	p := filepath.Join(t.TempDir(), "k")
	t.Setenv("HL_TEST_KEY_FILE", p)
	t.Setenv("HL_TEST_KEY", "")
	if Present("HL_TEST_KEY") {
		t.Fatal("a missing file is a key")
	}
	_ = os.WriteFile(p, []byte(" \n\t\n"), 0o600)
	if Present("HL_TEST_KEY") || Or("HL_TEST_KEY", "def") != "def" {
		t.Fatal("an empty file is a key")
	}
	_ = os.WriteFile(p, []byte("\n  first-value \r\n"), 0o600)
	if v := Value("HL_TEST_KEY"); v != "first-value" {
		t.Fatalf("value = %q", v)
	}
	_ = os.WriteFile(p, []byte("second-value\n"), 0o600)
	if v := Value("HL_TEST_KEY"); v != "second-value" {
		t.Fatalf("a changed file is not re-read: %q", v)
	}
	_ = os.WriteFile(p, nil, 0o600)
	t.Setenv("HL_TEST_KEY", " plain ")
	if v := Value("HL_TEST_KEY"); v != "plain" {
		t.Fatalf("plain fallback = %q", v)
	}
}

func TestValueFromTheKeysFolder(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("KEYS_DIR", dir)
	t.Setenv("HL_TEST_OTHER_FILE", "")
	t.Setenv("HL_TEST_OTHER", "")
	if Present("HL_TEST_OTHER") {
		t.Fatal("a key with no file")
	}
	_ = os.WriteFile(filepath.Join(dir, "hl_test_other"), []byte("from-the-folder\n"), 0o600)
	if v := Value("HL_TEST_OTHER"); v != "from-the-folder" {
		t.Fatalf("value = %q", v)
	}
}

// A value pasted into .env (the variable) wins over the key file; an empty
// variable falls back to the file.
func TestVariableWinsOverFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "k")
	_ = os.WriteFile(p, []byte("from-file\n"), 0o600)
	t.Setenv("HL_TEST_BOTH_FILE", p)
	t.Setenv("HL_TEST_BOTH", " from-env ")
	if v := Value("HL_TEST_BOTH"); v != "from-env" {
		t.Fatalf("variable set: %q", v)
	}
	t.Setenv("HL_TEST_BOTH", "")
	if v := Value("HL_TEST_BOTH"); v != "from-file" {
		t.Fatalf("variable empty: %q", v)
	}
}
