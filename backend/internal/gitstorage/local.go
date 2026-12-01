package gitstorage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

type Local struct {
	root string
	git  string
}

func NewLocal(root, gitExecutable string) (*Local, error) {
	if root == "" || gitExecutable == "" {
		return nil, errors.New(
			"repository root and git executable are required",
		)
	}

	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}

	absolute, err = filepath.EvalSymlinks(absolute)
	if err != nil {
		return nil, fmt.Errorf("repository root: %w", err)
	}

	info, err := os.Stat(absolute)
	if err != nil || !info.IsDir() {
		return nil, errors.New(
			"repository root must be an existing directory",
		)
	}

	return &Local{
		root: absolute,
		git:  gitExecutable,
	}, nil
}

func (l *Local) repoPath(id string) (string, error) {
	parsed, err := uuid.Parse(id)

	if err != nil ||
		parsed.Version() != 7 ||
		parsed.String() != id {
		return "", errors.New("invalid repository UUIDv7")
	}

	return filepath.Join(l.root, id+".git"), nil
}

// This hook rejects deletion of the default branch.
// It is executed by the Git server during receive-pack.
const protectMainHook = `#!/bin/sh
# This check runs inside git-receive-pack, not in the Web API.
while read old new ref
do
    if [ "$ref" = "refs/heads/main" ]; then
        case "$new" in
            *[!0]*) ;;
            *) echo "GitNova: default branch main cannot be deleted" >&2; exit 1 ;;
        esac
    fi
done
exit 0
`

func (l *Local) configureProtection(
	ctx context.Context,
	path string,
) error {
	// Git itself rejects non-fast-forward pushes.
	cmd := exec.CommandContext(
		ctx,
		l.git,
		"--git-dir="+path,
		"config",
		"receive.denyNonFastForwards",
		"true",
	)

	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf(
			"set denyNonFastForwards: %w: %s",
			err,
			strings.TrimSpace(string(output)),
		)
	}

	hook := filepath.Join(path, "hooks", "pre-receive")

	file, err := os.OpenFile(
		hook,
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		0700,
	)
	if err != nil {
		return fmt.Errorf(
			"install main protection hook: %w",
			err,
		)
	}

	_, writeErr := file.WriteString(protectMainHook)
	closeErr := file.Close()

	if writeErr != nil || closeErr != nil {
		return errors.Join(writeErr, closeErr)
	}

	return nil
}

func (l *Local) InitBare(
	ctx context.Context,
	id, defaultBranch string,
) error {
	path, err := l.repoPath(id)
	if err != nil {
		return err
	}

	if defaultBranch != "main" {
		return errors.New("unsupported default branch")
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if err := os.Mkdir(path, 0700); err != nil {
		return fmt.Errorf("reserve repository path: %w", err)
	}

	cmd := exec.CommandContext(
		ctx,
		l.git,
		"init",
		"--bare",
		"--initial-branch="+defaultBranch,
		path,
	)

	output, err := cmd.CombinedOutput()

	if err == nil {
		err = l.configureProtection(ctx, path)
	}

	if err != nil {
		cleanupErr := os.RemoveAll(path)

		return errors.Join(
			fmt.Errorf(
				"initialize bare repository: %w: %s",
				err,
				strings.TrimSpace(string(output)),
			),
			cleanupErr,
		)
	}

	return nil
}

// This destructive method is only for creation failure compensation.
func (l *Local) RemoveBare(
	ctx context.Context,
	id string,
) error {
	path, err := l.repoPath(id)
	if err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	return os.RemoveAll(path)
}
