package api

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"hash/fnv"
	stdhtml "html"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/Sivan757/toolbay/internal/service"
)

const (
	ogWidth  = 1200
	ogHeight = 630
)

var (
	ogCanvasBg   = color.RGBA{0xFA, 0xF8, 0xF5, 0xFF} // #FAF8F5 warm cream
	ogDotGrid    = color.RGBA{0xE4, 0xDF, 0xD5, 0xFF} // #E4DFD5 subtle dot grid
	ogCardBg     = color.RGBA{0xFF, 0xFF, 0xFF, 0xFF} // #FFFFFF white card
	ogCardBorder = color.RGBA{0xE8, 0xE4, 0xDC, 0xFF} // #E8E4DC hairline border
	ogInk        = color.RGBA{0x17, 0x16, 0x15, 0xFF} // #171615 primary ink
	ogInkMuted   = color.RGBA{0x6E, 0x6A, 0x63, 0xFF} // #6E6A63 muted ink
	ogPillBg     = color.RGBA{0xF5, 0xF2, 0xEC, 0xFF} // #F5F2EC soft pill
)

var ogAccentPalette = []color.RGBA{
	{0x23, 0x47, 0xE5, 0xFF}, // cobalt #2347E5
	{0xF2, 0x64, 0x30, 0xFF}, // coral #F26430
	{0x10, 0xB9, 0x81, 0xFF}, // mint #10B981
	{0x7C, 0x5C, 0xFF, 0xFF}, // violet #7C5CFF
}

var (
	decodedBrandLogoOnce sync.Once
	decodedBrandLogoImg  image.Image

	brandLogoB64Once sync.Once
	brandLogoB64Str  string

	defaultOGPNGOnce sync.Once
	defaultOGPNGData []byte
	defaultOGPNGErr  error
)

func getDecodedBrandLogo() image.Image {
	decodedBrandLogoOnce.Do(func() {
		if len(brandLogoPNG) == 0 {
			return
		}
		img, err := png.Decode(bytes.NewReader(brandLogoPNG))
		if err == nil {
			decodedBrandLogoImg = img
		}
	})
	return decodedBrandLogoImg
}

func getBrandLogoBase64() string {
	brandLogoB64Once.Do(func() {
		brandLogoB64Str = base64.StdEncoding.EncodeToString(brandLogoPNG)
	})
	return brandLogoB64Str
}

func pickOGAccent(category, slug string) color.RGBA {
	raw := strings.TrimSpace(category)
	if raw == "STUDIO" {
		return ogAccentPalette[0]
	}
	norm := service.NormalizeCategory(raw)
	switch norm {
	case service.CategoryEfficiency:
		return ogAccentPalette[2] // mint #10B981
	case service.CategoryCollab:
		return ogAccentPalette[0] // cobalt #2347E5
	case service.CategoryCreative:
		return ogAccentPalette[1] // coral #F26430
	case service.CategoryInteractive:
		return ogAccentPalette[3] // violet #7C5CFF
	case service.CategoryOfficial:
		return ogInk // obsidian #171615
	}
	key := norm
	if key == "" {
		key = strings.TrimSpace(slug)
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return ogAccentPalette[int(h.Sum32())%len(ogAccentPalette)]
}

func ogAccentHex(c color.RGBA) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

// RenderDefaultOGPNG generates the cached 1200x630 default ToolBay Studio OG card PNG.
func RenderDefaultOGPNG() ([]byte, error) {
	defaultOGPNGOnce.Do(func() {
		defaultOGPNGData, defaultOGPNGErr = RenderOGCardPNG("TOOLBAY", "AI MICRO-APP STUDIO", "STUDIO")
	})
	if defaultOGPNGErr != nil {
		return nil, defaultOGPNGErr
	}
	out := make([]byte, len(defaultOGPNGData))
	copy(out, defaultOGPNGData)
	return out, nil
}

// RenderOGCardPNG renders a zero-dependency 1200x630 Notion x Arc OG PNG card.
func RenderOGCardPNG(slug, subtitle, category string) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, ogWidth, ogHeight))

	// 1. Warm cream canvas + subtle dot grid
	for y := 0; y < ogHeight; y++ {
		for x := 0; x < ogWidth; x++ {
			img.SetRGBA(x, y, ogCanvasBg)
		}
	}
	for gy := 12; gy < ogHeight; gy += 24 {
		for gx := 12; gx < ogWidth; gx += 24 {
			drawDisc(img, gx, gy, 1, ogDotGrid)
		}
	}

	// 2. Clean white inner card frame with hairline border
	const (
		cardX0 = 56
		cardY0 = 52
		cardX1 = 1144
		cardY1 = 578
		cardR  = 24
	)
	fillRoundedRect(img, cardX0, cardY0, cardX1, cardY1, cardR, ogCardBg)
	strokeRoundedRect(img, cardX0, cardY0, cardX1, cardY1, cardR, 2, ogCardBorder)

	// 3. Category-colored top & left accent bar inside card
	accent := pickOGAccent(category, slug)
	fillRoundedRect(img, cardX0+2, cardY0+2, cardX1-2, cardY0+14, 6, accent)
	fillRoundedRect(img, cardX0+22, cardY0+168, cardX0+32, cardY1-118, 5, accent)

	// 4. Smoothly scaled embedded brandLogoPNG in header
	if logo := getDecodedBrandLogo(); logo != nil {
		drawScaledImage(img, logo, cardX0+44, cardY0+46, 72, 72)
	}

	// 5. Header label & category pill
	drawBitmapText(img, "TOOLBAY", cardX0+136, cardY0+54, 4, ogInk)
	drawBitmapText(img, "MICRO-APP STUDIO", cardX0+136, cardY0+94, 2, ogInkMuted)

	catASCII := sanitizeOGASCII(mapCategoryASCII(category), 18)
	if catASCII == "" {
		catASCII = "MICRO-APP"
	}
	pillW := bitmapTextWidth(catASCII, 2) + 36
	pillX1 := cardX1 - 44
	pillX0 := pillX1 - pillW
	if pillX0 < cardX0+360 {
		pillX0 = cardX0 + 360
	}
	fillRoundedRect(img, pillX0, cardY0+56, pillX1, cardY0+98, 21, ogPillBg)
	strokeRoundedRect(img, pillX0, cardY0+56, pillX1, cardY0+98, 21, 1, ogCardBorder)
	drawDisc(img, pillX0+18, cardY0+77, 4, accent)
	drawBitmapText(img, catASCII, pillX0+32, cardY0+70, 2, ogInk)

	// Hairline divider under header
	for x := cardX0 + 44; x < cardX1-44; x++ {
		img.SetRGBA(x, cardY0+138, ogCardBorder)
	}

	// 6. Main headline (slug) & subtitle
	slugASCII := sanitizeOGASCII(slug, 22)
	if slugASCII == "" {
		slugASCII = "TOOLBAY"
	}
	headlineScale := 8
	if len(slugASCII) > 16 {
		headlineScale = 6
	} else if len(slugASCII) > 12 {
		headlineScale = 7
	}
	drawBitmapText(img, slugASCII, cardX0+54, cardY0+196, headlineScale, ogInk)

	subASCII := sanitizeOGASCII(subtitle, 34)
	if subASCII == "" {
		subASCII = "INSTANT ONLINE MICRO-APP"
	}
	drawBitmapText(img, subASCII, cardX0+54, cardY0+314, 3, ogInkMuted)

	// 7. Bottom footer strip inside card
	for x := cardX0 + 44; x < cardX1-44; x++ {
		img.SetRGBA(x, cardY1-84, ogCardBorder)
	}
	routeLabel := "TOOLBAY.APP"
	if slugASCII != "TOOLBAY" {
		routeLabel = "/T/" + sanitizeOGASCII(slug, 24) + "/"
	}
	drawBitmapText(img, routeLabel, cardX0+54, cardY1-56, 3, accent)

	// 4 decorative palette dots on bottom right
	for i, c := range ogAccentPalette {
		drawDisc(img, cardX1-130+i*24, cardY1-45, 6, c)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// RenderOGCardSVG renders a 1200x630 Notion x Arc SVG social card with full UTF-8 Chinese support.
func RenderOGCardSVG(name, slug, description, category string) []byte {
	displayName := strings.TrimSpace(name)
	if displayName == "" {
		displayName = strings.TrimSpace(slug)
	}
	if displayName == "" {
		displayName = "兔贝 ToolBay 微应用"
	}
	displayCat := strings.TrimSpace(category)
	if displayCat == "" {
		displayCat = "在线微应用"
	}
	displayDesc := strings.TrimSpace(description)
	if displayDesc == "" {
		displayDesc = fmt.Sprintf("%s（%s）— 打开即用的兔贝 ToolBay 在线微应用。", displayName, displayCat)
	}

	titleLine := truncateRunes(displayName, 26)
	descLines := wrapRunes(truncateRunes(displayDesc, 84), 38, 2)
	catLabel := truncateRunes(displayCat, 14)
	slugLabel := "/" + strings.TrimSpace(slug)
	if slug != "" {
		slugLabel = "/t/" + strings.TrimSpace(slug) + "/"
	}

	accent := pickOGAccent(displayCat, slug)
	accentHex := ogAccentHex(accent)
	logoB64 := getBrandLogoBase64()

	var descSVG strings.Builder
	for i, line := range descLines {
		y := 346 + i*44
		descSVG.WriteString(fmt.Sprintf(
			`<text x="116" y="%d" font-family="-apple-system, BlinkMacSystemFont, 'PingFang SC', 'Microsoft YaHei', sans-serif" font-size="26" font-weight="500" fill="#54514B">%s</text>`,
			y, stdhtml.EscapeString(line),
		))
	}

	catBadgeW := utf8.RuneCountInString(catLabel)*22 + 64
	if catBadgeW < 120 {
		catBadgeW = 120
	}
	catBadgeX := 1100 - catBadgeW

	svg := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="630" viewBox="0 0 1200 630">
  <defs>
    <pattern id="tbDots" width="24" height="24" patternUnits="userSpaceOnUse">
      <circle cx="12" cy="12" r="1.25" fill="#E4DFD5"/>
    </pattern>
    <clipPath id="cardClip">
      <rect x="56" y="52" width="1088" height="526" rx="24" ry="24"/>
    </clipPath>
  </defs>
  <rect width="1200" height="630" fill="#FAF8F5"/>
  <rect width="1200" height="630" fill="url(#tbDots)"/>
  <g clip-path="url(#cardClip)">
    <rect x="56" y="52" width="1088" height="526" rx="24" ry="24" fill="#FFFFFF"/>
    <rect x="56" y="52" width="1088" height="12" fill="%s"/>
  </g>
  <rect x="56" y="52" width="1088" height="526" rx="24" ry="24" fill="none" stroke="#E8E4DC" stroke-width="2"/>
  <image href="data:image/png;base64,%s" x="100" y="96" width="68" height="68" preserveAspectRatio="xMidYMid meet"/>
  <text x="184" y="128" font-family="-apple-system, BlinkMacSystemFont, 'PingFang SC', 'Microsoft YaHei', sans-serif" font-size="26" font-weight="800" fill="#171615">兔贝 ToolBay</text>
  <text x="184" y="156" font-family="-apple-system, BlinkMacSystemFont, 'PingFang SC', 'Microsoft YaHei', sans-serif" font-size="16" font-weight="600" fill="#7A766E">AI 微应用创意工坊</text>
  <rect x="%d" y="104" width="%d" height="44" rx="22" fill="#F5F2EC" stroke="#E8E4DC" stroke-width="1.5"/>
  <circle cx="%d" cy="126" r="5" fill="%s"/>
  <text x="%d" y="133" font-family="-apple-system, BlinkMacSystemFont, 'PingFang SC', 'Microsoft YaHei', sans-serif" font-size="18" font-weight="700" fill="#171615">%s</text>
  <line x1="100" y1="190" x2="1100" y2="190" stroke="#E8E4DC" stroke-width="1.5"/>
  <rect x="88" y="232" width="10" height="164" rx="5" fill="%s"/>
  <text x="116" y="286" font-family="-apple-system, BlinkMacSystemFont, 'PingFang SC', 'Microsoft YaHei', sans-serif" font-size="48" font-weight="800" fill="#171615">%s</text>
  %s
  <line x1="100" y1="490" x2="1100" y2="490" stroke="#E8E4DC" stroke-width="1.5"/>
  <text x="104" y="538" font-family="ui-monospace, SFMono-Regular, Menlo, Consolas, monospace" font-size="22" font-weight="700" fill="%s">%s</text>
  <circle cx="1012" cy="530" r="6" fill="#2347E5"/>
  <circle cx="1036" cy="530" r="6" fill="#F26430"/>
  <circle cx="1060" cy="530" r="6" fill="#10B981"/>
  <circle cx="1084" cy="530" r="6" fill="#7C5CFF"/>
</svg>`,
		accentHex,
		logoB64,
		catBadgeX, catBadgeW,
		catBadgeX+24, accentHex,
		catBadgeX+40, stdhtml.EscapeString(catLabel),
		accentHex,
		stdhtml.EscapeString(titleLine),
		descSVG.String(),
		accentHex, stdhtml.EscapeString(slugLabel),
	)
	return []byte(svg)
}

func mapCategoryASCII(cat string) string {
	switch service.NormalizeCategory(cat) {
	case service.CategoryOfficial:
		return "OFFICIAL"
	case service.CategoryEfficiency:
		return "EFFICIENCY"
	case service.CategoryCollab:
		return "COLLAB"
	case service.CategoryCreative:
		return "CREATIVE"
	case service.CategoryInteractive:
		return "INTERACTIVE"
	case service.CategoryOther:
		return "OTHER"
	case service.CategoryLegal:
		return "LEGAL"
	default:
		return strings.TrimSpace(cat)
	}
}

func sanitizeOGASCII(raw string, maxChars int) string {
	var b strings.Builder
	prevSpace := true
	for _, r := range strings.ToUpper(strings.TrimSpace(raw)) {
		if _, ok := ogFont5x7[r]; ok {
			if r == ' ' {
				if prevSpace {
					continue
				}
				prevSpace = true
			} else {
				prevSpace = false
			}
			b.WriteRune(r)
		} else if r == '\t' || r == '\n' {
			if !prevSpace {
				b.WriteRune(' ')
				prevSpace = true
			}
		}
	}
	res := strings.TrimSpace(b.String())
	if maxChars > 3 && len(res) > maxChars {
		res = strings.TrimSpace(res[:maxChars-3]) + "..."
	}
	return res
}

func truncateRunes(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if maxRunes <= 1 {
		return string(runes[:maxRunes])
	}
	return strings.TrimSpace(string(runes[:maxRunes-1])) + "…"
}

func wrapRunes(s string, lineWidth, maxLines int) []string {
	runes := []rune(strings.TrimSpace(s))
	if len(runes) == 0 || lineWidth <= 0 || maxLines <= 0 {
		return nil
	}
	var lines []string
	for len(runes) > 0 && len(lines) < maxLines {
		if len(runes) <= lineWidth {
			lines = append(lines, string(runes))
			break
		}
		if len(lines) == maxLines-1 {
			lines = append(lines, strings.TrimSpace(string(runes[:lineWidth-1]))+"…")
			break
		}
		lines = append(lines, string(runes[:lineWidth]))
		runes = runes[lineWidth:]
	}
	return lines
}

func drawDisc(img *image.RGBA, cx, cy, r int, c color.RGBA) {
	r2 := r * r
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			if dx*dx+dy*dy <= r2 {
				px, py := cx+dx, cy+dy
				if px >= 0 && px < ogWidth && py >= 0 && py < ogHeight {
					img.SetRGBA(px, py, c)
				}
			}
		}
	}
}

func pointInRoundedRect(x, y, x0, y0, x1, y1, r int) bool {
	if x < x0 || x >= x1 || y < y0 || y >= y1 {
		return false
	}
	if r <= 0 {
		return true
	}
	var cx, cy int
	switch {
	case x < x0+r && y < y0+r:
		cx, cy = x0+r, y0+r
	case x >= x1-r && y < y0+r:
		cx, cy = x1-r-1, y0+r
	case x < x0+r && y >= y1-r:
		cx, cy = x0+r, y1-r-1
	case x >= x1-r && y >= y1-r:
		cx, cy = x1-r-1, y1-r-1
	default:
		return true
	}
	dx, dy := x-cx, y-cy
	return dx*dx+dy*dy <= r*r
}

func fillRoundedRect(img *image.RGBA, x0, y0, x1, y1, r int, c color.RGBA) {
	for y := max(0, y0); y < min(ogHeight, y1); y++ {
		for x := max(0, x0); x < min(ogWidth, x1); x++ {
			if pointInRoundedRect(x, y, x0, y0, x1, y1, r) {
				img.SetRGBA(x, y, c)
			}
		}
	}
}

func strokeRoundedRect(img *image.RGBA, x0, y0, x1, y1, r, thickness int, c color.RGBA) {
	if thickness <= 0 {
		return
	}
	ix0, iy0, ix1, iy1 := x0+thickness, y0+thickness, x1-thickness, y1-thickness
	ir := max(0, r-thickness)
	for y := max(0, y0); y < min(ogHeight, y1); y++ {
		for x := max(0, x0); x < min(ogWidth, x1); x++ {
			if pointInRoundedRect(x, y, x0, y0, x1, y1, r) && !pointInRoundedRect(x, y, ix0, iy0, ix1, iy1, ir) {
				img.SetRGBA(x, y, c)
			}
		}
	}
}

func drawScaledImage(dst *image.RGBA, src image.Image, dstX, dstY, dstW, dstH int) {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 || dstW <= 0 || dstH <= 0 {
		return
	}
	for y := 0; y < dstH; y++ {
		py := dstY + y
		if py < 0 || py >= ogHeight {
			continue
		}
		sy := float64(y)*(float64(sh-1)/float64(max(1, dstH-1))) + float64(sb.Min.Y)
		y0 := int(sy)
		y1 := min(sb.Max.Y-1, y0+1)
		fy := sy - float64(y0)
		for x := 0; x < dstW; x++ {
			px := dstX + x
			if px < 0 || px >= ogWidth {
				continue
			}
			sx := float64(x)*(float64(sw-1)/float64(max(1, dstW-1))) + float64(sb.Min.X)
			x0 := int(sx)
			x1 := min(sb.Max.X-1, x0+1)
			fx := sx - float64(x0)

			c00 := color.NRGBAModel.Convert(src.At(x0, y0)).(color.NRGBA)
			c10 := color.NRGBAModel.Convert(src.At(x1, y0)).(color.NRGBA)
			c01 := color.NRGBAModel.Convert(src.At(x0, y1)).(color.NRGBA)
			c11 := color.NRGBAModel.Convert(src.At(x1, y1)).(color.NRGBA)

			sr := bilerp(c00.R, c10.R, c01.R, c11.R, fx, fy)
			sg := bilerp(c00.G, c10.G, c01.G, c11.G, fx, fy)
			sgB := bilerp(c00.B, c10.B, c01.B, c11.B, fx, fy)
			sa := bilerp(c00.A, c10.A, c01.A, c11.A, fx, fy)

			if sa == 0 {
				continue
			}
			bg := dst.RGBAAt(px, py)
			alpha := float64(sa) / 255.0
			inv := 1.0 - alpha
			dst.SetRGBA(px, py, color.RGBA{
				R: uint8(float64(sr)*alpha + float64(bg.R)*inv),
				G: uint8(float64(sg)*alpha + float64(bg.G)*inv),
				B: uint8(float64(sgB)*alpha + float64(bg.B)*inv),
				A: 0xFF,
			})
		}
	}
}

func bilerp(c00, c10, c01, c11 uint8, fx, fy float64) uint8 {
	top := float64(c00)*(1-fx) + float64(c10)*fx
	bot := float64(c01)*(1-fx) + float64(c11)*fx
	v := top*(1-fy) + bot*fy
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v + 0.5)
}

func bitmapTextWidth(text string, scale int) int {
	n := len([]rune(text))
	if n == 0 || scale <= 0 {
		return 0
	}
	return (n*6 - 1) * scale
}

func drawBitmapText(img *image.RGBA, text string, startX, startY, scale int, c color.RGBA) {
	if scale <= 0 {
		return
	}
	cursorX := startX
	for _, r := range text {
		glyph, ok := ogFont5x7[r]
		if !ok {
			glyph = ogFont5x7[' ']
		}
		for row := 0; row < 7; row++ {
			bits := glyph[row]
			for col := 0; col < 5; col++ {
				if bits&(1<<(4-col)) != 0 {
					px0 := cursorX + col*scale
					py0 := startY + row*scale
					for dy := 0; dy < scale; dy++ {
						for dx := 0; dx < scale; dx++ {
							px, py := px0+dx, py0+dy
							if px >= 0 && px < ogWidth && py >= 0 && py < ogHeight {
								img.SetRGBA(px, py, c)
							}
						}
					}
				}
			}
		}
		cursorX += 6 * scale
	}
}

// 5x7 crisp bitmap font for ASCII uppercase + digits + common punctuation.
var ogFont5x7 = map[rune][7]uint8{
	' ': {0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
	'A': {0x0E, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'B': {0x1E, 0x11, 0x11, 0x1E, 0x11, 0x11, 0x1E},
	'C': {0x0E, 0x11, 0x10, 0x10, 0x10, 0x11, 0x0E},
	'D': {0x1C, 0x12, 0x11, 0x11, 0x11, 0x12, 0x1C},
	'E': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x1F},
	'F': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x10},
	'G': {0x0E, 0x11, 0x10, 0x17, 0x11, 0x11, 0x0F},
	'H': {0x11, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'I': {0x0E, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'J': {0x07, 0x02, 0x02, 0x02, 0x12, 0x12, 0x0C},
	'K': {0x11, 0x12, 0x14, 0x18, 0x14, 0x12, 0x11},
	'L': {0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x1F},
	'M': {0x11, 0x1B, 0x15, 0x15, 0x11, 0x11, 0x11},
	'N': {0x11, 0x19, 0x15, 0x13, 0x11, 0x11, 0x11},
	'O': {0x0E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'P': {0x1E, 0x11, 0x11, 0x1E, 0x10, 0x10, 0x10},
	'Q': {0x0E, 0x11, 0x11, 0x11, 0x15, 0x12, 0x0D},
	'R': {0x1E, 0x11, 0x11, 0x1E, 0x14, 0x12, 0x11},
	'S': {0x0F, 0x10, 0x10, 0x0E, 0x01, 0x01, 0x1E},
	'T': {0x1F, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04},
	'U': {0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'V': {0x11, 0x11, 0x11, 0x11, 0x11, 0x0A, 0x04},
	'W': {0x11, 0x11, 0x11, 0x15, 0x15, 0x1B, 0x11},
	'X': {0x11, 0x11, 0x0A, 0x04, 0x0A, 0x11, 0x11},
	'Y': {0x11, 0x11, 0x0A, 0x04, 0x04, 0x04, 0x04},
	'Z': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x10, 0x1F},
	'0': {0x0E, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0E},
	'1': {0x04, 0x0C, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'2': {0x0E, 0x11, 0x01, 0x02, 0x04, 0x08, 0x1F},
	'3': {0x1E, 0x01, 0x01, 0x0E, 0x01, 0x01, 0x1E},
	'4': {0x02, 0x06, 0x0A, 0x12, 0x1F, 0x02, 0x02},
	'5': {0x1F, 0x10, 0x1E, 0x01, 0x01, 0x11, 0x0E},
	'6': {0x06, 0x08, 0x10, 0x1E, 0x11, 0x11, 0x0E},
	'7': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08},
	'8': {0x0E, 0x11, 0x11, 0x0E, 0x11, 0x11, 0x0E},
	'9': {0x0E, 0x11, 0x11, 0x0F, 0x01, 0x02, 0x0C},
	'-': {0x00, 0x00, 0x00, 0x1F, 0x00, 0x00, 0x00},
	'_': {0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x1F},
	'.': {0x00, 0x00, 0x00, 0x00, 0x00, 0x0C, 0x0C},
	'/': {0x01, 0x02, 0x02, 0x04, 0x08, 0x08, 0x10},
	':': {0x00, 0x0C, 0x0C, 0x00, 0x0C, 0x0C, 0x00},
	'+': {0x00, 0x04, 0x04, 0x1F, 0x04, 0x04, 0x00},
	'!': {0x04, 0x04, 0x04, 0x04, 0x04, 0x00, 0x04},
	'?': {0x0E, 0x11, 0x01, 0x02, 0x04, 0x00, 0x04},
	'(': {0x02, 0x04, 0x08, 0x08, 0x08, 0x04, 0x02},
	')': {0x08, 0x04, 0x02, 0x02, 0x02, 0x04, 0x08},
	'&': {0x0C, 0x12, 0x14, 0x08, 0x15, 0x12, 0x0D},
	'|': {0x04, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04},
	'·': {0x00, 0x00, 0x00, 0x04, 0x00, 0x00, 0x00},
}
