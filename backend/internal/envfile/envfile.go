// Package envfile loads locally kept environment files (for example
// backend/.env.local) into the process environment.
//
// It exists so running the binaries never depends on the caller remembering to
// `source .env.local` first. Real process environment always wins: a variable
// that is already set is never overwritten.
package envfile

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// DefaultFileEnv overrides which file LoadDefault reads.
const DefaultFileEnv = "GITNOVA_ENV_FILE"

// LoadDefault reads the first file that exists among GITNOVA_ENV_FILE,
// .env.local and .env (relative to the working directory).
//
// A missing file is not an error; it is simply skipped. The returned path is
// empty when no candidate existed.
func LoadDefault() (string, error) {
	return Load(DefaultPaths()...)
}

// DefaultPaths lists the candidate files consulted by LoadDefault.
func DefaultPaths() []string {
	paths := make([]string, 0, 3)
	if custom := os.Getenv(DefaultFileEnv); custom != "" {
		paths = append(paths, custom)
	}
	return append(paths, ".env.local", ".env")
}

// Load reads the first candidate that exists and applies its variables.
// Missing files are skipped, and already-set variables are left untouched.
func Load(candidates ...string) (string, error) {
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		applied, err := loadFile(candidate)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return "", err
		}
		_ = applied
		return candidate, nil
	}
	return "", nil
}

// loadFile applies one file and reports whether it existed.
func loadFile(path string) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	// .env values may legitimately be long (DSNs, certificates).
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)

	line := 0
	for scanner.Scan() {
		line++
		key, value, ok := parseLine(scanner.Text())
		if !ok {
			continue
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return false, fmt.Errorf("%s:%d: set %s: %w", path, line, key, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	return true, nil
}

// parseLine accepts "KEY=value", "export KEY=value" and returns ok=false for
// blank lines, comments and lines without an assignment.
func parseLine(raw string) (key, value string, ok bool) {
	line := strings.TrimSpace(raw)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	line = strings.TrimPrefix(line, "export ")
	line = strings.TrimSpace(line)

	key, value, found := strings.Cut(line, "=")
	if !found {
		return "", "", false
	}
	key = strings.TrimSpace(key)
	if key == "" || strings.ContainsAny(key, " \t") {
		return "", "", false
	}
	return key, unquote(strings.TrimSpace(value)), true
}

// unquote removes one layer of matching surrounding quotes.
func unquote(value string) string {
	if len(value) < 2 {
		return value
	}
	quote := value[0]
	if (quote != '\'' && quote != '"') || value[len(value)-1] != quote {
		return value
	}
	inner := value[1 : len(value)-1]
	if quote == '"' {
		inner = strings.ReplaceAll(inner, `\"`, `"`)
		inner = strings.ReplaceAll(inner, `\n`, "\n")
	}
	return inner
}
