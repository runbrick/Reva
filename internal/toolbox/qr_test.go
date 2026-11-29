package toolbox

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"strings"
	"testing"
)

func TestQRCodeRoundTripDecodeAndVerify(t *testing.T) {
	cases := []struct {
		name  string
		input string
		level QRLevel
	}{
		{"numeric_short", "7", QRMedium},
		{"numeric_two", "42", QRLow},
		{"numeric_long", "012345678901234567890123456789012345678901", QRHigh},
		{"alphanumeric_even", "HELLO WORLD", QRMedium},
		{"alphanumeric_odd", "HTTPS://REVA.DEV/API:8080", QRQuartile},
		{"url_byte", "https://example.test/users?id=42&lang=zh", QRMedium},
		{"utf8_chinese_emoji", "你好，Reva 工具箱二维码！🚀", QRHigh},
		{"version_7_plus", strings.Repeat("https://example.test/path?q=12345&", 6), QRQuartile},
		{"version_10_plus_16bit_count", strings.Repeat("a", 300), QRMedium},
		{"version_32_alignment", strings.Repeat("x", 1500), QRMedium},
		{"version_40_L_max", strings.Repeat("b", 2953), QRLow},
		{"version_40_H_max", strings.Repeat("c", 1273), QRHigh},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := Run(Job{Tool: QRCode, Input: tc.input, QRLevel: tc.level})
			if err != nil {
				t.Fatalf("Run(QRCode) error = %v", err)
			}
			if len(res.Image) == 0 || res.QRVersion < 1 || res.QRVersion > 40 || res.QRModules != 17+4*res.QRVersion {
				t.Fatalf("unexpected QR result metadata: len=%d v=%d size=%d", len(res.Image), res.QRVersion, res.QRModules)
			}
			wantDataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(res.Image)
			if res.Text != wantDataURL {
				t.Fatalf("data URL mismatch")
			}

			decoded, gotVersion, gotLevel := decodeAndVerifyQRPNG(t, res.Image)
			if gotVersion != res.QRVersion {
				t.Fatalf("decoded version = %d, want %d", gotVersion, res.QRVersion)
			}
			if gotLevel != tc.level {
				t.Fatalf("decoded level = %v, want %v", gotLevel, tc.level)
			}
			if decoded != tc.input {
				t.Fatalf("decoded payload = %q (len %d), want %q (len %d)", decoded, len(decoded), tc.input, len(tc.input))
			}

			// Data URL must also preview cleanly in the Image tool.
			preview, err := Run(Job{Tool: Image, Input: res.Text})
			if err != nil || !bytes.Equal(preview.Image, res.Image) {
				t.Fatalf("Image tool failed to accept QR data URL: err=%v", err)
			}
		})
	}
}

func TestQRCodeDefaultLevelAndAllLevels(t *testing.T) {
	input := "Reva API Client"
	var prevVersion int
	for _, level := range []QRLevel{QRLow, QRMedium, QRQuartile, QRHigh} {
		res, err := Run(Job{Tool: QRCode, Input: input, QRLevel: level})
		if err != nil {
			t.Fatalf("level %v failed: %v", level, err)
		}
		decoded, _, gotLevel := decodeAndVerifyQRPNG(t, res.Image)
		if decoded != input || gotLevel != level {
			t.Fatalf("level %v: got (%q, %v)", level, decoded, gotLevel)
		}
		if res.QRVersion < prevVersion {
			t.Fatalf("higher EC level shrank version: %d < %d", res.QRVersion, prevVersion)
		}
		prevVersion = res.QRVersion
	}

	// Zero-value QRLevel defaults to QRMedium.
	res, err := Run(Job{Tool: QRCode, Input: input})
	if err != nil {
		t.Fatal(err)
	}
	_, _, gotLevel := decodeAndVerifyQRPNG(t, res.Image)
	if gotLevel != QRMedium {
		t.Fatalf("default QRLevel = %v, want QRMedium", gotLevel)
	}
}

func TestQRCodeRejectsInvalidAndOversizedInputs(t *testing.T) {
	if res, err := Run(Job{Tool: QRCode, Input: ""}); err != ErrInput || len(res.Image) != 0 {
		t.Fatalf("empty input: res=%+v err=%v; want ErrInput", res, err)
	}
	if res, err := Run(Job{Tool: QRCode, Input: "ok", QRLevel: QRLevel(99)}); err != ErrInput || len(res.Image) != 0 {
		t.Fatalf("invalid level: res=%+v err=%v; want ErrInput", res, err)
	}
	if res, err := Run(Job{Tool: QRCode, Input: strings.Repeat("a", 2954), QRLevel: QRLow}); err != ErrLimit || len(res.Image) != 0 {
		t.Fatalf("oversized L: res=%+v err=%v; want ErrLimit", res, err)
	}
	if res, err := Run(Job{Tool: QRCode, Input: strings.Repeat("a", 1274), QRLevel: QRHigh}); err != ErrLimit || len(res.Image) != 0 {
		t.Fatalf("oversized H: res=%+v err=%v; want ErrLimit", res, err)
	}
}

func TestQRCodeGeometryMatchesRawCapacityAllVersions(t *testing.T) {
	for v := 1; v <= 40; v++ {
		size := 17 + 4*v
		code := &qrCode{
			version: v,
			size:    size,
			level:   QRMedium,
			modules: make([]bool, size*size),
			isFunc:  make([]bool, size*size),
		}
		code.drawFunctionPatterns()
		dataModules := 0
		for _, fn := range code.isFunc {
			if !fn {
				dataModules++
			}
		}
		if want := qrRawDataModules(v); dataModules != want {
			t.Fatalf("version %d: placed non-function modules = %d, qrRawDataModules = %d", v, dataModules, want)
		}
	}
}

// decodeAndVerifyQRPNG independently decodes a generated QR PNG, verifies
// quiet zone, structural patterns, BCH format/version bits, Reed-Solomon
// syndromes for every block, and decodes the payload back to UTF-8 text.
func decodeAndVerifyQRPNG(t *testing.T, pngBytes []byte) (string, int, QRLevel) {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("png.Decode: %v", err)
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w != h || w == 0 {
		t.Fatalf("QR image not square: %dx%d", w, h)
	}

	isDark := func(px, py int) bool {
		r, g, b, a := img.At(bounds.Min.X+px, bounds.Min.Y+py).RGBA()
		if a != 0xFFFF {
			t.Fatalf("non-opaque pixel at (%d,%d): a=%d", px, py, a)
		}
		return r == 0 && g == 0 && b == 0
	}

	// Find first dark pixel on top-left finder diagonal to deduce quiet zone and scale.
	firstDark := -1
	for i := 0; i < w; i++ {
		if isDark(i, i) {
			firstDark = i
			break
		}
	}
	if firstDark <= 0 || firstDark%4 != 0 {
		t.Fatalf("invalid quiet zone offset: %d", firstDark)
	}
	scale := firstDark / 4
	if w%scale != 0 {
		t.Fatalf("image width %d not divisible by scale %d", w, scale)
	}
	totalModules := w / scale
	size := totalModules - 8
	if (size-17)%4 != 0 {
		t.Fatalf("invalid QR module size %d", size)
	}
	version := (size - 17) / 4

	// Verify 4-module white quiet zone around the entire symbol.
	for y := 0; y < totalModules; y++ {
		for x := 0; x < totalModules; x++ {
			if x < 4 || x >= totalModules-4 || y < 4 || y >= totalModules-4 {
				if isDark(x*scale+scale/2, y*scale+scale/2) {
					t.Fatalf("dark pixel in quiet zone at module (%d,%d)", x, y)
				}
			}
		}
	}

	// Extract module grid and verify uniform pixels inside each module.
	mod := make([]bool, size*size)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			px0, py0 := (x+4)*scale, (y+4)*scale
			d := isDark(px0, py0)
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					if isDark(px0+dx, py0+dy) != d {
						t.Fatalf("non-uniform pixel inside module (%d,%d)", x, y)
					}
				}
			}
			mod[y*size+x] = d
		}
	}
	at := func(x, y int) bool { return mod[y*size+x] }

	// Verify dark module.
	if !at(8, size-8) {
		t.Fatalf("dark module (8, %d) is light", size-8)
	}

	// Read and verify both format information copies.
	var fmt1, fmt2 int
	for i := 0; i <= 5; i++ {
		fmt1 |= qrBoolInt(at(8, i)) << i
	}
	fmt1 |= qrBoolInt(at(8, 7)) << 6
	fmt1 |= qrBoolInt(at(8, 8)) << 7
	fmt1 |= qrBoolInt(at(7, 8)) << 8
	for i := 9; i < 15; i++ {
		fmt1 |= qrBoolInt(at(14-i, 8)) << i
	}
	for i := 0; i < 8; i++ {
		fmt2 |= qrBoolInt(at(size-1-i, 8)) << i
	}
	for i := 8; i < 15; i++ {
		fmt2 |= qrBoolInt(at(8, size-15+i)) << i
	}
	if fmt1 != fmt2 {
		t.Fatalf("format copies differ: %015b vs %015b", fmt1, fmt2)
	}
	unmaskedFmt := fmt1 ^ 0x5412
	if bchRemainder(unmaskedFmt, 0x537, 10) != 0 {
		t.Fatalf("format info fails BCH(15,5): %015b", unmaskedFmt)
	}
	ecBits := (unmaskedFmt >> 13) & 0x3
	mask := (unmaskedFmt >> 10) & 0x7

	var level QRLevel
	switch ecBits {
	case 1:
		level = QRLow
	case 0:
		level = QRMedium
	case 3:
		level = QRQuartile
	case 2:
		level = QRHigh
	}

	// For version >= 7, verify both version info blocks.
	if version >= 7 {
		var ver1, ver2 int
		for i := 0; i < 18; i++ {
			a := size - 11 + i%3
			b := i / 3
			ver1 |= qrBoolInt(at(a, b)) << i
			ver2 |= qrBoolInt(at(b, a)) << i
		}
		if ver1 != ver2 || bchRemainder(ver1, 0x1F25, 12) != 0 || (ver1>>12) != version {
			t.Fatalf("version info invalid: ver1=%018b ver2=%018b want v=%d", ver1, ver2, version)
		}
	}

	// Reconstruct function mask to read codewords in zigzag order and unmask.
	ref := &qrCode{
		version: version,
		size:    size,
		level:   level,
		modules: make([]bool, size*size),
		isFunc:  make([]bool, size*size),
	}
	ref.drawFunctionPatterns()
	ref.drawFormatBits(mask)
	for i, fn := range ref.isFunc {
		if fn && mod[i] != ref.modules[i] {
			t.Fatalf("function module mismatch at (%d,%d)", i%size, i/size)
		}
	}

	// Unmask non-function modules.
	unmasked := make([]bool, len(mod))
	copy(unmasked, mod)
	tmp := &qrCode{version: version, size: size, modules: unmasked, isFunc: ref.isFunc}
	tmp.applyMask(mask)

	// Read raw codewords in zigzag order.
	rawCWCount := qrRawDataModules(version) / 8
	rawCW := make([]byte, rawCWCount)
	bitIdx := 0
	upward := true
	for right := size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for step := 0; step < size; step++ {
			y := step
			if upward {
				y = size - 1 - step
			}
			for j := 0; j < 2; j++ {
				x := right - j
				idx := y*size + x
				if ref.isFunc[idx] {
					continue
				}
				if bitIdx < rawCWCount*8 {
					if unmasked[idx] {
						rawCW[bitIdx/8] |= 1 << (7 - bitIdx%8)
					}
					bitIdx++
				}
			}
		}
		upward = !upward
	}

	// Deinterleave blocks and verify Reed-Solomon syndromes.
	levelIdx, _ := level.tableIndex()
	numBlocks := qrNumBlocks[levelIdx][version]
	ecLen := qrECCPerBlock[levelIdx][version]
	numShort := numBlocks - rawCWCount%numBlocks
	shortDataLen := rawCWCount/numBlocks - ecLen
	maxDataLen := shortDataLen
	if numShort < numBlocks {
		maxDataLen++
	}

	dataBlocks := make([][]byte, numBlocks)
	ecBlocks := make([][]byte, numBlocks)
	for i := 0; i < numBlocks; i++ {
		n := shortDataLen
		if i >= numShort {
			n++
		}
		dataBlocks[i] = make([]byte, n)
		ecBlocks[i] = make([]byte, ecLen)
	}
	pos := 0
	for col := 0; col < maxDataLen; col++ {
		for b := 0; b < numBlocks; b++ {
			if col < len(dataBlocks[b]) {
				dataBlocks[b][col] = rawCW[pos]
				pos++
			}
		}
	}
	for col := 0; col < ecLen; col++ {
		for b := 0; b < numBlocks; b++ {
			ecBlocks[b][col] = rawCW[pos]
			pos++
		}
	}

	gen := qrRSGenerator(ecLen)
	var dataStream []byte
	for b := 0; b < numBlocks; b++ {
		wantEC := qrRSRemainder(dataBlocks[b], gen)
		if !bytes.Equal(wantEC, ecBlocks[b]) {
			t.Fatalf("block %d RS check failed", b)
		}
		// Also verify polynomial evaluation at every root alpha^0..alpha^(ecLen-1) is 0.
		full := append(append([]byte(nil), dataBlocks[b]...), ecBlocks[b]...)
		root := byte(1)
		for r := 0; r < ecLen; r++ {
			var eval byte
			for _, coeff := range full {
				eval = qrGFMul(eval, root) ^ coeff
			}
			if eval != 0 {
				t.Fatalf("block %d RS syndrome non-zero at root %d: %d", b, r, eval)
			}
			root = qrGFMul(root, 2)
		}
		dataStream = append(dataStream, dataBlocks[b]...)
	}

	// Decode bit stream payload.
	reader := &qrBitReader{data: dataStream}
	mode := qrMode(reader.readBits(4))
	count := int(reader.readBits(qrCharCountBits(mode, version)))
	var out strings.Builder
	switch mode {
	case qrModeNumeric:
		for rem := count; rem > 0; {
			n := min(3, rem)
			val := int(reader.readBits([4]int{0, 4, 7, 10}[n]))
			digits := make([]byte, n)
			for i := n - 1; i >= 0; i-- {
				digits[i] = byte('0' + val%10)
				val /= 10
			}
			out.Write(digits)
			rem -= n
		}
	case qrModeAlphanumeric:
		for rem := count; rem > 0; {
			if rem >= 2 {
				val := int(reader.readBits(11))
				out.WriteByte(qrAlphanumericChars[val/45])
				out.WriteByte(qrAlphanumericChars[val%45])
				rem -= 2
			} else {
				val := int(reader.readBits(6))
				out.WriteByte(qrAlphanumericChars[val])
				rem--
			}
		}
	case qrModeByte:
		for i := 0; i < count; i++ {
			out.WriteByte(byte(reader.readBits(8)))
		}
	default:
		t.Fatalf("unexpected mode %d", mode)
	}
	return out.String(), version, level
}

func bchRemainder(val, poly, deg int) int {
	for bit := 30; bit >= deg; bit-- {
		if (val>>bit)&1 != 0 {
			val ^= poly << (bit - deg)
		}
	}
	return val
}

type qrBitReader struct {
	data []byte
	pos  int
}

func (r *qrBitReader) readBits(count int) uint32 {
	var out uint32
	for i := 0; i < count; i++ {
		out <<= 1
		if (r.data[r.pos/8]>>(7-r.pos%8))&1 != 0 {
			out |= 1
		}
		r.pos++
	}
	return out
}

// Keep image imported for compile-time interface sanity when debugging tests.
var _ image.Image
