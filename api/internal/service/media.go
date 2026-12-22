package service

import (
	"context"
	"fmt"
	"io/fs"
	"strings"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/store"
	"github.com/teamthy/edumart/api/internal/store/db"
)

// seedMediaPrefix marks an asset whose bytes ship inside the binary with the seed data.
const seedMediaPrefix = "seed/"

// MediaFile is an image ready to send.
type MediaFile struct {
	ContentType string
	Bytes       []byte
}

// MediaStore is the data the media service needs.
type MediaStore interface {
	GetMediaAsset(ctx context.Context, id uuid.UUID) (db.GetMediaAssetRow, error)
}

// Media serves question images. For now the only images are the sample diagrams bundled
// with the seed data; uploaded images arrive with the admin panel and object storage.
type Media struct {
	store  MediaStore
	bundle fs.FS
}

// NewMedia builds the service. bundle holds the seed images under "media/".
func NewMedia(s MediaStore, bundle fs.FS) *Media { return &Media{store: s, bundle: bundle} }

// Get returns an image by id.
func (m *Media) Get(ctx context.Context, id uuid.UUID) (MediaFile, error) {
	a, err := m.store.GetMediaAsset(ctx, id)
	if store.NotFound(err) {
		return MediaFile{}, NotFound("That image")
	}
	if err != nil {
		return MediaFile{}, fmt.Errorf("get media asset: %w", err)
	}
	name, bundled := strings.CutPrefix(a.StoragePath, seedMediaPrefix)
	if !bundled || a.Kind != "image" || strings.ContainsAny(name, "/\\") {
		return MediaFile{}, NotFound("That image")
	}
	raw, err := fs.ReadFile(m.bundle, "media/"+name)
	if err != nil {
		return MediaFile{}, NotFound("That image")
	}
	return MediaFile{ContentType: a.ContentType, Bytes: raw}, nil
}
