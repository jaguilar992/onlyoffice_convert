# onlyoffice_convert

Convierte **DOCX → PDF** con un servidor [ONLYOFFICE Document Server](https://api.onlyoffice.com/docs/docs-api/additional-api/conversion-api/request/)
(servicio de conversión con JWT). Sin dependencias.

ONLYOFFICE no recibe el archivo: lo **descarga de una URL**. Por eso el DOCX se publica un momento en
`/files/<token>.docx` (de un solo uso) y tu servidor HTTP debe atender esa ruta con `Converter.Shared.Get`.

```go
import "github.com/jaguilar992/onlyoffice_convert"

converter := onlyoffice_convert.New("http://192.168.1.50", secreto, "") // "" = URL pública automática

http.HandleFunc("GET /files/{token}", func(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSuffix(r.PathValue("token"), ".docx")
	if docx, ok := converter.Shared.Get(token); ok {
		w.Write(docx)
		return
	}
	http.NotFound(w, r)
})

pdf, err := converter.Convert(ctx, 8631, docx, "carta.docx") // 8631: el puerto en que escucha tu servidor
var convertErr *onlyoffice_convert.Error
if errors.As(err, &convertErr) {
	// convertErr.Kind: Unavailable, Unreachable, Failed o Timeout; convertErr.Message, para el usuario.
}
```

- **URL pública**: la que usa ONLYOFFICE para descargar el DOCX. Vacía, se arma con la IP de este equipo hacia
  ONLYOFFICE y el puerto que le pases a `Convert`.
- **Consultas**: cada `PollInterval` (1 s), hasta `MaxPolls` (180). El contexto cancela la conversión.
- **Errores**: `*Error` con `Kind` y un mensaje en español listo para mostrar.

## Pruebas

```sh
go test ./...   # con un ONLYOFFICE falso que valida la firma y descarga el DOCX
```

Licencia MIT.
