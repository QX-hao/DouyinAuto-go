package douyin

import (
	crand "crypto/rand"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/emmansun/gmsm/sm3"
)

const (
	aBogusAID         = 6383
	aBogusPageID      = 0
	aBogusSalt        = "cus"
	aBogusPaddingBase = 0
	aBogusPaddingAB   = 1

	// These are the public s4/s3 alphabets used by the matching web-client
	// implementation. Keep them overridable because the web implementation can
	// change independently of this SDK.
	defaultABogusAlphabet0 = "Dkdpgh2ZmsQB80/MfvV36XI1R45-WUAlEixNLwoqYTOPuzKFjJnry79HbGcaStCe"
	defaultABogusAlphabet1 = "ckdp1h4ZKsUB80/Mfvw36XIgR25+WQAlEi7NLboqYTOPuzmFjJnryx9HVGDaStCe"
)

var (
	aBogusUAKey = []byte{0, 1, 14}
	aBogusSort1 = []int{18, 20, 52, 26, 30, 34, 58, 38, 40, 53, 42, 21, 27, 54, 55, 31, 35, 57, 39, 41, 43, 22, 28, 32, 60, 36, 23, 29, 33, 37, 44, 45, 59, 46, 47, 48, 49, 50, 24, 25, 65, 66, 70, 71}
	aBogusSort2 = []int{18, 20, 26, 30, 34, 38, 40, 42, 21, 27, 31, 35, 39, 41, 43, 22, 28, 32, 36, 23, 29, 33, 37, 44, 45, 46, 47, 48, 49, 50, 24, 25, 52, 53, 54, 55, 57, 58, 59, 60, 65, 66, 70, 71}
	aBogusBig   = []int{121, 243, 55, 234, 103, 36, 47, 228, 30, 231, 106, 6, 115, 95, 78, 101, 250, 207, 198, 50, 139, 227, 220, 105, 97, 143, 34, 28, 194, 215, 18, 100, 159, 160, 43, 8, 169, 217, 180, 120, 247, 45, 90, 11, 27, 197, 46, 3, 84, 72, 5, 68, 62, 56, 221, 75, 144, 79, 73, 161, 178, 81, 64, 187, 134, 117, 186, 118, 16, 241, 130, 71, 89, 147, 122, 129, 65, 40, 88, 150, 110, 219, 199, 255, 181, 254, 48, 4, 195, 248, 208, 32, 116, 167, 69, 201, 17, 124, 125, 104, 96, 83, 80, 127, 236, 108, 154, 126, 204, 15, 20, 135, 112, 158, 13, 1, 188, 164, 210, 237, 222, 98, 212, 77, 253, 42, 170, 202, 26, 22, 29, 182, 251, 10, 173, 152, 58, 138, 54, 141, 185, 33, 157, 31, 252, 132, 233, 235, 102, 196, 191, 223, 240, 148, 39, 123, 92, 82, 128, 109, 57, 24, 38, 113, 209, 245, 2, 119, 153, 229, 189, 214, 230, 174, 232, 63, 52, 205, 86, 140, 66, 175, 111, 171, 246, 133, 238, 193, 99, 60, 74, 91, 225, 51, 76, 37, 145, 211, 166, 151, 213, 206, 0, 200, 244, 176, 218, 44, 184, 172, 49, 216, 93, 168, 53, 21, 183, 41, 67, 85, 224, 155, 226, 242, 87, 177, 146, 70, 190, 12, 162, 19, 137, 114, 25, 165, 163, 192, 23, 59, 9, 94, 179, 107, 35, 7, 142, 131, 239, 203, 149, 136, 61, 249, 14, 156}
)

func randomInt(min, max int) int {
	if max <= min {
		return min
	}
	n, err := crand.Int(crand.Reader, big.NewInt(int64(max-min)))
	if err != nil {
		return min
	}
	return min + int(n.Int64())
}

func randomFingerprint() string {
	innerWidth := randomInt(1024, 1920)
	innerHeight := randomInt(768, 1080)
	outerWidth := innerWidth + randomInt(24, 32)
	outerHeight := innerHeight + randomInt(75, 90)
	screenY := []int{0, 30}[randomInt(0, 2)]
	availWidth := randomInt(1280, 1920)
	availHeight := randomInt(800, 1080)
	values := []int{innerWidth, innerHeight, outerWidth, outerHeight, 0, screenY, 0, 0, availWidth, availHeight, availWidth, availHeight, innerWidth, innerHeight, 24, 24}
	var builder strings.Builder
	for _, value := range values {
		builder.WriteString(intToString(value))
		builder.WriteByte('|')
	}
	builder.WriteString("|win")
	return builder.String()
}

func intToString(value int) string {
	if value == 0 {
		return "0"
	}
	var buf [24]byte
	idx := len(buf)
	negative := value < 0
	if negative {
		value = -value
	}
	for value > 0 {
		idx--
		buf[idx] = byte('0' + value%10)
		value /= 10
	}
	if negative {
		idx--
		buf[idx] = '-'
	}
	return string(buf[idx:])
}

func sm3Hash(data []byte) []byte {
	sum := sm3.Sum(data)
	result := make([]byte, len(sum))
	copy(result, sum[:])
	return result
}

func rc4ABogus(input string) []byte {
	s := make([]int, 256)
	for i := range s {
		s[i] = i
	}
	j := 0
	for i := 0; i < 256; i++ {
		j = (j + s[i] + int(aBogusUAKey[i%len(aBogusUAKey)])) % 256
		s[i], s[j] = s[j], s[i]
	}
	i, j := 0, 0
	out := make([]byte, len([]byte(input)))
	for index, value := range []byte(input) {
		i = (i + 1) % 256
		j = (j + s[i]) % 256
		s[i], s[j] = s[j], s[i]
		out[index] = value ^ byte(s[(s[i]+s[j])%256])
	}
	return out
}

func transformABogus(input []int) []byte {
	bigTable := append([]int(nil), aBogusBig...)
	out := make([]byte, len(input))
	j, initial, e := bigTable[1], 0, 0
	for i, value := range input {
		var sum int
		if i == 0 {
			initial = bigTable[j]
			sum = j + initial
			bigTable[1], bigTable[j] = initial, j
		} else {
			sum = initial + e
		}
		sum %= len(bigTable)
		out[i] = byte(value ^ bigTable[sum])
		e = bigTable[i+2] % len(bigTable)
		sum = (j + e) % len(bigTable)
		initial = bigTable[sum]
		k := (i + 2) % len(bigTable)
		bigTable[sum], bigTable[k] = bigTable[k], initial
		j = sum
	}
	return out
}

func customBase64(input []byte, alphabet []byte, paddingMode int) (string, error) {
	if len(alphabet) != 64 {
		return "", fmt.Errorf("a_bogus alphabet must contain exactly 64 bytes, got %d", len(alphabet))
	}
	if len(input) == 0 {
		return "", nil
	}
	var bits strings.Builder
	for _, value := range input {
		for shift := 7; shift >= 0; shift-- {
			if value&(1<<shift) != 0 {
				bits.WriteByte('1')
			} else {
				bits.WriteByte('0')
			}
		}
	}
	if padding := (6 - len(input)*8%6) % 6; padding > 0 {
		bits.WriteString(strings.Repeat("0", padding))
	}
	bitString := bits.String()
	var result strings.Builder
	for i := 0; i < len(bitString); i += 6 {
		index := 0
		for _, bit := range bitString[i : i+6] {
			index <<= 1
			if bit == '1' {
				index++
			}
		}
		result.WriteByte(alphabet[index])
	}
	if paddingMode == aBogusPaddingBase {
		padding := ((6-len(input)*8%6)%6 + 1) / 2
		result.WriteString(strings.Repeat("=", padding))
	} else if paddingMode == aBogusPaddingAB {
		result.WriteString(strings.Repeat("=", (4-result.Len()%4)%4))
	}
	return result.String(), nil
}

func validateABogusAlphabet(name, alphabet string) error {
	values := []byte(alphabet)
	if len(values) != 64 {
		return fmt.Errorf("%s must contain exactly 64 ASCII bytes, got %d", name, len(values))
	}
	seen := [256]bool{}
	for _, value := range values {
		if seen[value] {
			return fmt.Errorf("%s contains duplicate byte %q", name, value)
		}
		seen[value] = true
	}
	return nil
}

// GenerateABogusWithAlphabets ports the Java SDK's request signature
// algorithm. The two obfuscated 64-byte alphabets are supplied by the caller
// so a newer web-client version can be selected without changing the default.
func GenerateABogusWithAlphabets(params, userAgent, alphabet0, alphabet1 string) (string, error) {
	if err := validateABogusAlphabet("alphabet0", alphabet0); err != nil {
		return "", err
	}
	if err := validateABogusAlphabet("alphabet1", alphabet1); err != nil {
		return "", err
	}

	return generateABogus(params, userAgent, []byte(alphabet0), []byte(alphabet1))
}

// GenerateABogus uses the bundled public alphabets. Callers that track a
// different web-client version should use GenerateABogusWithAlphabets or
// Config.ABogusGenerator instead.
func GenerateABogus(params, userAgent string) string {
	value, _ := GenerateABogusWithAlphabets(params, userAgent, defaultABogusAlphabet0, defaultABogusAlphabet1)
	return value
}

// generateABogus creates a signature after the caller has supplied the
// version-specific custom alphabets.
func generateABogus(params, userAgent string, alphabet0, alphabet1 []byte) (string, error) {
	if len(alphabet0) != 64 || len(alphabet1) != 64 {
		return "", fmt.Errorf("a_bogus alphabets are not configured")
	}
	fingerprint := randomFingerprint()
	start := time.Now().UnixMilli() / 1000 * 1000
	first := sm3Hash(sm3Hash([]byte(params + aBogusSalt)))
	second := sm3Hash(sm3Hash([]byte("GET" + aBogusSalt)))
	thirdEncoded, err := customBase64(rc4ABogus(userAgent), alphabet1, aBogusPaddingBase)
	if err != nil {
		return "", err
	}
	third := sm3Hash([]byte(thirdEncoded))
	end := time.Now().UnixMilli() / 1000 * 1000

	data := make([]int, 128)
	data[8], data[18] = 3, 44
	data[20] = int((start >> 24) & 255)
	data[21] = int((start >> 16) & 255)
	data[22] = int((start >> 8) & 255)
	data[23] = int(start & 255)
	data[24] = int(start / 256 / 256 / 256 / 256)
	data[25] = int(start / 256 / 256 / 256 / 256 / 256)
	data[31], data[37] = 1, 14
	data[38], data[39] = int(first[21]), int(first[22])
	data[40], data[41] = int(second[21]), int(second[22])
	data[42], data[43] = int(third[23]), int(third[24])
	data[44] = int((end >> 24) & 255)
	data[45] = int((end >> 16) & 255)
	data[46] = int((end >> 8) & 255)
	data[47] = int(end & 255)
	data[48] = data[8]
	data[49] = int(end / 256 / 256 / 256 / 256)
	data[50] = int(end / 256 / 256 / 256 / 256 / 256)
	data[51] = (aBogusPageID >> 24) & 255
	data[52] = (aBogusPageID >> 16) & 255
	data[53] = (aBogusPageID >> 8) & 255
	data[54], data[55] = aBogusPageID&255, aBogusPageID
	data[56] = aBogusAID
	data[57] = aBogusAID & 255
	data[58] = (aBogusAID >> 8) & 255
	data[59] = (aBogusAID >> 16) & 255
	data[60] = (aBogusAID >> 24) & 255
	data[64], data[65] = len(fingerprint), len(fingerprint)

	sortedValues := make([]int, len(aBogusSort1))
	for i, index := range aBogusSort1 {
		sortedValues[i] = data[index]
	}
	fingerprintData := make([]int, len([]byte(fingerprint)))
	for i, value := range []byte(fingerprint) {
		fingerprintData[i] = int(value)
	}
	xor := 0
	for i := 0; i < len(aBogusSort2)-1; i++ {
		if i == 0 {
			xor = data[aBogusSort2[i]]
		}
		xor ^= data[aBogusSort2[i+1]]
	}
	valueData := make([]int, 0, len(sortedValues)+len(fingerprintData)+1)
	valueData = append(valueData, sortedValues...)
	valueData = append(valueData, fingerprintData...)
	valueData = append(valueData, xor)

	randomData := make([]byte, 12)
	for i := 0; i < 3; i++ {
		randomValue := randomInt(0, 10000)
		randomData[i*4] = byte((randomValue&255)&170 | 1)
		randomData[i*4+1] = byte((randomValue&255)&85 | 2)
		randomData[i*4+2] = byte(((randomValue >> 8) & 170) | 5)
		randomData[i*4+3] = byte(((randomValue >> 8) & 85) | 40)
	}
	transformed := transformABogus(valueData)
	result := append(randomData, transformed...)
	return customBase64(result, alphabet0, aBogusPaddingAB)
}
