package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"

	"golang.org/x/crypto/argon2"
)

const (
	saltLength   = 16
	hashLength   = 32
	argonPasses  = 2
	argonMemory  = 19 * 1024
	argonThreads = 1
)

func hashPassword(password string) (salt, hash []byte) {
	salt = make([]byte, saltLength)
	rand.Read(salt)

	return salt, argon(password, salt)
}

func passwordMatches(password string, salt, hash []byte) bool {
	return subtle.ConstantTimeCompare(argon(password, salt), hash) == 1
}

func argon(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, argonPasses, argonMemory, argonThreads, hashLength)
}

func newToken() string {
	secret := make([]byte, 32)
	rand.Read(secret)

	return base64.RawURLEncoding.EncodeToString(secret)
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
