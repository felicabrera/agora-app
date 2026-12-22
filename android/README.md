# android/

App de Android de ÁGORA, en Kotlin con Jetpack Compose.

Todavía no hay proyecto de Gradle: se crea cuando esté paga la cuenta de Google
Play.

## Qué va acá

- La app: embebe la webapp de votación y agrega la lectura de la cédula por NFC
  con el PIN (`IsoDep`, solo el permiso `NFC`).
- Android no tiene equivalente a la App Clip: el votante instala la app o vota
  por la web.

## CI

El workflow `Android CI` corre cuando un pull request cambia algo en `android/` y
existe `android/gradlew`. Primero verifica que `gradle-wrapper.jar` sea el
oficial de Gradle (compara su SHA-256 con el publicado para esa versión), después
corre `assembleDebug`, `testDebugUnitTest` y `lintDebug` con Java 17, sin firmar.
Ver [docs/ci.md](../docs/ci.md).

Al crear el proyecto, agregá `distributionSha256Sum` en
`gradle/wrapper/gradle-wrapper.properties` para que Gradle también verifique la
distribución que descarga.

## Reglas

- El PIN va solo al chip: nunca a logs, almacenamiento, portapapeles ni red.
- Nada de material de firma en el repositorio (keystores, credenciales de Play);
  el `.gitignore` los excluye.
