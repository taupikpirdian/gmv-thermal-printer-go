package clipboard

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestCancelledWriteDoesNotTouchClipboard(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Write(ctx, "data"); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled clipboard command was attempted")
	}
}
func TestSSHUsesTerminalFallbackWithoutNativeClipboard(t *testing.T) {
	t.Setenv("SSH_CONNECTION", "test-connection")
	if err := Write(context.Background(), "data"); !errors.Is(err, ErrUnavailable) {
		t.Fatal("remote session used the server clipboard")
	}
}
func TestInvalidOrExcessiveClipboardTextIsRejected(t *testing.T) {
	for _, data := range []string{string([]byte{0xff}), strings.Repeat("x", 64*1024+1)} {
		if err := Write(context.Background(), data); err == nil {
			t.Fatal("invalid clipboard data accepted")
		}
	}
}
