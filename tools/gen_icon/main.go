package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

func main() {
	webDir := filepath.Join("internal", "server", "web")
	cmdDir := filepath.Join("cmd", "gleam-ide")
	if err := os.MkdirAll(webDir, 0755); err != nil {
		panic(err)
	}
	if err := os.MkdirAll(cmdDir, 0755); err != nil {
		panic(err)
	}

	sizes := []int{16, 32, 48, 64, 192, 256}
	pngBySize := map[int][]byte{}

	for _, sz := range sizes {
		img := renderGleamIDEIcon(sz)
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			panic(err)
		}
		pngBySize[sz] = buf.Bytes()
	}

	// Write individual PNGs for Web App Manifest & high-DPI window icons
	for _, sz := range []int{32, 48, 192, 256} {
		out := filepath.Join(webDir, fmt.Sprintf("icon-%d.png", sz))
		if err := os.WriteFile(out, pngBySize[sz], 0644); err != nil {
			panic(err)
		}
	}

	// Build multi-resolution Windows .ico (16, 32, 48, 64, 256)
	icoSizes := []int{16, 32, 48, 64, 256}
	var icoPayloads [][]byte
	for _, sz := range icoSizes {
		icoPayloads = append(icoPayloads, pngBySize[sz])
	}
	icoBytes := buildICO(icoSizes, icoPayloads)

	if err := os.WriteFile(filepath.Join(webDir, "favicon.ico"), icoBytes, 0644); err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(cmdDir, "gleam_ide.ico"), icoBytes, 0644); err != nil {
		panic(err)
	}

	// Build x86_64 COFF .syso PE Resource Object so `go build` embeds the icon natively into gleam-ide.exe!
	sysoBytes := buildWindowsAMD64Syso(icoSizes, icoPayloads)
	if err := os.WriteFile(filepath.Join(cmdDir, "rsrc_windows_amd64.syso"), sysoBytes, 0644); err != nil {
		panic(err)
	}

	// Write crisp SVG icon & Web App Manifest
	if err := os.WriteFile(filepath.Join(webDir, "icon.svg"), []byte(buildSVG()), 0644); err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(webDir, "manifest.webmanifest"), []byte(buildManifest()), 0644); err != nil {
		panic(err)
	}

	fmt.Println("Generated Gleam IDE icons (.ico, .png, .svg, .webmanifest, rsrc_windows_amd64.syso) successfully.")
}

// renderGleamIDEIcon renders a 4x supersampled anti-aliased Gleam IDE icon:
// - Calm VS Code dark slate rounded-squircle badge
// - Bold sky-blue IDE code brackets `<` and `>`
// - Gleam's iconic tilted 5-pointed Lucy Star (#ffaff3) in the center with cute eyes
// - Subtle dual-target accent bar (BEAM lavender + JS gold) along the bottom
func renderGleamIDEIcon(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	const ss = 4 // 4x4 supersampling

	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var rSum, gSum, bSum, aSum float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					// Normalized coordinates in [-1, 1]
					u := ((float64(px)+((float64(sx)+0.5)/float64(ss)))/float64(size))*2.0 - 1.0
					v := ((float64(py)+((float64(sy)+0.5)/float64(ss)))/float64(size))*2.0 - 1.0
					cr, cg, cb, ca := sampleIcon(u, v, size)
					rSum += cr * ca
					gSum += cg * ca
					bSum += cb * ca
					aSum += ca
				}
			}
			samples := float64(ss * ss)
			alpha := aSum / samples
			if alpha <= 0.001 {
				img.SetNRGBA(px, py, color.NRGBA{0, 0, 0, 0})
				continue
			}
			r := clampByte((rSum / aSum) * 255.0)
			g := clampByte((gSum / aSum) * 255.0)
			b := clampByte((bSum / aSum) * 255.0)
			a := clampByte(alpha * 255.0)
			img.SetNRGBA(px, py, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	return img
}

func sampleIcon(u, v float64, size int) (r, g, b, a float64) {
	// 1. Rounded squircle tile SDF
	tileDist := sdRoundedBox(u, v, 0.90, 0.90, 0.36)
	if tileDist > 0.02 {
		return 0, 0, 0, 0
	}

	// Calm VS Code charcoal background gradient (#25272e -> #18191e)
	t := (v + 1.0) * 0.5
	r = lerp(0.155, 0.095, t)
	g = lerp(0.162, 0.100, t)
	b = lerp(0.192, 0.122, t)
	a = 1.0
	if tileDist > -0.02 {
		a = clamp01((-tileDist + 0.02) / 0.04)
	}

	// Subtle outer border (#3d424f, slightly brighter at top)
	if tileDist > -0.075 && tileDist <= 0.0 {
		br := lerp(0.32, 0.21, t)
		bg := lerp(0.34, 0.23, t)
		bb := lerp(0.41, 0.28, t)
		edgeMix := 0.85
		r = lerp(r, br, edgeMix)
		g = lerp(g, bg, edgeMix)
		b = lerp(b, bb, edgeMix)
	}

	// Subtle dual-target bottom indicator bar (left: BEAM lavender #b180d7, right: JS gold #d7ba7d)
	if v > 0.72 && v < 0.80 && math.Abs(u) < 0.54 {
		if u < -0.02 {
			r, g, b = 0.69, 0.50, 0.84
		} else if u > 0.02 {
			r, g, b = 0.86, 0.74, 0.44
		}
	}

	// 2. IDE Code Chevrons `<` (left) and `>` (right) in VS Code calm sky blue (#4fc1ff)
	strokeW := 0.072
	if size <= 24 {
		strokeW = 0.090 // extra bold at 16px/24px taskbar sizes!
	}
	leftChevron := math.Min(
		sdSegment(u, v, -0.58, -0.34, -0.80, -0.02),
		sdSegment(u, v, -0.80, -0.02, -0.58, 0.30),
	)
	rightChevron := math.Min(
		sdSegment(u, v, 0.58, -0.34, 0.80, -0.02),
		sdSegment(u, v, 0.80, -0.02, 0.58, 0.30),
	)
	chevDist := math.Min(leftChevron, rightChevron)
	if chevDist < strokeW {
		// Sky blue (#4fc1ff) for `<` and warm teal-blue (#56b6c2) for `>`
		cr, cg, cb := 0.31, 0.76, 1.00
		if u > 0 {
			cr, cg, cb = 0.36, 0.78, 0.96
		}
		cov := clamp01((strokeW - chevDist) / 0.025)
		r = lerp(r, cr, cov)
		g = lerp(g, cg, cov)
		b = lerp(b, cb, cov)
	}

	// 3. Drop shadow under Gleam Lucy Star
	sdShadow := sdFiveStar(u-0.025, v-0.035, 0.45, 0.21, -0.19) - 0.045
	if sdShadow < 0.05 {
		sh := 0.50 * clamp01((0.05-sdShadow)/0.08)
		r *= (1.0 - sh)
		g *= (1.0 - sh)
		b *= (1.0 - sh)
	}

	// 4. Gleam Signature Tilted 5-Pointed "Lucy" Star (#ffaff3)
	roundedStar := sdFiveStar(u, v-0.01, 0.45, 0.21, -0.19) - 0.045
	if roundedStar < 0.015 {
		cov := clamp01((0.015 - roundedStar) / 0.028)
		// Soft glossy Gleam pink gradient (#ffd8fa top-left -> #ffaff3 center -> #e87fd5 bottom-right)
		shade := clamp01((u + v + 0.75) * 0.55)
		sr := lerp(1.00, 0.92, shade)
		sg := lerp(0.84, 0.54, shade)
		sb := lerp(0.98, 0.86, shade)

		// Lucy's cute eyes (drawn clearly at >= 32px so icon is unmistakably Gleam!)
		if size >= 32 {
			ang := 0.19
			ru := u*math.Cos(ang) - (v-0.01)*math.Sin(ang)
			rv := u*math.Sin(ang) + (v-0.01)*math.Cos(ang)

			eyeL := math.Hypot((ru+0.115)/0.044, (rv+0.02)/0.062)
			eyeR := math.Hypot((ru-0.115)/0.044, (rv+0.02)/0.062)
			if eyeL < 1.0 || eyeR < 1.0 {
				eyeEdge := math.Min(eyeL, eyeR)
				eyeCov := clamp01((1.0 - eyeEdge) / 0.22)
				sr = lerp(sr, 0.11, eyeCov)
				sg = lerp(sg, 0.12, eyeCov)
				sb = lerp(sb, 0.15, eyeCov)
			}
		}

		r = lerp(r, sr, cov)
		g = lerp(g, sg, cov)
		b = lerp(b, sb, cov)
	}

	return r, g, b, a
}

func sdRoundedBox(px, py, bx, by, rad float64) float64 {
	qx := math.Abs(px) - bx + rad
	qy := math.Abs(py) - by + rad
	out := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	in := math.Min(math.Max(qx, qy), 0)
	return out + in - rad
}

func sdSegment(px, py, ax, ay, bx, by float64) float64 {
	pax, pay := px-ax, py-ay
	bax, bay := bx-ax, by-ay
	h := clamp01((pax*bax + pay*bay) / (bax*bax + bay*bay))
	return math.Hypot(pax-bax*h, pay-bay*h)
}

// sdFiveStar computes exact 2D polygon signed distance to a 10-vertex 5-pointed star.
// Negative inside, positive outside.
func sdFiveStar(px, py, outerR, innerR, angleRad float64) float64 {
	var vx, vy [10]float64
	for i := 0; i < 10; i++ {
		rad := outerR
		if i%2 == 1 {
			rad = innerR
		}
		a := -math.Pi/2.0 + angleRad + float64(i)*(math.Pi/5.0)
		vx[i] = rad * math.Cos(a)
		vy[i] = rad * math.Sin(a)
	}

	minDistSq := 1e9
	inside := false
	j := 9
	for i := 0; i < 10; i++ {
		ex := vx[j] - vx[i]
		ey := vy[j] - vy[i]
		wx := px - vx[i]
		wy := py - vy[i]
		h := clamp01((wx*ex + wy*ey) / (ex*ex + ey*ey))
		bx := wx - ex*h
		by := wy - ey*h
		dSq := bx*bx + by*by
		if dSq < minDistSq {
			minDistSq = dSq
		}
		if (vy[i] > py) != (vy[j] > py) && (px < (vx[j]-vx[i])*(py-vy[i])/(vy[j]-vy[i])+vx[i]) {
			inside = !inside
		}
		j = i
	}
	if inside {
		return -math.Sqrt(minDistSq)
	}
	return math.Sqrt(minDistSq)
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func clamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func buildICO(sizes []int, pngs [][]byte) []byte {
	var buf bytes.Buffer
	// ICONDIR header: Reserved(0), Type(1 = ICO), Count
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(sizes)))

	offset := uint32(6 + 16*len(sizes))
	for i, sz := range sizes {
		w := uint8(sz)
		h := uint8(sz)
		if sz >= 256 {
			w, h = 0, 0
		}
		buf.WriteByte(w)
		buf.WriteByte(h)
		buf.WriteByte(0) // ColorCount
		buf.WriteByte(0) // Reserved
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))  // Planes
		_ = binary.Write(&buf, binary.LittleEndian, uint16(32)) // BitCount
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(pngs[i])))
		_ = binary.Write(&buf, binary.LittleEndian, offset)
		offset += uint32(len(pngs[i]))
	}
	for _, p := range pngs {
		buf.Write(p)
	}
	return buf.Bytes()
}

// buildWindowsAMD64Syso builds a valid x86_64 COFF object (.syso) containing a .rsrc section
// with RT_ICON (3) entries 1..N and RT_GROUP_ICON (14) entry 1 so Go's internal PE linker
// embeds the application icon directly into gleam-ide.exe without needing gcc or windres!
func buildWindowsAMD64Syso(sizes []int, pngs [][]byte) []byte {
	n := len(sizes)

	// Build GRPICONDIR payload for RT_GROUP_ICON #1
	var grp bytes.Buffer
	_ = binary.Write(&grp, binary.LittleEndian, uint16(0))
	_ = binary.Write(&grp, binary.LittleEndian, uint16(1))
	_ = binary.Write(&grp, binary.LittleEndian, uint16(n))
	for i, sz := range sizes {
		w, h := uint8(sz), uint8(sz)
		if sz >= 256 {
			w, h = 0, 0
		}
		grp.WriteByte(w)
		grp.WriteByte(h)
		grp.WriteByte(0)
		grp.WriteByte(0)
		_ = binary.Write(&grp, binary.LittleEndian, uint16(1))
		_ = binary.Write(&grp, binary.LittleEndian, uint16(32))
		_ = binary.Write(&grp, binary.LittleEndian, uint32(len(pngs[i])))
		_ = binary.Write(&grp, binary.LittleEndian, uint16(i+1)) // nID = 1..N
	}
	grpBytes := grp.Bytes()

	// Layout of .rsrc section:
	// 1. Root Dir (16) + 2 entries (RT_ICON=3, RT_GROUP_ICON=14) (16) = 32 bytes (off 0)
	// 2. RT_ICON Dir (16) + N entries (8*N)                            (off 32)
	// 3. RT_GROUP_ICON Dir (16) + 1 entry (8) = 24 bytes               (off 32 + 16 + 8*N)
	// 4. (N + 1) Language Dirs, each 16 + 8 = 24 bytes
	// 5. (N + 1) IMAGE_RESOURCE_DATA_ENTRY structs, each 16 bytes
	// 6. Raw icon payloads (8-byte aligned)

	offIconDir := uint32(32)
	offGroupDir := offIconDir + uint32(16+8*n)
	offLangDirs := offGroupDir + 24
	totalItems := n + 1 // items 0..n-1 = RT_ICON 1..n, item n = RT_GROUP_ICON 1
	offDataEntries := offLangDirs + uint32(totalItems*24)
	offPayloads := align8(offDataEntries + uint32(totalItems*16))

	var rsrc bytes.Buffer
	writeDirHeader := func(idCount uint16) {
		_ = binary.Write(&rsrc, binary.LittleEndian, uint32(0)) // Characteristics
		_ = binary.Write(&rsrc, binary.LittleEndian, uint32(0)) // TimeDateStamp
		_ = binary.Write(&rsrc, binary.LittleEndian, uint16(0)) // MajorVersion
		_ = binary.Write(&rsrc, binary.LittleEndian, uint16(0)) // MinorVersion
		_ = binary.Write(&rsrc, binary.LittleEndian, uint16(0)) // NumberOfNamedEntries
		_ = binary.Write(&rsrc, binary.LittleEndian, idCount)   // NumberOfIdEntries
	}
	writeDirEntry := func(id uint32, offset uint32, isSubdir bool) {
		_ = binary.Write(&rsrc, binary.LittleEndian, id)
		if isSubdir {
			offset |= 0x80000000
		}
		_ = binary.Write(&rsrc, binary.LittleEndian, offset)
	}

	// 1. Root Dir: RT_ICON (3) and RT_GROUP_ICON (14)
	writeDirHeader(2)
	writeDirEntry(3, offIconDir, true)
	writeDirEntry(14, offGroupDir, true)

	// 2. RT_ICON Dir (IDs 1..N)
	writeDirHeader(uint16(n))
	for i := 0; i < n; i++ {
		writeDirEntry(uint32(i+1), offLangDirs+uint32(i*24), true)
	}

	// 3. RT_GROUP_ICON Dir (ID 1)
	writeDirHeader(1)
	writeDirEntry(1, offLangDirs+uint32(n*24), true)

	// 4. Language Dirs (lang 0x0409 -> DataEntry i)
	for i := 0; i < totalItems; i++ {
		writeDirHeader(1)
		writeDirEntry(0x0409, offDataEntries+uint32(i*16), false)
	}

	// Prepare payloads and track relocation offsets
	allPayloads := make([][]byte, totalItems)
	copy(allPayloads, pngs)
	allPayloads[n] = grpBytes

	payloadOffsets := make([]uint32, totalItems)
	curPayOff := offPayloads
	for i, p := range allPayloads {
		payloadOffsets[i] = curPayOff
		curPayOff = align8(curPayOff + uint32(len(p)))
	}

	relocVAs := make([]uint32, totalItems)
	// 5. IMAGE_RESOURCE_DATA_ENTRY (OffsetToData, Size, CodePage, Reserved)
	for i, p := range allPayloads {
		relocVAs[i] = uint32(rsrc.Len())
		_ = binary.Write(&rsrc, binary.LittleEndian, payloadOffsets[i])
		_ = binary.Write(&rsrc, binary.LittleEndian, uint32(len(p)))
		_ = binary.Write(&rsrc, binary.LittleEndian, uint32(0))
		_ = binary.Write(&rsrc, binary.LittleEndian, uint32(0))
	}

	// Pad up to offPayloads and write payloads
	for uint32(rsrc.Len()) < offPayloads {
		rsrc.WriteByte(0)
	}
	for i, p := range allPayloads {
		for uint32(rsrc.Len()) < payloadOffsets[i] {
			rsrc.WriteByte(0)
		}
		rsrc.Write(p)
	}
	for rsrc.Len()%8 != 0 {
		rsrc.WriteByte(0)
	}
	rsrcData := rsrc.Bytes()

	// Assemble COFF Object File (Machine = AMD64 = 0x8664)
	// FileHeader (20 bytes) + 1 SectionHeader (40 bytes) = 60 bytes
	rawPtr := uint32(60)
	relocPtr := rawPtr + uint32(len(rsrcData))
	symPtr := relocPtr + uint32(totalItems*10)

	var coff bytes.Buffer
	// COFF File Header (20 bytes)
	_ = binary.Write(&coff, binary.LittleEndian, uint16(0x8664)) // IMAGE_FILE_MACHINE_AMD64
	_ = binary.Write(&coff, binary.LittleEndian, uint16(1))      // NumberOfSections
	_ = binary.Write(&coff, binary.LittleEndian, uint32(0))      // TimeDateStamp
	_ = binary.Write(&coff, binary.LittleEndian, symPtr)         // PointerToSymbolTable
	_ = binary.Write(&coff, binary.LittleEndian, uint32(1))      // NumberOfSymbols
	_ = binary.Write(&coff, binary.LittleEndian, uint16(0))      // SizeOfOptionalHeader
	_ = binary.Write(&coff, binary.LittleEndian, uint16(0))      // Characteristics

	// COFF Section Header (40 bytes)
	var secName [8]byte
	copy(secName[:], ".rsrc")
	coff.Write(secName[:])
	_ = binary.Write(&coff, binary.LittleEndian, uint32(0))              // VirtualSize
	_ = binary.Write(&coff, binary.LittleEndian, uint32(0))              // VirtualAddress
	_ = binary.Write(&coff, binary.LittleEndian, uint32(len(rsrcData)))  // SizeOfRawData
	_ = binary.Write(&coff, binary.LittleEndian, rawPtr)                 // PointerToRawData
	_ = binary.Write(&coff, binary.LittleEndian, relocPtr)               // PointerToRelocations
	_ = binary.Write(&coff, binary.LittleEndian, uint32(0))              // PointerToLinenumbers
	_ = binary.Write(&coff, binary.LittleEndian, uint16(totalItems))     // NumberOfRelocations
	_ = binary.Write(&coff, binary.LittleEndian, uint16(0))              // NumberOfLinenumbers
	_ = binary.Write(&coff, binary.LittleEndian, uint32(0x40000040))     // IMAGE_SCN_CNT_INITIALIZED_DATA | IMAGE_SCN_MEM_READ

	// Section Data
	coff.Write(rsrcData)

	// COFF Relocations (10 bytes each: VirtualAddress(4), SymbolTableIndex(4), Type(2))
	for _, va := range relocVAs {
		_ = binary.Write(&coff, binary.LittleEndian, va)
		_ = binary.Write(&coff, binary.LittleEndian, uint32(0))      // symbol 0 (.rsrc)
		_ = binary.Write(&coff, binary.LittleEndian, uint16(0x0003)) // IMAGE_REL_AMD64_ADDR32NB
	}

	// COFF Symbol Table (18 bytes for 1 symbol) + Empty String Table (4 bytes)
	coff.Write(secName[:])                                  // Name = ".rsrc\0\0\0"
	_ = binary.Write(&coff, binary.LittleEndian, uint32(0)) // Value = 0
	_ = binary.Write(&coff, binary.LittleEndian, int16(1))  // SectionNumber = 1
	_ = binary.Write(&coff, binary.LittleEndian, uint16(0)) // Type = 0
	coff.WriteByte(3)                                       // StorageClass = IMAGE_SYM_CLASS_STATIC
	coff.WriteByte(0)                                       // NumberOfAuxSymbols = 0
	_ = binary.Write(&coff, binary.LittleEndian, uint32(4)) // StringTable size = 4

	return coff.Bytes()
}

func align8(v uint32) uint32 {
	if r := v % 8; r != 0 {
		return v + (8 - r)
	}
	return v
}

func buildSVG() string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256" width="256" height="256">
  <defs>
    <linearGradient id="bg" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0%" stop-color="#272932"/>
      <stop offset="100%" stop-color="#18191f"/>
    </linearGradient>
    <linearGradient id="lucy" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%" stop-color="#ffd4f9"/>
      <stop offset="55%" stop-color="#ffaff3"/>
      <stop offset="100%" stop-color="#ec82d8"/>
    </linearGradient>
  </defs>
  <rect x="12" y="12" width="232" height="232" rx="52" fill="url(#bg)" stroke="#3e4352" stroke-width="6"/>
  <!-- Code IDE Brackets < and > -->
  <polyline points="58,86 28,126 58,166" fill="none" stroke="#4fc1ff" stroke-width="15" stroke-linecap="round" stroke-linejoin="round"/>
  <polyline points="198,86 228,126 198,166" fill="none" stroke="#5cc9f5" stroke-width="15" stroke-linecap="round" stroke-linejoin="round"/>
  <!-- Gleam Lucy 5-Pointed Tilted Star -->
  <g transform="translate(128,126) rotate(-11)">
    <path d="M0,-74 L21,-26 L73,-21 L34,14 L45,65 L0,39 L-45,65 L-34,14 L-73,-21 L-21,-26 Z"
          fill="url(#lucy)" stroke="#ffaff3" stroke-width="10" stroke-linejoin="round"/>
    <ellipse cx="-16" cy="2" rx="6.5" ry="9.5" fill="#1e1e24"/>
    <ellipse cx="16" cy="2" rx="6.5" ry="9.5" fill="#1e1e24"/>
  </g>
  <!-- Dual-Target BEAM & JS Bottom Bar -->
  <rect x="64" y="214" width="58" height="8" rx="4" fill="#b180d7"/>
  <rect x="134" y="214" width="58" height="8" rx="4" fill="#dbb968"/>
</svg>
`
}

func buildManifest() string {
	return `{
  "name": "Gleam Studio IDE",
  "short_name": "Gleam IDE",
  "description": "High-Performance Gleam IDE (BEAM & JavaScript Dual-Target)",
  "start_url": "/",
  "display": "standalone",
  "background_color": "#1e1e1e",
  "theme_color": "#1f1f1f",
  "icons": [
    { "src": "/favicon.ico", "sizes": "16x16 32x32 48x48 64x64 256x256", "type": "image/x-icon" },
    { "src": "/icon-32.png", "sizes": "32x32", "type": "image/png" },
    { "src": "/icon-48.png", "sizes": "48x48", "type": "image/png" },
    { "src": "/icon-192.png", "sizes": "192x192", "type": "image/png", "purpose": "any" },
    { "src": "/icon-256.png", "sizes": "256x256", "type": "image/png", "purpose": "any" },
    { "src": "/icon.svg", "sizes": "any", "type": "image/svg+xml" }
  ]
}
`
}
