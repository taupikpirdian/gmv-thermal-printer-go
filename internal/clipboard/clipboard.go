// Package clipboard writes only; it never reads the user's clipboard.
package clipboard

import (
	"context"
	"errors"
	"os"
	"unicode/utf8"
)

var ErrUnavailable = errors.New("native clipboard is unavailable")

func Write(ctx context.Context, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !utf8.ValidString(text) || len(text) > 64*1024 {
		return errors.New("clipboard text is invalid or too large")
	}
	if os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" {
		return ErrUnavailable
	}
	return writeNative(ctx, text)
}
