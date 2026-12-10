package service

import (
	"fmt"
	"strings"
)

func commandError(what string, out []byte, err error) error {
	if msg := strings.TrimSpace(string(out)); msg != "" {
		return fmt.Errorf("%s: %s (%w)", what, msg, err)
	}
	return fmt.Errorf("%s: %w", what, err)
}
