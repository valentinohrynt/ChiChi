package vector

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"testing"

	xdraw "golang.org/x/image/draw"
)

func sampleImage(width, height int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{245, 245, 245, 255}}, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, 0, width/2, height/2), &image.Uniform{C: color.RGBA{220, 30, 30, 255}}, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(width/2, height/2, width, height), &image.Uniform{C: color.RGBA{20, 80, 220, 255}}, image.Point{}, draw.Src)
	for x := 0; x < width; x++ {
		for y := 0; y < height; y++ {
			if (x/17+y/13)%7 == 0 {
				img.SetRGBA(x, y, color.RGBA{20, 170, 60, 255})
			}
		}
	}
	return img
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPreprocessImageExactAndPerceptualHashes(t *testing.T) {
	original := sampleImage(640, 480)
	raw := encodePNG(t, original)
	processed, err := PreprocessImage(raw, ImageLimits{})
	if err != nil {
		t.Fatal(err)
	}
	if processed.SourceSHA256 != sha256Hex(raw) || processed.NormalizedSHA256 == "" || processed.Width != 640 || processed.Height != 480 {
		t.Fatalf("processed hashes/dimensions: %#v", processed)
	}
	if processed.NormalizedWidth > 512 || processed.NormalizedHeight > 512 || len(processed.NormalizedPNG) == 0 || len(processed.SourceBytes) != len(raw) {
		t.Fatalf("normalization: %#v", processed)
	}
	if processed.PHash == 0 || processed.DHash == 0 || processed.PHashHex == "" || processed.PreprocessVersion != PreprocessVersion {
		t.Fatalf("perceptual hashes missing: %#v", processed)
	}
	// Same image with different bytes due to JPEG recompression and resize must
	// have different exact hashes but close perceptual hashes.
	resized := image.NewRGBA(image.Rect(0, 0, 320, 240))
	xdraw.CatmullRom.Scale(resized, resized.Bounds(), original, original.Bounds(), xdraw.Src, nil)
	var jpegBuf bytes.Buffer
	if err := jpeg.Encode(&jpegBuf, resized, &jpeg.Options{Quality: 72}); err != nil {
		t.Fatal(err)
	}
	variant, err := PreprocessImage(jpegBuf.Bytes(), ImageLimits{})
	if err != nil {
		t.Fatal(err)
	}
	if variant.SourceSHA256 == processed.SourceSHA256 || variant.NormalizedSHA256 == processed.NormalizedSHA256 {
		t.Fatal("variant should not exact-match original")
	}
	phashDistance := HammingDistance(processed.PHash, variant.PHash)
	dhashDistance := HammingDistance(processed.DHash, variant.DHash)
	if min(phashDistance, dhashDistance) > 16 {
		t.Fatalf("perceptual hashes too far after minor resize/compression: phash=%d dhash=%d", phashDistance, dhashDistance)
	}
	// A structurally different image should be farther than the minor variant.
	other := image.NewRGBA(image.Rect(0, 0, 640, 480))
	draw.Draw(other, other.Bounds(), &image.Uniform{C: color.RGBA{10, 10, 10, 255}}, image.Point{}, draw.Src)
	otherRaw := encodePNG(t, other)
	otherProcessed, err := PreprocessImage(otherRaw, ImageLimits{})
	if err != nil {
		t.Fatal(err)
	}
	if HammingDistance(processed.PHash, otherProcessed.PHash) <= 0 {
		t.Fatal("different image produced identical pHash")
	}
}

func TestPreprocessLimitsAndInvalidImages(t *testing.T) {
	raw := encodePNG(t, sampleImage(200, 200))
	if _, err := PreprocessImage(raw, ImageLimits{MaxDimension: 100}); err == nil {
		t.Fatal("oversized dimensions accepted")
	}
	if _, err := PreprocessImage(raw, ImageLimits{MaxBytes: 20}); err == nil {
		t.Fatal("oversized bytes accepted")
	}
	if _, err := PreprocessImage([]byte("not an image"), ImageLimits{}); err == nil {
		t.Fatal("non-image accepted")
	}
	if _, err := PreprocessImage(nil, ImageLimits{}); err == nil {
		t.Fatal("empty image accepted")
	}
}

func TestEXIFOrientationHandling(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 3, 2))
	src.SetRGBA(0, 0, color.RGBA{255, 0, 0, 255})
	rotated := applyOrientation(src, 6)
	if rotated.Bounds().Dx() != 2 || rotated.Bounds().Dy() != 3 {
		t.Fatalf("orientation 6 dimensions: %v", rotated.Bounds())
	}
	// Top-left source pixel rotates to top-right under orientation 6.
	r, _, _, _ := rotated.At(1, 0).RGBA()
	if r < 0xf000 {
		t.Fatalf("orientation 6 mapping wrong: %v", rotated.At(1, 0))
	}
	// Minimal EXIF TIFF (big endian) with orientation=6.
	tiff := []byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, 6, 0, 0, 0, 0, 0, 0}
	if got := parseEXIFOrientation(tiff); got != 6 {
		t.Fatalf("EXIF parser: %d", got)
	}
	if got := parseEXIFOrientation([]byte("bad")); got != 1 {
		t.Fatalf("invalid EXIF should default to 1: %d", got)
	}
}

func TestMemoryEmbeddingCacheInvalidation(t *testing.T) {
	cache := NewMemoryEmbeddingCache()
	key := EmbeddingCacheKey{SourceHash: sha256Hex([]byte("image")), Provider: "voyage", Model: "voyage-multimodal-3", Revision: "1", Dimensions: 3, PreprocessVersion: PreprocessVersion, TaskType: "query"}
	ctx := context.Background()
	if _, ok, err := cache.Get(ctx, key); err != nil || ok {
		t.Fatal("unexpected cache hit")
	}
	vector := []float32{1, 2, 3}
	if err := cache.Put(ctx, key, vector); err != nil {
		t.Fatal(err)
	}
	got, ok, err := cache.Get(ctx, key)
	if err != nil || !ok || got[0] != 1 || got[2] != 3 {
		t.Fatalf("cache get: %v %v %v", got, ok, err)
	}
	if err := cache.Invalidate(ctx, "voyage", "voyage-multimodal-3"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := cache.Get(ctx, key); ok {
		t.Fatal("cache not invalidated")
	}
	if err := cache.Put(ctx, key, []float32{1, 2}); err == nil {
		t.Fatal("dimension mismatch accepted")
	}
}

func TestVectorStoreCompatibility(t *testing.T) {
	space := EmbeddingSpace{Provider: "p", Model: "m", Revision: "1", Dimensions: 3, PreprocessVersion: "v1", TaskType: "query"}
	store := NewMemoryVectorStore()
	ctx := context.Background()
	if err := store.Upsert(ctx, []VectorRecord{{ID: "v1", Workspace: "ws", Collection: "c", OfferingID: 7, Vector: []float32{1, 0, 0}, Space: space}}); err != nil {
		t.Fatal(err)
	}
	matches, err := store.Query(ctx, VectorQuery{Workspace: "ws", Collection: "c", Vector: []float32{1, 0, 0}, Space: space, Limit: 5})
	if err != nil || len(matches) != 1 || matches[0].Record.OfferingID != 7 || matches[0].Score < 0.99 {
		t.Fatalf("query: %v %#v", err, matches)
	}
	other := space
	other.Model = "other"
	if matches, err := store.Query(ctx, VectorQuery{Workspace: "ws", Collection: "c", Vector: []float32{1, 0, 0}, Space: other, Limit: 5}); err != nil || len(matches) != 0 {
		t.Fatalf("incompatible space returned matches: %v %#v", err, matches)
	}
	if matches, _ := store.Query(ctx, VectorQuery{Workspace: "other", Collection: "c", Vector: []float32{1, 0, 0}, Space: space, Limit: 5}); len(matches) != 0 {
		t.Fatal("workspace isolation failed")
	}
	if err := store.Upsert(ctx, []VectorRecord{{ID: "bad", Workspace: "ws", Collection: "c", OfferingID: 8, Vector: []float32{1, 0}, Space: space}}); err == nil {
		t.Fatal("dimension mismatch accepted")
	}
}
