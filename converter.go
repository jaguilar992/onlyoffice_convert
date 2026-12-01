// Package onlyoffice_convert convierte DOCX → PDF con un servidor ONLYOFFICE (Document Server, servicio de
// conversión con JWT).
//
// ONLYOFFICE no recibe el archivo: lo descarga de una URL. Por eso el DOCX se publica con una URL de un solo
// uso (/files/<token>.docx, ver SharedFiles) que tu servidor HTTP debe atender con Converter.Shared.Get; se
// consulta la conversión hasta que termina y se devuelve el PDF. Los errores son *Error, con su Kind y un
// mensaje para el usuario (en español).
package onlyoffice_convert

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"
)

// Converter convierte con el servidor ONLYOFFICE de URL, firmando con Secret.
type Converter struct {
	URL    string // p. ej. http://192.168.1.50; vacío = sin conversión
	Secret string // secreto JWT de ONLYOFFICE
	// PublicURL es la dirección con que ONLYOFFICE alcanza este puente; vacío = automática (la IP de este
	// equipo hacia ONLYOFFICE y el puerto en que escucha).
	PublicURL    string
	Shared       *SharedFiles  // los DOCX que ONLYOFFICE descarga; tu servidor los sirve en /files/<token>.docx
	PollInterval time.Duration // entre consultas a ONLYOFFICE
	MaxPolls     int
	Client       *http.Client
}

// New consulta cada segundo, hasta 3 minutos.
func New(url, secret, publicURL string) *Converter {
	return &Converter{
		URL: strings.TrimRight(url, "/"), Secret: secret, PublicURL: strings.TrimRight(publicURL, "/"),
		Shared: &SharedFiles{}, PollInterval: time.Second, MaxPolls: 180, Client: &http.Client{},
	}
}

// Enabled dice si hay ONLYOFFICE configurado.
func (c *Converter) Enabled() bool { return c.URL != "" && c.Secret != "" }

// Convert devuelve el PDF de docx. port es el puerto en que escucha el puente (para la URL automática).
func (c *Converter) Convert(ctx context.Context, port int, docx []byte, title string) ([]byte, error) {
	if !c.Enabled() {
		return nil, newError(Unavailable, "El servidor no tiene ONLYOFFICE configurado para convertir DOCX")
	}
	unreachable := func(err error) error {
		return newError(Unreachable, "No se pudo conectar a ONLYOFFICE: %v", err)
	}
	public := c.PublicURL
	if public == "" {
		address, err := localAddressTowards(c.URL)
		if err != nil {
			return nil, unreachable(err)
		}
		public = fmt.Sprintf("http://%s", net.JoinHostPort(address, fmt.Sprint(port)))
	}

	token := c.Shared.Add(docx, 10*time.Minute)
	defer c.Shared.Remove(token)
	key := make([]byte, 16)
	rand.Read(key)
	name := strings.TrimSuffix(title, filepath.Ext(title))
	if name == "" {
		name = "documento"
	}
	payload := conversion{
		Async: true, Filetype: "docx", Key: hex.EncodeToString(key), Outputtype: "pdf",
		Title: name + ".pdf", URL: public + "/files/" + token + ".docx", Exp: time.Now().Unix() + 300,
	}
	jwt, err := jwtHS256(payload, c.Secret)
	if err != nil {
		return nil, err
	}
	request, _ := json.Marshal(map[string]string{"token": jwt})
	endpoint := c.URL + "/converter?shardkey=" + url.QueryEscape(payload.Key)

	for range c.MaxPolls {
		reply, err := c.fetch(ctx, http.MethodPost, endpoint, request, 20*time.Second)
		if err != nil {
			return nil, unreachable(err)
		}
		var result struct {
			Error      any    `json:"error"`
			EndConvert bool   `json:"endConvert"`
			FileURL    string `json:"fileUrl"`
		}
		if err := json.Unmarshal(reply, &result); err != nil {
			return nil, newError(Failed, "ONLYOFFICE respondió algo inesperado: %v", err)
		}
		if code := fmt.Sprint(result.Error); result.Error != nil && code != "0" && code != "" && code != "false" {
			return nil, newError(Failed, "ONLYOFFICE devolvió el error %s", code)
		}
		if result.EndConvert {
			pdf, err := c.fetch(ctx, http.MethodGet, result.FileURL, nil, 60*time.Second)
			if err != nil {
				return nil, unreachable(err)
			}
			if !bytes.HasPrefix(pdf, []byte("%PDF")) {
				return nil, newError(Failed, "ONLYOFFICE no devolvió un PDF válido")
			}
			return pdf, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(c.PollInterval):
		}
	}
	return nil, newError(Timeout, "ONLYOFFICE tardó demasiado en convertir")
}

// fetch hace una petición a ONLYOFFICE (JSON si lleva cuerpo) y devuelve lo que respondió; un estado ≥ 400
// también es error.
func (c *Converter) fetch(ctx context.Context, method, endpoint string, body []byte, timeout time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Accept", "application/json")
	}
	response, err := c.Client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %s", response.Status)
	}
	return io.ReadAll(response.Body)
}

// localAddressTowards es la IP de este equipo en la red por la que se llega a ONLYOFFICE.
func localAddressTowards(base string) (string, error) {
	parsed, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	port := parsed.Port()
	if port == "" {
		port = "80"
	}
	conn, err := net.Dial("udp", net.JoinHostPort(parsed.Hostname(), port)) // UDP: no envía nada
	if err != nil {
		return "", err
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP.String(), nil
}
