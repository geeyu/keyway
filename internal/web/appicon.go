package web

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io/fs"
	"math"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/geeyu/keyway/internal/domain"
)

const maxCachedServiceIcons = 128

var (
	serviceIconCacheMu sync.RWMutex
	serviceIconCache   = make(map[string][]byte)
)

type iconPalette struct {
	top    color.RGBA
	bottom color.RGBA
	glow   color.RGBA
	fg     color.RGBA
}

// 10 Apple Liquid Glass (浅雾液态玻璃) palettes synchronized with web/src/lib/liquidGlyphs.tsx.
var appIconPalettes = []iconPalette{
	{color.RGBA{0x8a, 0x9e, 0xb9, 0xff}, color.RGBA{0x4e, 0x62, 0x80, 0xff}, color.RGBA{0xc6, 0xe0, 0xff, 0xff}, color.RGBA{0xf8, 0xfb, 0xff, 0xff}}, // Smoked Silver-Blue
	{color.RGBA{0x82, 0xb9, 0xf7, 0xff}, color.RGBA{0x41, 0x7a, 0xc9, 0xff}, color.RGBA{0xba, 0xe8, 0xff, 0xff}, color.RGBA{0xf5, 0xfa, 0xff, 0xff}}, // Sky Sapphire
	{color.RGBA{0x9a, 0xbb, 0xe0, 0xff}, color.RGBA{0x56, 0x7c, 0xa6, 0xff}, color.RGBA{0xd6, 0xf0, 0xff, 0xff}, color.RGBA{0xf7, 0xfb, 0xff, 0xff}}, // Glacier Mist
	{color.RGBA{0x9b, 0xa8, 0xee, 0xff}, color.RGBA{0x58, 0x67, 0xbc, 0xff}, color.RGBA{0xd2, 0xdc, 0xff, 0xff}, color.RGBA{0xf7, 0xf8, 0xff, 0xff}}, // Periwinkle Indigo
	{color.RGBA{0xb8, 0xa2, 0xec, 0xff}, color.RGBA{0x75, 0x5c, 0xba, 0xff}, color.RGBA{0xea, 0xd8, 0xff, 0xff}, color.RGBA{0xfa, 0xf8, 0xff, 0xff}}, // Misty Amethyst
	{color.RGBA{0x74, 0xce, 0xb2, 0xff}, color.RGBA{0x35, 0x8e, 0x73, 0xff}, color.RGBA{0xba, 0xfc, 0xe6, 0xff}, color.RGBA{0xf5, 0xfe, 0xf9, 0xff}}, // Sea-Glass Jade
	{color.RGBA{0x74, 0xc7, 0xda, 0xff}, color.RGBA{0x36, 0x85, 0x9c, 0xff}, color.RGBA{0xbc, 0xf6, 0xff, 0xff}, color.RGBA{0xf4, 0xfd, 0xff, 0xff}}, // Fjord Teal
	{color.RGBA{0xe6, 0x9f, 0xb6, 0xff}, color.RGBA{0xac, 0x5e, 0x7a, 0xff}, color.RGBA{0xff, 0xd8, 0xe6, 0xff}, color.RGBA{0xff, 0xf8, 0xfa, 0xff}}, // Rose Quartz
	{color.RGBA{0xeb, 0xbe, 0x7e, 0xff}, color.RGBA{0xb4, 0x7e, 0x3c, 0xff}, color.RGBA{0xff, 0xec, 0xbc, 0xff}, color.RGBA{0xff, 0xfb, 0xf5, 0xff}}, // Champagne Amber
	{color.RGBA{0xab, 0xb8, 0xca, 0xff}, color.RGBA{0x67, 0x77, 0x8e, 0xff}, color.RGBA{0xe8, 0xf0, 0xfc, 0xff}, color.RGBA{0xf9, 0xfb, 0xfe, 0xff}}, // Titanium Slate
}

var service3DIconFiles = map[string]string{
	"ai":       "assets/img/svc-ai.png",
	"bot":      "assets/img/svc-bot.png",
	"workflow": "assets/img/svc-workflow.png",
	"jupyter":  "assets/img/svc-jupyter.png",
	"code":     "assets/img/svc-code.png",
	"terminal": "assets/img/svc-terminal.png",
	"git":      "assets/img/svc-git.png",
	"docker":   "assets/img/svc-docker.png",
	"deploy":   "assets/img/svc-deploy.png",
	"rocket":   "assets/img/svc-deploy.png",
	"database": "assets/img/svc-database.png",
	"server":   "assets/img/svc-server.png",
	"pm2":      "assets/img/svc-server.png",
	"pulse":    "assets/img/svc-server.png",
	"chart":    "assets/img/svc-chart.png",
	"network":  "assets/img/svc-network.png",
	"shield":   "assets/img/svc-shield.png",
	"key":      "assets/img/svc-key.png",
	"reports":  "assets/img/svc-reports.png",
	"doc":      "assets/img/svc-doc.png",
	"design":   "assets/img/svc-design.png",
	"kanban":   "assets/img/svc-kanban.png",
	"chat":     "assets/img/svc-chat.png",
	"mail":     "assets/img/svc-mail.png",
	"folder":   "assets/img/svc-folder.png",
	"cloud":    "assets/img/svc-cloud.png",
	"download": "assets/img/svc-download.png",
	"media":    "assets/img/svc-media.png",
	"video":    "assets/img/svc-media.png",
	"photo":    "assets/img/svc-design.png",
	"music":    "assets/img/svc-music.png",
	"book":     "assets/img/svc-book.png",
	"game":     "assets/img/svc-game.png",
	"home":     "assets/img/svc-home.png",
	"globe":    "assets/img/svc-globe.png",
}

// inferService3DKey maps well-known self-hosted service names to a cohesive smoked-glass preset
// when the service uses auto-icon mode and no backend favicon is available.
func inferService3DKey(svc domain.Service) string {
	hay := strings.ToLower(strings.TrimSpace(svc.Name + " " + svc.Path + " " + svc.Category))
	if hay == "" {
		return ""
	}
	matchAny := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(hay, w) {
				return true
			}
		}
		return false
	}
	switch {
	case matchAny("design", "设计稿", "画板", "canvas", "excalidraw", "penpot", "figma"):
		return "design"
	case matchAny("游戏", "game", "emulator", "retro", "romm"):
		return "game"
	case matchAny("sso", "凭据", "bitwarden", "infisical", "kms", "密钥"):
		return "key"
	case matchAny("shipit", "发布", "deploy", "argocd", "coolify", "dokploy", "jenkins"):
		return "deploy"
	case matchAny("report-hub", "reports", "报告中心", "报告"):
		return "reports"
	case matchAny("bot", "机器人"):
		return "bot"
	case matchAny("n8n", "coze", "windmill", "workflow", "工作流"):
		return "workflow"
	case matchAny("jupyter", "notebook", "colab", "comfyui", "vllm", "算力", "gpu"):
		return "jupyter"
	case matchAny("code", "vscode", "ide", "cursor"):
		return "code"
	case matchAny("gitea", "gitlab", "forgejo", "github", "git"):
		return "git"
	case matchAny("openwebui", "webui", "ollama", "llm", "chatgpt", "claude", "gemini", "dify", "lobechat", "agent", "智能体", "ai"):
		return "ai"
	case matchAny("proxmox", "pve", "esxi", "unraid", "1panel", "casaos", "server", "panel", "node", "主机", "节点"):
		return "server"
	case matchAny("pm2", "脉搏", "grafana", "prometheus", "metric", "monitor", "uptime", "kuma", "status", "监控", "可观测"):
		return "chart"
	case matchAny("tailscale", "headscale", "wireguard", "openwrt", "adguard", "clash", "vpn"):
		return "network"
	case matchAny("vaultwarden", "authelia", "authentik", "crowdsec", "shield", "安全"):
		return "shield"
	case matchAny("terminal", "tty", "ssh", "shell", "console", "终端"):
		return "terminal"
	case matchAny("postgres", "mysql", "mariadb", "redis", "mongo", "sqlite", "adminer", "pgadmin", "nocodb", "supabase", "database", "数据库"):
		return "database"
	case matchAny("docker", "portainer", "dockge", "kube", "k8s", "container", "容器"):
		return "docker"
	case matchAny("plane", "vikunja", "planka", "linear", "kanban", "看板"):
		return "kanban"
	case matchAny("mattermost", "element", "matrix", "vocechat", "chat", "聊天"):
		return "chat"
	case matchAny("roundcube", "gotify", "ntfy", "bark", "mail", "邮件"):
		return "mail"
	case matchAny("alist", "openlist", "nextcloud", "owncloud", "cloudreve", "nas", "drive", "filebrowser", "网盘", "文件"):
		return "folder"
	case matchAny("minio", "syncthing", "rclone", "rustfs", "cloud"):
		return "cloud"
	case matchAny("qbittorrent", "transmission", "aria2", "moviepilot", "download", "下载"):
		return "download"
	case matchAny("wiki", "docs", "doc", "memo", "siyuan", "obsidian", "outline", "bookstack", "notion", "笔记", "文档"):
		return "doc"
	case matchAny("navidrome", "audiobookshelf", "xiaomusic", "music", "音乐"):
		return "music"
	case matchAny("calibre", "kavita", "komga", "book", "漫画", "电子书"):
		return "book"
	case matchAny("homeassistant", "hass", "homekit", "zigbee", "家居"):
		return "home"
	case matchAny("plex", "jellyfin", "emby", "immich", "media", "video", "photo", "影院", "影音", "相册"):
		return "media"
	default:
		return ""
	}
}

func loadService3DIconPNG(key string, size int) []byte {
	rel, ok := service3DIconFiles[key]
	if !ok {
		return nil
	}
	raw, err := fs.ReadFile(assetsFS, rel)
	if err != nil || len(raw) == 0 {
		return nil
	}
	if size == 192 {
		return raw
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return raw
	}
	dst := resizeImageBilinear(src, size, size)
	var buf bytes.Buffer
	_ = png.Encode(&buf, dst)
	return buf.Bytes()
}

// RenderServiceAppIconPNG generates a full-bleed opaque iOS/Android maskable PNG icon
// (192x192 or 512x512) tailored to svc. Priority:
//  1. Embedded tactile 3D Nano Banana preset icon (`preset:<key>`)
//  2. Auto-fetched backend favicon composited onto a luminous porcelain-glass tile
//  3. Smart-inferred 3D icon for well-known self-hosted apps (when icon == "")
//  4. Smooth anti-aliased multi-layer glass squircle with crisp SDF geometric monogram
func RenderServiceAppIconPNG(size int, svc domain.Service, rawFavicon []byte) []byte {
	if size < 64 {
		size = 192
	}
	if size > 512 {
		size = 512
	}

	h := sha256.New()
	h.Write([]byte(strconv.Itoa(size)))
	h.Write([]byte{0})
	h.Write([]byte(strings.TrimSpace(svc.Icon)))
	h.Write([]byte{0})
	h.Write([]byte(svc.Name))
	h.Write([]byte{0})
	h.Write([]byte(svc.Category))
	h.Write([]byte{0})
	h.Write([]byte(svc.Path))
	h.Write([]byte{0})
	h.Write(rawFavicon)
	cacheKey := hex.EncodeToString(h.Sum(nil))

	serviceIconCacheMu.RLock()
	if cached, ok := serviceIconCache[cacheKey]; ok {
		serviceIconCacheMu.RUnlock()
		return cached
	}
	serviceIconCacheMu.RUnlock()

	pngBytes := renderServiceAppIconPNGUncached(size, svc, rawFavicon)

	serviceIconCacheMu.Lock()
	if len(serviceIconCache) >= maxCachedServiceIcons {
		serviceIconCache = make(map[string][]byte, maxCachedServiceIcons/2)
	}
	serviceIconCache[cacheKey] = pngBytes
	serviceIconCacheMu.Unlock()
	return pngBytes
}

func renderServiceAppIconPNGUncached(size int, svc domain.Service, rawFavicon []byte) []byte {

	spec := strings.TrimSpace(svc.Icon)

	// 1. Explicit 3D preset icon.
	if strings.HasPrefix(spec, "preset:") {
		key := strings.TrimPrefix(spec, "preset:")
		if pngBytes := loadService3DIconPNG(key, size); len(pngBytes) > 0 {
			return pngBytes
		}
	}

	// 2. Auto-fetched backend favicon composited on a lustrous porcelain-glass card.
	if spec == "" && len(rawFavicon) > 0 {
		if src, _, err := image.Decode(bytes.NewReader(rawFavicon)); err == nil {
			b := src.Bounds()
			if b.Dx() >= 16 && b.Dy() >= 16 {
				return compositeFaviconTile(size, src)
			}
		}
	}

	// 3. Smart-inferred 3D icon for auto-mode services without a decodable favicon.
	if spec == "" {
		if inferred := inferService3DKey(svc); inferred != "" {
			if pngBytes := loadService3DIconPNG(inferred, size); len(pngBytes) > 0 {
				return pngBytes
			}
		}
	}

	// 4. Smooth anti-aliased luminous glass squircle with crisp SDF vector glyph.
	pal := appIconPalettes[tintIndexGo(firstNonEmpty(svc.Category, svc.Name))]
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	fSize := float64(size)

	// Diagonal jewel gradient + soft top-left studio radial glow.
	for y := range size {
		ny := (float64(y) + 0.5) / fSize
		for x := range size {
			nx := (float64(x) + 0.5) / fSize
			t := clamp01(0.35*nx + 0.65*ny)
			base := lerpRGBA(pal.top, pal.bottom, t)
			// Top-left studio softbox radiance.
			dist := math.Hypot((nx-0.28)*1.15, (ny-0.22)*1.15)
			glowAmt := math.Pow(clamp01(1.0-dist*1.08), 2.1) * 0.28
			c := lerpRGBA(base, pal.glow, glowAmt)
			img.SetRGBA(x, y, c)
		}
	}

	// Frosted-glass inner floating squircle lens with specular rim.
	margin := fSize * 0.16
	halfBox := fSize/2 - margin
	cornerR := fSize * 0.15
	rimW := math.Max(1.4, fSize*0.011)
	for y := range size {
		fy := float64(y) + 0.5
		for x := range size {
			fx := float64(x) + 0.5
			sd := sdRoundedBox(fx-fSize/2, fy-fSize/2, halfBox, halfBox, cornerR)
			// Subtle cast shadow beneath inner glass lens.
			sdSh := sdRoundedBox(fx-fSize/2, fy-fSize/2-fSize*0.025, halfBox, halfBox, cornerR)
			if sdSh < fSize*0.05 && sd > 0 {
				shA := clamp01(1.0-sdSh/(fSize*0.05)) * 0.22
				blendAlpha(img, x, y, color.RGBA{0, 0, 0, uint8(math.Round(shA * 255))})
			}
			// Frosted translucent glass fill (slightly brighter at top).
			if sd < 1.0 {
				cov := clamp01(0.5 - sd)
				topFade := clamp01(1.0 - (fy-margin)/(fSize-2*margin))
				glassA := (0.09 + 0.11*topFade) * cov
				blendAlpha(img, x, y, color.RGBA{255, 255, 255, uint8(math.Round(glassA * 255))})
			}
			// Specular bevel rim (brighter along top-left edge).
			rimDist := math.Abs(sd)
			if rimDist < rimW+1.0 {
				cov := clamp01(rimW + 0.5 - rimDist)
				ny := (fy - fSize/2) / halfBox
				nx := (fx - fSize/2) / halfBox
				spec := clamp01(0.55 - 0.35*ny - 0.15*nx)
				rimA := (0.14 + 0.34*spec) * cov
				blendAlpha(img, x, y, color.RGBA{255, 255, 255, uint8(math.Round(rimA * 255))})
			}
		}
	}

	// Crisp anti-aliased SDF geometric monogram or crystal emblem with soft drop shadow.
	letter := firstASCIIUpper(svc.Name)
	if segs, ok := vectorGlyphs[letter]; ok {
		drawVectorGlyph(img, segs, pal.fg)
	} else {
		drawCrystalEmblem(img, pal.fg)
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func compositeFaviconTile(size int, src image.Image) []byte {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	fSize := float64(size)
	bgTop := color.RGBA{0xff, 0xff, 0xff, 0xff}
	bgBot := color.RGBA{0xe4, 0xea, 0xf3, 0xff}
	for y := range size {
		ny := (float64(y) + 0.5) / fSize
		for x := range size {
			nx := (float64(x) + 0.5) / fSize
			t := clamp01(0.2*nx + 0.8*ny)
			c := lerpRGBA(bgTop, bgBot, t)
			// Soft ambient center studio lift.
			dist := math.Hypot(nx-0.5, ny-0.44)
			lift := math.Pow(clamp01(1.0-dist*1.3), 2.0) * 0.45
			img.SetRGBA(x, y, lerpRGBA(c, bgTop, lift))
		}
	}

	// Scale src cleanly into the inner 60% square (bilinear sampling) with soft drop shadow.
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	targetBox := fSize * 0.60
	scale := math.Min(targetBox/float64(sw), targetBox/float64(sh))
	dw := int(math.Round(float64(sw) * scale))
	dh := int(math.Round(float64(sh) * scale))
	ox := (size - dw) / 2
	oy := (size - dh) / 2
	shOffY := int(math.Max(2, math.Round(fSize*0.02)))

	// Subtle shadow pass beneath opaque favicon pixels.
	for dy := range dh {
		sy := (float64(dy)+0.5)/scale - 0.5
		for dx := range dw {
			sx := (float64(dx)+0.5)/scale - 0.5
			c := sampleBilinear(src, sb, sx, sy)
			if c.A > 16 {
				shA := uint8(math.Round(float64(c.A) * 0.14))
				blendAlpha(img, ox+dx, oy+dy+shOffY, color.RGBA{15, 23, 42, shA})
			}
		}
	}

	// Foreground favicon pass.
	for dy := range dh {
		sy := (float64(dy)+0.5)/scale - 0.5
		for dx := range dw {
			sx := (float64(dx)+0.5)/scale - 0.5
			c := sampleBilinear(src, sb, sx, sy)
			blendAlpha(img, ox+dx, oy+dy, c)
		}
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func resizeImageBilinear(src image.Image, w, h int) *image.RGBA {
	sb := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	scaleX := float64(sb.Dx()) / float64(w)
	scaleY := float64(sb.Dy()) / float64(h)
	for y := range h {
		sy := (float64(y)+0.5)*scaleY - 0.5
		for x := range w {
			sx := (float64(x)+0.5)*scaleX - 0.5
			dst.SetRGBA(x, y, sampleBilinear(src, sb, sx, sy))
		}
	}
	return dst
}

func sampleBilinear(src image.Image, b image.Rectangle, sx, sy float64) color.RGBA {
	clamp := func(v, lo, hi int) int {
		if v < lo {
			return lo
		}
		if v > hi {
			return hi
		}
		return v
	}
	x0 := int(math.Floor(sx))
	y0 := int(math.Floor(sy))
	fx := sx - float64(x0)
	fy := sy - float64(y0)

	get := func(x, y int) (float64, float64, float64, float64) {
		cx := clamp(b.Min.X+x, b.Min.X, b.Max.X-1)
		cy := clamp(b.Min.Y+y, b.Min.Y, b.Max.Y-1)
		r, g, bl, a := src.At(cx, cy).RGBA()
		return float64(r >> 8), float64(g >> 8), float64(bl >> 8), float64(a >> 8)
	}
	r00, g00, b00, a00 := get(x0, y0)
	r10, g10, b10, a10 := get(x0+1, y0)
	r01, g01, b01, a01 := get(x0, y0+1)
	r11, g11, b11, a11 := get(x0+1, y0+1)

	mix := func(v00, v10, v01, v11 float64) uint8 {
		top := v00*(1-fx) + v10*fx
		bot := v01*(1-fx) + v11*fx
		v := top*(1-fy) + bot*fy
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(math.Round(v))
	}
	return color.RGBA{
		R: mix(r00, r10, r01, r11),
		G: mix(g00, g10, g01, g11),
		B: mix(b00, b10, b01, b11),
		A: mix(a00, a10, a01, a11),
	}
}

func blendAlpha(img *image.RGBA, x, y int, fg color.RGBA) {
	if !image.Pt(x, y).In(img.Bounds()) || fg.A == 0 {
		return
	}
	if fg.A == 0xff {
		img.SetRGBA(x, y, fg)
		return
	}
	bg := img.RGBAAt(x, y)
	a := float64(fg.A) / 255.0
	inv := 1.0 - a
	img.SetRGBA(x, y, color.RGBA{
		R: uint8(math.Round(float64(fg.R)*a + float64(bg.R)*inv)),
		G: uint8(math.Round(float64(fg.G)*a + float64(bg.G)*inv)),
		B: uint8(math.Round(float64(fg.B)*a + float64(bg.B)*inv)),
		A: 0xff,
	})
}

func lerpRGBA(a, b color.RGBA, t float64) color.RGBA {
	return color.RGBA{
		R: uint8(math.Round(float64(a.R)*(1-t) + float64(b.R)*t)),
		G: uint8(math.Round(float64(a.G)*(1-t) + float64(b.G)*t)),
		B: uint8(math.Round(float64(a.B)*(1-t) + float64(b.B)*t)),
		A: 0xff,
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func sdRoundedBox(px, py, bx, by, r float64) float64 {
	qx := math.Abs(px) - bx + r
	qy := math.Abs(py) - by + r
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
}

func sdSegment(px, py, ax, ay, bx, by float64) float64 {
	pax, pay := px-ax, py-ay
	bax, bay := bx-ax, by-ay
	denom := bax*bax + bay*bay
	if denom == 0 {
		return math.Hypot(pax, pay)
	}
	h := clamp01((pax*bax + pay*bay) / denom)
	return math.Hypot(pax-bax*h, pay-bay*h)
}

func tintIndexGo(key string) int {
	var h int32
	for _, r := range key {
		h = (h<<5 - h + r)
	}
	if h < 0 {
		h = -h
	}
	return int(h) % len(appIconPalettes)
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func firstASCIIUpper(s string) rune {
	for _, r := range strings.TrimSpace(s) {
		u := unicode.ToUpper(r)
		if (u >= 'A' && u <= 'Z') || (u >= '0' && u <= '9') {
			return u
		}
	}
	return 0
}

// vecStroke defines a rounded-cap stroke segment in normalized glyph coordinates [0..1, 0..1].
type vecStroke struct {
	x1, y1, x2, y2 float64
}

func drawVectorGlyph(img *image.RGBA, strokes []vecStroke, fg color.RGBA) {
	size := img.Bounds().Dx()
	fSize := float64(size)
	boxW := fSize * 0.34
	boxH := fSize * 0.42
	ox := (fSize - boxW) / 2
	oy := (fSize - boxH) / 2
	radius := fSize * 0.044
	shOff := fSize * 0.022
	shBlur := fSize * 0.035

	minX := int(math.Max(0, math.Floor(ox-radius-shBlur-2)))
	maxX := int(math.Min(fSize-1, math.Ceil(ox+boxW+radius+shBlur+2)))
	minY := int(math.Max(0, math.Floor(oy-radius-shBlur-2)))
	maxY := int(math.Min(fSize-1, math.Ceil(oy+boxH+radius+shOff+shBlur+2)))

	distToGlyph := func(px, py float64) float64 {
		best := math.MaxFloat64
		for _, s := range strokes {
			d := sdSegment(px, py, ox+s.x1*boxW, oy+s.y1*boxH, ox+s.x2*boxW, oy+s.y2*boxH)
			if d < best {
				best = d
			}
		}
		return best - radius
	}

	for y := minY; y <= maxY; y++ {
		fy := float64(y) + 0.5
		for x := minX; x <= maxX; x++ {
			fx := float64(x) + 0.5
			// Soft ambient shadow pass.
			sdSh := distToGlyph(fx, fy-shOff)
			if sdSh < shBlur {
				shCov := clamp01(1.0 - math.Max(0, sdSh)/shBlur)
				shA := uint8(math.Round(shCov * shCov * 0.28 * 255))
				blendAlpha(img, x, y, color.RGBA{0, 0, 0, shA})
			}
			// Crisp anti-aliased foreground glyph with subtle top specular lift.
			sd := distToGlyph(fx, fy)
			if sd < 1.0 {
				cov := clamp01(0.5 - sd)
				shade := clamp01((fy - oy) / boxH)
				c := lerpRGBA(color.RGBA{255, 255, 255, 255}, fg, shade*0.55)
				c.A = uint8(math.Round(cov * 255))
				blendAlpha(img, x, y, c)
			}
		}
	}
}

// drawCrystalEmblem draws a smooth anti-aliased sculptural 4-point diamond aperture
// for non-ASCII service names (e.g. Chinese app titles without a preset icon).
func drawCrystalEmblem(img *image.RGBA, fg color.RGBA) {
	size := img.Bounds().Dx()
	fSize := float64(size)
	cx, cy := fSize/2, fSize/2
	rOut := fSize * 0.21
	rIn := fSize * 0.085
	thick := fSize * 0.036
	shOff := fSize * 0.022

	for y := range size {
		fy := float64(y) + 0.5
		for x := range size {
			fx := float64(x) + 0.5
			// Rotated rounded square (diamond) ring + central luminous orb.
			rx := (fx - cx + fy - cy) * 0.70710678
			ry := (fy - cy - fx + cx) * 0.70710678
			sdRing := math.Abs(sdRoundedBox(rx, ry, rOut*0.72, rOut*0.72, fSize*0.045)) - thick/2
			sdDot := math.Hypot(fx-cx, fy-cy) - rIn
			sd := math.Min(sdRing, sdDot)

			// Shadow
			rxS := (fx - cx + fy - shOff - cy) * 0.70710678
			ryS := (fy - shOff - cy - fx + cx) * 0.70710678
			sdSh := math.Min(
				math.Abs(sdRoundedBox(rxS, ryS, rOut*0.72, rOut*0.72, fSize*0.045))-thick/2,
				math.Hypot(fx-cx, fy-shOff-cy)-rIn,
			)
			if sdSh < fSize*0.03 {
				shA := clamp01(1.0-math.Max(0, sdSh)/(fSize*0.03)) * 0.24
				blendAlpha(img, x, y, color.RGBA{0, 0, 0, uint8(math.Round(shA * 255))})
			}

			if sd < 1.0 {
				cov := clamp01(0.5 - sd)
				c := fg
				c.A = uint8(math.Round(cov * 255))
				blendAlpha(img, x, y, c)
			}
		}
	}
}

// Smooth geometric sans-serif vector strokes (normalized to [0..1, 0..1]) — replaces blocky 5x7 dot-matrix glyphs.
var vectorGlyphs = map[rune][]vecStroke{
	'A': {{0.10, 1.0, 0.50, 0.0}, {0.50, 0.0, 0.90, 1.0}, {0.24, 0.68, 0.76, 0.68}},
	'B': {{0.14, 0.0, 0.14, 1.0}, {0.14, 0.0, 0.68, 0.0}, {0.68, 0.0, 0.84, 0.14}, {0.84, 0.14, 0.84, 0.34}, {0.84, 0.34, 0.66, 0.48}, {0.14, 0.48, 0.72, 0.48}, {0.72, 0.48, 0.88, 0.62}, {0.88, 0.62, 0.88, 0.86}, {0.88, 0.86, 0.70, 1.0}, {0.14, 1.0, 0.70, 1.0}},
	'C': {{0.86, 0.18, 0.68, 0.0}, {0.68, 0.0, 0.32, 0.0}, {0.32, 0.0, 0.12, 0.22}, {0.12, 0.22, 0.12, 0.78}, {0.12, 0.78, 0.32, 1.0}, {0.32, 1.0, 0.68, 1.0}, {0.68, 1.0, 0.86, 0.82}},
	'D': {{0.14, 0.0, 0.14, 1.0}, {0.14, 0.0, 0.58, 0.0}, {0.58, 0.0, 0.86, 0.24}, {0.86, 0.24, 0.86, 0.76}, {0.86, 0.76, 0.58, 1.0}, {0.58, 1.0, 0.14, 1.0}},
	'E': {{0.16, 0.0, 0.16, 1.0}, {0.16, 0.0, 0.84, 0.0}, {0.16, 0.48, 0.74, 0.48}, {0.16, 1.0, 0.84, 1.0}},
	'F': {{0.18, 0.0, 0.18, 1.0}, {0.18, 0.0, 0.84, 0.0}, {0.18, 0.48, 0.74, 0.48}},
	'G': {{0.86, 0.18, 0.66, 0.0}, {0.66, 0.0, 0.30, 0.0}, {0.30, 0.0, 0.12, 0.22}, {0.12, 0.22, 0.12, 0.78}, {0.12, 0.78, 0.30, 1.0}, {0.30, 1.0, 0.72, 1.0}, {0.72, 1.0, 0.88, 0.82}, {0.88, 0.82, 0.88, 0.52}, {0.52, 0.52, 0.88, 0.52}},
	'H': {{0.14, 0.0, 0.14, 1.0}, {0.86, 0.0, 0.86, 1.0}, {0.14, 0.48, 0.86, 0.48}},
	'I': {{0.26, 0.0, 0.74, 0.0}, {0.50, 0.0, 0.50, 1.0}, {0.26, 1.0, 0.74, 1.0}},
	'J': {{0.28, 0.0, 0.82, 0.0}, {0.68, 0.0, 0.68, 0.76}, {0.68, 0.76, 0.48, 1.0}, {0.48, 1.0, 0.26, 1.0}, {0.26, 1.0, 0.14, 0.82}},
	'K': {{0.16, 0.0, 0.16, 1.0}, {0.84, 0.0, 0.18, 0.52}, {0.36, 0.40, 0.86, 1.0}},
	'L': {{0.18, 0.0, 0.18, 1.0}, {0.18, 1.0, 0.84, 1.0}},
	'M': {{0.08, 1.0, 0.08, 0.0}, {0.08, 0.0, 0.50, 0.56}, {0.50, 0.56, 0.92, 0.0}, {0.92, 0.0, 0.92, 1.0}},
	'N': {{0.14, 1.0, 0.14, 0.0}, {0.14, 0.0, 0.86, 1.0}, {0.86, 1.0, 0.86, 0.0}},
	'O': {{0.30, 0.0, 0.70, 0.0}, {0.70, 0.0, 0.88, 0.22}, {0.88, 0.22, 0.88, 0.78}, {0.88, 0.78, 0.70, 1.0}, {0.70, 1.0, 0.30, 1.0}, {0.30, 1.0, 0.12, 0.78}, {0.12, 0.78, 0.12, 0.22}, {0.12, 0.22, 0.30, 0.0}},
	'P': {{0.16, 0.0, 0.16, 1.0}, {0.16, 0.0, 0.66, 0.0}, {0.66, 0.0, 0.86, 0.16}, {0.86, 0.16, 0.86, 0.38}, {0.86, 0.38, 0.66, 0.54}, {0.66, 0.54, 0.16, 0.54}},
	'Q': {{0.30, 0.0, 0.70, 0.0}, {0.70, 0.0, 0.88, 0.22}, {0.88, 0.22, 0.88, 0.74}, {0.88, 0.74, 0.70, 0.96}, {0.70, 0.96, 0.30, 0.96}, {0.30, 0.96, 0.12, 0.74}, {0.12, 0.74, 0.12, 0.22}, {0.12, 0.22, 0.30, 0.0}, {0.58, 0.72, 0.92, 1.0}},
	'R': {{0.16, 0.0, 0.16, 1.0}, {0.16, 0.0, 0.66, 0.0}, {0.66, 0.0, 0.86, 0.16}, {0.86, 0.16, 0.86, 0.36}, {0.86, 0.36, 0.66, 0.52}, {0.66, 0.52, 0.16, 0.52}, {0.52, 0.52, 0.86, 1.0}},
	'S': {{0.84, 0.16, 0.66, 0.0}, {0.66, 0.0, 0.30, 0.0}, {0.30, 0.0, 0.14, 0.16}, {0.14, 0.16, 0.14, 0.32}, {0.14, 0.32, 0.32, 0.46}, {0.32, 0.46, 0.68, 0.54}, {0.68, 0.54, 0.86, 0.68}, {0.86, 0.68, 0.86, 0.84}, {0.86, 0.84, 0.68, 1.0}, {0.68, 1.0, 0.30, 1.0}, {0.30, 1.0, 0.14, 0.84}},
	'T': {{0.10, 0.0, 0.90, 0.0}, {0.50, 0.0, 0.50, 1.0}},
	'U': {{0.14, 0.0, 0.14, 0.74}, {0.14, 0.74, 0.34, 1.0}, {0.34, 1.0, 0.66, 1.0}, {0.66, 1.0, 0.86, 0.74}, {0.86, 0.74, 0.86, 0.0}},
	'V': {{0.10, 0.0, 0.50, 1.0}, {0.50, 1.0, 0.90, 0.0}},
	'W': {{0.06, 0.0, 0.26, 1.0}, {0.26, 1.0, 0.50, 0.38}, {0.50, 0.38, 0.74, 1.0}, {0.74, 1.0, 0.94, 0.0}},
	'X': {{0.12, 0.0, 0.88, 1.0}, {0.88, 0.0, 0.12, 1.0}},
	'Y': {{0.12, 0.0, 0.50, 0.48}, {0.88, 0.0, 0.50, 0.48}, {0.50, 0.48, 0.50, 1.0}},
	'Z': {{0.14, 0.0, 0.86, 0.0}, {0.86, 0.0, 0.14, 1.0}, {0.14, 1.0, 0.86, 1.0}},
	'0': {{0.30, 0.0, 0.70, 0.0}, {0.70, 0.0, 0.86, 0.22}, {0.86, 0.22, 0.86, 0.78}, {0.86, 0.78, 0.70, 1.0}, {0.70, 1.0, 0.30, 1.0}, {0.30, 1.0, 0.14, 0.78}, {0.14, 0.78, 0.14, 0.22}, {0.14, 0.22, 0.30, 0.0}, {0.24, 0.78, 0.76, 0.22}},
	'1': {{0.26, 0.20, 0.52, 0.0}, {0.52, 0.0, 0.52, 1.0}, {0.24, 1.0, 0.80, 1.0}},
	'2': {{0.16, 0.22, 0.34, 0.0}, {0.34, 0.0, 0.68, 0.0}, {0.68, 0.0, 0.84, 0.18}, {0.84, 0.18, 0.84, 0.36}, {0.84, 0.36, 0.14, 1.0}, {0.14, 1.0, 0.86, 1.0}},
	'3': {{0.16, 0.14, 0.34, 0.0}, {0.34, 0.0, 0.68, 0.0}, {0.68, 0.0, 0.84, 0.18}, {0.84, 0.18, 0.84, 0.34}, {0.84, 0.34, 0.64, 0.48}, {0.42, 0.48, 0.68, 0.48}, {0.68, 0.48, 0.86, 0.64}, {0.86, 0.64, 0.86, 0.82}, {0.86, 0.82, 0.68, 1.0}, {0.68, 1.0, 0.32, 1.0}, {0.32, 1.0, 0.14, 0.86}},
	'4': {{0.68, 1.0, 0.68, 0.0}, {0.68, 0.0, 0.12, 0.68}, {0.12, 0.68, 0.88, 0.68}},
	'5': {{0.82, 0.0, 0.20, 0.0}, {0.20, 0.0, 0.16, 0.44}, {0.16, 0.44, 0.66, 0.44}, {0.66, 0.44, 0.86, 0.60}, {0.86, 0.60, 0.86, 0.82}, {0.86, 0.82, 0.66, 1.0}, {0.66, 1.0, 0.28, 1.0}, {0.28, 1.0, 0.14, 0.86}},
	'6': {{0.76, 0.06, 0.56, 0.0}, {0.56, 0.0, 0.26, 0.14}, {0.26, 0.14, 0.14, 0.46}, {0.14, 0.46, 0.14, 0.80}, {0.14, 0.80, 0.32, 1.0}, {0.32, 1.0, 0.68, 1.0}, {0.68, 1.0, 0.86, 0.80}, {0.86, 0.80, 0.86, 0.60}, {0.86, 0.60, 0.68, 0.44}, {0.68, 0.44, 0.28, 0.44}, {0.28, 0.44, 0.14, 0.58}},
	'7': {{0.14, 0.0, 0.86, 0.0}, {0.86, 0.0, 0.36, 1.0}},
	'8': {{0.32, 0.0, 0.68, 0.0}, {0.68, 0.0, 0.84, 0.16}, {0.84, 0.16, 0.84, 0.32}, {0.84, 0.32, 0.68, 0.48}, {0.68, 0.48, 0.32, 0.48}, {0.32, 0.48, 0.16, 0.32}, {0.16, 0.32, 0.16, 0.16}, {0.16, 0.16, 0.32, 0.0}, {0.32, 0.48, 0.14, 0.66}, {0.14, 0.66, 0.14, 0.84}, {0.14, 0.84, 0.32, 1.0}, {0.32, 1.0, 0.68, 1.0}, {0.68, 1.0, 0.86, 0.84}, {0.86, 0.84, 0.86, 0.66}, {0.86, 0.66, 0.68, 0.48}},
	'9': {{0.24, 0.94, 0.44, 1.0}, {0.44, 1.0, 0.74, 0.86}, {0.74, 0.86, 0.86, 0.54}, {0.86, 0.54, 0.86, 0.20}, {0.86, 0.20, 0.68, 0.0}, {0.68, 0.0, 0.32, 0.0}, {0.32, 0.0, 0.14, 0.20}, {0.14, 0.20, 0.14, 0.40}, {0.14, 0.40, 0.32, 0.56}, {0.32, 0.56, 0.72, 0.56}, {0.72, 0.56, 0.86, 0.42}},
}
