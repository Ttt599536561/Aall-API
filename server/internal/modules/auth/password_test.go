package auth

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// ValidatePassword — valid passwords
// ---------------------------------------------------------------------------

func TestValidatePassword_Valid_LettersAndSymbol(t *testing.T) {
	err := ValidatePassword("MyPass@1")
	assert.NoError(t, err)
}

func TestValidatePassword_Valid_LongPassword(t *testing.T) {
	err := ValidatePassword("abcdefgh!@#")
	assert.NoError(t, err)
}

func TestValidatePassword_Valid_SymbolOnly_NoDigits(t *testing.T) {
	// Letters + symbols, no digits — should still be valid
	err := ValidatePassword("abcdefg!")
	assert.NoError(t, err)
}

func TestValidatePassword_Valid_UpperAndLowerWithSymbol(t *testing.T) {
	err := ValidatePassword("AbCdEfG#")
	assert.NoError(t, err)
}

func TestValidatePassword_Valid_SpaceAsSymbol(t *testing.T) {
	// Space counts as a symbol (non-letter, non-digit)
	err := ValidatePassword("abcdefg !")
	assert.NoError(t, err)
}

// ---------------------------------------------------------------------------
// ValidatePassword — invalid passwords
// ---------------------------------------------------------------------------

func TestValidatePassword_TooShort(t *testing.T) {
	err := ValidatePassword("Ab@1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "8")
}

func TestValidatePassword_Empty(t *testing.T) {
	err := ValidatePassword("")
	require.Error(t, err)
}

func TestValidatePassword_NoSymbol_LettersAndDigitsOnly(t *testing.T) {
	// Letters + digits but no symbol
	err := ValidatePassword("Abcdef12")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "symbol")
}

func TestValidatePassword_NoLetter_DigitsAndSymbolsOnly(t *testing.T) {
	// Digits + symbols but no letter
	err := ValidatePassword("12345678!")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "letter")
}

func TestValidatePassword_OnlyLetters(t *testing.T) {
	err := ValidatePassword("abcdefgh")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "symbol")
}

func TestValidatePassword_OnlySymbols(t *testing.T) {
	err := ValidatePassword("!@#$%^&*()")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "letter")
}

func TestValidatePassword_OnlyDigits(t *testing.T) {
	err := ValidatePassword("12345678")
	require.Error(t, err)
}

func TestValidatePassword_SevenCharsWithLetterAndSymbol(t *testing.T) {
	// Meets letter+symbol but too short (7 chars)
	err := ValidatePassword("abcde!f")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "8")
}
