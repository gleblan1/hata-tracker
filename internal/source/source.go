package source

import (
	"context"
	"net/http"
	"time"

	"github.com/keksk/hata-tracker/internal/model"
)

type Source interface {
	Name() string
	Fetch(ctx context.Context, q model.Query) ([]model.Listing, error)
}

func NewHTTPClient() *http.Client {
	return &http.Client{Timeout: 25 * time.Second}
}

const DefaultUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Safari/537.36"
