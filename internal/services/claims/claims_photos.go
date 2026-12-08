package services

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	cc "fairchild-admin-panel-be/internal/constants"
)

// Photo kinds in GET /admin/account-claims/:id/photos/:kind.
const (
	PhotoSelfie = "selfie"
	PhotoID     = "id"
)

const (
	blobHostSuffix = ".blob.vercel-storage.com"
	maxPhotoBytes  = 8 << 20
)

// Photo is one image of a claim, read from the private blob store.
type Photo struct {
	ContentType string
	Data        []byte
}

// PhotoFetcher reads a claim photo from its blob URL.
type PhotoFetcher interface {
	Fetch(ctx context.Context, rawURL string) (*Photo, error)
}

// BlobPhotos reads from fairchild-fe's private Vercel Blob store, which only
// answers requests carrying the store's read-write token.
type BlobPhotos struct {
	token  string
	client *http.Client
}

func NewBlobPhotos(token string) *BlobPhotos {
	return &BlobPhotos{token: token, client: &http.Client{Timeout: 20 * time.Second}}
}

func (b *BlobPhotos) Fetch(ctx context.Context, rawURL string) (*Photo, error) {
	if b.token == "" {
		return nil, cc.ErrClaimPhotoUnavailable
	}
	// The URL comes from the database, but only ever send the token to the
	// blob store itself.
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.User != nil || !strings.HasSuffix(u.Hostname(), blobHostSuffix) {
		return nil, cc.ErrClaimPhotoNotFound
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+b.token)

	resp, err := b.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", cc.ErrClaimPhotoUnavailable, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, cc.ErrClaimPhotoNotFound
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%w: store answered %d", cc.ErrClaimPhotoUnavailable, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPhotoBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxPhotoBytes {
		return nil, cc.ErrClaimPhotoUnavailable
	}
	// Serve only what the upload route allows, whatever the store claims.
	ct := http.DetectContentType(data)
	if ct != "image/jpeg" && ct != "image/png" && ct != "image/webp" {
		return nil, cc.ErrClaimPhotoNotFound
	}
	return &Photo{ContentType: ct, Data: data}, nil
}

// WithPhotos sets where claim photos are read from; without it they can't be.
func (s *ClaimsService) WithPhotos(p PhotoFetcher) *ClaimsService {
	s.photos = p
	return s
}

// Photo returns the claim's selfie or ID photo (kind PhotoSelfie or PhotoID).
func (s *ClaimsService) Photo(ctx context.Context, rawID, kind string) (*Photo, error) {
	c, err := s.Get(ctx, rawID)
	if err != nil {
		return nil, err
	}
	var raw string
	switch kind {
	case PhotoSelfie:
		raw = c.SelfieURL
	case PhotoID:
		raw = c.IDPhotoURL
	}
	if raw == "" {
		return nil, cc.ErrClaimPhotoNotFound
	}
	if s.photos == nil {
		return nil, cc.ErrClaimPhotoUnavailable
	}
	return s.photos.Fetch(ctx, raw)
}
