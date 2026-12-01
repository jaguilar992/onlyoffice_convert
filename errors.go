package onlyoffice_convert

import "fmt"

// Kind es qué salió mal al convertir.
type Kind int

const (
	Unavailable Kind = iota + 1 // no hay ONLYOFFICE configurado (URL o secreto vacíos)
	Unreachable                 // no se pudo hablar con ONLYOFFICE (red, HTTP ≥ 400, firma rechazada)
	Failed                      // ONLYOFFICE respondió un error, algo que no se entiende o algo que no es un PDF
	Timeout                     // no terminó dentro de MaxPolls consultas
)

func (k Kind) String() string {
	switch k {
	case Unavailable:
		return "unavailable"
	case Unreachable:
		return "unreachable"
	case Failed:
		return "failed"
	case Timeout:
		return "timeout"
	}
	return fmt.Sprintf("Kind(%d)", int(k))
}

// Error es un error de la conversión: qué pasó (Kind) y un mensaje para el usuario.
type Error struct {
	Kind    Kind
	Message string
}

func (e *Error) Error() string { return e.Message }

func newError(kind Kind, format string, args ...any) *Error {
	return &Error{Kind: kind, Message: fmt.Sprintf(format, args...)}
}
