# Verificación del consumidor de IssoraCore

Este módulo de prueba importa el módulo Go desde una ruta local y arranca un servidor HTTP en loopback. Para comparar contra Java se necesita Go 1.22 o superior, JDK 21, Maven y una copia de IssoraCore Java con su proyecto `consumer-smoke`.

```bash
bash consumer-smoke/verify.sh /ruta/a/IssoraCore
```

El script compila una copia temporal de Java, captura las respuestas reales de sus controladores de referencia con MockMvc y envía las mismas solicitudes al router Go. Compara estado, tipo de contenido, métodos permitidos presentes en Java y JSON, incluida la distinción entre un cuerpo vacío, `null` y `[]`. Ejecuta además las pruebas Go normales y con detector de carreras, `go vet` y la revisión de dependencias. Para exigir TCP incluso en un entorno restringido, establece `ISSORA_REQUIRE_TCP=1`. Maven usa un repositorio temporal por defecto y admite `ISSORA_MAVEN_REPOSITORY` para reutilizar un caché explícito.

El flujo **Paridad REST Java y Go** de GitHub Actions admite un commit Java de referencia. Si el repositorio Java requiere acceso adicional, el secreto `ISSORA_JAVA_READ_TOKEN` debe tener permiso de lectura sobre él.

## Adopción en Andiva

La referencia Java documenta `PassengerController` como piloto. La paridad de las rutas de ejemplo permite probar los adaptadores en una copia Go del consumidor. Cada ruta requiere una comparación con el servicio y la autenticación de Andiva antes de habilitarse.

| Ruta candidata | Contrato que debe comprobar Andiva |
| --- | --- |
| `GET /passenger/destinations-list` | `200`, contenido y metadatos. Tamaño 101 vuelve a 10. |
| `GET /passenger/destinations-suggestions` | `200` y `data: []` cuando no hay coincidencias. |
| `POST /passenger/destinations-save/{kind}` | `201` para la entrada válida y `400` con los errores de validación en el orden publicado. |

Usa las mismas entradas, identidad y datos en Java y Go. Verifica el rol `PASAJERO`, el comportamiento de solicitudes sin permisos y las cabeceras que consume el cliente. Habilita cada ruta después de pasar estas comprobaciones en el entorno de prueba del piloto.
