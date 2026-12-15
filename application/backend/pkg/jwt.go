package pkg

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/spf13/viper"
)

type Myclaims struct {
	UserID   string `json:"userID"`
	UserType string `json:"userType"`
	jwt.RegisteredClaims
}

const TokenExpireDuration = time.Hour * 48

func signingSecret() ([]byte, error) {
	secret := viper.GetString("jwt.secret")
	if secret == "" {
		return nil, errors.New("jwt.secret must be configured")
	}
	return []byte(secret), nil
}

func GenToken(userID string, userType string) (string, error) {
	c := Myclaims{
		UserID:   userID,
		UserType: userType,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(TokenExpireDuration)),
			Issuer:    viper.GetString("jwt.issuer"),
		},
	}
	secret, err := signingSecret()
	if err != nil {
		return "", err
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, c)
	return token.SignedString(secret)
}

// 解析token
func ParseToken(tokenString string) (*Myclaims, error) {
	secret, err := signingSecret()
	if err != nil {
		return nil, err
	}
	token, err := jwt.ParseWithClaims(tokenString, &Myclaims{}, func(token *jwt.Token) (i interface{}, err error) {
		return secret, nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	if err != nil {
		return nil, err
	}
	if claims, ok := token.Claims.(*Myclaims); ok && token.Valid {
		return claims, nil
	}
	return nil, errors.New("invalid token claims")
}
