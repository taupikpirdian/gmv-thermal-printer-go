package clipboard

import (
	"context"
	"os"
	"os/exec"
	"strings"
)

func writeNative(ctx context.Context, text string) error {
	cmd := exec.CommandContext(ctx, "/usr/bin/pbcopy")
	cmd.Env = append(os.Environ(), "LC_CTYPE=UTF-8")
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Run(); err != nil {
		return ErrUnavailable
	}
	return nil
}
