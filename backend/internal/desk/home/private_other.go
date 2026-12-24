//go:build !linux

package home

import "os"

// privateTemp: macOS and Windows give each user a temporary folder of their own.
func privateTemp() string { return os.TempDir() }
