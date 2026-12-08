package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"strings"

	"golang.org/x/crypto/argon2"
)

var errMalformedHash = errors.New("malformed hash")

type PasswordParams struct {
	Memory  uint32 // The amount of memory used by the algorithm (in kibibytes).
	Time    uint32 // passes over the memory
	Threads uint8
}

var DefaultParams = PasswordParams{
	Memory:  64 * 1024, // 64 Mibs
	Time:    3,         // 3 iterations
	Threads: 4,
}

const (
	defaultSaltLen = 16 // bytes
	defaultKeyLen  = 32 // bytes
)

// counting semaphore
var sem = make(chan struct{}, runtime.GOMAXPROCS(0))

func hashPassword(ctx context.Context, password string) (string, error) {
	salt := make([]byte, defaultSaltLen)
	rand.Read(salt) // crashes in case of an error
	key, err := derive(ctx, password, DefaultParams, salt, defaultKeyLen)
	if err != nil {
		return "", nil
	}
	return encodeHash(salt, key, DefaultParams), nil
}

func verifyPassword(ctx context.Context, password string, encoded string) (bool, error) {
	p, salt, key, err := decodeHash(encoded)
	if err != nil {
		return false, err
	}
	other, err := derive(ctx, password, p, salt, uint32(len(key)))
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(key, other) == 1, nil
}

func derive(ctx context.Context, password string, p PasswordParams, salt []byte, keyLen uint32) ([]byte, error) {
	select {
	case sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-sem }()

	return argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, keyLen), nil
}

func encodeHash(salt, key []byte, p PasswordParams) string {
	encodedSalt := base64.RawStdEncoding.EncodeToString(salt)
	encodedKey := base64.RawStdEncoding.EncodeToString(key)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, p.Memory, p.Time, p.Threads, encodedSalt, encodedKey)
}

func decodeHash(encoded string) (p PasswordParams, salt, key []byte, err error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return p, nil, nil, errMalformedHash
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.Memory, &p.Time, &p.Threads); err != nil {
		return p, nil, nil, errMalformedHash
	}
	salt, err = base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return p, nil, nil, errMalformedHash
	}
	key, err = base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return p, nil, nil, errMalformedHash
	}
	return p, salt, key, nil
}
