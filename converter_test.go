package onlyoffice_convert

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Mismo JWT que onlyoffice.jwt_hs256 del servidor Python para el mismo contenido.
func TestJWTMatchesPythonServer(t *testing.T) {
	jwt, err := jwtHS256(conversion{Async: true, Filetype: "docx", Key: "abc", Outputtype: "pdf", Title: "carta.pdf",
		URL: "http://192.168.1.11:8631/files/t.docx", Exp: 1700000300}, "secreto")
	want := "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJhc3luYyI6dHJ1ZSwiZmlsZXR5cGUiOiJkb2N4Iiwia2V5IjoiYWJjIiwib3V0cHV0dHlwZSI6InBkZiIsInRpdGxlIjoiY2FydGEucGRmIiwidXJsIjoiaHR0cDovLzE5Mi4xNjguMS4xMTo4NjMxL2ZpbGVzL3QuZG9jeCIsImV4cCI6MTcwMDAwMDMwMH0.oM3m1SX4cRfg3tYLkewyOCBojFvTXTl97MINLZInWDk"
	if err != nil || jwt != want {
		t.Errorf("jwt:\n got %s\nwant %s", jwt, want)
	}
}

func TestSharedFilesExpireAndAreRemoved(t *testing.T) {
	var shared SharedFiles
	token := shared.Add([]byte("a"), time.Minute)
	if data, ok := shared.Get(token); !ok || string(data) != "a" || len(token) != 32 {
		t.Errorf("recién publicado: %q %v (token %q)", data, ok, token)
	}
	shared.Remove(token)
	if _, ok := shared.Get(token); ok {
		t.Error("sigue publicado después de quitarlo")
	}
	old := shared.Add([]byte("b"), -time.Second)
	if _, ok := shared.Get(old); ok {
		t.Error("vencido y publicado")
	}
	shared.Add([]byte("c"), time.Minute) // limpia los vencidos
	if len(shared.files) != 1 {
		t.Errorf("quedan %d archivos", len(shared.files))
	}
}

// bridgeFiles sirve /files/<token>.docx como el puente.
func bridgeFiles(t *testing.T, shared *SharedFiles) *httptest.Server {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/files/"), ".docx")
		if data, ok := shared.Get(token); ok {
			w.Write(data)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)
	return server
}

// newTestConverter: ONLYOFFICE falso (secreto "jwt") que alcanza el puente por publicURL; consultas rápidas.
func newTestConverter(t *testing.T) (*Converter, *fakeOnlyoffice) {
	office := newFakeOnlyoffice(t, "jwt")
	converter := New(office.URL+"/", "jwt", "")
	converter.PublicURL = bridgeFiles(t, converter.Shared).URL
	converter.PollInterval, converter.MaxPolls = time.Millisecond, 3
	return converter, office
}

func TestConvertDOCXThroughOnlyoffice(t *testing.T) {
	converter, office := newTestConverter(t)
	office.SetReply(func(poll int) string {
		if poll == 1 {
			return `{"endConvert": false, "percent": 50}` // todavía convirtiendo: vuelve a consultar
		}
		return ""
	})
	pdf, err := converter.Convert(context.Background(), 8631, []byte("PK\x03\x04contenido"), "carta.docx")
	if err != nil || string(pdf) != "%PDF-1.7\n" {
		t.Fatalf("pdf %q, error %v", pdf, err)
	}
	if string(office.Fetched()) != "PK\x03\x04contenido" || office.Polls() != 2 || office.Title() != "carta.pdf" {
		t.Errorf("ONLYOFFICE descargó %q en %d consultas, título %q", office.Fetched(), office.Polls(), office.Title())
	}
	if len(converter.Shared.files) != 0 {
		t.Error("el DOCX sigue publicado después de convertir")
	}
}

func TestConvertDOCXErrors(t *testing.T) {
	code := func(err error) string {
		var convertErr *Error
		if errors.As(err, &convertErr) {
			return convertErr.Kind.String() + " " + convertErr.Message
		}
		return "?" + err.Error()
	}
	docx := []byte("PK")

	converter, office := newTestConverter(t)
	office.SetReply(func(int) string { return `{"error": -4}` })
	_, err := converter.Convert(context.Background(), 8631, docx, "carta.docx")
	if got := code(err); got != "failed ONLYOFFICE devolvió el error -4" {
		t.Errorf("error de ONLYOFFICE: %s", got)
	}

	office.SetReply(func(int) string { return `{"endConvert": false}` })
	_, err = converter.Convert(context.Background(), 8631, docx, "carta.docx")
	if got := code(err); got != "timeout ONLYOFFICE tardó demasiado en convertir" || office.Polls() != 4 {
		t.Errorf("sin terminar: %s (%d consultas)", got, office.Polls())
	}

	office.SetReply(func(int) string { return `no es JSON` })
	_, err = converter.Convert(context.Background(), 8631, docx, "carta.docx")
	if got := code(err); !strings.HasPrefix(got, "failed ONLYOFFICE respondió algo inesperado") {
		t.Errorf("respuesta rara: %s", got)
	}

	office.SetReply(nil)
	office.SetPDF("<html>")
	_, err = converter.Convert(context.Background(), 8631, docx, "carta.docx")
	if got := code(err); got != "failed ONLYOFFICE no devolvió un PDF válido" {
		t.Errorf("sin PDF: %s", got)
	}

	wrong := *converter
	wrong.Secret = "otro"
	_, err = wrong.Convert(context.Background(), 8631, docx, "carta.docx")
	if got := code(err); !strings.HasPrefix(got, "unreachable No se pudo conectar a ONLYOFFICE: HTTP 403") {
		t.Errorf("firma rechazada: %s", got)
	}

	down := *converter
	down.URL = "http://127.0.0.1:9"
	_, err = down.Convert(context.Background(), 8631, docx, "carta.docx")
	if got := code(err); !strings.HasPrefix(got, "unreachable No se pudo conectar a ONLYOFFICE:") {
		t.Errorf("apagado: %s", got)
	}

	unconfigured := New("http://x", "", "")
	_, err = unconfigured.Convert(context.Background(), 8631, docx, "carta.docx")
	var convertErr *Error
	if unconfigured.Enabled() || !errors.As(err, &convertErr) || convertErr.Kind != Unavailable {
		t.Errorf("sin configurar: %v", err)
	}
}

// Sin public_url, ONLYOFFICE recibe la IP de este equipo hacia ONLYOFFICE y el puerto en que escucha el puente.
func TestConvertDOCXPublicURLIsAutomatic(t *testing.T) {
	office := newFakeOnlyoffice(t, "jwt")
	converter := New(office.URL, "jwt", "")
	converter.PollInterval, converter.MaxPolls = time.Millisecond, 2
	files := bridgeFiles(t, converter.Shared)
	_, port, _ := strings.Cut(strings.TrimPrefix(files.URL, "http://"), ":")
	portNumber, _ := strconv.Atoi(port)
	if _, err := converter.Convert(context.Background(), portNumber, []byte("PK1"), "carta.docx"); err != nil {
		t.Fatal(err)
	}
	if string(office.Fetched()) != "PK1" {
		t.Errorf("ONLYOFFICE no pudo descargar el DOCX por la URL automática: %q", office.Fetched())
	}
}
