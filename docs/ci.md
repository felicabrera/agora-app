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
| CodeQL | `Analyze (actions)`, `Analyze (go)`, `Analyze (swift)`, `Analyze (java-kotlin)` | Analiza los workflows siempre, y Go, Swift y Kotlin cuando haya código |
| zizmor | `zizmor` | Análisis de seguridad de los workflows |
| Trivy | `trivy-repo`, `trivy-repo-report` | Vulnerabilidades, configuraciones y secretos en el repositorio |
| Dependency Review | `dependency-review` | Bloquea dependencias nuevas con vulnerabilidades altas, cuando haya manifiestos de Go, Swift o Gradle |
| OpenSSF Scorecard | no es un check | Sube resultados a code scanning |
| Release | no es un check | Etiqueta y publica el Release al hacer push a `main` |

## Cómo deciden compilar iOS y Android

Cada workflow de plataforma tiene tres jobs:

1. `changes` (Linux) corre `.github/scripts/platform-changes.sh`: compila si
   existe el proyecto y, en un pull request, si el diff toca la carpeta de la
   plataforma, su workflow o el propio script. En un push compila siempre que
   exista el proyecto.
2. `build` corre solo si `changes` dijo que sí.
3. `ios-ci` o `android-ci` siempre corre y falla si `changes` falló o si `build`
   no terminó bien. Ese es el check obligatorio.

## Reglas de las ramas

`protect-def-branches` protege `main` y `development`: todo cambio entra por
pull request con revisión, sin borrado ni force push, con historial lineal, solo
squash y las conversaciones resueltas. Checks obligatorios (todos de GitHub
Actions salvo `CodeQL`, que viene de code scanning): `ios-ci`, `android-ci`,
`changelog`, `scripts`, `zizmor`, `dependency-review`, `Analyze (actions)`,
`Analyze (swift)`, `Analyze (java-kotlin)`, `CodeQL`, `trivy-repo` y
`trivy-repo-report`. La regla de code scanning bloquea cualquier alerta de
CodeQL, Trivy, Scorecard y zizmor.

`protect-release-tags` protege las etiquetas `v*`: no se pueden borrar, mover ni
actualizar.

## Convenciones de los proyectos

- Xcode: con más de un esquema, `IOS_SCHEME` en `ios-ci.yml` indica cuál se
  compila.
- Gradle: `gradle-wrapper.properties` tiene que declarar `distributionSha256Sum`.
- Dependabot: cada plataforma con manifiesto necesita su bloque (`swift` para
  `/ios`, `gradle` para `/android`).
