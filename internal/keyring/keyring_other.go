//go:build !windows

package keyring

import (
	"errors"

	gokeyring "github.com/zalando/go-keyring"
)

type osStore struct{}

func (osStore) Get(service, user string) (string, error) {
	s, err := gokeyring.Get(service, user)
	return s, notFound(err)
}

func (osStore) Set(service, user, secret string) error {
	return gokeyring.Set(service, user, secret)
}

func (osStore) Delete(service, user string) error {
	return notFound(gokeyring.Delete(service, user))
}

func notFound(err error) error {
	if errors.Is(err, gokeyring.ErrNotFound) {
		return ErrNotFound
	}
	return err
}
