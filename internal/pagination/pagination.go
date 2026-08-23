package pagination

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
)

type Request struct {
	Limit  int
	Cursor string
	Sort   string
	Order  string
}

func (r Request) Normalize() (Request, error) {
	if r.Limit == 0 {
		r.Limit = 50
	}
	if r.Limit < 1 || r.Limit > 200 {
		return Request{}, common.ErrInvalid
	}
	if r.Sort == "" {
		r.Sort = "updated_at"
	}
	if r.Order == "" {
		r.Order = "desc"
	}
	r.Order = strings.ToLower(r.Order)
	if r.Order != "asc" && r.Order != "desc" {
		return Request{}, common.ErrInvalid
	}
	return r, nil
}

type Cursor struct {
	Timestamp time.Time `json:"timestamp"`
	ID        string    `json:"id"`
}

func Encode(cursor Cursor) (string, error) {
	if cursor.Timestamp.IsZero() || cursor.ID == "" {
		return "", common.ErrInvalid
	}
	encoded, err := json.Marshal(cursor)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(encoded), nil
}

func Decode(value string) (Cursor, error) {
	if value == "" {
		return Cursor{}, nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return Cursor{}, fmt.Errorf("decode cursor: %w", common.ErrInvalid)
	}
	var cursor Cursor
	if err := json.Unmarshal(decoded, &cursor); err != nil || cursor.Timestamp.IsZero() || cursor.ID == "" {
		return Cursor{}, fmt.Errorf("parse cursor: %w", common.ErrInvalid)
	}
	return cursor, nil
}

type Page[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
	Total      int    `json:"total"`
}
