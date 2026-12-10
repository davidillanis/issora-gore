# Modelos de integración de issora-gore

Los punteros conservan los `null` en JSON. Las listas distinguen `null` de `[]`. Los importes decimales conservan el número y su escala en JSON sin pasar por `float64`. Los decimales admiten una escala resultante de 32 bits con signo, como `BigDecimal` de Java. Las fechas y horas locales se publican sin zona horaria. La validación de `UserCreateRequest` rechaza etiquetas de dominio que empiezan o terminan en guion, etiquetas ASCII de más de 63 caracteres y dominios ASCII de más de 255 caracteres.

Ejecuta `Validate` en el límite de la aplicación. Las solicitudes de alta y actualización tienen reglas propias. Las pruebas cubren los casos de referencia de Java. La validación de correo usa `net/mail` y tiene diferencias en casos límite de Hibernate Validator. La lectura de JSON sigue las reglas de Go y los tipos explícitos del paquete.

Las conversiones `ToUserResponseProjection` y `ToPartialUser` copian los campos puntero. Cada resultado puede modificarse de forma independiente. La proyección de usuario omite las aplicaciones y los roles y conserva los datos personales restantes. Para una respuesta pública, selecciona los campos autorizados mediante un DTO de la aplicación.

El ajuste compartido exige una clave de idempotencia con contenido y conserva el texto recibido. El consumidor Java Issora Users limita la clave a 100 caracteres y normaliza sus espacios con `strip()` antes de consultarla. Acepta una repetición cuando coinciden la billetera, el importe, el mensaje y el sentido del ajuste completado. Rechaza la reutilización con datos distintos y aplica unicidad en la base de datos. Sus rutas de crédito y débito también exigen importe positivo con máximo dos decimales y mensaje presente. Estas reglas de servicio pertenecen al consumidor.

Ejecuta `go test ./model` para comprobar los casos de compatibilidad con datos ficticios.
