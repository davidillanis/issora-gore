# Lanzamiento de IssoraCore Go v0.1.0

La migración ya se completó; véase [el plan de migración](../PLAN-MIGRACION.md) para los contratos implementados. Este documento distingue la verificación local de la publicación efectiva.

## Requisitos previos

- [x] Configurar la paridad Java↔Go para cambios en `main` y en etiquetas `v*`.
- [x] Añadir la licencia MIT (`2026 davidillanis`).
- [x] Alcanzar el 100 % de cobertura de sentencias en `model`, `rest` y `util`, y exigirlo en el flujo de Go.
- [x] Ejecutar localmente pruebas Go, consumidor TCP y verificador Java↔Go contra la revisión Java fijada en CI después del cambio de ruta del módulo.
- [x] Hacer coincidir la ruta canónica del módulo con el repositorio público `github.com/davidillanis/issora-gore`. Un reemplazo local no demuestra que un tercero pueda instalar una etiqueta todavía no publicada.
- [ ] Confirmar que los dos flujos de GitHub Actions, **Verificación de Go** y **Paridad REST Java y Go**, pasan en el mismo commit definitivo de `main`. El flujo de paridad requiere acceso de lectura a la referencia Java.
- [ ] Crear la etiqueta anotada `v0.1.0` apuntando a ese commit y publicarla; comprobar los flujos de la etiqueta.
- [ ] Desde un módulo consumidor nuevo, sin `replace`, ejecutar `go get github.com/davidillanis/issora-gore@v0.1.0` y `go test ./...`. Confirmar que el origen remoto y la etiqueta están disponibles antes de intentarlo.

No se debe marcar como completadas las tareas de CI remoto, publicación e instalación pública a partir de pruebas locales.
