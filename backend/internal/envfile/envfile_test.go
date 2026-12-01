package envfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAppliesFileWithoutOverridingExisting(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env.local")
	content := "# comment\n" +
		"\n" +
		"export PLAIN=value\n" +
		"export SINGLE='quoted value'\n" +
		"export DOUBLE=\"double value\"\n" +
		"EXISTING=from-file\n" +
		"NO_EQUALS\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("EXISTING", "from-process")

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded != path {
		t.Fatalf("loaded = %q, want %q", loaded, path)
	}

	checks := map[string]string{
		"PLAIN":    "value",
		"SINGLE":   "quoted value",
		"DOUBLE":   "double value",
		"EXISTING": "from-process",
	}
	for key, want := range checks {
		if got := os.Getenv(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestLoadSkipsMissingFiles(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, ".env.local")

	loaded, err := Load(missing)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded != "" {
		t.Fatalf("loaded = %q, want empty", loaded)
	}
}

func TestLoadUsesFirstExistingCandidate(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, ".env.local")
	second := filepath.Join(dir, ".env")
	if err := os.WriteFile(first, []byte("ORDER=first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte("ORDER=second\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	loaded, err := Load(first, second)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded != first {
		t.Fatalf("loaded = %q, want %q", loaded, first)
	}
	if got := os.Getenv("ORDER"); got != "first" {
		t.Fatalf("ORDER = %q, want %q", got, "first")
	}
}

func TestParseLineRejectsBrokenAssignments(t *testing.T) {
	cases := []string{"", "   ", "# comment", "NO_EQUALS", "=novalue", "BAD KEY=value"}
	for _, raw := range cases {
		if key, value, ok := parseLine(raw); ok {
			t.Errorf("parseLine(%q) = (%q, %q, true), want ok=false", raw, key, value)
		}
	}
}

func TestUnquote(t *testing.T) {
	cases := map[string]string{
		`plain`:         "plain",
		`'single'`:      "single",
		`"double"`:      "double",
		`"`:             `"`,
		`'mismatch"`:    `'mismatch"`,
		`'has "quote"'`: `has "quote"`,
	}
	for raw, want := range cases {
		if got := unquote(raw); got != want {
			t.Errorf("unquote(%q) = %q, want %q", raw, got, want)
		}
	}
}
