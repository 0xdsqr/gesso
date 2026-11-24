//go:build !unix

package text

import "os"

func mapFile(path string) ([]byte, error) { return os.ReadFile(path) }
