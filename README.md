# IssoraCore Go

IssoraCore define un contrato común para respuestas REST, validación y paginación. Usa la biblioteca estándar y admite Go 1.22 o superior. Cada aplicación conserva sus rutas, autenticación, permisos, consultas y selección de datos públicos.

La migración está completada. El estado de las comprobaciones y requisitos para publicar la primera versión se encuentra en el [plan de lanzamiento v0.1.0](docs/plan-lanzamiento-v0.1.0.md). El proyecto se distribuye bajo la [licencia MIT](LICENSE).

## Instalación

Desde el módulo de tu aplicación, agrega una revisión publicada de IssoraCore. La ruta del repositorio coincide con el módulo `github.com/davidillanis/issora-gore`. Sustituye `REVISION` por una etiqueta publicada (por ejemplo, `v0.1.0` cuando esté disponible) o por un commit accesible.

```bash
go get github.com/davidillanis/issora-gore@REVISION
```

Para probar una copia local, agrega un reemplazo en el `go.mod` de tu aplicación. Ajusta la ruta al checkout local.

```bash
go mod edit -replace github.com/davidillanis/issora-gore=../issora-core
go get github.com/davidillanis/issora-gore@v0.0.0
```

## API REST

| Operación | Función | Respuesta exitosa |
| --- | --- | --- |
| Consulta por ID | `rest.Get` | 200 con el recurso |
| Alta | `rest.Create` | 201 con el recurso creado |
| Colección | `rest.GetAll` | 200 con una lista. Los slices vacíos y `nil` se devuelven como `[]` |
| Acción | `rest.Execute` | Estado 2xx con cuerpo, salvo 204 y 205 |

### Registrar una consulta

`rest.Get` entrega al resolver el contexto de la petición y el valor del parámetro `{id}`. El resolver devuelve el recurso, si se encontró y cualquier error.

```go
package api

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/davidillanis/issora-gore/rest"
)

type resource struct {
	ID string `json:"id"`
}

func routes(
	find func(context.Context, string) (resource, bool, error),
	logger *slog.Logger,
) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /resources/{id}", rest.Get(find, logger))
	return (rest.Transport{Logger: logger}).WrapMux(mux)
}
```

### Leer las respuestas

Una consulta exitosa a `GET /resources/17` devuelve HTTP 200 y `Content-Type: application/json`.

```json
{"isSuccess":true,"message":"Successful operation","errors":null,"data":{"id":"17"}}
```

Una ausencia devuelve HTTP 404. Desde un callback también puedes devolver `rest.ErrNotFound` para informar que el recurso no existe.

```json
{"isSuccess":false,"message":"Resource not found","errors":["Resource not found"],"data":null}
```

El sobre siempre incluye `isSuccess`, `message`, `errors` y `data`. `code` aparece cuando se suministra un código público. Si falla la serialización o se produce un error inesperado, se devuelve un 500 genérico y el diagnóstico se registra con el `slog.Logger` suministrado, o con `slog.Default()` si se pasa `nil`. Si falla la escritura del cuerpo después de enviar el estado HTTP, el mismo logger registra el estado y el error de escritura.

### Alta, colecciones y acciones

`Create` y `Execute` reciben una `rest.Action[T]` con firma `func(context.Context) (T, error)`. Para un alta, decodifica la entrada en el handler, prepara la validación y devuelve el resultado de `rest.Create` desde un handler adaptado con `Transport.Handle`. Este ejemplo usa un DTO propio y una función de persistencia que aporta la aplicación.

```go
func createResource(
	save func(context.Context, resource) (resource, error),
	logger *slog.Logger,
) http.HandlerFunc {
	transport := rest.Transport{Logger: logger}
	return transport.Handle(func(w http.ResponseWriter, r *http.Request) error {
		var input resource
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			return rest.InvalidRequestBody()
		}
		var validation rest.Validation
		if strings.TrimSpace(input.ID) == "" {
			validation.Details = []string{"id: Required."}
		}
		return rest.Create(w, r, validation, func(ctx context.Context) (resource, error) {
			return save(ctx, input)
		}, logger)
	})
}
```

Agrega `encoding/json` y `strings` a los imports del ejemplo anterior y registra el handler con `mux.Handle("POST /resources", createResource(save, logger))`.

- `rest.Create` devuelve 201 con el valor creado. Un resultado que se serializa como `null` produce un 500.
- Llama a `rest.GetAll(w, r, list, logger)` desde un handler de colección. `list` devuelve `([]T, error)` y recibe el contexto de la petición. Una consulta exitosa con un slice vacío o `nil` produce `"data":[]`.
- Llama a `rest.Execute(w, r, http.StatusOK, validation, action, logger)` para una acción que devuelve datos o `null`. Para una ruta que devuelve 204 o 205, escribe el estado directamente con `http.ResponseWriter`.

`Create` y `Execute` ya escriben las respuestas de validación y los errores de sus callbacks. Devuelven un error antes de escribir si reciben una configuración inválida, como un código de validación en blanco o un estado incompatible con `Execute`. Al usar `Transport.Handle`, devuelve ese error al adaptador.

### Errores de aplicación y de transporte

Para devolver un error 4xx propio desde la aplicación, usa `rest.NewPublicError` con un mensaje y detalles aptos para el cliente. El código es opcional. `rest.Transport.Handle` escribe ese contrato cuando un handler devuelve un error antes de enviar la respuesta. Si ya se enviaron cabeceras definitivas, se escribió el cuerpo o se inició el flujo con un flush, el adaptador registra el error y conserva la respuesta. Para controlar el flujo o tomar control de la conexión, usa `http.NewResponseController`. El adaptador conserva las interfaces opcionales `http.Flusher`, `http.Hijacker` y `http.Pusher` del escritor recibido. Las operaciones REST aplican el mismo contrato a los errores que devuelven sus callbacks, incluidos los de entrada como `rest.MissingParameter`.

`rest.NewPublicError(status, message, details, code)` devuelve `(*rest.PublicError, error)`. Usa `[]string{}` cuando el error carezca de detalles y `nil` cuando carezca de código. El mensaje, los detalles individuales y el código, si se suministra, deben tener contenido.

| Situación | API | HTTP |
| --- | --- | --- |
| Recurso inexistente con detalle público | `rest.NotFoundWithDetail(detail)` | 404 |
| Conflicto de negocio | `rest.Conflict(detail)` | 409 |
| Cuerpo ilegible | `rest.InvalidRequestBody()` | 400 |
| Parámetro ausente o inválido | `rest.MissingParameter(name)` o `rest.InvalidParameter(name, expectedType)` | 400 |
| Errores de validación ordenados | `rest.InvalidRequest(details)` | 400 |
| Tipo de contenido incompatible | `rest.UnsupportedMediaType(supported...)` | 415 |

Cuando se indican tipos admitidos, el 415 incluye `Accept` y, para PATCH, también `Accept-Patch`. `Transport.WrapMux` aplica el sobre JSON a los 404 y 405 generados por `http.ServeMux` y conserva `Allow` en el 405. El detalle JSON del 405 enumera los métodos registrados, incluido `HEAD` cuando se declara explícitamente. Cada ruta registrada controla las respuestas que escribe. El destino HTTP `*` se delega directamente a `http.ServeMux`. Al escribir un sobre JSON, los helpers descartan cualquier `Content-Length` preparado previamente y dejan que `net/http` determine la longitud.

## Paginación REST

Para devolver una página con `rest.Execute`, lee `r.URL.RawQuery` con `rest.ParsePageQuery`. Esta función rechaza la codificación inválida, los parámetros de paginación repetidos y los valores con formato incorrecto. El resultado es un `rest.PageRequestDTO`. Su método `Resolve` aplica los valores predeterminados y la política del endpoint. Con la página resuelta, los registros y el total de coincidencias, `rest.NewPageResponseDTO` construye el `rest.PageResponseDTO[T]` que se publica en `data`. [Ejemplo ejecutable](rest/example_page_test.go)

| Parámetro | Comportamiento |
| --- | --- |
| `page` | Índice desde cero. Ausente o negativo se resuelve a 0. |
| `size` | Admite valores de 1 a 100. Ausente o fuera de ese intervalo se resuelve a 10. |
| `sortBy` | Vacío o en blanco omite la ordenación. Con política, el nombre debe coincidir con un campo permitido. |
| `direction` | Admite `ASC` y `DESC`. El valor predeterminado es `ASC`. |

En endpoints públicos, resuelve la página con una `PagePolicy` que fije los campos admitidos y el límite inclusivo de `Offset = Page × Size`. Propaga los errores a `Transport.Handle` para responder con 400 ante entradas inválidas. Aplica un orden predeterminado estable en el repositorio y usa un identificador único para desempatar. El repositorio recibe los valores resueltos y devuelve los registros de la página junto con el total de la consulta. La respuesta incluye `content`, `page`, `size`, `totalElements` y `totalPages`. Una página vacía conserva sus metadatos y devuelve `content: []`. Si el repositorio entrega un total negativo o registros que exceden la página o el total disponible, `rest.Execute` registra el fallo de serialización y devuelve un 500 genérico.

## Validación de modelos en REST

Las proyecciones de usuario copian sus campos puntero para que el resultado pueda modificarse de forma independiente. [Contratos de modelos](model/README.md)

La validación de correo de `model.UserCreateRequest` comprueba los límites de los dominios ASCII y la posición de los guiones en sus etiquetas.

Los importes JSON de tipo `model.Decimal` conservan su representación y admiten el rango de escala de `BigDecimal` de Java.

Construye la validación con `rest.Validation{Details: model.ValidationDetails(input.Validate())}` y pásala a `rest.Create` o `rest.Execute`. Cada detalle conserva el orden original y se presenta como `campo: mensaje` cuando hay campo. Las violaciones de objeto conservan su mensaje completo. Una lista vacía permite continuar. Si hay violaciones, la operación responde con 400 antes de ejecutar la acción. [Ejemplo ejecutable](model/example_validation_test.go)

## DTO y utilidades

- Importa `github.com/davidillanis/issora-gore/model` para compartir DTO de usuarios, dispositivos, notificaciones, billeteras y transacciones. `model.Decimal` conserva la escala de los números JSON y `model.LocalDate` y `model.LocalDateTime` representan fechas sin zona. [Contrato de los DTO](model/README.md)
- Importa `github.com/davidillanis/issora-gore/util` para usar `ParseFields(input, ignored...)` con listas de campos separadas por comas o `PeruClock(nil)` para obtener un reloj en `America/Lima`. Pasa una función `func() time.Time` como fuente al probar con un instante fijo. La pertenencia a polígonos y zonas incluye vértices y aristas. Dentro del rectángulo delimitado por los extremos de cada arista se admite una distancia perpendicular de hasta `1e-10` grados. Las funciones geográficas también permiten medir distancias en kilómetros con `HaversineKM` y calcular una puntuación con `DistanceScore`.

## Verificación

Ejecuta `go test ./...`, `go test -race ./...` y `go vet ./...`. El flujo de Go comprueba además que la cobertura de sentencias del módulo se mantenga en 100 %. Para contrastar el contrato HTTP con IssoraCore Java, usa el [consumidor independiente](consumer-smoke/README.md). El [plan de migración](PLAN-MIGRACION.md) registra los contratos y el [plan de lanzamiento](docs/plan-lanzamiento-v0.1.0.md) los criterios de publicación.

## Diseño y arquitectura

- [Propósito, alcance y decisiones de diseño](DISENO-ISSORACORE.md)
- [Arquitectura e integración en una aplicación](docs/arquitectura.md)
