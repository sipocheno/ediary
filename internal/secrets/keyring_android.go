//go:build android

package secrets

import (
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"
)

var (
	errKeyringNotFound    = errors.New("secret not found in Android Keystore")
	errKeyringUnsupported = application.ErrSecureStorageUnsupported
)

func androidKey(service, user string) string {
	return service + ":" + user
}

func platformKeyringGet(service, user string) (string, error) {
	val, found, err := application.Mobile.SecureGet(androidKey(service, user))
	if err != nil {
		return "", err
	}
	if !found {
		return "", errKeyringNotFound
	}
	return val, nil
}

func platformKeyringSet(service, user, val string) error {
	return application.Mobile.SecureSet(androidKey(service, user), val)
}

func platformKeyringDelete(service, user string) error {
	return application.Mobile.SecureDelete(androidKey(service, user))
}
