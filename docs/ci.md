# CI y code scanning

Todos los workflows corren en pull requests a `development` y `main` y en push a
esas ramas. Ninguno usa filtros de `paths:`: cada uno siempre reporta un
resultado, así que todos se pueden exigir como checks obligatorios. Las acciones
de terceros están fijadas por SHA de commit, como en felicabrera/agora.

| Workflow | Check | Qué hace |
|---|---|---|
| iOS CI | `ios-ci` | Si existe el proyecto de Xcode y el pull request cambia `ios/`, compila en el simulador sin firmar (macOS) |
| Core CI | `core-ci` | Si el pull request cambia `core/`, corre las pruebas y el análisis del núcleo en Go y compila con gomobile el xcframework y el AAR, sin firmar |
| Android CI | `android-ci` | Si existe `android/gradlew` y el pull request cambia `android/`, verifica el wrapper de Gradle y corre `assembleDebug`, `testDebugUnitTest` y `lintDebug` sin firmar |
| Repo checks | `changelog`, `scripts` | `VERSION` coincide con el CHANGELOG; shellcheck y pruebas de los scripts de release |
| CodeQL | `Analyze (actions)`, `Analyze (swift)`, `Analyze (java-kotlin)` | Analiza los workflows siempre, y Swift y Kotlin cuando haya código |
| zizmor | `zizmor` | Análisis de seguridad de los workflows |
| Trivy | `trivy-repo`, `trivy-repo-report` | Vulnerabilidades, configuraciones y secretos en el repositorio |
| Dependency Review | `dependency-review` | Bloquea dependencias nuevas con vulnerabilidades altas, cuando haya manifiestos |
| OpenSSF Scorecard | no es un check | Sube resultados a code scanning |
| Release | no es un check | Etiqueta y publica el Release al hacer push a `main` |

## Cómo deciden compilar iOS y Android

Cada workflow de plataforma tiene tres jobs:

1. `changes` (Linux) corre `.github/scripts/platform-changes.sh`: compila si
   existe el proyecto y, en un pull request, si el diff toca la carpeta de la
   plataforma o su workflow. En un push compila siempre que exista el proyecto.
2. `build` corre solo si `changes` dijo que sí.
3. `ios-ci` o `android-ci` siempre corre y falla si `changes` falló o si `build`
   no terminó bien. Ese es el check obligatorio.

## Reglas de las ramas (configuradas el 22/12/2026)

`protect-def-branches` protege `main` y `development`: sin borrado ni force
push, historial lineal, solo squash, conversaciones resueltas y 2 aprobaciones
obligatorias. Checks obligatorios (todos de GitHub Actions salvo `CodeQL`, que
viene de code scanning): `ios-ci`, `android-ci`, `changelog`, `scripts`,
`zizmor`, `dependency-review`, `Analyze (actions)`, `Analyze (swift)`,
`Analyze (java-kotlin)`, `CodeQL`, `trivy-repo` y `trivy-repo-report`. La regla
de code scanning bloquea cualquier alerta de CodeQL, Trivy, Scorecard y zizmor.

`protect-release-tags` protege las etiquetas `v*`: no se pueden borrar, mover ni
actualizar.

### Cómo se mergea (decisión de Felipe Cabrera, 22/12/2026)

- Los pull requests de Stefano Francolino y Lucía Vázquez se mergean solo con la
  aprobación de Felipe Cabrera, la del otro integrante y la de CodeRabbit. Nunca
  con bypass.
- Los pull requests de Felipe Cabrera, las promociones de `development` a `main` y
  los de Dependabot se mergean con el bypass del administrador del repositorio
  (solo por pull request), y solo después de verificar que todos los checks
  obligatorios terminaron en verde y que code scanning no tiene alertas abiertas
  en el pull request. Con un check rojo o pendiente no se fuerza nunca.

Justificación: las 2 aprobaciones quedan exigidas por GitHub y no solo por
costumbre, así ningún cambio de otra persona entra sin que lo revisen dos. Felipe
Cabrera escribe la app solo y no tiene quién le revise a tiempo, así que sus
cambios pasan por los mismos checks y por code scanning, pero no esperan
aprobaciones que nadie puede dar. El bypass es solo para administradores y solo
por pull request, así que nadie puede pushear directo a las ramas protegidas.

## Al crear los proyectos

- Xcode: si hay más de un esquema, fijar `IOS_SCHEME` en `ios-ci.yml`.
- Gradle: agregar `distributionSha256Sum` en `gradle-wrapper.properties`.
- Dependabot: sumar el bloque `swift` para `/ios` y `gradle` para `/android` en
  el mismo pull request que crea el proyecto.
