package douyin

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"strconv"
	"strings"
)

const bdTicketBase64Alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

func pemBytes(value string, expectedType string) ([]byte, error) {
	value = strings.ReplaceAll(value, `\n`, "\n")
	block, _ := pem.Decode([]byte(value))
	if block == nil {
		return nil, errors.New("invalid PEM data")
	}
	if expectedType != "" && block.Type != expectedType {
		return nil, errors.New("unexpected PEM block type: " + block.Type)
	}
	return block.Bytes, nil
}

func BdTicketGuardREEPublicKey(publicKeyPEM string) (string, error) {
	der, err := pemBytes(publicKeyPEM, "PUBLIC KEY")
	if err != nil {
		return "", err
	}
	if len(der) <= 26 {
		return "", errors.New("public key is too short")
	}
	return base64.StdEncoding.EncodeToString(der[26:]), nil
}

func BdTicketGuardCookieData(reePublicKey string) string {
	data := struct {
		Version   int    `json:"bd-ticket-guard-version"`
		Iteration int    `json:"bd-ticket-guard-iteration-version"`
		PublicKey string `json:"bd-ticket-guard-ree-public-key"`
		Web       int    `json:"bd-ticket-guard-web-version"`
	}{2, 1, reePublicKey, 2}
	encoded, _ := json.Marshal(data)
	return strings.TrimRight(base64.StdEncoding.EncodeToString(encoded), "=") + "%3D%3D"
}

func BdTicketGuardY(hexString string) string {
	var result strings.Builder
	for offset := 0; offset+3 <= len(hexString); offset += 3 {
		value, err := strconvParseHex(hexString[offset : offset+3])
		if err != nil {
			return ""
		}
		result.WriteByte(bdTicketBase64Alphabet[value>>6])
		result.WriteByte(bdTicketBase64Alphabet[value&63])
	}
	remaining := len(hexString) % 3
	start := len(hexString) - remaining
	if remaining == 1 {
		value, err := strconvParseHex(hexString[start:])
		if err != nil {
			return ""
		}
		result.WriteByte(bdTicketBase64Alphabet[value<<2])
	} else if remaining == 2 {
		value, err := strconvParseHex(hexString[start:])
		if err != nil {
			return ""
		}
		result.WriteByte(bdTicketBase64Alphabet[value>>2])
		result.WriteByte(bdTicketBase64Alphabet[(value&3)<<4])
	}
	for result.Len()%4 != 0 {
		result.WriteByte('=')
	}
	return result.String()
}

func strconvParseHex(value string) (int, error) {
	parsed, err := hex.DecodeString(strings.Repeat("0", len(value)%2) + value)
	if err != nil {
		return 0, err
	}
	result := 0
	for _, item := range parsed {
		result = result<<8 | int(item)
	}
	return result, nil
}

func hkdfSHA256(input []byte, length int) []byte {
	mac := hmac.New(sha256.New, make([]byte, sha256.Size))
	_, _ = mac.Write(input)
	prk := mac.Sum(nil)
	result := make([]byte, 0, length)
	previous := []byte{}
	for counter := byte(1); len(result) < length; counter++ {
		mac = hmac.New(sha256.New, prk)
		_, _ = mac.Write(previous)
		_, _ = mac.Write([]byte{counter})
		previous = mac.Sum(nil)
		result = append(result, previous...)
	}
	return result[:length]
}

func BdTicketGuardDerivedKey(privatePEM, certificatePEM string) ([]byte, error) {
	privateDER, err := pemBytes(privatePEM, "PRIVATE KEY")
	if err != nil {
		return nil, err
	}
	privateKey, err := x509.ParsePKCS8PrivateKey(privateDER)
	if err != nil {
		return nil, err
	}
	ecdsaPrivate, ok := privateKey.(*ecdsa.PrivateKey)
	if !ok || ecdsaPrivate.Curve == nil {
		return nil, errors.New("private key is not an EC key")
	}
	if ecdsaPrivate.Curve.Params().Name != elliptic.P256().Params().Name {
		return nil, errors.New("only P-256 ticket guard keys are supported")
	}
	privateBytes := ecdsaPrivate.D.Bytes()
	if len(privateBytes) > 32 {
		return nil, errors.New("invalid P-256 private key")
	}
	privatePadded := make([]byte, 32)
	copy(privatePadded[32-len(privateBytes):], privateBytes)
	ecdhPrivate, err := ecdh.P256().NewPrivateKey(privatePadded)
	if err != nil {
		return nil, err
	}

	certificateDER, err := pemBytes(certificatePEM, "CERTIFICATE")
	if err != nil {
		return nil, err
	}
	certificate, err := x509.ParseCertificate(certificateDER)
	if err != nil {
		return nil, err
	}
	ecdsaPublic, ok := certificate.PublicKey.(*ecdsa.PublicKey)
	if !ok || ecdsaPublic.Curve.Params().Name != elliptic.P256().Params().Name {
		return nil, errors.New("certificate does not contain a P-256 public key")
	}
	publicBytes := elliptic.Marshal(elliptic.P256(), ecdsaPublic.X, ecdsaPublic.Y)
	ecdhPublic, err := ecdh.P256().NewPublicKey(publicBytes)
	if err != nil {
		return nil, err
	}
	sharedKey, err := ecdhPrivate.ECDH(ecdhPublic)
	if err != nil {
		return nil, err
	}
	return hkdfSHA256(sharedKey, 32), nil
}

type bdTicketGuardPayload struct {
	TSSign      string `json:"ts_sign"`
	RequestBody string `json:"req_content"`
	RequestSign string `json:"req_sign"`
	Timestamp   int64  `json:"timestamp"`
}

func GenerateBdTicketGuardClientData(privatePEM, certificatePEM, tsSign, ticket, path string, timestamp int64) (string, error) {
	key, err := BdTicketGuardDerivedKey(privatePEM, certificatePEM)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte("ticket=" + ticket + "&path=" + path + "&timestamp=" + strconv.FormatInt(timestamp, 10)))
	reqSign := BdTicketGuardY(hex.EncodeToString(mac.Sum(nil)))
	payload := bdTicketGuardPayload{TSSign: tsSign, RequestBody: "ticket,path,timestamp", RequestSign: reqSign, Timestamp: timestamp}
	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(data), nil
}
