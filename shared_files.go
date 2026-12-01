package onlyoffice_convert

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"
)

// SharedFiles guarda los archivos que ONLYOFFICE descarga con una URL de un solo uso.
type SharedFiles struct {
	mu    sync.Mutex
	files map[string]sharedFile
}

type sharedFile struct {
	data    []byte
	expires time.Time
}

// Add publica data por ttl y devuelve su token.
func (s *SharedFiles) Add(data []byte, ttl time.Duration) string {
	raw := make([]byte, 24)
	rand.Read(raw)
	token := base64.RawURLEncoding.EncodeToString(raw)
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if s.files == nil {
		s.files = map[string]sharedFile{}
	}
	for key, file := range s.files {
		if !file.expires.After(now) {
			delete(s.files, key)
		}
	}
	s.files[token] = sharedFile{data, now.Add(ttl)}
	return token
}

// Get devuelve el archivo si existe y no venció.
func (s *SharedFiles) Get(token string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	file, ok := s.files[token]
	if !ok || !file.expires.After(time.Now()) {
		return nil, false
	}
	return file.data, true
}

// Remove deja de publicar el archivo.
func (s *SharedFiles) Remove(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.files, token)
}
