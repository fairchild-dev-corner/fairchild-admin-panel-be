package services

import (
	"context"
	"errors"
	"testing"

	cc "fairchild-admin-panel-be/internal/constants"
	models "fairchild-admin-panel-be/internal/models/claims"
)

type fakePhotos struct{ got string }

func (f *fakePhotos) Fetch(_ context.Context, u string) (*Photo, error) {
	f.got = u
	return &Photo{ContentType: "image/jpeg", Data: []byte("x")}, nil
}

func TestClaimPhoto(t *testing.T) {
	claim := &models.ClaimRequest{SelfieURL: "https://s.blob.vercel-storage.com/claim-selfies/a.jpg"}
	ctx := context.Background()

	f := &fakePhotos{}
	s := NewClaimsService(claimRepo{claim: claim}, nil, nil).WithPhotos(f)
	if _, err := s.Photo(ctx, "CR-00001", PhotoSelfie); err != nil || f.got != claim.SelfieURL {
		t.Fatalf("selfie: err=%v fetched=%q", err, f.got)
	}
	for name, kind := range map[string]string{"no id photo": PhotoID, "bad kind": "passport"} {
		if _, err := s.Photo(ctx, "CR-00001", kind); !errors.Is(err, cc.ErrClaimPhotoNotFound) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if _, err := NewClaimsService(claimRepo{claim: claim}, nil, nil).Photo(ctx, "CR-00001", PhotoSelfie); !errors.Is(err, cc.ErrClaimPhotoUnavailable) {
		t.Errorf("no store configured: got %v", err)
	}
}

// The token is only ever sent to the blob store.
func TestBlobPhotosRefusesOtherHosts(t *testing.T) {
	b := NewBlobPhotos("tok")
	for _, u := range []string{"http://x.blob.vercel-storage.com/a.jpg", "https://evil.example.com/a.jpg", "https://u:p@x.blob.vercel-storage.com/a.jpg"} {
		if _, err := b.Fetch(context.Background(), u); !errors.Is(err, cc.ErrClaimPhotoNotFound) {
			t.Errorf("%s: got %v", u, err)
		}
	}
	if _, err := NewBlobPhotos("").Fetch(context.Background(), "https://x.blob.vercel-storage.com/a.jpg"); !errors.Is(err, cc.ErrClaimPhotoUnavailable) {
		t.Errorf("no token: got %v", err)
	}
}
