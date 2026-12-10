# issora-gore

issora-gore define un contrato común para respuestas REST, validación y paginación. Usa la biblioteca estándar y admite Go 1.22 o superior. Cada aplicación conserva sus rutas, autenticación, permisos, consultas y selección de datos públicos.

La migración inicial está completada. Java es una referencia opcional para evaluar mejoras, no una exigencia de paridad exacta ni un requisito de publicación. El estado de las comprobaciones y requisitos para publicar la primera versión se encuentra en el [plan de lanzamiento v0.1.0](docs/plan-lanzamiento-v0.1.0.md). El proyecto se distribuye bajo la [licencia MIT](LICENSE).

## Instalación

Desde el módulo de tu aplicación, agrega una revisión publicada de issora-gore. La ruta del repositorio coincide con el módulo `github.com/davidillanis/issora-gore`. Sustituye `REVISION` por una etiqueta publicada (por ejemplo, `v0.1.0` cuando esté disponible) o por un commit accesible.

```bash
go get github.com/davidillanis/issora-gore@REVISION
```

Para probar una copia local, agrega un reemplazo en el `go.mod` de tu aplicación. Ajusta la ruta al checkout local.

```bash
go mod edit -replace github.com/davidillanis/issora-gore=../issora-gore
go get github.com/davidillanis/issora-gore@v0.0.0
```

En este caso `v0.0.0` es un requisito local de prueba, **no** una versión publicada: `replace` hace que Go lea el checkout indicado. El módulo `consumer-smoke/` contiene un ejemplo independiente de esta configuración. Cuando `v0.1.0` esté publicada y comprobada, retira el reemplazo en tu aplicación e instala la etiqueta:

```bash
go mod edit -dropreplace=github.com/davidillanis/issora-gore
go get github.com/davidillanis/issora-gore@v0.1.0
go test ./...
```

No uses ese comando para verificar la publicación antes de que el commit, la etiqueta y los flujos de CI estén disponibles en GitHub. El nombre del directorio local no tiene que coincidir con el del módulo; sí deben coincidir la ruta de importación, el `module` de `go.mod` y la ubicación pública.

## API REST

| Operación | Función | Respuesta exitosa |
| --- | --- | --- |
| Consulta por ID | `rest.Get` | 200 con el recurso |
| Alta | `rest.Create` | 201 con el recurso creado |
| Colección | `rest.GetAll` | 200 con una lista. Los slices vacíos y `nil` se devuelven como `[]` |
| Acción | `rest.Execute` | Estado 2xx con cuerpo, salvo 204 y 205 |

### Conectar rutas, repositorio y validación

El consumidor proporciona las rutas, los DTO públicos y las funciones que acceden a los datos. `rest.Get` entrega al resolver el contexto de la petición y el valor de `{id}`. El resolver devuelve `(recurso, encontrado, error)`; `false` sin error significa 404, mientras que un error tiene prioridad sobre el valor y sobre `encontrado`. Este ejemplo conecta consulta, alta y listado a un repositorio de la aplicación (no incluye persistencia ni autenticación):

```go
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"

	"github.com/davidillanis/issora-gore/rest"
)

type resource struct {
	ID string `json:"id"`
}

func routes(
	find func(context.Context, string) (resource, bool, error),
	save func(context.Context, resource) (resource, error),
	list func(context.Context) ([]resource, error),
	logger *slog.Logger,
) http.Handler {
	transport := rest.Transport{Logger: logger}
	mux := http.NewServeMux()
	mux.Handle("GET /resources/{id}", rest.Get(find, logger))
	mux.Handle("GET /resources", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest.GetAll(w, r, list, logger)
	}))
	mux.Handle("POST /resources", transport.Handle(func(w http.ResponseWriter, r *http.Request) error {
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			return rest.UnsupportedMediaType("application/json")
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // Límite de entrada: 1 MiB.
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		var input resource
		if err := decoder.Decode(&input); err != nil {
			return rest.InvalidRequestBody()
		}
		if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
			return rest.InvalidRequestBody() // Rechaza JSON adicional.
		}
		var validation rest.Validation
		if strings.TrimSpace(input.ID) == "" {
			validation.Details = []string{"id: Required."}
		}
		return rest.Create(w, r, validation, func(ctx context.Context) (resource, error) {
			return save(ctx, input)
		}, logger)
	}))
	return transport.WrapMux(mux)
}
```

El handler limita el cuerpo, exige JSON, rechaza propiedades desconocidas y comprueba que haya un único valor JSON. Estas son **decisiones del consumidor**, no validaciones automáticas de `rest.Create`. Adapta el límite, el tipo de contenido y el DTO a tu endpoint. Coloca autenticación, permisos y control transaccional en la aplicación antes de acceder al repositorio; evita publicar directamente entidades de dominio con campos sensibles. `Transport.Handle` convierte errores devueltos antes de escribir; `WrapMux` formatea los 404 y 405 que genera `http.ServeMux`. Para una ruta que escriba su propio error o un cuerpo vacío, el transporte no altera esa respuesta.

Para comprobar la integración sin base de datos, usa `net/http/httptest` con funciones de repositorio de prueba:

```go
func TestRoutes(t *testing.T) {
	saves := 0
	handler := routes(
		func(_ context.Context, id string) (resource, bool, error) {
			return resource{ID: id}, id == "17", nil
		},
		func(_ context.Context, input resource) (resource, error) {
			saves++
			return input, nil
		},
		func(context.Context) ([]resource, error) { return nil, nil },
		nil,
	)
	check := func(method, target, body, wantBody string, wantStatus int) {
		t.Helper()
		request := httptest.NewRequest(method, target, strings.NewReader(body))
		if method == http.MethodPost {
			request.Header.Set("Content-Type", "application/json")
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != wantStatus || response.Body.String() != wantBody ||
			response.Header().Get("Content-Type") != "application/json" {
			t.Fatalf("%s %s: status=%d, body=%s", method, target, response.Code, response.Body.String())
		}
	}
	check("GET", "/resources/17", "",
		`{"isSuccess":true,"message":"Successful operation","errors":null,"data":{"id":"17"}}`, 200)
	check("GET", "/resources/absent", "",
		`{"isSuccess":false,"message":"Resource not found","errors":["Resource not found"],"data":null}`, 404)
	check("POST", "/resources", `{"id":""}`,
		`{"isSuccess":false,"message":"Validation failed","errors":["id: Required."],"data":null}`, 400)
	check("GET", "/resources", "",
		`{"isSuccess":true,"message":"Successful operation","errors":null,"data":[]}`, 200)
	if saves != 0 {
		t.Fatalf("la validación ejecutó save %d veces", saves)
	}
}
```

Añade `net/http/httptest` y `testing` a los imports del archivo de prueba. Los tests HTTP más amplios, incluido el consumidor en un módulo independiente, están en [`consumer-smoke/`](consumer-smoke/).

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

`Create` y `Execute` reciben una `rest.Action[T]` con firma `func(context.Context) (T, error)`. El contexto es el de la petición: pásalo al servicio y a la consulta para propagar cancelaciones. No ejecutes la acción antes de validar: `rest.Create` y `rest.Execute` omiten el callback cuando `Validation.Details` no está vacío.

- `rest.Create` devuelve 201 con el valor creado. Un resultado que se serializa como `null` produce un 500.
- `rest.GetAll(w, r, list, logger)` devuelve 200 con una colección. `list` recibe el contexto y devuelve `([]T, error)`; tanto el slice vacío como `nil` sin error producen `"data":[]`.
- `rest.Execute(w, r, http.StatusOK, validation, action, logger)` sirve para una acción con estado 2xx y resultado que puede ser `null`. No admite 204 ni 205: para esas rutas escribe solo `w.WriteHeader(http.StatusNoContent)` o `w.WriteHeader(http.StatusResetContent)`, sin sobre JSON.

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

Ejecuta `go test ./...`, `go test -race ./...` y `go vet ./...`. El flujo de Go comprueba además que la cobertura de sentencias del módulo se mantenga en 100 %. Para contrastar opcionalmente el contrato HTTP con IssoraCore Java, usa el [consumidor independiente](consumer-smoke/README.md); las diferencias intencionales pueden mejorar el contrato Go. El [plan de migración](PLAN-MIGRACION.md) registra los contratos históricos y el [plan de lanzamiento](docs/plan-lanzamiento-v0.1.0.md) los criterios actuales de publicación.

## Diseño y arquitectura

- [Propósito, alcance y decisiones de diseño](DISENO-ISSORA-GORE.md)
- [Arquitectura e integración en una aplicación](docs/arquitectura.md)
