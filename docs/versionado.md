# Versionado

Las mismas reglas que felicabrera/agora y felicabrera/faro, con versión propia.

- SemVer. El primer release es 0.1.0. La 1.0.0 sale con ÁGORA v1.0 Lite.
- Mientras la versión sea 0.x, una funcionalidad nueva (`Added`) sube el número
  menor y el resto sube el patch.
- `VERSION` tiene la versión vigente. `0.0.0` significa que todavía no hubo
  release.
- `CHANGELOG.md` en inglés, formato Keep a Changelog, con el número de pull
  request en cada línea. Todo cambio entra en `[Unreleased]`.
- Cada promoción de `development` a `main` sube `VERSION` y mueve `[Unreleased]`
  a `## [X.Y.Z] - AAAA-MM-DD`. El check `changelog` verifica que coincidan.
- Al hacer push a `main`, el workflow Release crea la etiqueta `vX.Y.Z` y el
  Release de GitHub con las notas de esa versión. Una promoción sin subir la
  versión no publica nada. No hace falta ejecutar ningún workflow a mano.
- Las etiquetas `v*` están protegidas: no se pueden borrar ni mover.
- La versión de la app en las tiendas (`MARKETING_VERSION` en iOS y
  `versionName` en Android) es la misma que `VERSION`.
