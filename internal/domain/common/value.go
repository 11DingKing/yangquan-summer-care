package common

import (
	"crypto/rand"
	"encoding/hex"
	"regexp"
	"strings"
	"time"
)

var identifierPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{2,63}$`)

func NewID(prefix string) (string, error) {
	bytes := make([]byte, 12)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return prefix + "_" + hex.EncodeToString(bytes), nil
}

func ValidID(value string) bool {
	return identifierPattern.MatchString(value)
}

func NormalizeCode(value string) string {
	return strings.ToUpper(strings.TrimSpace(value))
}

func NormalizeText(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

type Window struct {
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
}

func (w Window) Validate() error {
	if w.StartsAt.IsZero() || w.EndsAt.IsZero() || !w.EndsAt.After(w.StartsAt) {
		return ErrInvalid
	}
	return nil
}

func (w Window) Contains(value time.Time) bool {
	return !value.Before(w.StartsAt) && value.Before(w.EndsAt)
}

func (w Window) Overlaps(other Window) bool {
	return w.StartsAt.Before(other.EndsAt) && other.StartsAt.Before(w.EndsAt)
}
