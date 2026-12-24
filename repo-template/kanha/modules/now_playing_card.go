/*
 * ● Prime X Music
 * ○ High-performance Telegram voice chat music bot.
 *
 * Copyright (C) 2026 Kanha
 *
 * This program is free software: you can redistribute it and/or modify it under the
 * terms of the GNU General Public License as published by the Free Software Foundation,
 * either version 3 of the License, or (at your option) any later version.
 *
 * Repository: https://github.com/PremKumar829/Premxmusic2m
 */

package modules

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"KanhaMusic/kanha/logger"
	"KanhaMusic/kanha/utils"
)

const (
	npCardWidth     = 640
	npCardHeight    = 360
	npRingSize      = 740 // > diagonal sqrt(640^2 + 360^2) = 734.3
	npBorderWidth   = 9.0
	npOuterRadius   = 22.0
	npInnerRadius   = 14.0
	npGlowFeather   = 20.0
	npLoopSeconds   = 3
	npFPS           = 20
	npMaxArtBytes   = 5 << 20 // 5 MB safety cap
	npThumbWidth    = 320
	npThumbHeight   = 180
)

var (
	npArtHTTP   = &http.Client{Timeout: 4 * time.Second}
	npCardSem   = make(chan struct{}, 2)
	npRingMu    sync.Mutex
	npRingCache = make(map[string]string)
)

// hsvToRGB converts H in [0,1), S in [0,1], V in [0,1] into RGB floats in [0,1].
func hsvToRGB(h, s, v float64) (float64, float64, float64) {
	h = h - math.Floor(h)
	i := int(h * 6.0)
	f := h*6.0 - float64(i)
	p := v * (1.0 - s)
	q := v * (1.0 - f*s)
	t := v * (1.0 - (1.0-f)*s)
	switch i % 6 {
	case 0:
		return v, t, p
	case 1:
		return q, v, p
	case 2:
		return p, v, t
	case 3:
		return p, q, v
	case 4:
		return t, p, v
	default:
		return v, p, q
	}
}

func normalizeCardTheme(theme string) string {
	switch strings.ToLower(strings.TrimSpace(theme)) {
	case "cyber", "gold", "crimson", "galaxy":
		return strings.ToLower(strings.TrimSpace(theme))
	default:
		return "rainbow"
	}
}

// themeRingRGB computes the neon gradient RGB color for a given angle in [-pi, pi].
func themeRingRGB(theme string, ang float64) (float64, float64, float64) {
	u := (ang + math.Pi) / (2.0 * math.Pi) // [0, 1)
	wave := 0.5 + 0.5*math.Sin(2.0*math.Pi*u)
	pulse := 0.86 + 0.14*math.Cos(2.0*ang)
	var hue, sat float64
	switch theme {
	case "cyber":
		// Electric cyan <-> deep neon blue
		hue = 0.49 + 0.13*wave
		sat = 0.94
	case "gold":
		// Warm amber <-> gleaming bright gold
		hue = 0.08 + 0.06*wave
		sat = 0.92
	case "crimson":
		// Ruby red <-> blazing coral orange
		hue = 0.97 + 0.08*wave
		sat = 0.95
	case "galaxy":
		// Ultraviolet purple <-> neon magenta-pink
		hue = 0.74 + 0.16*wave
		sat = 0.90
	default:
		// Classic full-spectrum rainbow
		hue = u
		sat = 0.94
	}
	r, g, b := hsvToRGB(hue, sat, pulse)
	if pulse > 0.95 {
		w := (pulse - 0.95) / 0.05 * 0.42
		r += (1.0 - r) * w
		g += (1.0 - g) * w
		b += (1.0 - b) * w
	}
	return r, g, b
}

// roundedBoxSDF returns signed distance from point (px,py) to a rounded box
// centered at (cx,cy) with half-extents (hw,hh) and corner radius r.
func roundedBoxSDF(px, py, cx, cy, hw, hh, r float64) float64 {
	dx := math.Abs(px-cx) - (hw - r)
	dy := math.Abs(py-cy) - (hh - r)
	ox := math.Max(dx, 0)
	oy := math.Max(dy, 0)
	outside := math.Hypot(ox, oy)
	inside := math.Min(math.Max(dx, dy), 0)
	return outside + inside - r
}

// ensureThemeRingBase generates a reusable 740x740 conic neon gradient PNG once per theme.
func ensureThemeRingBase(theme string) (string, error) {
	theme = normalizeCardTheme(theme)

	npRingMu.Lock()
	if cached, ok := npRingCache[theme]; ok {
		if _, err := os.Stat(cached); err == nil {
			npRingMu.Unlock()
			return cached, nil
		}
	}
	npRingMu.Unlock()

	path := filepath.Join(os.TempDir(), fmt.Sprintf("primex_ring_%s.png", theme))
	img := image.NewNRGBA(image.Rect(0, 0, npRingSize, npRingSize))
	c := float64(npRingSize) / 2.0

	for y := 0; y < npRingSize; y++ {
		dy := float64(y) - c
		for x := 0; x < npRingSize; x++ {
			dx := float64(x) - c
			ang := math.Atan2(dy, dx)
			r, g, b := themeRingRGB(theme, ang)
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(r * 255)),
				G: uint8(math.Round(g * 255)),
				B: uint8(math.Round(b * 255)),
				A: 255,
			})
		}
	}

	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		os.Remove(path)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return "", err
	}

	npRingMu.Lock()
	npRingCache[theme] = path
	npRingMu.Unlock()
	return path, nil
}

// sampleBilinear samples src smoothly at floating coordinates (fx, fy).
func sampleBilinear(src image.Image, fx, fy float64) color.NRGBA {
	b := src.Bounds()
	if fx < float64(b.Min.X) {
		fx = float64(b.Min.X)
	}
	if fy < float64(b.Min.Y) {
		fy = float64(b.Min.Y)
	}
	maxX := float64(b.Max.X - 1)
	maxY := float64(b.Max.Y - 1)
	if fx > maxX {
		fx = maxX
	}
	if fy > maxY {
		fy = maxY
	}

	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	x1 := x0 + 1
	y1 := y0 + 1
	if x1 >= b.Max.X {
		x1 = b.Max.X - 1
	}
	if y1 >= b.Max.Y {
		y1 = b.Max.Y - 1
	}
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	c00 := color.NRGBAModel.Convert(src.At(x0, y0)).(color.NRGBA)
	c10 := color.NRGBAModel.Convert(src.At(x1, y0)).(color.NRGBA)
	c01 := color.NRGBAModel.Convert(src.At(x0, y1)).(color.NRGBA)
	c11 := color.NRGBAModel.Convert(src.At(x1, y1)).(color.NRGBA)

	lerp := func(a, b, c, d uint8) uint8 {
		top := float64(a)*(1.0-tx) + float64(b)*tx
		bot := float64(c)*(1.0-tx) + float64(d)*tx
		val := top*(1.0-ty) + bot*ty
		if val < 0 {
			return 0
		}
		if val > 255 {
			return 255
		}
		return uint8(val + 0.5)
	}

	return color.NRGBA{
		R: lerp(c00.R, c10.R, c01.R, c11.R),
		G: lerp(c00.G, c10.G, c01.G, c11.G),
		B: lerp(c00.B, c10.B, c01.B, c11.B),
		A: 255,
	}
}

// composeCardArtwork fills a 640x360 canvas with the artwork.
// Wide artwork (e.g. YouTube 16:9) uses smooth cover-fill.
// Square/portrait artwork (e.g. JioSaavn 500x500) sits uncropped over a dark ambient backdrop.
func composeCardArtwork(src image.Image) *image.NRGBA {
	canvas := image.NewNRGBA(image.Rect(0, 0, npCardWidth, npCardHeight))
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 {
		return canvas
	}

	srcAspect := float64(sw) / float64(sh)
	dstAspect := float64(npCardWidth) / float64(npCardHeight)

	// Cover scale helper
	var scale, ox, oy float64
	if srcAspect > dstAspect {
		scale = float64(sh) / float64(npCardHeight)
		cropW := float64(npCardWidth) * scale
		ox = float64(sb.Min.X) + (float64(sw)-cropW)/2.0
		oy = float64(sb.Min.Y)
	} else {
		scale = float64(sw) / float64(npCardWidth)
		cropH := float64(npCardHeight) * scale
		ox = float64(sb.Min.X)
		oy = float64(sb.Min.Y) + (float64(sh)-cropH)/2.0
	}

	if srcAspect >= 1.35 {
		// Wide artwork: sharp cover fill
		for y := 0; y < npCardHeight; y++ {
			fy := oy + float64(y)*scale
			for x := 0; x < npCardWidth; x++ {
				fx := ox + float64(x)*scale
				canvas.SetNRGBA(x, y, sampleBilinear(src, fx, fy))
			}
		}
		return canvas
	}

	// Square / portrait artwork: soft darkened ambient background + crisp centered uncropped cover
	for y := 0; y < npCardHeight; y++ {
		// Slight coarse sampling gives a smooth dreamy backdrop cheaply
		sy := oy + float64(y/4*4)*scale
		for x := 0; x < npCardWidth; x++ {
			sx := ox + float64(x/4*4)*scale
			c := sampleBilinear(src, sx, sy)
			canvas.SetNRGBA(x, y, color.NRGBA{
				R: uint8(float64(c.R)*0.26 + 6),
				G: uint8(float64(c.G)*0.26 + 9),
				B: uint8(float64(c.B)*0.28 + 18),
				A: 255,
			})
		}
	}

	// Draw full uncropped artwork centered inside inner frame height
	padY := 24
	boxH := npCardHeight - padY*2
	boxW := int(math.Round(float64(boxH) * srcAspect))
	maxBoxW := npCardWidth - 48
	if boxW > maxBoxW {
		boxW = maxBoxW
		boxH = int(math.Round(float64(boxW) / srcAspect))
	}
	bx := (npCardWidth - boxW) / 2
	by := (npCardHeight - boxH) / 2
	bcx := float64(bx) + float64(boxW)/2.0
	bcy := float64(by) + float64(boxH)/2.0
	bhw := float64(boxW) / 2.0
	bhh := float64(boxH) / 2.0

	for y := by; y < by+boxH; y++ {
		fy := float64(sb.Min.Y) + (float64(y-by)+0.5)*float64(sh)/float64(boxH) - 0.5
		for x := bx; x < bx+boxW; x++ {
			d := roundedBoxSDF(float64(x), float64(y), bcx, bcy, bhw, bhh, 14.0)
			if d > 1.0 {
				continue
			}
			fx := float64(sb.Min.X) + (float64(x-bx)+0.5)*float64(sw)/float64(boxW) - 0.5
			c := sampleBilinear(src, fx, fy)
			if d > -0.8 {
				// Blend anti-aliased corner onto backdrop
				cov := math.Max(0.0, math.Min(1.0, (1.0-d)/1.8))
				bg := canvas.NRGBAAt(x, y)
				c = color.NRGBA{
					R: uint8(float64(bg.R)*(1-cov) + float64(c.R)*cov),
					G: uint8(float64(bg.G)*(1-cov) + float64(c.G)*cov),
					B: uint8(float64(bg.B)*(1-cov) + float64(c.B)*cov),
					A: 255,
				}
			}
			canvas.SetNRGBA(x, y, c)
		}
	}

	return canvas
}

// downloadArtworkToTemp fetches artwork URL (JPEG/PNG/WebP) into a temp file.
func downloadArtworkToTemp(rawURL string) (string, error) {
	clean := strings.TrimSpace(utils.CleanURL(rawURL))
	if !strings.HasPrefix(clean, "http://") && !strings.HasPrefix(clean, "https://") {
		return "", fmt.Errorf("unsupported artwork url")
	}

	req, err := http.NewRequest(http.MethodGet, clean, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")

	resp, err := npArtHTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("artwork HTTP %d", resp.StatusCode)
	}

	rawPath := filepath.Join(os.TempDir(), fmt.Sprintf("np_raw_%d.img", time.Now().UnixNano()))
	f, err := os.Create(rawPath)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, npMaxArtBytes))
	if err != nil || n < 256 {
		f.Close()
		os.Remove(rawPath)
		if err != nil {
			return "", err
		}
		return "", fmt.Errorf("artwork too small")
	}
	if err := f.Close(); err != nil {
		os.Remove(rawPath)
		return "", err
	}
	return rawPath, nil
}

// decodeArtworkWithFallback decodes JPEG/PNG via Go stdlib and falls back to
// ffmpeg conversion (for WebP thumbnails such as YouTube vi_webp).
func decodeArtworkWithFallback(rawPath string) (image.Image, error) {
	if img, err := loadAndDecodeImage(rawPath); err == nil {
		return img, nil
	}
	convPath := rawPath + ".png"
	defer os.Remove(convPath)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "ffmpeg", "-y", "-v", "error", "-i", rawPath, "-frames:v", "1", convPath)
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return loadAndDecodeImage(convPath)
}

// writeCardThumb saves a crisp 320x180 JPEG thumbnail for Telegram's animation preview.
func writeCardThumb(art *image.NRGBA, outPath string) error {
	thumb := image.NewNRGBA(image.Rect(0, 0, npThumbWidth, npThumbHeight))
	for y := 0; y < npThumbHeight; y++ {
		fy := (float64(y) + 0.5) * float64(npCardHeight) / float64(npThumbHeight) - 0.5
		for x := 0; x < npThumbWidth; x++ {
			fx := (float64(x) + 0.5) * float64(npCardWidth) / float64(npThumbWidth) - 0.5
			thumb.SetNRGBA(x, y, sampleBilinear(art, fx, fy))
		}
	}
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	if err := jpeg.Encode(f, thumb, &jpeg.Options{Quality: 85}); err != nil {
		f.Close()
		os.Remove(outPath)
		return err
	}
	return f.Close()
}

// buildAnimatedNowPlayingCard creates a seamless 3s looping 640x360 H.264 MP4
// showing the song artwork surrounded by a glowing animated rainbow RGB border
// flowing continuously around all four edges.
// Callers must invoke cleanup after Telegram finishes sending the file.
func buildAnimatedNowPlayingCard(artworkURL string) (mp4Path string, thumbPath string, cleanup func(), err error) {
	return buildAnimatedNowPlayingCardThemed(artworkURL, "rainbow")
}

func buildAnimatedNowPlayingCardThemed(artworkURL, theme string) (mp4Path string, thumbPath string, cleanup func(), err error) {
	noop := func() {}
	select {
	case npCardSem <- struct{}{}:
		defer func() { <-npCardSem }()
	default:
		return "", "", noop, fmt.Errorf("card renderer busy")
	}

	ringPath, err := ensureThemeRingBase(theme)
	if err != nil {
		return "", "", noop, err
	}

	rawArtPath, err := downloadArtworkToTemp(artworkURL)
	if err != nil {
		return "", "", noop, err
	}
	defer os.Remove(rawArtPath)

	srcImg, err := decodeArtworkWithFallback(rawArtPath)
	if err != nil {
		return "", "", noop, err
	}

	artCanvas := composeCardArtwork(srcImg)

	stamp := time.Now().UnixNano()
	tmpDir := os.TempDir()
	overlayPath := filepath.Join(tmpDir, fmt.Sprintf("np_ov_%d.png", stamp))
	outMP4 := filepath.Join(tmpDir, fmt.Sprintf("np_card_%d.mp4", stamp))
	outThumb := filepath.Join(tmpDir, fmt.Sprintf("np_thumb_%d.jpg", stamp))
	defer os.Remove(overlayPath)

	// Build RGBA overlay with transparent rounded RGB border channel + soft inner neon bloom
	overlay := image.NewNRGBA(image.Rect(0, 0, npCardWidth, npCardHeight))
	cx := float64(npCardWidth) / 2.0
	cy := float64(npCardHeight) / 2.0
	outerHW := float64(npCardWidth)/2.0 - 1.0
	outerHH := float64(npCardHeight)/2.0 - 1.0
	innerHW := outerHW - npBorderWidth
	innerHH := outerHH - npBorderWidth

	for y := 0; y < npCardHeight; y++ {
		for x := 0; x < npCardWidth; x++ {
			od := roundedBoxSDF(float64(x), float64(y), cx, cy, outerHW, outerHH, npOuterRadius)
			id := roundedBoxSDF(float64(x), float64(y), cx, cy, innerHW, innerHH, npInnerRadius)
			switch {
			case od > 0.8:
				// Sleek dark corner outside rounded card
				overlay.SetNRGBA(x, y, color.NRGBA{R: 8, G: 12, B: 22, A: 255})
			case od > -0.8:
				// Anti-aliased outer rim
				a := uint8(math.Max(0.0, math.Min(1.0, (od+0.8)/1.6)) * 255)
				overlay.SetNRGBA(x, y, color.NRGBA{R: 8, G: 12, B: 22, A: a})
			case id > 0.8:
				// Fully transparent glowing animated RGB border band
				overlay.SetNRGBA(x, y, color.NRGBA{A: 0})
			case id > -0.8:
				// Smooth anti-aliased transition from neon border into artwork
				ac := artCanvas.NRGBAAt(x, y)
				cov := math.Max(0.0, math.Min(1.0, (0.8-id)/1.6))
				overlay.SetNRGBA(x, y, color.NRGBA{R: ac.R, G: ac.G, B: ac.B, A: uint8(cov * 255)})
			case id > -npGlowFeather:
				// Soft inward neon glow cast onto the artwork edges
				ac := artCanvas.NRGBAAt(x, y)
				t := (id + npGlowFeather) / (npGlowFeather - 0.8)
				alpha := uint8((1.0 - 0.34*(t*t)) * 255)
				overlay.SetNRGBA(x, y, color.NRGBA{R: ac.R, G: ac.G, B: ac.B, A: alpha})
			default:
				overlay.SetNRGBA(x, y, artCanvas.NRGBAAt(x, y))
			}
		}
	}

	ovFile, err := os.Create(overlayPath)
	if err != nil {
		return "", "", noop, err
	}
	if err := png.Encode(ovFile, overlay); err != nil {
		ovFile.Close()
		return "", "", noop, err
	}
	if err := ovFile.Close(); err != nil {
		return "", "", noop, err
	}

	if terr := writeCardThumb(artCanvas, outThumb); terr != nil {
		logger.Debugf("[np_card] thumbnail encode skipped: %v", terr)
		outThumb = ""
	}

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	filter := fmt.Sprintf(
		"[0:v]rotate=2*PI*t/%d:ow=%d:oh=%d:c=black,format=rgba[bg];[bg][1:v]overlay=0:0:format=auto[out]",
		npLoopSeconds, npCardWidth, npCardHeight,
	)

	cmd := exec.CommandContext(ctx, "ffmpeg",
		"-y", "-v", "error",
		"-loop", "1", "-framerate", fmt.Sprintf("%d", npFPS),
		"-t", fmt.Sprintf("%d", npLoopSeconds), "-i", ringPath,
		"-i", overlayPath,
		"-filter_complex", filter,
		"-map", "[out]",
		"-an",
		"-t", fmt.Sprintf("%d", npLoopSeconds),
		"-r", fmt.Sprintf("%d", npFPS),
		"-c:v", "libx264",
		"-preset", "ultrafast",
		"-crf", "24",
		"-pix_fmt", "yuv420p",
		"-movflags", "+faststart",
		outMP4,
	)
	if err := cmd.Run(); err != nil {
		os.Remove(outMP4)
		if outThumb != "" {
			os.Remove(outThumb)
		}
		return "", "", noop, fmt.Errorf("ffmpeg animated card failed: %w", err)
	}

	cleanup = func() {
		time.AfterFunc(20*time.Second, func() {
			_ = os.Remove(outMP4)
			if outThumb != "" {
				_ = os.Remove(outThumb)
			}
		})
	}
	return outMP4, outThumb, cleanup, nil
}
