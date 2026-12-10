# Migración de IssoraCore Java a issora-gore

**Estado: migración inicial completada.** Los seis pasos de este documento están implementados; la comparación local Java↔Go con la revisión de referencia `bf1390e92417c36fadee977554b2534b31bc4a20` pasó históricamente. Este documento conserva los contratos y las decisiones históricas; Java es ahora referencia opcional para mejoras, no requisito de paridad exacta ni de publicación. Los requisitos vigentes están en el [plan de lanzamiento v0.1.0](docs/plan-lanzamiento-v0.1.0.md).

La primera entrega será un módulo importable con la semántica de la consulta REST por ID. El módulo usará solo la biblioteca estándar de Go. Las aplicaciones conservarán sus rutas, autenticación, permisos, consultas, transacciones y selección de datos públicos. La paginación REST entra en el alcance por su uso demostrado en `/catalog/page`. GraphQL y la API deprecada `BaseResponseUtils` quedan fuera del alcance. La referencia REST para el módulo Go es `RestResponses`. La API recomendada en Go es `rest.Get`, `rest.Create`, `rest.GetAll` y `rest.Execute`.

## Contratos que se deben preservar

### Consulta REST por ID

`/resources/{id}` pertenece al consumidor de prueba. El contrato reutilizable es el de `RestResponses.get`, que ejecuta una sola vez la consulta de la aplicación. Conservar HTTP, tipo de contenido JSON y el cuerpo esperado. Los arrays conservan su orden y las claves se comparan por presencia y valor.

| Caso del consumidor de prueba | HTTP | `message` | `errors` | `data` |
| --- | --- | --- | --- | --- |
| `17` encontrado | 200 | Successful operation | `null` | `{"id":17}` |
| `absent` o `known-missing` | 404 | Resource not found | `["Resource not found"]` | `null` |
| `public-missing` | 404 | Resource not found | `["Check the resource number."]` | `null` |
| `conflict` | 409 | Conflict | `["The resource is already closed."]` | `null` |
| `invalid-fields` | 400 | Invalid fields | `["Fix name.","Fix email."]` | `null` |
| `restricted` | 403 | This resource is restricted. | `[]` | `null` |
| `unexpected`, `null-result` o `spring-error` | 500 | Internal server error | `["An error has occurred"]` | `null` |

La clave exacta es `isSuccess`, verdadera en el 200 y falsa en los errores de la tabla. `code` solo aparece cuando se suministra, por ejemplo `"INVALID_FIELDS"`. `errors` y `data` siempre aparecen. Un error de ausencia solo publica el detalle marcado como público. El conflicto usa `Conflict` cuando su detalle queda vacío o en blanco. El 500 registra el diagnóstico en el servidor y devuelve el texto público fijo, incluso ante un estado HTTP lanzado mediante una excepción de Spring dentro de la consulta. El equivalente de una respuesta de repositorio inválida deberá distinguirse de una ausencia válida. [Prueba HTTP](../../Java/IssoraCore/consumer-smoke/src/test/java/com/issora/core/test/RestContractSmokeTest.java)

### Resto de la superficie REST

| Capacidad | Comportamiento actual |
| --- | --- |
| Errores públicos | Solo 4xx. Mensaje, detalles individuales y código, cuando se aporta, deben tener contenido. La lista puede estar vacía y se copia conservando su orden. La fábrica de mensajes predeterminados tiene textos en español y usa `Error del cliente` para estados desconocidos. |
| Alta y validación | `create` devuelve 201 con datos. Devuelve 400 con `Validation failed`, errores ordenados de campo y globales en formato `campo: mensaje` u `objeto: mensaje` y código opcional. Con validación fallida se omite la acción. Una creación nula produce 500. |
| Colecciones y acciones | `getAll` devuelve 200 con la lista en `data`, incluso `[]`. La referencia Java devuelve 500 para una lista nula. La API Go publica `[]` cuando la consulta devuelve un slice `nil` sin error. `execute` admite un 2xx con cuerpo, excluye 204 y 205, y acepta `data: null`. También puede aplicar validación antes de la acción. |
| Paginación REST | Índice desde cero. Página negativa o ausente se normaliza a 0. Tamaño ausente o fuera de 1–100 se normaliza a 10. Sin `sortBy` o con cadena vacía se omite la ordenación. Dirección por defecto ASC. La opción restringida usa una lista de campos de coincidencia exacta y un límite inclusivo de `page × size` antes de consultar. En `data` se conservan `content`, `page`, `size`, `totalElements` y `totalPages`, incluso en páginas vacías con `content: []`. |
| Errores HTTP fuera de la acción | El manejo uniforme se instala explícitamente. Con él se preservan los 400 de cuerpo ilegible, parámetros y validación, el 404 de ruta, el 405 con `Allow`, el 415 con sus cabeceras y detalles aplicables, el error público y el 500 genérico con diagnóstico interno. Las cabeceras y reglas del router real se verifican en cada consumidor. |

En Java, `delete` es una propuesta. Una ruta que ya use 204 debe seguir devolviendo un cuerpo de cero bytes. [Código REST](../../Java/IssoraCore/src/main/java/com/issora/core/rest) · [Pruebas del catálogo](../../Java/IssoraCore/consumer-smoke/src/test/java/com/issora/core/test/CatalogContractSmokeTest.java) · [API propuesta](../../Java/IssoraCore/docs/propuesta-rest-responses.md)

### Modelos y utilidades

- **DTO de integración.** Conservar nombres JSON, tipos, nulabilidad, valores del sistema operativo `ANDROID`, `IOS` y `WEB`, y UUID como cadenas donde los DTO los publican. Las pruebas de billetera fijan importes como números decimales con escala visible (por ejemplo, `12.50`), versión entera y fechas locales como `2026-12-01T10:15:00`, sin zona. La proyección de usuario omite aplicaciones y roles, conserva datos personales y, al reconstruir, deja aplicaciones en nulo para representar información ausente. [Modelos Java](../../Java/IssoraCore/src/main/java/com/issora/core/application/model)
- **Validación de DTO.** Transferencia con ambos usuarios presentes y distintos e importe positivo. Ajuste con usuario, importe distinto de cero y clave de idempotencia con contenido. Notificación múltiple con tokens y mensaje obligatorios. Notificación individual con token obligatorio y título/cuerpo opcionales. Notificación por usuarios conserva destinatarios sin restricciones propias. Alta de usuario con nombre y correo válido. Dispositivo con ID y sistema operativo, modelo y token opcionales. Mantener los grupos de alta y actualización allí donde el consumidor aplique reglas distintas, así como los mensajes que ya se publiquen. [Pruebas de DTO](../../Java/IssoraCore/src/test/java/com/issora/core/application/model)
- **Utilidades.** El parser CSV conserva orden y repetidos, descarta vacíos, aplica exclusiones y falla si no quedan campos. Geografía incluye aristas y vértices, permite pertenencia simultánea a las dos zonas y protege los polígonos oficiales de mutaciones externas. Haversine devuelve kilómetros y la puntuación rechaza no finitos, usa 0.5 para máximo no positivo y acota a [0,1] en el resto. El reloj usa `America/Lima`. [Utilidades Java](../../Java/IssoraCore/src/main/java/com/issora/core/infrastructure/util)
- **Conversión compartida.** Donde se use `MapperObject` como contrato, conservar campos nulos, tolerancia a propiedades desconocidas y exclusiones de primer nivel en mapas. El mapeo de DTO debe mantener el aislamiento entre llamadas. Los métodos derivados de reflexión Java, como `collectionName()` y `listAttributes()`, requieren equivalentes explícitos si algún consumidor usa esos nombres. [Pruebas del mapper](../../Java/IssoraCore/src/test/java/com/issora/core/infrastructure/mapper/MapperObjectTest.java)

## Mejoras propuestas

| Mejora | Beneficio | Efecto en aplicaciones consumidoras |
| --- | --- | --- |
| Consulta tipada con `context.Context` y resultado `valor, encontrado, error`; clasificación explícita con `errors.As` y `errors.Is` | Distingue ausencia y fallo, admite errores envueltos y propaga cancelación hasta la consulta si esta respeta el contexto. | Los integradores Go adaptan su repositorio. Los clientes HTTP conservan el contrato. |
| Construir respuestas con tipos genéricos y serializar antes de escribir cabeceras mediante `encoding/json` y `net/http` | Preserva `null`, `[]` y claves omitidas. Permite responder con 500 coherente ante un fallo de codificación previo a la escritura. | Sin cambios en respuestas serializables. El 500 ante fallo de codificación es una mejora observable que debe fijarse con una prueba propia. |
| Registro inyectable con `log/slog`, operación e identificador de petición cuando esté disponible | Facilita correlacionar el 500 con su causa y mantener separados el diagnóstico y el mensaje público. | La aplicación puede aportar su logger. El formato operativo del log cambia; el cuerpo HTTP se conserva. |
| Validación explícita por operación y manejo de errores HTTP de instalación optativa | Hace visibles las reglas y el orden de errores. Mantiene la decisión de adopción en cada aplicación. | Los integradores sustituyen anotaciones y registran el manejo si corresponde. La activación en una ruta que antes usaba errores del framework cambia su cuerpo y requiere acuerdo. |
| Proyecciones tipadas, códecs explícitos para fechas locales y decimales exactos, con `math/big` cuando haga falta operar | Evita redondeos binarios, cambios de zona y exposición accidental de campos del dominio. | Los integradores Go cambian el mapeo interno. Se conservan los campos publicados, la escala requerida y el formato de fechas; retirar campos públicos exige acordar el cambio. |
| Política de ordenación y desplazamiento por endpoint, con aritmética comprobada antes del repositorio | Controla el coste de consulta y evita desbordamientos. | Conserva las reglas de rutas que ya aplican límites. Activar un límite en una ruta antes irrestricta puede introducir 400 y requiere acuerdo. |
| Mapeo síncrono por defecto, reloj inyectable y geometrías oficiales privadas | Simplifica pruebas y permite proyectar datos mientras la aplicación controla la transacción. Evita mutar zonas oficiales. | Los integradores Go sustituyen futuros y mutaciones por llamadas explícitas. Se conservan las respuestas HTTP y las clasificaciones geográficas existentes. |

## Plan de migración y verificación

1. **Consulta REST por ID.** Inicializar el módulo en esta carpeta cuando se autorice implementar. Crear el sobre REST, el resolver tipado, la clasificación mínima de errores públicos y el escritor JSON. Montar `GET /resources/{id}` en un consumidor de prueba. Reproducir toda la matriz HTTP anterior con `testing` y `net/http/httptest`. Comparar código, tipo de contenido y JSON estricto ignorando el orden de las claves, con comprobaciones separadas de claves ausentes, `null`, arrays ordenados y datos. Contar las invocaciones y comprobar que el diagnóstico solo quede en el log. Conservar la semántica del ID como cadena en esta prueba.
2. **Alta, listas y acciones.** Migrar `create`, `getAll` y `execute` con la clasificación del primer paso. Replicar los casos del catálogo y las pruebas unitarias de respuestas. Comprobar 201, 200 con `[]`, 400 con errores mixtos ordenados y código opcional, ausencia de efectos cuando falla la validación, reglas de 2xx y el tratamiento distinto de nulos por operación.
3. **Paginación REST.** Crear tipos Go de entrada y salida y aplicar la política de cada ruta antes de la consulta. Repetir `/catalog/page` con página y tamaño predeterminados, tamaño 100, tamaños 0 y 101, orden descendente, límite inclusivo y página vacía con metadatos. Probar campo no permitido, offset excesivo y desbordamiento. Medir con un repositorio de prueba que las peticiones rechazadas no llegan a ejecutar la consulta.
4. **Errores de transporte.** Incorporar el manejo optativo. Ejecutar pruebas de integración con el router real para 400, 404, 405 y 415, comprobar activación y ausencia de activación, cabeceras, diagnósticos y errores públicos.
5. **DTO y validación de integración.** Portar los DTO de integración descritos en este plan. Probar fixtures Java↔Go para nombres JSON, valores nulos, enum, UUID, validaciones, proyección y protección de datos personales. Comparar números exactos sin decodificarlos a `float64` y verificar escala decimal y fecha local con los casos de billetera. Verificar la regla compartida de clave de idempotencia con contenido.
6. **Utilidades y verificación del módulo.** Portar las utilidades usadas y validar parser, reloj y geografía con fixtures equivalentes a Java. Crear un consumidor Go independiente que importe el módulo y arranque un servidor de prueba. Ejecutar `go test ./...`, `go test -race ./...` y revisar `go list -deps -test ./...` para confirmar que solo entran paquetes propios y estándar. Comparar en CI las respuestas Java y Go de las rutas de prueba con la misma entrada y datos.

## Estado de la migración

| Paso | Estado |
| --- | --- |
| Consulta REST por ID | Implementada y cubierta por la matriz HTTP en Go. El consumidor compara un subconjunto directamente con Java. |
| Alta, listas y acciones | Implementadas y probadas en Go. El consumidor compara altas y listas del catálogo con Java. |
| Paginación REST | Implementada y probada con valores predeterminados, ordenación, límites y desbordamiento. |
| Errores de transporte | Manejo optativo implementado y probado en Go. La comparación directa con Java cubre 400, 404, 405 con `Allow` y 415 con `Accept` y `Accept-Patch`. |
| DTO y validación | Implementados con fixtures Go que reproducen los contratos Java. La comparación bidireccional cubre billetera, transacción y destinatarios. |
| Utilidades y verificación del módulo | Utilidades portadas y consumidor Go independiente disponible. El flujo de comparación con Java se activa solo manualmente; la verificación Go se ejecuta en los cambios y etiquetas. |

### Cierre de la migración

La migración entrega el módulo Go importable. El consumidor de prueba valida la importación del módulo y el contrato HTTP con rutas y datos de ejemplo. La verificación local Java↔Go terminó satisfactoriamente; para publicar `v0.1.0` aún se requiere confirmar los flujos de CI sobre el commit definitivo y verificar la instalación desde el repositorio público. [Verificación del módulo](consumer-smoke/README.md) · [Plan de lanzamiento](docs/plan-lanzamiento-v0.1.0.md)
