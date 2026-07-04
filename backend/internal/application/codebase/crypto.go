package codebase

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
)

// encryptSSHKey 使用 AES-256-GCM 加密 SSH 私钥内容，返回 base64 编码的密文。
// dataEncKey 应为 32 字节（256-bit）。若长度不足则用零字节填充，超出则截断。
func encryptSSHKey(plaintext, dataEncKey string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	key := deriveKey(dataEncKey)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("aes new cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("gcm: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("nonce: %w", err)
	}
	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// decryptSSHKey 解密 encryptSSHKey 加密的内容，返回原始 PEM 字符串。
// 若 encrypted 为空则返回空字符串（表示使用系统默认 SSH 配置）。
func decryptSSHKey(encrypted, dataEncKey string) (string, error) {
	if encrypted == "" {
		return "", nil
	}
	ciphertext, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil {
		return "", fmt.Errorf("decode ssh key: %w", err)
	}
	key := deriveKey(dataEncKey)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("aes new cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("gcm: %w", err)
	}
	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return "", fmt.Errorf("ciphertext too short")
	}
	nonce, ciphertext := ciphertext[:nonceSize], ciphertext[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("decrypt ssh key: %w", err)
	}
	return string(plaintext), nil
}

// deriveKey 将任意长度的字符串规范化为 32 字节的 AES-256 密钥。
func deriveKey(raw string) []byte {
	key := make([]byte, 32)
	copy(key, []byte(raw))
	return key
}
