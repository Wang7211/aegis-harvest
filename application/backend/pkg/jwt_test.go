package pkg

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/spf13/viper"
)

func TestTokenUsesLoadedConfiguration(t *testing.T) {
	viper.Set("jwt.secret", "migration-test-secret")
	viper.Set("jwt.issuer", "fabric-trace-test")
	t.Cleanup(viper.Reset)

	encoded, err := GenToken("123", "种植户")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ParseToken(encoded)
	if err != nil || claims.UserID != "123" || claims.UserType != "种植户" {
		t.Fatalf("token round trip failed: claims=%+v err=%v", claims, err)
	}

	// Keep the existing exp/iss/userID/userType wire format readable after migration.
	legacy := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"userID": "legacy-user", "userType": "工厂", "iss": "fabric-trace-test",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	encoded, err = legacy.SignedString([]byte("migration-test-secret"))
	if err != nil {
		t.Fatal(err)
	}
	claims, err = ParseToken(encoded)
	if err != nil || claims.UserID != "legacy-user" {
		t.Fatalf("existing token format rejected: %v", err)
	}
}

func TestTokenRejectsInvalidClaims(t *testing.T) {
	viper.Set("jwt.secret", "migration-test-secret")
	t.Cleanup(viper.Reset)

	for _, tc := range []struct {
		name   string
		method jwt.SigningMethod
		secret string
		claims jwt.MapClaims
	}{
		{"expired", jwt.SigningMethodHS256, "migration-test-secret", jwt.MapClaims{"exp": time.Now().Add(-time.Hour).Unix()}},
		{"missing expiration", jwt.SigningMethodHS256, "migration-test-secret", jwt.MapClaims{"userID": "123"}},
		{"wrong key", jwt.SigningMethodHS256, "another-secret", jwt.MapClaims{"exp": time.Now().Add(time.Hour).Unix()}},
		{"wrong algorithm", jwt.SigningMethodHS384, "migration-test-secret", jwt.MapClaims{"exp": time.Now().Add(time.Hour).Unix()}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			encoded, err := jwt.NewWithClaims(tc.method, tc.claims).SignedString([]byte(tc.secret))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ParseToken(encoded); err == nil {
				t.Fatal("invalid token accepted")
			}
		})
	}
	viper.Set("jwt.secret", "")
	if _, err := GenToken("123", "种植户"); err == nil {
		t.Fatal("empty signing secret accepted")
	}
}
