package feature_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
	"time"

	"app/services/vector"
	"app/tests"

	"go.laravel.com/db"
	xdraw "golang.org/x/image/draw"
)

func visualSample(width, height int) *image.RGBA {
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

func insertOffering(t *testing.T, ctx context.Context, sku string, published bool) int64 {
	t.Helper()
	now := time.Now().UTC()
	if _, err := db.Exec(ctx, "insert into chichi_offerings (sku,kind,name,category,description,price_minor,currency,stock,published,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?)",
		sku, "product", "Product "+sku, "test", "desc", 1000, "IDR", 5, published, now, now); err != nil {
		t.Fatal(err)
	}
	id, err := db.SelectOne[int64](ctx, "select id from chichi_offerings where sku=?", sku)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

type fakeImageEmbedder struct {
	space vector.EmbeddingSpace
	calls int
}

func (f *fakeImageEmbedder) Space() vector.EmbeddingSpace { return f.space }
func (f *fakeImageEmbedder) EmbedImage(context.Context, vector.ProcessedImage) ([]float32, error) {
	f.calls++
	return []float32{1, 0, 0}, nil
}

func TestVisualPipelineExactPerceptualVectorAndLocalStore(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	idA := insertOffering(t, ctx, "VIS-A", true)
	idDraft := insertOffering(t, ctx, "VIS-DRAFT", false)
	imgA := visualSample(640, 480)
	var original bytes.Buffer
	if err := jpeg.Encode(&original, imgA, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	processed, err := vector.AttachVisualImage(ctx, "VIS-A", original.Bytes(), vector.ImageLimits{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Remove(filepath.Join("storage", "app", "private", "catalog", processed.SourceSHA256))
	})
	space := vector.EmbeddingSpace{Provider: "fake", Model: "fake-v1", Revision: "1", Dimensions: 3, PreprocessVersion: vector.PreprocessVersion, TaskType: "query"}
	embedder := &fakeImageEmbedder{space: space}
	pipeline := vector.VisualPipeline{Workspace: "default", Collection: "products", HashEnabled: true, RerankEnabled: true, Limits: vector.ImageLimits{}, Embedder: embedder, VectorStore: vector.NewMemoryVectorStore()}

	exact, err := pipeline.Search(ctx, original.Bytes(), vector.VisualSearchOptions{})
	if err != nil || !exact.ExactResolved || len(exact.Matches) != 1 || exact.Matches[0].Offering.ID != idA || !exact.Matches[0].Exact {
		t.Fatalf("exact search: %v %#v", err, exact)
	}
	if embedder.calls != 0 {
		t.Fatalf("exact match should short-circuit embedding, calls=%d", embedder.calls)
	}

	// Minor resize/recompression should resolve through perceptual hashing even
	// when no vector candidates exist.
	resized := image.NewRGBA(image.Rect(0, 0, 320, 240))
	xdraw.CatmullRom.Scale(resized, resized.Bounds(), imgA, imgA.Bounds(), xdraw.Src, nil)
	var variant bytes.Buffer
	if err := jpeg.Encode(&variant, resized, &jpeg.Options{Quality: 72}); err != nil {
		t.Fatal(err)
	}
	perceptual, err := pipeline.Search(ctx, variant.Bytes(), vector.VisualSearchOptions{IncludeSimilar: true})
	if err != nil || len(perceptual.Matches) != 1 || perceptual.Matches[0].Offering.ID != idA || perceptual.Matches[0].Exact {
		t.Fatalf("perceptual search: %v %#v", err, perceptual)
	}

	// Vector/local-store path with encrypted DB cache. The image is unrelated
	// to VIS-A and has no hash match, so only vector retrieval can find it.
	local := vector.NewLocalVectorStore()
	if err := local.Upsert(ctx, []vector.VectorRecord{
		{ID: "vec-a", Workspace: "default", Collection: "products", OfferingID: idA, Vector: []float32{1, 0, 0}, Space: space},
		{ID: "vec-draft", Workspace: "default", Collection: "products", OfferingID: idDraft, Vector: []float32{1, 0, 0}, Space: space},
	}); err != nil {
		t.Fatal(err)
	}
	cache := vector.NewDBEmbeddingCache()
	vectorPipeline := vector.VisualPipeline{Workspace: "default", Collection: "products", CacheEnabled: true, Cache: cache, Embedder: embedder, VectorStore: local}
	unrelated := visualSample(320, 240)
	draw.Draw(unrelated, unrelated.Bounds(), &image.Uniform{C: color.RGBA{80, 80, 80, 255}}, image.Point{}, draw.Src)
	var unrelatedRaw bytes.Buffer
	if err := jpeg.Encode(&unrelatedRaw, unrelated, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	first, err := vectorPipeline.Search(ctx, unrelatedRaw.Bytes(), vector.VisualSearchOptions{})
	if err != nil || len(first.Matches) != 1 || first.Matches[0].Offering.ID != idA || !first.VectorUsed || first.Matches[0].Verification != "vector_similarity" {
		t.Fatalf("vector search: %v %#v", err, first)
	}
	callsAfterFirst := embedder.calls
	second, err := vectorPipeline.Search(ctx, unrelatedRaw.Bytes(), vector.VisualSearchOptions{})
	if err != nil || len(second.Matches) != 1 || !second.EmbeddingCached || embedder.calls != callsAfterFirst {
		t.Fatalf("embedding cache miss: %v %#v calls=%d/%d", err, second, embedder.calls, callsAfterFirst)
	}
	if err := cache.Invalidate(ctx, "fake", "fake-v1"); err != nil {
		t.Fatal(err)
	}
	if _, err := vectorPipeline.Search(ctx, unrelatedRaw.Bytes(), vector.VisualSearchOptions{}); err != nil || embedder.calls != callsAfterFirst+1 {
		t.Fatalf("cache invalidation did not refresh: %v calls=%d", err, embedder.calls)
	}
}
