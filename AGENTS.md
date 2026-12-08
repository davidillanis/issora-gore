# Guía de trabajo para IssoraCore Go

## Alcance

Esta guía aplica a todo el repositorio. IssoraCore es una biblioteca importable (`github.com/davidillanis/issora-core`) para respuestas REST, validación, paginación y DTO de integración. Mantén la compatibilidad con Go 1.22 y usa la biblioteca estándar. Las aplicaciones consumidoras controlan sus rutas, autenticación, permisos, consultas, transacciones y selección de datos públicos.

- `rest/` contiene las operaciones HTTP sobre `net/http`, el sobre JSON, los errores públicos, el transporte optativo y la paginación.
- `model/` contiene los DTO, sus tipos escalares, validaciones y proyecciones. Mantén estos modelos utilizables fuera de HTTP.
- `util/` contiene el parser de campos, el reloj de Lima y las utilidades geográficas.
- `consumer-smoke/` es un módulo Go independiente. Importa la biblioteca mediante un reemplazo local y contiene las rutas de prueba y el verificador de paridad con Java.

## Cambios y compatibilidad

- Comprueba el comportamiento vigente en el código y las pruebas. Usa el plan de migración para identificar los contratos de referencia y distinguir las capacidades implementadas de las propuestas.
- Ajusta el trabajo al encargo. Para un estudio, una comparación o una propuesta, entrega el análisis y los documentos solicitados. En una implementación, reutiliza las funciones y tipos existentes y aplica `gofmt` al código Go modificado.
- Preserva las firmas exportadas y el comportamiento observable que usan los consumidores. Si la tarea requiere cambiar un contrato público, identifica las diferencias y actualiza las pruebas y los ejemplos afectados.
- Usa `rest.Get`, `rest.Create`, `rest.GetAll` y `rest.Execute` en integraciones nuevas. Propaga el contexto de la petición y mantén la validación previa a la acción.
- Al tocar REST, revisa el estado, las cabeceras, las claves del sobre, el orden de los detalles y la diferencia entre un cuerpo vacío, `null` y `[]`. Los errores públicos exponen detalles aptos para el cliente. Los fallos inesperados devuelven un 500 genérico y el diagnóstico queda en el servidor.
- Aplica la política de ordenación y los límites de paginación antes de consultar. Preserva el índice desde cero, los valores predeterminados y los metadatos de páginas vacías.
- Para cambios en DTO, revisa los fixtures de `model/testdata/` y el contrato Java pertinente. Conserva nombres JSON, nulabilidad, omisiones, UUID, escala decimal y fechas locales sin zona. Verifica importes exactos sin convertirlos a `float64`.

## Documentación para consumidores

`README.md` es la guía de integración para otros proyectos. Actualízalo en el mismo cambio cada vez que se altere la funcionalidad de la biblioteca. Describe el comportamiento vigente y ajusta las instrucciones, ejemplos y resultados afectados. Revisa en particular las firmas, los estados HTTP, las cabeceras, el JSON, la validación, los valores predeterminados y los requisitos de integración que cambien. Enlaza la documentación específica de un paquete cuando el consumidor necesite más detalle.

## Verificación

| Cambio | Comprobación |
| --- | --- |
| Documentación | Contrasta enlaces, ejemplos y comandos con el repositorio. |
| Código Go | Desde la raíz ejecuta `go test ./...`, `go test -race ./...` y `go vet ./...`. |
| Integración de un consumidor | Desde `consumer-smoke/` ejecuta `ISSORA_REQUIRE_TCP=1 go test -race ./...`. El módulo raíz y el consumidor tienen suites independientes. |
| Contrato REST o DTO compartido con Java | Ejecuta `bash consumer-smoke/verify.sh /ruta/a/IssoraCore` con un checkout Java que tenga `consumer-smoke`, JDK 21 y Maven. Consulta el README del consumidor para comparar contra la revisión Java correspondiente. |
| Dependencias | Revisa `go list -deps -test ./...` para confirmar que el módulo usa paquetes propios y de la biblioteca estándar. |

Al entregar, resume los contratos afectados, las comprobaciones ejecutadas y cualquier verificación que haya quedado pendiente. Conserva los cambios del usuario.

## Referencias

- [README y ejemplos de uso](README.md)
- [Alcance y decisiones de diseño](DISENO-ISSORACORE.md)
- [Arquitectura e integración](docs/arquitectura.md)
- [Contratos y estado de la migración Java a Go](PLAN-MIGRACION.md)
- [DTO de integración](model/README.md)
- [Consumidor independiente y paridad Java a Go](consumer-smoke/README.md)
