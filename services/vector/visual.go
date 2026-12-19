package vector

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"math/bits"
	"net/http"
	"sort"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const PreprocessVersion = "image-preprocess-v1"

type ImageLimits struct {
	MaxBytes      int64
	MaxPixels     int64
	MaxDimension  int
	NormalizeSize int
}

func (l ImageLimits) normalized() (ImageLimits, error) {
	if l.MaxBytes == 0 {
		l.MaxBytes = 5 * 1024 * 1024
	}
	if l.MaxPixels == 0 {
		l.MaxPixels = 25_000_000
	}
	if l.MaxDimension == 0 {
		l.MaxDimension = 12000
	}
	if l.NormalizeSize == 0 {
		l.NormalizeSize = 512
	}
	if l.MaxBytes < 1024 || l.MaxBytes > 20*1024*1024 || l.MaxPixels < 100 || l.MaxPixels > 100_000_000 ||
		l.MaxDimension < 64 || l.MaxDimension > 20000 || l.NormalizeSize < 64 || l.NormalizeSize > 2048 {
		return l, errors.New("invalid image limits")
	}
	return l, nil
}

type ProcessedImage struct {
	SourceSHA256      string `json:"source_sha256"`
	NormalizedSHA256  string `json:"normalized_sha256"`
	MIME              string `json:"mime"`
	Width             int    `json:"width"`
	Height            int    `json:"height"`
	NormalizedWidth   int    `json:"normalized_width"`
	NormalizedHeight  int    `json:"normalized_height"`
	Orientation       int    `json:"orientation,omitempty"`
	PHash             uint64 `json:"-"`
	DHash             uint64 `json:"-"`
	PHashHex          string `json:"phash"`
	DHashHex          string `json:"dhash"`
	PreprocessVersion string `json:"preprocess_version"`
	NormalizedPNG     []byte `json:"-"`
	SourceBytes       []byte `json:"-"`
}

func sha256Hex(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// PreprocessImage validates format/size/dimensions, applies EXIF orientation,
// normalizes dimensions/alpha and computes exact and perceptual hashes. It
// never persists the source image copy.
func PreprocessImage(raw []byte, limits ImageLimits) (ProcessedImage, error) {
	var out ProcessedImage
	limits, err := limits.normalized()
	if err != nil {
		return out, err
	}
	if len(raw) == 0 || int64(len(raw)) > limits.MaxBytes {
		return out, errors.New("image empty or exceeds size limit")
	}
	mediaType := http.DetectContentType(raw)
	switch mediaType {
	case "image/jpeg", "image/png", "image/webp":
	default:
		return out, errors.New("unsupported image format: JPEG, PNG or WebP required")
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		return out, errors.New("corrupt image header")
	}
	if config.Width > limits.MaxDimension || config.Height > limits.MaxDimension || int64(config.Width)*int64(config.Height) > limits.MaxPixels {
		return out, errors.New("image dimensions exceed safety limits")
	}
	src, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return out, errors.New("corrupt image")
	}
	orientation := 1
	if format == "jpeg" {
		orientation = jpegOrientation(raw)
	}
	src = applyOrientation(src, orientation)
	bounds := src.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return out, errors.New("empty image")
	}
	out.SourceSHA256 = sha256Hex(raw)
	out.SourceBytes = raw
	out.MIME = mediaType
	out.Width, out.Height = bounds.Dx(), bounds.Dy()
	out.Orientation = orientation

	// Fit within NormalizeSize keeping aspect ratio.
	scale := 1.0
	if out.Width > limits.NormalizeSize || out.Height > limits.NormalizeSize {
		scale = math.Min(float64(limits.NormalizeSize)/float64(out.Width), float64(limits.NormalizeSize)/float64(out.Height))
	}
	nw := int(math.Round(float64(out.Width) * scale))
	nh := int(math.Round(float64(out.Height) * scale))
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	out.NormalizedWidth, out.NormalizedHeight = nw, nh
	canvas := image.NewRGBA(image.Rect(0, 0, nw, nh))
	// Composite transparent pixels over white for deterministic normalization.
	for y := 0; y < nh; y++ {
		for x := 0; x < nw; x++ {
			canvas.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	if scale == 1 {
		xdraw.Draw(canvas, canvas.Bounds(), src, bounds.Min, xdraw.Over)
	} else {
		xdraw.CatmullRom.Scale(canvas, canvas.Bounds(), src, bounds, xdraw.Over, nil)
	}
	var encoded bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.DefaultCompression}
	if err := encoder.Encode(&encoded, canvas); err != nil {
		return out, errors.New("image normalization failed")
	}
	out.NormalizedPNG = encoded.Bytes()
	out.NormalizedSHA256 = sha256Hex(out.NormalizedPNG)
	out.PHash, out.PHashHex = perceptualHash(canvas), ""
	out.PHashHex = fmt.Sprintf("%016x", out.PHash)
	out.DHash, out.DHashHex = differenceHash(canvas), ""
	out.DHashHex = fmt.Sprintf("%016x", out.DHash)
	out.PreprocessVersion = PreprocessVersion
	return out, nil
}

func HammingDistance(a, b uint64) int { return bits.OnesCount64(a ^ b) }

func grayscaleAt(img image.Image, normalizedX, normalizedY, gridW, gridH int) float64 {
	bounds := img.Bounds()
	x := bounds.Min.X + normalizedX*bounds.Dx()/gridW
	y := bounds.Min.Y + normalizedY*bounds.Dy()/gridH
	if x >= bounds.Max.X {
		x = bounds.Max.X - 1
	}
	if y >= bounds.Max.Y {
		y = bounds.Max.Y - 1
	}
	r, g, b, a := img.At(x, y).RGBA()
	// COLR's RGBA returns alpha-premultiplied values in [0,65535].
	// Composite over white: C + (1 - A) * white.
	inv := uint32(0xffff - a)
	r, g, b = r+inv, g+inv, b+inv
	return 0.299*float64(r>>8) + 0.587*float64(g>>8) + 0.114*float64(b>>8)
}

func perceptualHash(img image.Image) uint64 {
	const n = 32
	var cosTable [8][n]float64
	for u := 0; u < 8; u++ {
		for x := 0; x < n; x++ {
			cosTable[u][x] = math.Cos(math.Pi * float64((2*x+1)*u) / float64(2*n))
		}
	}
	gray := make([]float64, n*n)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			gray[y*n+x] = grayscaleAt(img, x, y, n, n)
		}
	}
	coeffs := make([]float64, 0, 63)
	for v := 0; v < 8; v++ {
		for u := 0; u < 8; u++ {
			if u == 0 && v == 0 {
				continue
			}
			sum := 0.0
			for y := 0; y < n; y++ {
				row := gray[y*n : (y+1)*n]
				cv := cosTable[v][y]
				for x := 0; x < n; x++ {
					sum += row[x] * cosTable[u][x] * cv
				}
			}
			coeffs = append(coeffs, sum)
		}
	}
	sorted := append([]float64(nil), coeffs...)
	sort.Float64s(sorted)
	median := sorted[len(sorted)/2]
	var hash uint64
	bit := 0
	for v := 0; v < 8; v++ {
		for u := 0; u < 8; u++ {
			if u == 0 && v == 0 {
				continue
			}
			if coeffs[bit] > median {
				hash |= 1 << uint(bit)
			}
			bit++
		}
	}
	return hash
}

func differenceHash(img image.Image) uint64 {
	const w, h = 9, 8
	grid := make([]float64, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			grid[y*w+x] = grayscaleAt(img, x, y, w, h)
		}
	}
	var hash uint64
	bit := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w-1; x++ {
			if grid[y*w+x] > grid[y*w+x+1] {
				hash |= 1 << uint(bit)
			}
			bit++
		}
	}
	return hash
}

// jpegOrientation extracts EXIF orientation (1-8) from JPEG APP1. Invalid or
// absent EXIF returns 1.
func jpegOrientation(raw []byte) int {
	if len(raw) < 4 || raw[0] != 0xff || raw[1] != 0xd8 {
		return 1
	}
	offset := 2
	for offset+4 <= len(raw) {
		if raw[offset] != 0xff {
			return 1
		}
		marker := raw[offset+1]
		offset += 2
		if marker == 0xd9 || marker == 0xda {
			break
		}
		if marker == 0x01 || (marker >= 0xd0 && marker <= 0xd7) {
			continue
		}
		if offset+2 > len(raw) {
			break
		}
		length := int(binary.BigEndian.Uint16(raw[offset : offset+2]))
		if length < 2 || offset+length > len(raw) {
			break
		}
		segment := raw[offset+2 : offset+length]
		if marker == 0xe1 && len(segment) > 14 && string(segment[:6]) == "Exif\x00\x00" {
			return parseEXIFOrientation(segment[6:])
		}
		offset += length
	}
	return 1
}

func parseEXIFOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(tiff[2:4]) != 42 {
		return 1
	}
	ifdOffset := int(order.Uint32(tiff[4:8]))
	if ifdOffset < 0 || ifdOffset+2 > len(tiff) {
		return 1
	}
	count := int(order.Uint16(tiff[ifdOffset : ifdOffset+2]))
	if count > 512 {
		return 1
	}
	pos := ifdOffset + 2
	for i := 0; i < count && pos+12 <= len(tiff); i++ {
		tag := order.Uint16(tiff[pos : pos+2])
		typ := order.Uint16(tiff[pos+2 : pos+4])
		num := order.Uint32(tiff[pos+4 : pos+8])
		if tag == 0x0112 && typ == 3 && num == 1 {
			value := int(order.Uint16(tiff[pos+8 : pos+10]))
			if value >= 1 && value <= 8 {
				return value
			}
			return 1
		}
		pos += 12
	}
	return 1
}

func applyOrientation(src image.Image, orientation int) image.Image {
	if orientation <= 1 || orientation > 8 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if orientation >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch orientation {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			dst.Set(dx, dy, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

// encodeJPEG is used by tests and callers needing a bounded re-encoding.
func encodeJPEG(img image.Image, quality int) ([]byte, error) {
	if quality < 1 || quality > 100 {
		quality = 80
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
