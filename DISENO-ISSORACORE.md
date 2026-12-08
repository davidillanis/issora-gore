# Propósito, alcance y diseño de IssoraCore Go

IssoraCore es un módulo importable para aplicaciones Go que comparten contratos REST y modelos de integración. Su objetivo es reducir la lógica repetida en los handlers y conservar el comportamiento que los clientes ya observan en IssoraCore Java.

## Alcance

- **REST.** Consulta individual, alta, colecciones, ejecución de acciones y paginación, con validación y manejo de errores de transporte optativos según la ruta.
- **Modelos de integración.** DTO de usuarios, dispositivos, notificaciones y billetera, con validación explícita y proyecciones.
- **Utilidades.** Selección de campos, reloj de Lima, distancias y pertenencia a los polígonos oficiales.

Las aplicaciones son responsables del acceso a datos, las transacciones, la autorización, la publicación de campos y la idempotencia de sus operaciones. El alcance de la migración es REST. GraphQL queda fuera. [Plan de migración](PLAN-MIGRACION.md)

## Contratos de respuesta

| Operación | Decisión |
| --- | --- |
| `Get` | Una consulta por ID. Devuelve 200 con el recurso o 404 cuando está ausente. |
| `Create` | Devuelve 201 con el recurso creado. Si hay errores de validación, devuelve 400 sin ejecutar la acción. |
| `GetAll` | Devuelve 200 con una lista, incluida `[]` cuando está vacía. |
| `Execute` | La aplicación elige un estado 2xx que permita cuerpo. Una acción sin datos puede emitir `data: null`. |

El sobre JSON incluye `isSuccess`, `message`, `errors` y `data`. El campo `code` aparece cuando se suministra un identificador público. El éxito tiene `errors: null`. Un error tiene `data: null` y una lista de detalles que puede estar vacía. Los detalles de validación se publican en el orden recibido.

Las aplicaciones deciden qué mensajes de negocio se pueden publicar. Un fallo inesperado devuelve un 500 genérico y deja el diagnóstico en el registro del servidor. Los consumidores pueden activar el mismo sobre para errores de entrada y del router. [Operaciones REST](rest/operations.go) · [Formato de respuesta](rest/response.go)

## Decisiones de integración

- **Biblioteca estándar.** El módulo se integra con `net/http` y recibe callbacks con el contexto de la petición. Cada aplicación conserva su control sobre la ejecución de consultas y acciones.
- **Paginación por endpoint.** La librería calcula el desplazamiento y aplica la política de la ruta antes de la consulta. La aplicación define los campos ordenables, el máximo permitido y el error que verá el cliente.
- **Tipos de datos explícitos.** Los importes conservan su representación numérica y escala en JSON. Las fechas locales conservan su formato sin zona. Las proyecciones permiten seleccionar campos de acuerdo con el propósito de la respuesta. [Modelos de integración](model/README.md)

## Criterio de evolución

Una capacidad entra al módulo cuando resuelve un caso compartido y tiene un contrato comprobable. Los cambios en estados HTTP, mensajes, campos, nulabilidad o reglas de entrada requieren pruebas de compatibilidad. La paridad con Java se verifica con entradas y datos equivalentes en un consumidor independiente. [Verificación del consumidor](consumer-smoke/README.md)
