package onlyoffice_convert

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
)

// jwtHS256 firma payload como lo espera ONLYOFFICE (y como lo hacía el servidor Python).
func jwtHS256(payload any, secret string) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	encode := base64.RawURLEncoding.EncodeToString
	signed := encode([]byte(`{"alg":"HS256","typ":"JWT"}`)) + "." + encode(body)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signed))
	return signed + "." + encode(mac.Sum(nil)), nil
}

// conversion es lo que se firma para ONLYOFFICE (el orden de los campos es el del servidor Python).
type conversion struct {
	Async      bool   `json:"async"`
	Filetype   string `json:"filetype"`
	Key        string `json:"key"`
	Outputtype string `json:"outputtype"`
	Title      string `json:"title"`
	URL        string `json:"url"`
	Exp        int64  `json:"exp"`
}
