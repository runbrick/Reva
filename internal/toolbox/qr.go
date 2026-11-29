package toolbox

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
)

// QRLevel controls QR code Reed-Solomon error correction capacity.
// The zero value is QRMedium (15%), the standard default.
type QRLevel int

const (
	QRMedium QRLevel = iota
	QRLow
	QRQuartile
	QRHigh
)

func (level QRLevel) String() string {
	switch level {
	case QRLow:
		return "L (7%)"
	case QRMedium:
		return "M (15%)"
	case QRQuartile:
		return "Q (25%)"
	case QRHigh:
		return "H (30%)"
	default:
		return ""
	}
}

func (level QRLevel) tableIndex() (int, bool) {
	switch level {
	case QRLow:
		return 0, true
	case QRMedium:
		return 1, true
	case QRQuartile:
		return 2, true
	case QRHigh:
		return 3, true
	default:
		return 0, false
	}
}

func (level QRLevel) formatBits() int {
	switch level {
	case QRLow:
		return 1
	case QRMedium:
		return 0
	case QRQuartile:
		return 3
	case QRHigh:
		return 2
	default:
		return 0
	}
}

type qrMode uint8

const (
	qrModeNumeric      qrMode = 0x1
	qrModeAlphanumeric qrMode = 0x2
	qrModeByte         qrMode = 0x4
)

const qrAlphanumericChars = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ $%*+-./:"

// ISO/IEC 18004 Table 9: EC codewords per block and total number of blocks,
// indexed by [levelIndex: L, M, Q, H][version: 1..40].
var qrECCPerBlock = [4][41]int{
	{0, 7, 10, 15, 20, 26, 18, 20, 24, 30, 18, 20, 24, 26, 30, 22, 24, 28, 30, 28, 28, 28, 28, 30, 30, 26, 28, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30},
	{0, 10, 16, 26, 18, 24, 16, 18, 22, 22, 26, 30, 22, 22, 24, 24, 28, 28, 26, 26, 26, 26, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28},
	{0, 13, 22, 18, 26, 18, 24, 18, 22, 20, 24, 28, 26, 24, 20, 30, 24, 28, 28, 26, 30, 28, 30, 30, 30, 30, 28, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30},
	{0, 17, 28, 22, 16, 22, 28, 26, 26, 24, 28, 24, 28, 22, 24, 24, 30, 28, 28, 26, 28, 30, 24, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30},
}

var qrNumBlocks = [4][41]int{
	{0, 1, 1, 1, 1, 1, 2, 2, 2, 2, 4, 4, 4, 4, 4, 6, 6, 6, 6, 7, 8, 8, 9, 9, 10, 12, 12, 12, 13, 14, 15, 16, 17, 18, 19, 19, 20, 21, 22, 24, 25},
	{0, 1, 1, 1, 2, 2, 4, 4, 4, 5, 5, 5, 8, 9, 9, 10, 10, 11, 13, 14, 16, 17, 17, 18, 20, 21, 23, 25, 26, 28, 29, 31, 33, 35, 37, 38, 40, 43, 45, 47, 49},
	{0, 1, 1, 2, 2, 4, 4, 6, 6, 8, 8, 8, 10, 12, 16, 12, 17, 16, 18, 21, 20, 23, 23, 25, 27, 29, 34, 34, 35, 38, 40, 43, 45, 48, 51, 53, 56, 59, 62, 65, 68},
	{0, 1, 1, 2, 4, 4, 4, 5, 6, 8, 8, 11, 11, 16, 16, 18, 16, 19, 21, 25, 25, 25, 34, 30, 32, 35, 37, 40, 42, 45, 48, 51, 54, 57, 60, 63, 66, 70, 74, 77, 81},
}

type qrCode struct {
	version int
	size    int
	level   QRLevel
	modules []bool
	isFunc  []bool
}

func generateQR(input string, level QRLevel) (Result, error) {
	code, err := encodeQR(input, level)
	if err != nil {
		return Result{}, err
	}
	pngBytes, err := code.encodePNG()
	if err != nil {
		return Result{}, ErrInput
	}
	return Result{
		Text:      "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes),
		Image:     pngBytes,
		QRVersion: code.version,
		QRModules: code.size,
	}, nil
}

func encodeQR(input string, level QRLevel) (*qrCode, error) {
	if input == "" {
		return nil, ErrInput
	}
	levelIdx, ok := level.tableIndex()
	if !ok {
		return nil, ErrInput
	}
	mode := selectQRMode(input)
	payloadBits := qrPayloadBitLen(mode, input)

	version := 0
	for v := 1; v <= 40; v++ {
		totalBits := 4 + qrCharCountBits(mode, v) + payloadBits
		if totalBits <= qrDataCodewords(v, levelIdx)*8 {
			version = v
			break
		}
	}
	if version == 0 {
		return nil, ErrLimit
	}

	dataCW := qrEncodeData(input, mode, version, qrDataCodewords(version, levelIdx))
	allCW := qrAddECCAndInterleave(dataCW, version, levelIdx)

	size := 17 + 4*version
	code := &qrCode{
		version: version,
		size:    size,
		level:   level,
		modules: make([]bool, size*size),
		isFunc:  make([]bool, size*size),
	}
	code.drawFunctionPatterns()
	code.drawCodewords(allCW)

	bestMask, bestPenalty := 0, int(^uint(0)>>1)
	for mask := 0; mask < 8; mask++ {
		code.applyMask(mask)
		code.drawFormatBits(mask)
		penalty := code.penaltyScore()
		if penalty < bestPenalty {
			bestPenalty = penalty
			bestMask = mask
		}
		code.applyMask(mask)
	}
	code.applyMask(bestMask)
	code.drawFormatBits(bestMask)
	return code, nil
}

func selectQRMode(input string) qrMode {
	numeric := true
	alphanumeric := true
	for i := 0; i < len(input); i++ {
		ch := input[i]
		if ch < '0' || ch > '9' {
			numeric = false
		}
		if strings.IndexByte(qrAlphanumericChars, ch) < 0 {
			alphanumeric = false
			break
		}
	}
	if numeric {
		return qrModeNumeric
	}
	if alphanumeric {
		return qrModeAlphanumeric
	}
	return qrModeByte
}

func qrCharCountBits(mode qrMode, version int) int {
	bucket := 0
	switch {
	case version <= 9:
		bucket = 0
	case version <= 26:
		bucket = 1
	default:
		bucket = 2
	}
	switch mode {
	case qrModeNumeric:
		return [3]int{10, 12, 14}[bucket]
	case qrModeAlphanumeric:
		return [3]int{9, 11, 13}[bucket]
	default:
		return [3]int{8, 16, 16}[bucket]
	}
}

func qrPayloadBitLen(mode qrMode, input string) int {
	n := len(input)
	switch mode {
	case qrModeNumeric:
		return (n/3)*10 + [3]int{0, 4, 7}[n%3]
	case qrModeAlphanumeric:
		return (n/2)*11 + (n%2)*6
	default:
		return n * 8
	}
}

func qrRawDataModules(version int) int {
	result := (16*version+128)*version + 64
	if version >= 2 {
		numAlign := version/7 + 2
		result -= (25*numAlign-10)*numAlign - 55
		if version >= 7 {
			result -= 36
		}
	}
	return result
}

func qrDataCodewords(version, levelIdx int) int {
	return qrRawDataModules(version)/8 - qrECCPerBlock[levelIdx][version]*qrNumBlocks[levelIdx][version]
}

type qrBitBuffer struct {
	data []byte
	len  int
}

func (b *qrBitBuffer) appendBits(val uint32, count int) {
	for i := count - 1; i >= 0; i-- {
		if b.len%8 == 0 {
			b.data = append(b.data, 0)
		}
		if (val>>i)&1 != 0 {
			b.data[b.len/8] |= 1 << (7 - b.len%8)
		}
		b.len++
	}
}

func qrEncodeData(input string, mode qrMode, version, capacityBytes int) []byte {
	var buf qrBitBuffer
	buf.appendBits(uint32(mode), 4)
	buf.appendBits(uint32(len(input)), qrCharCountBits(mode, version))

	switch mode {
	case qrModeNumeric:
		for i := 0; i < len(input); {
			n := min(3, len(input)-i)
			val := uint32(0)
			for j := 0; j < n; j++ {
				val = val*10 + uint32(input[i+j]-'0')
			}
			buf.appendBits(val, [4]int{0, 4, 7, 10}[n])
			i += n
		}
	case qrModeAlphanumeric:
		for i := 0; i < len(input); {
			if i+1 < len(input) {
				a := strings.IndexByte(qrAlphanumericChars, input[i])
				b := strings.IndexByte(qrAlphanumericChars, input[i+1])
				buf.appendBits(uint32(a*45+b), 11)
				i += 2
			} else {
				a := strings.IndexByte(qrAlphanumericChars, input[i])
				buf.appendBits(uint32(a), 6)
				i++
			}
		}
	default:
		for i := 0; i < len(input); i++ {
			buf.appendBits(uint32(input[i]), 8)
		}
	}

	capBits := capacityBytes * 8
	buf.appendBits(0, min(4, capBits-buf.len))
	if rem := buf.len % 8; rem != 0 {
		buf.appendBits(0, 8-rem)
	}
	for padByte := uint32(0xEC); len(buf.data) < capacityBytes; padByte ^= 0xEC ^ 0x11 {
		buf.appendBits(padByte, 8)
	}
	return buf.data
}

func qrAddECCAndInterleave(data []byte, version, levelIdx int) []byte {
	numBlocks := qrNumBlocks[levelIdx][version]
	ecLen := qrECCPerBlock[levelIdx][version]
	rawCodewords := qrRawDataModules(version) / 8
	numShortBlocks := numBlocks - rawCodewords%numBlocks
	shortBlockLen := rawCodewords / numBlocks
	shortDataLen := shortBlockLen - ecLen

	gen := qrRSGenerator(ecLen)
	dataBlocks := make([][]byte, numBlocks)
	ecBlocks := make([][]byte, numBlocks)

	offset := 0
	for i := 0; i < numBlocks; i++ {
		blockDataLen := shortDataLen
		if i >= numShortBlocks {
			blockDataLen++
		}
		block := data[offset : offset+blockDataLen]
		offset += blockDataLen
		dataBlocks[i] = block
		ecBlocks[i] = qrRSRemainder(block, gen)
	}

	result := make([]byte, 0, rawCodewords)
	maxDataLen := shortDataLen
	if numShortBlocks < numBlocks {
		maxDataLen++
	}
	for i := 0; i < maxDataLen; i++ {
		for _, block := range dataBlocks {
			if i < len(block) {
				result = append(result, block[i])
			}
		}
	}
	for i := 0; i < ecLen; i++ {
		for _, block := range ecBlocks {
			result = append(result, block[i])
		}
	}
	return result
}

func qrGFMul(x, y byte) byte {
	var z byte
	for i := 7; i >= 0; i-- {
		hi := z & 0x80
		z <<= 1
		if hi != 0 {
			z ^= 0x1D
		}
		if (y>>i)&1 != 0 {
			z ^= x
		}
	}
	return z
}

func qrRSGenerator(degree int) []byte {
	gen := []byte{1}
	root := byte(1)
	for i := 0; i < degree; i++ {
		next := make([]byte, len(gen)+1)
		copy(next, gen)
		for j, coeff := range gen {
			next[j+1] ^= qrGFMul(coeff, root)
		}
		gen = next
		root = qrGFMul(root, 2)
	}
	return gen
}

func qrRSRemainder(data, gen []byte) []byte {
	degree := len(gen) - 1
	rem := make([]byte, degree)
	for _, b := range data {
		factor := b ^ rem[0]
		copy(rem, rem[1:])
		rem[degree-1] = 0
		for j := 0; j < degree; j++ {
			rem[j] ^= qrGFMul(gen[j+1], factor)
		}
	}
	return rem
}

func qrAlignmentCoords(version int) []int {
	if version == 1 {
		return nil
	}
	numAlign := version/7 + 2
	step := (version*8 + numAlign*3 + 5) / (numAlign*4 - 4) * 2
	coords := make([]int, numAlign)
	coords[0] = 6
	for pos, i := version*4+10, numAlign-1; i >= 1; pos, i = pos-step, i-1 {
		coords[i] = pos
	}
	return coords
}

func (q *qrCode) setFunc(x, y int, dark bool) {
	idx := y*q.size + x
	q.modules[idx] = dark
	q.isFunc[idx] = true
}

func (q *qrCode) module(x, y int) bool {
	return q.modules[y*q.size+x]
}

func (q *qrCode) drawFunctionPatterns() {
	for i := 0; i < q.size; i++ {
		q.setFunc(6, i, i%2 == 0)
		q.setFunc(i, 6, i%2 == 0)
	}
	q.drawFinder(3, 3)
	q.drawFinder(q.size-4, 3)
	q.drawFinder(3, q.size-4)

	align := qrAlignmentCoords(q.version)
	for i, cy := range align {
		for j, cx := range align {
			if (i == 0 && j == 0) || (i == 0 && j == len(align)-1) || (i == len(align)-1 && j == 0) {
				continue
			}
			q.drawAlignment(cx, cy)
		}
	}

	q.drawFormatBits(0)
	if q.version >= 7 {
		q.drawVersionBits()
	}
}

func (q *qrCode) drawFinder(cx, cy int) {
	for dy := -4; dy <= 4; dy++ {
		for dx := -4; dx <= 4; dx++ {
			x, y := cx+dx, cy+dy
			if x < 0 || x >= q.size || y < 0 || y >= q.size {
				continue
			}
			dist := max(qrAbs(dx), qrAbs(dy))
			q.setFunc(x, y, dist != 2 && dist != 4)
		}
	}
}

func (q *qrCode) drawAlignment(cx, cy int) {
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			q.setFunc(cx+dx, cy+dy, max(qrAbs(dx), qrAbs(dy)) != 1)
		}
	}
}

func (q *qrCode) drawFormatBits(mask int) {
	data := (q.level.formatBits() << 3) | mask
	rem := data
	for i := 0; i < 10; i++ {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	bits := ((data << 10) | rem) ^ 0x5412

	for i := 0; i <= 5; i++ {
		q.setFunc(8, i, (bits>>i)&1 != 0)
	}
	q.setFunc(8, 7, (bits>>6)&1 != 0)
	q.setFunc(8, 8, (bits>>7)&1 != 0)
	q.setFunc(7, 8, (bits>>8)&1 != 0)
	for i := 9; i < 15; i++ {
		q.setFunc(14-i, 8, (bits>>i)&1 != 0)
	}

	for i := 0; i < 8; i++ {
		q.setFunc(q.size-1-i, 8, (bits>>i)&1 != 0)
	}
	for i := 8; i < 15; i++ {
		q.setFunc(8, q.size-15+i, (bits>>i)&1 != 0)
	}
	q.setFunc(8, q.size-8, true)
}

func (q *qrCode) drawVersionBits() {
	rem := q.version
	for i := 0; i < 12; i++ {
		rem = (rem << 1) ^ ((rem >> 11) * 0x1F25)
	}
	bits := (q.version << 12) | rem
	for i := 0; i < 18; i++ {
		dark := (bits>>i)&1 != 0
		a := q.size - 11 + i%3
		b := i / 3
		q.setFunc(a, b, dark)
		q.setFunc(b, a, dark)
	}
}

func (q *qrCode) drawCodewords(data []byte) {
	bitIdx := 0
	upward := true
	for right := q.size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for step := 0; step < q.size; step++ {
			y := step
			if upward {
				y = q.size - 1 - step
			}
			for j := 0; j < 2; j++ {
				x := right - j
				idx := y*q.size + x
				if q.isFunc[idx] {
					continue
				}
				dark := false
				if bitIdx < len(data)*8 {
					dark = (data[bitIdx/8]>>(7-bitIdx%8))&1 != 0
					bitIdx++
				}
				q.modules[idx] = dark
			}
		}
		upward = !upward
	}
}

func (q *qrCode) applyMask(mask int) {
	for y := 0; y < q.size; y++ {
		for x := 0; x < q.size; x++ {
			idx := y*q.size + x
			if q.isFunc[idx] {
				continue
			}
			var invert bool
			switch mask {
			case 0:
				invert = (x+y)%2 == 0
			case 1:
				invert = y%2 == 0
			case 2:
				invert = x%3 == 0
			case 3:
				invert = (x+y)%3 == 0
			case 4:
				invert = (x/3+y/2)%2 == 0
			case 5:
				invert = (x*y)%2+(x*y)%3 == 0
			case 6:
				invert = ((x*y)%2+(x*y)%3)%2 == 0
			case 7:
				invert = ((x+y)%2+(x*y)%3)%2 == 0
			}
			if invert {
				q.modules[idx] = !q.modules[idx]
			}
		}
	}
}

func (q *qrCode) penaltyScore() int {
	score := 0
	// Rule 1 & Rule 3 across rows and columns.
	for y := 0; y < q.size; y++ {
		runColor := false
		runLen := 0
		bits := 0
		for x := 0; x < q.size; x++ {
			dark := q.module(x, y)
			if x == 0 || dark != runColor {
				runColor = dark
				runLen = 1
			} else {
				runLen++
				if runLen == 5 {
					score += 3
				} else if runLen > 5 {
					score++
				}
			}
			bits = ((bits << 1) & 0x7FF) | qrBoolInt(dark)
			if x >= 10 && (bits == 0x5D0 || bits == 0x05D) {
				score += 40
			}
		}
	}
	for x := 0; x < q.size; x++ {
		runColor := false
		runLen := 0
		bits := 0
		for y := 0; y < q.size; y++ {
			dark := q.module(x, y)
			if y == 0 || dark != runColor {
				runColor = dark
				runLen = 1
			} else {
				runLen++
				if runLen == 5 {
					score += 3
				} else if runLen > 5 {
					score++
				}
			}
			bits = ((bits << 1) & 0x7FF) | qrBoolInt(dark)
			if y >= 10 && (bits == 0x5D0 || bits == 0x05D) {
				score += 40
			}
		}
	}
	// Rule 2: 2x2 blocks of the same color.
	for y := 0; y < q.size-1; y++ {
		for x := 0; x < q.size-1; x++ {
			c := q.module(x, y)
			if c == q.module(x+1, y) && c == q.module(x, y+1) && c == q.module(x+1, y+1) {
				score += 3
			}
		}
	}
	// Rule 4: balance of dark and light modules.
	dark := 0
	for _, m := range q.modules {
		if m {
			dark++
		}
	}
	total := q.size * q.size
	k := qrAbs(dark*20-total*10) / total
	score += k * 10
	return score
}

func (q *qrCode) encodePNG() ([]byte, error) {
	const quietZone = 4
	totalModules := q.size + quietZone*2
	scale := max(4, 384/totalModules)
	imgSize := totalModules * scale

	img := image.NewPaletted(image.Rect(0, 0, imgSize, imgSize), color.Palette{color.White, color.Black})
	for y := 0; y < q.size; y++ {
		for x := 0; x < q.size; x++ {
			if !q.module(x, y) {
				continue
			}
			px0 := (x + quietZone) * scale
			py0 := (y + quietZone) * scale
			for dy := 0; dy < scale; dy++ {
				row := (py0+dy)*img.Stride + px0
				for dx := 0; dx < scale; dx++ {
					img.Pix[row+dx] = 1
				}
			}
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func qrAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func qrBoolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
