package twitter

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

func buildOAuthHeader(method, rawURL, consumerKey, consumerSecret, accessToken, accessTokenSecret string) (string, error) {
	nonce, err := generateNonce()
	if err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}
	timestamp := fmt.Sprintf("%d", time.Now().Unix())

	oauthParams := map[string]string{
		"oauth_consumer_key":     consumerKey,
		"oauth_nonce":            nonce,
		"oauth_signature_method": "HMAC-SHA1",
		"oauth_timestamp":        timestamp,
		"oauth_token":            accessToken,
		"oauth_version":          "1.0",
	}

	paramStr := buildParamString(oauthParams)
	sigBase := strings.Join([]string{
		strings.ToUpper(method),
		percentEncode(rawURL),
		percentEncode(paramStr),
	}, "&")

	signingKey := percentEncode(consumerSecret) + "&" + percentEncode(accessTokenSecret)
	signature, err := hmacSHA1Base64(signingKey, sigBase)
	if err != nil {
		return "", fmt.Errorf("compute HMAC-SHA1: %w", err)
	}
	oauthParams["oauth_signature"] = signature

	parts := make([]string, 0, len(oauthParams))
	for k, v := range oauthParams {
		parts = append(parts, fmt.Sprintf(`%s="%s"`, percentEncode(k), percentEncode(v)))
	}
	sort.Strings(parts)
	return "OAuth " + strings.Join(parts, ", "), nil
}

func buildParamString(params map[string]string) string {
	pairs := make([]string, 0, len(params))
	for k, v := range params {
		pairs = append(pairs, percentEncode(k)+"="+percentEncode(v))
	}
	sort.Strings(pairs)
	return strings.Join(pairs, "&")
}

func percentEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isUnreserved(c) {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func isUnreserved(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
		c == '-' || c == '.' || c == '_' || c == '~'
}

func hmacSHA1Base64(key, data string) (string, error) {
	mac := hmac.New(sha1.New, []byte(key))
	if _, err := mac.Write([]byte(data)); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(mac.Sum(nil)), nil
}

func generateNonce() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func setOAuthHeader(req *http.Request, consumerKey, consumerSecret, accessToken, accessTokenSecret string) error {
	header, err := buildOAuthHeader(req.Method, req.URL.String(), consumerKey, consumerSecret, accessToken, accessTokenSecret)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", header)
	return nil
}
