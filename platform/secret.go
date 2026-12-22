package platform

import "errors"

// ErrSecretTooLong is returned by [SecretSet] for a secret that does not fit
// in the keychain. Nothing is stored, and any earlier secret is kept.
var ErrSecretTooLong = errors.New("platform: secret too long")

// ErrSecretNotFound is returned by [SecretGet] when no secret is stored for
// the service and account.
var ErrSecretNotFound = errors.New("platform: secret not found")
