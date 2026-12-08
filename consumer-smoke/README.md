# Verificación del consumidor de IssoraCore

Este módulo de prueba importa el módulo Go desde una ruta local y arranca un servidor HTTP en loopback. Para comparar contra Java se necesita Go 1.22 o superior, JDK 21, Maven y una copia de IssoraCore Java con su proyecto `consumer-smoke`.

```bash
bash consumer-smoke/verify.sh /ruta/a/IssoraCore
```

El script compila una copia temporal de Java, captura las respuestas reales de sus controladores de referencia con MockMvc y envía las mismas solicitudes al router Go. Compara estado, tipo de contenido, métodos permitidos presentes en Java y JSON, incluida la distinción entre un cuerpo vacío, `null` y `[]`. Ejecuta además las pruebas Go normales y con detector de carreras, `go vet` y la revisión de dependencias. Para exigir TCP incluso en un entorno restringido, establece `ISSORA_REQUIRE_TCP=1`. Maven usa un repositorio temporal por defecto y admite `ISSORA_MAVEN_REPOSITORY` para reutilizar un caché explícito.

El flujo **Paridad REST Java y Go** de GitHub Actions se ejecuta con cambios en el módulo o el verificador en pull requests, en `master` y al subir etiquetas `v*`. Usa una revisión Java fija. Una ejecución manual permite indicar otra revisión. Si el repositorio Java requiere acceso adicional, el secreto `ISSORA_JAVA_READ_TOKEN` debe tener permiso de lectura sobre él. Los pull requests desde forks usan el token de GitHub del flujo, por lo que requieren que la referencia Java sea accesible con ese token.

Las rutas del consumidor son casos de prueba de la librería. Las mismas solicitudes se ejecutan contra los controladores de referencia Java y el router Go.

El verificador intercambia también DTO reales de billetera, transacción y destinatarios entre Java y Go. Los casos comprueban UUID, escala decimal, fechas locales y destinatarios con valores, vacíos o nulos.
