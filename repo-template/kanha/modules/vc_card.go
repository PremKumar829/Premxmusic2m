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
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"KanhaMusic/kanha/utils"
)

const (
	vcCardWidth  = 640
	vcCardHeight = 320
	vcAvatarSize = 200
	vcAvatarX    = 44
	vcAvatarY    = (vcCardHeight - vcAvatarSize) / 2
)

func cleanCardText(s string, maxLen int) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if r == '\n' || r == '\r' || r == '\t' || unicode.IsControl(r) {
			b.WriteRune(' ')
			continue
		}
		// Keep BMP printable runes that DejaVu Sans renders cleanly
		if r >= 0x20 && r <= 0x2FFF {
			b.WriteRune(r)
		}
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	if out == "" {
		return "Member"
	}
	return utils.ShortTitle(out, maxLen)
}

func findDejaVuFont(bold bool) string {
	candidates := []string{
		"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
		"/usr/share/fonts/TTF/DejaVuSans.ttf",
	}
	if bold {
		candidates = []string{
			"/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
			"/usr/share/fonts/TTF/DejaVuSans-Bold.ttf",
			"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
		}
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func loadAndDecodeImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	return img, nil
}

// drawCircularAvatar center-crops src and draws it into dst at (dx, dy) with diameter size.
func drawCircularAvatar(dst *image.RGBA, src image.Image, dx, dy, size int) {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 {
		return
	}

	crop := sw
	if sh < crop {
		crop = sh
	}
	ox := sb.Min.X + (sw-crop)/2
	oy := sb.Min.Y + (sh-crop)/2

	r := float64(size) / 2.0
	cx, cy := r, r

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dist := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
			if dist > r {
				continue
			}
			// Nearest-neighbor map from destination circle into square crop
			sx := ox + int(float64(x)*float64(crop)/float64(size))
			sy := oy + int(float64(y)*float64(crop)/float64(size))
			c := color.NRGBAModel.Convert(src.At(sx, sy)).(color.NRGBA)
			if dist > r-1.2 {
				alpha := (r - dist) / 1.2
				if alpha < 0 {
					alpha = 0
				}
				c.A = uint8(float64(c.A) * alpha)
			}
			dst.Set(dx+x, dy+y, c)
		}
	}
}

func drawRing(dst *image.RGBA, cx, cy int, innerR, outerR float64, col color.RGBA) {
	minX := cx - int(outerR) - 2
	maxX := cx + int(outerR) + 2
	minY := cy - int(outerR) - 2
	maxY := cy + int(outerR) + 2
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			d := math.Hypot(float64(x)-float64(cx), float64(y)-float64(cy))
			if d >= innerR && d <= outerR {
				dst.SetRGBA(x, y, col)
			}
		}
	}
}

func drawFilledCircle(dst *image.RGBA, cx, cy int, radius float64, col color.RGBA) {
	minX := cx - int(radius) - 1
	maxX := cx + int(radius) + 1
	minY := cy - int(radius) - 1
	maxY := cy + int(radius) + 1
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			if math.Hypot(float64(x)-float64(cx), float64(y)-float64(cy)) <= radius {
				dst.SetRGBA(x, y, col)
			}
		}
	}
}

// buildVCJoinCard renders a 640x320 PNG card containing the user's circular DP
// (when dpPath is available) and overlays their name, username, and VC status via ffmpeg.
// Callers must remove the returned path after uploading.
func buildVCJoinCard(dpPath, displayName, username string, userID int64) (string, error) {
	card := image.NewRGBA(image.Rect(0, 0, vcCardWidth, vcCardHeight))

	// Dark vertical-horizontal gradient matching Prime X Music palette
	for y := 0; y < vcCardHeight; y++ {
		fy := float64(y) / float64(vcCardHeight)
		for x := 0; x < vcCardWidth; x++ {
			fx := float64(x) / float64(vcCardWidth)
			r := uint8(9 + fx*10 + fy*6)
			g := uint8(14 + fx*14 + fy*8)
			b := uint8(28 + fx*22 + fy*12)
			card.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}

	// Subtle cyan top/bottom border
	borderCol := color.RGBA{R: 34, G: 211, B: 238, A: 255}
	draw.Draw(card, image.Rect(0, 0, vcCardWidth, 4), &image.Uniform{borderCol}, image.Point{}, draw.Src)
	draw.Draw(card, image.Rect(0, vcCardHeight-4, vcCardWidth, vcCardHeight), &image.Uniform{borderCol}, image.Point{}, draw.Src)

	cx := vcAvatarX + vcAvatarSize/2
	cy := vcAvatarY + vcAvatarSize/2

	// Subtle outer glow ring + crisp inner ring
	drawRing(card, cx, cy, float64(vcAvatarSize)/2+4, float64(vcAvatarSize)/2+10, color.RGBA{R: 14, G: 116, B: 144, A: 255})
	drawRing(card, cx, cy, float64(vcAvatarSize)/2, float64(vcAvatarSize)/2+4, borderCol)

	if dpPath != "" {
		if avatar, err := loadAndDecodeImage(dpPath); err == nil {
			drawCircularAvatar(card, avatar, vcAvatarX, vcAvatarY, vcAvatarSize)
		} else {
			drawFilledCircle(card, cx, cy, float64(vcAvatarSize)/2, color.RGBA{R: 30, G: 41, B: 59, A: 255})
		}
	} else {
		drawFilledCircle(card, cx, cy, float64(vcAvatarSize)/2, color.RGBA{R: 30, G: 41, B: 59, A: 255})
	}

	tmpDir := os.TempDir()
	stamp := time.Now().UnixNano()
	basePath := filepath.Join(tmpDir, fmt.Sprintf("vc_base_%d_%d.png", userID, stamp))
	outPath := filepath.Join(tmpDir, fmt.Sprintf("vc_card_%d_%d.png", userID, stamp))

	f, err := os.Create(basePath)
	if err != nil {
		return "", err
	}
	if err := png.Encode(f, card); err != nil {
		f.Close()
		os.Remove(basePath)
		return "", err
	}
	f.Close()

	boldFont := findDejaVuFont(true)
	regFont := findDejaVuFont(false)
	if boldFont == "" || regFont == "" {
		return basePath, nil
	}

	nameTxt := filepath.Join(tmpDir, fmt.Sprintf("vc_name_%d_%d.txt", userID, stamp))
	subTxt := filepath.Join(tmpDir, fmt.Sprintf("vc_sub_%d_%d.txt", userID, stamp))
	defer os.Remove(nameTxt)
	defer os.Remove(subTxt)

	safeName := cleanCardText(displayName, 18)
	_ = os.WriteFile(nameTxt, []byte(safeName), 0o600)

	filters := []string{
		fmt.Sprintf("drawtext=fontfile=%s:text='JOINED VOICE CHAT':fontcolor=#22d3ee:fontsize=18:x=278:y=92", regFont),
		fmt.Sprintf("drawtext=fontfile=%s:textfile=%s:fontcolor=white:fontsize=34:x=278:y=130", boldFont, nameTxt),
	}

	if u := strings.TrimSpace(username); u != "" {
		if !strings.HasPrefix(u, "@") {
			u = "@" + u
		}
		_ = os.WriteFile(subTxt, []byte(cleanCardText(u, 22)), 0o600)
		filters = append(filters,
			fmt.Sprintf("drawtext=fontfile=%s:textfile=%s:fontcolor=#94a3b8:fontsize=22:x=278:y=184", regFont, subTxt),
		)
	}

	// Small branding footer
	filters = append(filters,
		fmt.Sprintf("drawtext=fontfile=%s:text='PRIME X MUSIC':fontcolor=#64748b:fontsize=15:x=278:y=252", boldFont),
	)

	// If no DP was available, draw the first initial inside the circle
	if dpPath == "" && len(safeName) > 0 {
		initialTxt := filepath.Join(tmpDir, fmt.Sprintf("vc_init_%d_%d.txt", userID, stamp))
		defer os.Remove(initialTxt)
		initial := strings.ToUpper(string([]rune(safeName)[0]))
		_ = os.WriteFile(initialTxt, []byte(initial), 0o600)
		filters = append(filters,
			fmt.Sprintf("drawtext=fontfile=%s:textfile=%s:fontcolor=white:fontsize=82:x=%d-text_w/2:y=%d-text_h/2", boldFont, initialTxt, cx, cy),
		)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "ffmpeg", "-y", "-v", "error", "-i", basePath, "-vf", strings.Join(filters, ","), outPath)
	if err := cmd.Run(); err != nil {
		os.Remove(outPath)
		return basePath, nil
	}

	os.Remove(basePath)
	return outPath, nil
}
