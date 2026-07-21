package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"

	flag "github.com/spf13/pflag"
	"golang.org/x/image/draw"
)

const (
	aesKeyHex = "AB01B9D8E1622B08AFBAD84DBFC2A55D"

	rawJPEGOffset  = 76 // 16 (header) + 1 (sep=0x00) + 59 (skipped by out2jpg)
	lzssDataOffset = 20 // 16 (header) + 1 (sep) + 3 (consumed by out2jpg)
	lzssJPEGOffset = 60 // bytes to skip from start of LZSS output buffer

	widescreenWidth  = 854
	widescreenHeight = 480

	lzssMaxOutput = 64 << 20
)

var version = "dev"

func versionString() string {
	if version != "dev" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return version
}

var aesKey []byte

func init() {
	var err error
	aesKey, err = hex.DecodeString(aesKeyHex)
	if err != nil {
		panic(err)
	}
}

func decryptAESCBC(data []byte) ([]byte, error) {
	if len(data) < 32 || len(data)%16 != 0 {
		return nil, fmt.Errorf("invalid data length %d", len(data))
	}
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, err
	}
	dst := make([]byte, len(data)-16)
	cipher.NewCBCDecrypter(block, data[:16]).CryptBlocks(dst, data[16:])
	return dst, nil
}

func lzssDecompress(data []byte) []byte {
	out := make([]byte, 0, len(data)*3)
	pos := 0
	n := len(data)
	for pos < n {
		if len(out) > lzssMaxOutput {
			return out
		}
		ctrl := data[pos]
		pos++
		for bit := 7; bit >= 0; bit-- {
			if pos >= n {
				break
			}
			if ctrl&(1<<uint(bit)) != 0 {
				if pos+1 >= n {
					break
				}
				b1 := int(data[pos])
				pos++
				b2 := int(data[pos])
				pos++
				var length, distance int
				if b1&0xf0 != 0 {
					length = (b1 >> 4) + 1
					distance = (((b1 & 0x0f) << 8) | b2) + 1
				} else {
					if pos >= n {
						break
					}
					b3 := int(data[pos])
					pos++
					// Note: use + not | — operator precedence would corrupt the length
					length = 0x11 + ((b1 & 0x0f) << 4) + (b2 >> 4)
					distance = (((b2 & 0x0f) << 8) | b3) + 1
				}
				src := len(out) - distance
				if src < 0 {
					break
				}
				for i := 0; i < length; i++ {
					out = append(out, out[src+i])
				}
			} else {
				out = append(out, data[pos])
				pos++
			}
		}
	}
	return out
}

type decodeResult struct {
	jpeg       []byte
	widescreen bool
}

func decodeFile(decrypted []byte) (decodeResult, error) {
	if len(decrypted) < 20 {
		return decodeResult{}, fmt.Errorf("decrypted data too short (%d bytes)", len(decrypted))
	}

	// The widescreen flag sits 8 bytes before the JPEG start in both the raw and LZSS paths
	const wsOffset = 8

	sep := decrypted[16]
	if sep == 0x00 {
		if len(decrypted) <= rawJPEGOffset {
			return decodeResult{}, fmt.Errorf("data too short for raw JPEG")
		}
		widescreen := decrypted[rawJPEGOffset-wsOffset] != 0
		return decodeResult{jpeg: decrypted[rawJPEGOffset:], widescreen: widescreen}, nil
	}

	decompressed := lzssDecompress(decrypted[lzssDataOffset:])
	if len(decompressed) <= lzssJPEGOffset {
		return decodeResult{}, fmt.Errorf("decompressed data too short (%d bytes)", len(decompressed))
	}
	widescreen := decompressed[lzssJPEGOffset-wsOffset] != 0
	return decodeResult{jpeg: decompressed[lzssJPEGOffset:], widescreen: widescreen}, nil
}

// repairJPEG fixes missing 0xFF byte-stuffing in the entropy-coded scan data.
// Some JPEG encoders (including the Wii's) occasionally emit raw 0xFF bytes in
// the scan stream without the mandatory 0x00 stuffing byte. Go's strict decoder
// rejects these. We repair them before decoding.
func repairJPEG(jpegData []byte) []byte {
	sosIdx := bytes.Index(jpegData, []byte{0xff, 0xda})
	if sosIdx < 0 || sosIdx+3 >= len(jpegData) {
		return jpegData
	}
	// Skip the SOS segment header: marker(2) + length(2) + length_value bytes
	sosLen := int(jpegData[sosIdx+2])<<8 | int(jpegData[sosIdx+3])
	scanStart := sosIdx + 2 + sosLen
	if scanStart >= len(jpegData) {
		return jpegData
	}

	scan := jpegData[scanStart:]
	fixed := make([]byte, 0, len(jpegData)+len(scan)/64)
	fixed = append(fixed, jpegData[:scanStart]...)
	for i := 0; i < len(scan); i++ {
		fixed = append(fixed, scan[i])
		if scan[i] == 0xff && i+1 < len(scan) {
			next := scan[i+1]
			// Valid after 0xFF in scan data: 0x00 (stuffed), 0xD0-0xD7 (RST), 0xD9 (EOI)
			isValid := next == 0x00 || (next >= 0xd0 && next <= 0xd7) || next == 0xd9
			if !isValid {
				fixed = append(fixed, 0x00) // insert missing stuffing byte
			}
		}
	}
	return fixed
}

// stretchWidescreenResult carries the output bytes and whether the stretch was applied.
type stretchWidescreenResult struct {
	data      []byte
	stretched bool
}

func stretchWidescreen(jpegData []byte) stretchWidescreenResult {
	img, err := jpeg.Decode(bytes.NewReader(jpegData))
	if err != nil {
		repaired := repairJPEG(jpegData)
		img, err = jpeg.Decode(bytes.NewReader(repaired))
		if err != nil {
			// Go's strict decoder can't handle this JPEG even after repair.
			// Fall back to the repaired 640×480 JPEG for lenient decoders.
			return stretchWidescreenResult{data: repaired, stretched: false}
		}
	}

	dst := image.NewRGBA(image.Rect(0, 0, widescreenWidth, widescreenHeight))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 95}); err != nil {
		return stretchWidescreenResult{data: jpegData, stretched: false}
	}
	return stretchWidescreenResult{data: buf.Bytes(), stretched: true}
}

func convertFile(inputPath, outputDir string) error {
	data, err := os.ReadFile(inputPath)
	if err != nil {
		return fmt.Errorf("read: %w", err)
	}
	decrypted, err := decryptAESCBC(data)
	if err != nil {
		return fmt.Errorf("decrypt: %w", err)
	}

	result, err := decodeFile(decrypted)
	if err != nil {
		return fmt.Errorf("decode: %w", err)
	}

	if len(result.jpeg) < 2 || result.jpeg[0] != 0xff || result.jpeg[1] != 0xd8 {
		return fmt.Errorf("not a valid JPEG (missing SOI marker)")
	}

	outJPEG := result.jpeg
	ratio := "4:3"
	if result.widescreen {
		sr := stretchWidescreen(result.jpeg)
		outJPEG = sr.data
		if sr.stretched {
			ratio = "16:9"
		} else {
			ratio = "16:9 (stretch skipped: non-standard JPEG)"
		}
	}

	base := strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath))
	outPath := filepath.Join(outputDir, base+".jpg")

	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}
	if err := os.WriteFile(outPath, outJPEG, 0o644); err != nil {
		return fmt.Errorf("write: %w", err)
	}

	fmt.Printf("OK  %-40s -> %s  [%s]\n", filepath.Base(inputPath), outPath, ratio)
	return nil
}

func collectInputs(args []string) ([]string, error) {
	var files []string
	for _, arg := range args {
		info, err := os.Stat(arg)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			files = append(files, arg)
			continue
		}
		entries, err := os.ReadDir(arg)
		if err != nil {
			return nil, err
		}
		found := false
		for _, e := range entries {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".bin") {
				files = append(files, filepath.Join(arg, e.Name()))
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("no .bin files in directory %s", arg)
		}
	}
	return files, nil
}

func main() {
	outputDir := flag.StringP("output", "o", "", "output directory (default: same as input file)")
	showVersion := flag.BoolP("version", "V", false, "print version and exit")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: brawl-screenshot-converter [-o dir] <file.bin|directory> ...\n\n")
		fmt.Fprintf(os.Stderr, "Converts Super Smash Bros. Brawl screenshot .bin files to JPEG.\n")
		fmt.Fprintf(os.Stderr, "Directories are scanned for .bin files.\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *showVersion {
		fmt.Println("brawl-screenshot-converter", versionString())
		return
	}

	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(1)
	}

	files, err := collectInputs(flag.Args())
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR %v\n", err)
		os.Exit(1)
	}

	var failed atomic.Int64
	var wg sync.WaitGroup
	sem := make(chan struct{}, runtime.GOMAXPROCS(0))

	for _, f := range files {
		dir := *outputDir
		if dir == "" {
			dir = filepath.Dir(f)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if err := convertFile(f, dir); err != nil {
				fmt.Fprintf(os.Stderr, "ERROR %s: %v\n", filepath.Base(f), err)
				failed.Add(1)
			}
		}()
	}
	wg.Wait()

	if n := failed.Load(); n > 0 {
		fmt.Fprintf(os.Stderr, "%d file(s) failed\n", n)
		os.Exit(1)
	}
}
