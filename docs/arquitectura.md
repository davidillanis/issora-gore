# Arquitectura de issora-gore

issora-gore se importa desde los handlers o servicios de una aplicación. Los paquetes de la biblioteca usan Go 1.22 o superior y dependen de la biblioteca estándar.

## Paquetes y responsabilidades

| Paquete | Responsabilidad |
| --- | --- |
| [`rest`](../rest/) | Adapta consultas y acciones a `net/http`. Construye el sobre JSON, clasifica fallos y aplica las reglas de paginación. |
| [`model`](../model/) | Define DTO, tipos de datos JSON, validaciones y proyecciones. Puede usarse fuera de un servidor HTTP. |
| [`util`](../util/) | Brinda utilidades de campos, tiempo y geografía que se pueden usar desde cualquier capa de la aplicación. |
| [`consumer-smoke`](../consumer-smoke/) | Módulo Go independiente que importa issora-gore para comprobar la integración y comparar las rutas de prueba con Java. |

La aplicación conecta estos paquetes. Por ejemplo, el handler convierte las violaciones que devuelve el método `Validate` de un DTO en detalles con `model.ValidationDetails` y los pasa a `rest.Create` mediante `rest.Validation`. El contrato de validación de los modelos se puede aplicar también en otros transportes. [Ejemplo de validación](../model/example_validation_test.go)

## Flujo de una petición

1. El router y el middleware de la aplicación seleccionan la ruta y aplican autenticación y permisos.
2. El handler interpreta la entrada. Puede usar `rest.Transport.Handle` para devolver errores de entrada y `rest.Transport.WrapMux` para formatear los 404 y 405 del router.
3. La operación REST llama al callback con el contexto de la petición. En una consulta por ID, el callback devuelve el valor, si se encontró y el error.
4. El servicio ejecuta las reglas de negocio y accede al repositorio. Devuelve un DTO con los campos que el endpoint puede publicar.
5. El paquete REST serializa el resultado y escribe el estado HTTP. Para fallos inesperados, registra el diagnóstico y devuelve el mensaje público genérico.

El listado paginado sigue el mismo flujo. El handler usa `ParsePageQuery` con la consulta cruda y `Resolve` con la política del endpoint antes de invocar el repositorio. El repositorio recibe el desplazamiento y el tamaño efectivos. Con los registros y el total, `NewPageResponseDTO` construye la respuesta dentro de `rest.Execute`. [Ejemplo de paginación](../rest/example_page_test.go)

## Puntos de integración

- **Errores públicos.** El servicio puede comunicar una ausencia o un conflicto mediante los errores de `rest`. Para un 4xx específico, puede devolver un error creado con `NewPublicError`.
- **Registro.** Las operaciones aceptan un `slog.Logger` de la aplicación y usan el logger predeterminado cuando se omite.
- **Datos de usuario.** La proyección de integración omite aplicaciones y roles. Un endpoint público puede construir una vista propia con los campos autorizados.
- **Reloj.** `util.PeruClock` acepta una fuente de tiempo para probar servicios con instantes fijos.

## Verificación por capa

Las pruebas unitarias verifican tipos, validaciones y utilidades. Las pruebas HTTP verifican rutas, estados, cabeceras y JSON. El consumidor independiente verifica que otro módulo pueda importar issora-gore y compara las respuestas de prueba Java y Go. La aplicación consumidora valida adicionalmente sus permisos, consultas y datos. [Verificación del consumidor](../consumer-smoke/README.md)

[Guía de uso](../README.md) · [Decisiones de diseño](../DISENO-ISSORA-GORE.md)
