package onlyoffice_convert

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeOnlyoffice imita un Document Server: valida la firma del JWT, descarga el DOCX de la URL firmada (del
// puente) y responde lo que diga SetReply o, si no, que terminó, con un PDF que se descarga por GET.
type fakeOnlyoffice struct {
	URL    string // dirección del servidor falso
	Secret string // con el que se firman las peticiones

	mu      sync.Mutex
	fetched []byte
	title   string
	polls   int
	reply   func(poll int) string
	pdf     string
}

// newFakeOnlyoffice arranca el servidor falso; se cierra al terminar la prueba.
func newFakeOnlyoffice(t testing.TB, secret string) *fakeOnlyoffice {
	f := &fakeOnlyoffice{Secret: secret, pdf: "%PDF-1.7\n"}
	server := httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(server.Close)
	f.URL = server.URL
	return f
}

func (f *fakeOnlyoffice) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet { // la descarga del PDF convertido
		f.mu.Lock()
		pdf := f.pdf
		f.mu.Unlock()
		io.WriteString(w, pdf)
		return
	}
	var body struct{ Token string }
	json.NewDecoder(r.Body).Decode(&body)
	parts := strings.Split(body.Token, ".")
	if len(parts) != 3 {
		http.Error(w, "token inválido", http.StatusBadRequest)
		return
	}
	mac := hmac.New(sha256.New, []byte(f.Secret))
	mac.Write([]byte(parts[0] + "." + parts[1]))
	if base64.RawURLEncoding.EncodeToString(mac.Sum(nil)) != parts[2] {
		http.Error(w, "firma inválida", http.StatusForbidden)
		return
	}
	raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var payload struct{ Key, Outputtype, Title, URL string }
	json.Unmarshal(raw, &payload)
	if r.URL.Query().Get("shardkey") != payload.Key || payload.Outputtype != "pdf" {
		http.Error(w, "petición inesperada", http.StatusBadRequest)
		return
	}
	var docx []byte
	if response, err := http.Get(payload.URL); err == nil {
		docx, _ = io.ReadAll(response.Body)
		response.Body.Close()
	}
	f.mu.Lock()
	f.fetched, f.title = docx, payload.Title
	f.polls++
	poll, reply := f.polls, f.reply
	f.mu.Unlock()
	if reply != nil {
		if text := reply(poll); text != "" {
			io.WriteString(w, text)
			return
		}
	}
	json.NewEncoder(w).Encode(map[string]any{"endConvert": true, "fileUrl": f.URL + "/out.pdf"})
}

// SetReply cambia la respuesta JSON de cada consulta (poll desde 1); "" = terminó (lo normal).
func (f *fakeOnlyoffice) SetReply(reply func(poll int) string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reply = reply
}

// SetPDF cambia lo que devuelve la descarga del resultado.
func (f *fakeOnlyoffice) SetPDF(pdf string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pdf = pdf
}

// Fetched es el último DOCX que descargó del puente.
func (f *fakeOnlyoffice) Fetched() []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fetched
}

// Title es el título del último PDF pedido.
func (f *fakeOnlyoffice) Title() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.title
}

// Polls es cuántas consultas de conversión recibió.
func (f *fakeOnlyoffice) Polls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.polls
}
