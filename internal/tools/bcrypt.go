package tools

import (
	"errors"

	"golang.org/x/crypto/bcrypt"

	"treehemoth/internal/apperr"
)

// BcryptMinCost and BcryptMaxCost bound the accepted cost (log2 of rounds).
const (
	BcryptMinCost = bcrypt.MinCost // 4
	BcryptMaxCost = bcrypt.MaxCost // 31
)

// BcryptHash hashes text with the given cost.
func BcryptHash(text string, cost int) (string, error) {
	if cost < BcryptMinCost || cost > BcryptMaxCost {
		return "", apperr.New("tools.bcryptCost", "min", BcryptMinCost, "max", BcryptMaxCost)
	}
	if len(text) > 72 {
		return "", apperr.New("tools.bcryptTooLong", "bytes", len(text))
	}
	h, err := bcrypt.GenerateFromPassword([]byte(text), cost)
	if err != nil {
		return "", apperr.New("tools.bcryptFailed", "detail", err.Error())
	}
	return string(h), nil
}

// BcryptCompare checks text against hash and reports the hash cost.
func BcryptCompare(hash, text string) (bool, int, error) {
	cost, err := bcrypt.Cost([]byte(hash))
	if err != nil {
		return false, 0, apperr.New("tools.bcryptBadHash", "detail", err.Error())
	}
	err = bcrypt.CompareHashAndPassword([]byte(hash), []byte(text))
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return false, cost, nil
	}
	if err != nil {
		return false, cost, apperr.New("tools.bcryptBadHash", "detail", err.Error())
	}
	return true, cost, nil
}
