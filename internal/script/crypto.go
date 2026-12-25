package script

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"time"
)

func base64Encode(s string) string {
	return base64.StdEncoding.EncodeToString([]byte(s))
}

func base64Decode(b64 string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// Key generation in interpreted JavaScript can consume the entire script
// budget. Bound concurrent native work even when a script is interrupted.
var keySlots = make(chan struct{}, 2)

func (r *runner) rsaKey(bits int, exponent string) string {
	if bits < 1024 || bits > 4096 || exponent != "010001" && exponent != "10001" {
		panic(r.vm.NewTypeError("Expected 1024-4096 RSA bits and exponent 65537"))
	}
	timer := time.NewTimer(time.Until(r.deadline))
	defer timer.Stop()
	select {
	case keySlots <- struct{}{}:
	case <-timer.C:
		panic(r.vm.NewGoError(ErrTimeout))
	case <-r.ctx.Done():
		panic(r.vm.NewGoError(r.ctx.Err()))
	}
	result := make(chan string, 1)
	go func() {
		defer func() { <-keySlots }()
		key, err := rsa.GenerateKey(rand.Reader, bits)
		if err != nil {
			result <- ""
			return
		}
		result <- string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	}()
	select {
	case key := <-result:
		if key == "" {
			panic(r.vm.NewTypeError("RSA key generation failed"))
		}
		return key
	case <-timer.C:
		panic(r.vm.NewGoError(ErrTimeout))
	case <-r.ctx.Done():
		panic(r.vm.NewGoError(r.ctx.Err()))
	}
}

// JSEncrypt normalizes imported keys to PKIX public / PKCS#1 private PEM.
// Keep the expensive modular operations out of the JS interpreter.
func rsaEncrypt(publicPEM, message string) any {
	if len(publicPEM) > 8192 || len(message) > 512 {
		return false
	}
	block, _ := pem.Decode([]byte(publicPEM))
	if block == nil {
		return false
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	key, ok := parsed.(*rsa.PublicKey)
	if err != nil || !ok || key.Size() > 512 {
		return false
	}
	encrypted, err := rsa.EncryptPKCS1v15(rand.Reader, key, []byte(message))
	if err != nil {
		return false
	}
	return base64.StdEncoding.EncodeToString(encrypted)
}

func rsaDecrypt(privatePEM, ciphertext string) any {
	if len(privatePEM) > 8192 || len(ciphertext) > 1024 {
		return false
	}
	block, _ := pem.Decode([]byte(privatePEM))
	if block == nil {
		return false
	}
	key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil || key.Size() > 512 {
		return false
	}
	data, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return false
	}
	plain, err := rsa.DecryptPKCS1v15(nil, key, data)
	if err != nil {
		return false
	}
	return string(plain)
}
