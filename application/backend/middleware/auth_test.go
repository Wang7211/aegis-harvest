package middleware

import (
	"backend/pkg"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
)

func TestJWTAuthorizationHeaderCompatibility(t *testing.T) {
	viper.Set("jwt.secret", "middleware-test-secret")
	t.Cleanup(viper.Reset)
	token, err := pkg.GenToken("user-123", "工厂")
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.GET("/protected", JWTAuthMiddleware(), func(c *gin.Context) {
		if c.GetString("userID") != "user-123" {
			t.Error("authenticated identity missing")
		}
		c.Status(http.StatusNoContent)
	})
	for _, header := range []string{token, "Bearer " + token} {
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", header)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != http.StatusNoContent {
			t.Fatalf("valid header rejected: %s", response.Body.String())
		}
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/protected", nil))
	if response.Code == http.StatusNoContent {
		t.Fatal("unauthenticated request reached handler")
	}
}
