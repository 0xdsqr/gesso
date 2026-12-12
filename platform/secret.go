package platform

import "errors"

// ErrSecretNotFound is returned by [SecretGet] when no secret is stored for
// the service and account.
var ErrSecretNotFound = errors.New("platform: secret not found")
