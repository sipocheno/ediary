//go:build !android && !ios

package secrets

import "github.com/zalando/go-keyring"

var (
	errKeyringNotFound    = keyring.ErrNotFound
	errKeyringUnsupported = keyring.ErrUnsupportedPlatform
)

func platformKeyringGet(service, user string) (string, error) {
	return keyring.Get(service, user)
}

func platformKeyringSet(service, user, val string) error {
	return keyring.Set(service, user, val)
}

func platformKeyringDelete(service, user string) error {
	return keyring.Delete(service, user)
}
