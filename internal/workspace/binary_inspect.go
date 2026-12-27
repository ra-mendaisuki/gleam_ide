package workspace

import (
	"crypto/sha256"
	"debug/pe"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// FileKind categorizes files so the IDE opens the appropriate viewer/editor without freezing.
type FileKind string

const (
	FileKindText      FileKind = "text"
	FileKindCSV       FileKind = "csv"
	FileKindJSON      FileKind = "json"
	FileKindPDF       FileKind = "pdf"
	FileKindImage     FileKind = "image"
	FileKindBinary    FileKind = "binary"
	FileKindLargeText FileKind = "large_text"
)

// PEInfo summarizes Windows Portable Executable (.exe / .dll / .syso) headers.
type PEInfo struct {
	IsPE         bool     `json:"isPe"`
	Architecture string   `json:"architecture"`
	Subsystem    string   `json:"subsystem"`
	Sections     []string `json:"sections"`
	EntryPoint   string   `json:"entryPoint,omitempty"`
}

// FileReadResult is returned by InspectAndReadFile with safe size & binary guards.
type FileReadResult struct {
	Path      string   `json:"path"`
	Kind      FileKind `json:"kind"`
	Size      int64    `json:"size"`
	Ext       string   `json:"ext"`
	MimeType  string   `json:"mimeType"`
	Content   string   `json:"content"`
	Truncated bool     `json:"truncated,omitempty"`
	SHA256    string   `json:"sha256,omitempty"`
	PDFPages  int      `json:"pdfPages,omitempty"`
	PE        *PEInfo  `json:"pe,omitempty"`
}

// HexSlice represents a paginated window of raw bytes for the built-in Hex Editor.
type HexSlice struct {
	Path      string `json:"path"`
	TotalSize int64  `json:"totalSize"`
	Offset    int64  `json:"offset"`
	Length    int    `json:"length"`
	Bytes     []int  `json:"bytes"` // 0..255 array for fast JSON consumption in JS
}

// HexBytePatch represents a single byte modification at an exact file offset.
type HexBytePatch struct {
	Offset int64 `json:"offset"`
	Value  int   `json:"value"` // 0..255
}

const maxSafeEditorTextBytes = 1024 * 1024 // 1 MB max direct text buffer; larger opens safely truncated or hex

// InspectAndReadFile safely classifies any file on disk without loading large binaries into string buffers.
func (m *Manager) InspectAndReadFile(rel string) (*FileReadResult, error) {
	full, err := m.SafePath(rel)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(full)
	if err != nil {
		if virt := m.ResolveVirtualPackageFile(rel); virt != "" {
			f, err = os.Open(virt)
		}
		if err != nil {
			return nil, err
		}
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("'%s' is a directory", rel)
	}

	ext := strings.ToLower(filepath.Ext(info.Name()))
	res := &FileReadResult{
		Path:     filepath.ToSlash(rel),
		Size:     info.Size(),
		Ext:      ext,
		MimeType: guessMimeType(ext),
	}

	// Read first 4096 bytes header probe
	header := make([]byte, 4096)
	n, _ := f.Read(header)
	header = header[:n]

	// 1. PDF Detection (by extension or %PDF- magic header)
	if ext == ".pdf" || (len(header) >= 5 && string(header[:5]) == "%PDF-") {
		res.Kind = FileKindPDF
		res.MimeType = "application/pdf"
		res.PDFPages = estimatePDFPageCount(f, info.Size())
		return res, nil
	}

	// 2. Image Detection
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".ico":
		res.Kind = FileKindImage
		return res, nil
	}

	// 3. Explicit Binary / Executable Extensions or Null-Byte Binary Detection
	if IsKnownBinaryExt(ext) || isBinaryBuffer(header) {
		res.Kind = FileKindBinary
		res.MimeType = "application/octet-stream"
		res.SHA256 = computePartialOrFullSHA256(full, info.Size())
		if (len(header) >= 2 && header[0] == 'M' && header[1] == 'Z') || ext == ".exe" || ext == ".dll" || ext == ".syso" {
			res.PE = inspectPEHeader(full)
		}
		return res, nil
	}

	// 4. CSV / TSV Detection
	if ext == ".csv" || ext == ".tsv" {
		res.Kind = FileKindCSV
	} else if ext == ".json" || ext == ".webmanifest" {
		res.Kind = FileKindJSON
	} else {
		res.Kind = FileKindText
	}

	// 5. Large Text File Guard (> 1 MB never freezes UI!)
	if info.Size() > maxSafeEditorTextBytes {
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		buf := make([]byte, maxSafeEditorTextBytes)
		rn, _ := io.ReadFull(f, buf)
		if res.Kind == FileKindText {
			res.Kind = FileKindLargeText
		}
		res.Content = string(buf[:rn])
		res.Truncated = true
		return res, nil
	}

	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	allBytes, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	// Secondary check in case null bytes appeared past byte 4096
	if isBinaryBuffer(allBytes) {
		res.Kind = FileKindBinary
		res.MimeType = "application/octet-stream"
		res.SHA256 = computePartialOrFullSHA256(full, info.Size())
		return res, nil
	}

	res.Content = string(allBytes)
	return res, nil
}

// ReadHexSlice reads at most `length` bytes (capped at 16384) starting at `offset` in O(1) time.
func (m *Manager) ReadHexSlice(rel string, offset int64, length int) (*HexSlice, error) {
	full, err := m.SafePath(rel)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(full)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	total := info.Size()
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	if length <= 0 {
		length = 4096
	}
	if length > 16384 {
		length = 16384
	}
	rem := total - offset
	if int64(length) > rem {
		length = int(rem)
	}

	buf := make([]byte, length)
	n := 0
	if length > 0 {
		n, _ = f.ReadAt(buf, offset)
	}
	ints := make([]int, n)
	for i := 0; i < n; i++ {
		ints[i] = int(buf[i])
	}
	return &HexSlice{
		Path:      filepath.ToSlash(rel),
		TotalSize: total,
		Offset:    offset,
		Length:    n,
		Bytes:     ints,
	}, nil
}

// ApplyHexPatches writes surgical byte patches in-place using WriteAt without loading the whole file.
func (m *Manager) ApplyHexPatches(rel string, patches []HexBytePatch) error {
	if len(patches) == 0 {
		return nil
	}
	full, err := m.SafePath(rel)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(full, os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("ファイルを書き込みモードで開けませんでした (実行中またはロック中の可能性があります): %v", err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return err
	}
	size := info.Size()

	for _, p := range patches {
		if p.Offset < 0 || p.Offset > size {
			return fmt.Errorf("offset 0x%X is out of bounds (size %d)", p.Offset, size)
		}
		if p.Value < 0 || p.Value > 255 {
			return fmt.Errorf("invalid byte value %d at offset 0x%X", p.Value, p.Offset)
		}
		if _, err := f.WriteAt([]byte{byte(p.Value)}, p.Offset); err != nil {
			return err
		}
		if p.Offset == size {
			size++
		}
	}
	return nil
}

func inspectPEHeader(fullPath string) *PEInfo {
	pf, err := pe.Open(fullPath)
	if err != nil {
		return nil
	}
	defer pf.Close()

	info := &PEInfo{IsPE: true}
	switch pf.Machine {
	case pe.IMAGE_FILE_MACHINE_AMD64:
		info.Architecture = "x86_64 (AMD64 / 64-bit)"
	case pe.IMAGE_FILE_MACHINE_ARM64:
		info.Architecture = "ARM64 (64-bit)"
	case pe.IMAGE_FILE_MACHINE_I386:
		info.Architecture = "x86 (i388 / 32-bit)"
	default:
		info.Architecture = fmt.Sprintf("Machine 0x%X", pf.Machine)
	}

	switch opt := pf.OptionalHeader.(type) {
	case *pe.OptionalHeader64:
		info.Subsystem = formatPESubsystem(opt.Subsystem)
		info.EntryPoint = fmt.Sprintf("0x%08X", opt.AddressOfEntryPoint)
	case *pe.OptionalHeader32:
		info.Subsystem = formatPESubsystem(opt.Subsystem)
		info.EntryPoint = fmt.Sprintf("0x%08X", opt.AddressOfEntryPoint)
	default:
		info.Subsystem = "COFF Object (.syso / .obj)"
	}

	for _, sec := range pf.Sections {
		info.Sections = append(info.Sections, fmt.Sprintf("%s (%d B)", sec.Name, sec.Size))
	}
	return info
}

func formatPESubsystem(sub uint16) string {
	switch sub {
	case 2:
		return "Windows GUI Application (WINDOWS_GUI)"
	case 3:
		return "Windows Console Application (WINDOWS_CUI)"
	case 1:
		return "Native Windows Driver / System"
	default:
		return fmt.Sprintf("Subsystem %d", sub)
	}
}

func computePartialOrFullSHA256(fullPath string, size int64) string {
	// Hash up to 32 MB for instant responsiveness even on huge binaries
	f, err := os.Open(fullPath)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	limit := size
	if limit > 32*1024*1024 {
		limit = 32 * 1024 * 1024
	}
	_, _ = io.CopyN(h, f, limit)
	sum := hex.EncodeToString(h.Sum(nil))
	if size > limit {
		return sum[:24] + "... (partial)"
	}
	return sum
}

func estimatePDFPageCount(f *os.File, size int64) int {
	limit := size
	if limit > 4*1024*1024 {
		limit = 4 * 1024 * 1024
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return 0
	}
	buf := make([]byte, limit)
	n, _ := f.Read(buf)
	raw := string(buf[:n])
	// Count "/Type /Page" occurrences excluding "/Type /Pages"
	count := 0
	idx := 0
	for {
		pos := strings.Index(raw[idx:], "/Type")
		if pos < 0 {
			break
		}
		idx += pos + 5
		rem := strings.TrimLeft(raw[idx:], " \t\r\n")
		if strings.HasPrefix(rem, "/Page") && !strings.HasPrefix(rem, "/Pages") {
			count++
		}
	}
	return count
}

func guessMimeType(ext string) string {
	switch ext {
	case ".pdf":
		return "application/pdf"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".ico":
		return "image/x-icon"
	case ".json", ".webmanifest":
		return "application/json; charset=utf-8"
	case ".csv":
		return "text/csv; charset=utf-8"
	case ".tsv":
		return "text/tab-separated-values; charset=utf-8"
	default:
		return "text/plain; charset=utf-8"
	}
}

// IsKnownBinaryExt returns true for binary, archive, image, PDF, or executable extensions.
func IsKnownBinaryExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".exe", ".dll", ".syso", ".sys", ".obj", ".o", ".a", ".lib", ".so", ".dylib",
		".beam", ".wasm", ".zip", ".gz", ".tar", ".7z", ".rar", ".db", ".sqlite", ".bin", ".dat", ".class", ".pyc":
		return true
	}
	return false
}

// DuplicateFile copies any text or binary file safely via streaming io.Copy.
func (m *Manager) DuplicateFile(rel string) (string, error) {
	srcFull, err := m.SafePath(rel)
	if err != nil {
		return "", err
	}
	srcFile, err := os.Open(srcFull)
	if err != nil {
		return "", err
	}
	defer srcFile.Close()

	info, err := srcFile.Stat()
	if err != nil || info.IsDir() {
		return "", fmt.Errorf("cannot duplicate directory '%s'", rel)
	}

	ext := filepath.Ext(rel)
	base := strings.TrimSuffix(rel, ext)
	dupRel := filepath.ToSlash(base + "_copy" + ext)
	dstFull, err := m.SafePath(dupRel)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(dstFull), 0755); err != nil {
		return "", err
	}
	dstFile, err := os.OpenFile(dstFull, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return "", err
	}
	defer dstFile.Close()

	if _, err := io.Copy(dstFile, srcFile); err != nil {
		return "", err
	}
	return dupRel, nil
}
