//go:build !windows

package credentials

import "errors"

func Read(string) (string, string, error) {
	return "", "", errors.New("MQTT_CREDENTIAL_TARGET is supported only on Windows; use environment credentials for dry-run testing")
}
