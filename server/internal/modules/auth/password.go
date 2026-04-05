package auth

import (
	"errors"
	"unicode"
)

// ValidatePassword checks that a password meets strength requirements:
// - At least 8 characters
// - At least 1 letter (a-z or A-Z)
// - At least 1 symbol (non-letter, non-digit)
func ValidatePassword(password string) error {
	if len(password) < 8 {
		return errors.New("password must be at least 8 characters")
	}

	var hasLetter, hasSymbol bool
	for _, r := range password {
		switch {
		case unicode.IsLetter(r):
			hasLetter = true
		case !unicode.IsDigit(r):
			hasSymbol = true
		}
	}

	if !hasLetter {
		return errors.New("password must contain at least one letter")
	}
	if !hasSymbol {
		return errors.New("password must contain at least one symbol")
	}
	return nil
}
