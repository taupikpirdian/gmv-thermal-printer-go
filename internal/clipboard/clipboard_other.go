//go:build !darwin && !windows

package clipboard

import "context"

func writeNative(context.Context, string) error { return ErrUnavailable }
