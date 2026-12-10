# Lanzamiento de issora-gore v0.1.0

La migración ya se completó; véase [el plan de migración](../PLAN-MIGRACION.md) para los contratos implementados. Este documento distingue la verificación local de la publicación efectiva.

## Requisitos previos

- [x] Conservar la comparación Java↔Go como herramienta manual y referencia de mejora, no como requisito de publicación ni de igualdad exacta.
- [x] Añadir la licencia MIT (`2026 davidillanis`).
- [x] Alcanzar el 100 % de cobertura de sentencias en `model`, `rest` y `util`, y exigirlo en el flujo de Go.
- [x] Ejecutar localmente pruebas Go, consumidor TCP y verificador Java↔Go contra la revisión de referencia histórica después del cambio de ruta del módulo. La ejecución histórica no garantiza paridad futura.
- [x] Hacer coincidir la ruta canónica del módulo con el repositorio público `github.com/davidillanis/issora-gore`. Un reemplazo local no demuestra que un tercero pueda instalar una etiqueta todavía no publicada.
- [ ] Confirmar que el flujo obligatorio de GitHub Actions **Verificación de Go** pasa en el commit definitivo de `main`, en Go 1.22 y stable. El flujo **Paridad REST Java y Go** es manual y opcional; si se ejecuta, requiere acceso de lectura a la referencia Java.
- [ ] Crear la etiqueta anotada `v0.1.0` apuntando a ese commit y publicarla; comprobar los flujos de la etiqueta.
- [ ] Desde un módulo consumidor nuevo, sin `replace`, ejecutar `go get github.com/davidillanis/issora-gore@v0.1.0` y `go test ./...`. Confirmar que el origen remoto y la etiqueta están disponibles antes de intentarlo.

No se debe marcar como completadas las tareas de CI remoto, publicación e instalación pública a partir de pruebas locales. La referencia Java no determina la API pública de Go: las diferencias deliberadas se evalúan según los contratos Go y sus pruebas.
