package identity

import (
	"strings"

	kitauth "github.com/PouryDev/server-infrastructure/gokit/auth"
	"golang.org/x/crypto/bcrypt"
)

// Legacy Laravel hashes remain usable until a successful login upgrades them.
type legacyPasswordHasher struct{ kitauth.PasswordHasher }

func (h legacyPasswordHasher) Verify(password, encoded string) (bool, bool, error) {
	if strings.HasPrefix(encoded, "$2y$") || strings.HasPrefix(encoded, "$2a$") || strings.HasPrefix(encoded, "$2b$") {
		cost, err := bcrypt.Cost([]byte(encoded))
		if err != nil || cost > 16 {
			return false, false, nil
		}
		err = bcrypt.CompareHashAndPassword([]byte(encoded), []byte(password))
		return err == nil, err == nil, nil
	}
	return h.PasswordHasher.Verify(password, encoded)
}
