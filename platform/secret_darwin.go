package platform

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

const securityTool = "/usr/bin/security"

const errItemNotFound = 44

// maxSecurityLine is somewhat less than the longest command the tool reads.
const maxSecurityLine = 4000

// SecretSet stores secret in the login keychain under service and account,
// replacing any secret already there, and checks that it reads back. The
// secret is passed to the keychain on standard input, never on a command
// line. It may be up to about 2,900 bytes, or SecretSet returns
// [ErrSecretTooLong]; keep something longer in a file, encrypted with a key
// that is a secret. service and account must not be empty or contain quotes,
// backslashes or line breaks.
func SecretSet(service, account string, secret []byte) error {
	if err := checkSecretName(service, account); err != nil {
		return err
	}
	line := fmt.Sprintf("add-generic-password -U -s %q -a %q -w %s\n", service, account, base64.StdEncoding.EncodeToString(secret))
	if len(secret) == 0 {
		line = fmt.Sprintf("add-generic-password -U -s %q -a %q -X \"\"\n", service, account)
	}
	if len(line) > maxSecurityLine {
		// The tool would cut it off and store what is left.
		return ErrSecretTooLong
	}
	cmd := exec.Command(securityTool, "-i")
	cmd.Stdin = strings.NewReader(line)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("platform: keychain: %w", err)
	}
	if msg := strings.TrimSpace(errb.String()); msg != "" {
		return fmt.Errorf("platform: keychain: %s", firstLine(msg))
	}

	got, err := SecretGet(service, account)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, secret) {
		return errors.New("platform: keychain: stored value did not read back")
	}
	return nil
}

// SecretGet returns the secret stored by [SecretSet] under service and
// account, or [ErrSecretNotFound].
func SecretGet(service, account string) ([]byte, error) {
	if err := checkSecretName(service, account); err != nil {
		return nil, err
	}
	var out, errb bytes.Buffer
	cmd := exec.Command(securityTool, "find-generic-password", "-s", service, "-a", account, "-w")
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return nil, keychainErr(err, errb.String())
	}
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(out.String()))
	if err != nil {
		return nil, errors.New("platform: keychain: item was not written by this program")
	}
	return b, nil
}

// SecretDelete removes the secret stored under service and account. Deleting
// a secret that does not exist is not an error.
func SecretDelete(service, account string) error {
	if err := checkSecretName(service, account); err != nil {
		return err
	}
	var errb bytes.Buffer
	cmd := exec.Command(securityTool, "delete-generic-password", "-s", service, "-a", account)
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		if err := keychainErr(err, errb.String()); !errors.Is(err, ErrSecretNotFound) {
			return err
		}
	}
	return nil
}

func keychainErr(err error, stderr string) error {
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == errItemNotFound {
		return ErrSecretNotFound
	}
	if msg := strings.TrimSpace(stderr); msg != "" {
		return fmt.Errorf("platform: keychain: %s", firstLine(msg))
	}
	return fmt.Errorf("platform: keychain: %w", err)
}

func checkSecretName(service, account string) error {
	for _, s := range []string{service, account} {
		if s == "" || strings.ContainsAny(s, "\"\\\n\r") {
			return fmt.Errorf("platform: keychain: unusable name %q", s)
		}
	}
	return nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
