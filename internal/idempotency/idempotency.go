package idempotency

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
)

type Scope struct {
	TenantID string
	ActorID  string
	Method   string
	Path     string
	Key      string
}

func (s Scope) Validate() error {
	if !common.ValidID(s.TenantID) || !common.ValidID(s.ActorID) || strings.TrimSpace(s.Method) == "" || strings.TrimSpace(s.Path) == "" || len(strings.TrimSpace(s.Key)) < 8 {
		return common.ErrInvalid
	}
	return nil
}

func (s Scope) Digest() (string, error) {
	if err := s.Validate(); err != nil {
		return "", err
	}
	canonical := strings.Join([]string{s.TenantID, s.ActorID, strings.ToUpper(s.Method), s.Path, s.Key}, "\x00")
	digest := sha256.Sum256([]byte(canonical))
	return hex.EncodeToString(digest[:]), nil
}

type Record struct {
	Digest      string          `json:"digest"`
	RequestHash string          `json:"request_hash"`
	StatusCode  int             `json:"status_code"`
	Response    json.RawMessage `json:"response"`
	CreatedAt   time.Time       `json:"created_at"`
	ExpiresAt   time.Time       `json:"expires_at"`
}

func HashRequest(value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}

func NewRecord(scope Scope, request any, statusCode int, response any, now time.Time, ttl time.Duration) (Record, error) {
	digest, err := scope.Digest()
	if err != nil {
		return Record{}, err
	}
	requestHash, err := HashRequest(request)
	if err != nil {
		return Record{}, err
	}
	encoded, err := json.Marshal(response)
	if err != nil {
		return Record{}, err
	}
	if statusCode < 100 || statusCode > 599 || ttl <= 0 {
		return Record{}, common.ErrInvalid
	}
	return Record{Digest: digest, RequestHash: requestHash, StatusCode: statusCode,
		Response: encoded, CreatedAt: now.UTC(), ExpiresAt: now.UTC().Add(ttl)}, nil
}

func (r Record) Matches(request any, now time.Time) (bool, error) {
	if !now.Before(r.ExpiresAt) {
		return false, nil
	}
	hash, err := HashRequest(request)
	if err != nil {
		return false, err
	}
	return hash == r.RequestHash, nil
}
