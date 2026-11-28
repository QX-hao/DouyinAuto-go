package douyin

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"strings"
	"time"
)

type sessionDtraitPayload struct {
	Dtrait     string `json:"dtrait"`
	Timestamp  int64  `json:"timestamp"`
	Subversion string `json:"subversion"`
	Path       string `json:"path"`
}

func parseRSAPublicKeyPEM(value string) (*rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(strings.ReplaceAll(value, `\n`, "\n")))
	if block == nil {
		return nil, errors.New("invalid RSA public key PEM")
	}
	if key, err := x509.ParsePKCS1PublicKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("PEM does not contain an RSA public key")
	}
	return key, nil
}

func pkcs7Pad(data []byte, blockSize int) []byte {
	padding := blockSize - len(data)%blockSize
	result := make([]byte, len(data)+padding)
	copy(result, data)
	for index := len(data); index < len(result); index++ {
		result[index] = byte(padding)
	}
	return result
}

func aesCBCEncrypt(key, iv, data []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	data = pkcs7Pad(data, block.BlockSize())
	result := make([]byte, len(data))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(result, data)
	return result, nil
}

func GenerateSessionDtrait(path, dtrait, publicKeyPEM string) string {
	if path == "" {
		path = "/web/api/media/ameme/create_v2/"
	}
	publicKey, err := parseRSAPublicKeyPEM(publicKeyPEM)
	if err != nil {
		return ""
	}
	randomKey := make([]byte, 16)
	randomIV := make([]byte, 16)
	if _, err := rand.Read(randomKey); err != nil {
		return ""
	}
	if _, err := rand.Read(randomIV); err != nil {
		return ""
	}
	payload, err := json.Marshal(sessionDtraitPayload{
		Dtrait:     dtrait,
		Timestamp:  time.Now().Unix(),
		Subversion: "1.0.31-beta.4",
		Path:       path,
	})
	if err != nil {
		return ""
	}
	keyText := hexEncode(randomKey)
	encryptedKey, err := rsa.EncryptPKCS1v15(rand.Reader, publicKey, []byte(keyText))
	if err != nil {
		return ""
	}
	encryptedPayload, err := aesCBCEncrypt(randomKey, randomIV, payload)
	if err != nil {
		return ""
	}
	return "d0_" + base64.StdEncoding.EncodeToString(encryptedKey) + "_" + base64.StdEncoding.EncodeToString(encryptedPayload)
}

func hexEncode(data []byte) string {
	const alphabet = "0123456789abcdef"
	result := make([]byte, len(data)*2)
	for index, value := range data {
		result[index*2] = alphabet[value>>4]
		result[index*2+1] = alphabet[value&15]
	}
	return string(result)
}
