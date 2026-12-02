package athena

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/drdreo/daylog/internal/config"
)

var modelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,255}$`)

// CheckModel queries only the configured catalog, never inference. Fail closed
// on unrecognized output rather than interpreting Pi's fuzzy search results.
func CheckModel(parent context.Context, c config.Runner, model string) error {
	if !modelID.MatchString(model) {
		return fmt.Errorf("expected a literal model ID")
	}
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp("", "daylog-catalog-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	args := append(append([]string{}, c.Arguments...), "--offline", "--no-extensions", "--no-skills", "--no-context-files", "--no-prompt-templates", "--no-themes", "--no-approve", "--list-models", model)
	cmd := exec.CommandContext(ctx, c.Binary, args...)
	cmd.Dir = dir
	cmd.Env = runnerEnv(c)
	cmd.WaitDelay = 2 * time.Second
	buf := &capBuffer{max: c.MaxOutputBytes}
	cmd.Stdout = struct{ io.Writer }{buf}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("configured Pi catalog unavailable: %w", err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if strings.Join(strings.Fields(lines[0]), " ") == "provider model context max-out thinking images" {
		for _, line := range lines[1:] {
			f := strings.Fields(line)
			if len(f) == 6 && f[0] == c.Provider && f[1] == model {
				return nil
			}
		}
	}
	return fmt.Errorf("exact model %s/%s not listed by configured Pi", c.Provider, model)
}
