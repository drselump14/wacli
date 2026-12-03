package app

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"os"
	"strconv"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// MediaPreviewSuffix is appended to a downloaded file's path to name its
// preview: a small PNG written next to the original when sync runs with
// --media-preview, so terminal clients can show an inline thumbnail
// without decoding a full-size photo themselves.
const MediaPreviewSuffix = ".preview.png"

// MediaPreviewSize is the bounding box a preview is downscaled to fit.
// The zero value disables previews.
type MediaPreviewSize struct {
	W, H int
}

func (s MediaPreviewSize) Enabled() bool { return s.W > 0 && s.H > 0 }

// ParseMediaPreviewSize parses "WxH" (e.g. "480x300"); "" disables previews.
func ParseMediaPreviewSize(v string) (MediaPreviewSize, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return MediaPreviewSize{}, nil
	}
	ws, hs, ok := strings.Cut(strings.ToLower(v), "x")
	w, errW := strconv.Atoi(ws)
	h, errH := strconv.Atoi(hs)
	if !ok || errW != nil || errH != nil || w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		return MediaPreviewSize{}, fmt.Errorf("invalid media preview size %q (want WxH, e.g. 480x300)", v)
	}
	return MediaPreviewSize{W: w, H: h}, nil
}

// mediaPreviewable reports whether mediaType gets a preview. Videos and
// documents don't: decoding them needs more than the Go image packages.
func mediaPreviewable(mediaType string) bool {
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "image", "sticker":
		return true
	}
	return false
}

// WriteMediaPreview decodes the image at src, downscales it to fit size
// (keeping its aspect ratio, never upscaling) and writes it as PNG to
// src+MediaPreviewSuffix, atomically so a reader never sees a partial file.
// Animated WebP stickers fail to decode (x/image/webp has no animation
// support); callers treat any error as "no preview", never as a failed
// download.
func WriteMediaPreview(src string, size MediaPreviewSize) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	img, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		return fmt.Errorf("decode %s: %w", src, err)
	}

	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > size.W || h > size.H {
		scale := min(float64(size.W)/float64(w), float64(size.H)/float64(h))
		dw, dh := max(int(float64(w)*scale), 1), max(int(float64(h)*scale), 1)
		dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
		img = dst
	}

	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return err
	}
	out := src + MediaPreviewSuffix
	tmp := out + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, out); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
