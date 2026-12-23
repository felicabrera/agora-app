# ÁGORA para Android

App de Android de ÁGORA, en Kotlin con Jetpack Compose. En desarrollo: el
proyecto de Gradle todavía no está en el repositorio.

## Funcionalidad prevista

- La app embebe la webapp de votación y lee la cédula de identidad por NFC con
  su PIN (`IsoDep`, solo el permiso `NFC`).
- Android no tiene equivalente a la App Clip: el votante instala la app o vota
  por la web.

## Compilación

El workflow `Android CI` compila cuando existe el proyecto (`android/gradlew`) y
un pull request cambia algo en `android/`. Verifica que `gradle-wrapper.jar` sea el oficial de Gradle (compara su SHA-256
con el publicado para esa versión) y corre `assembleDebug`, `testDebugUnitTest`
y `lintDebug` con Java 17, sin firmar. Ver [docs/ci.md](../docs/ci.md).

El proyecto tiene que declarar `distributionSha256Sum` en
`gradle/wrapper/gradle-wrapper.properties`, para que Gradle también verifique la
distribución que descarga.

## Seguridad

- El PIN va solo al chip: nunca a logs, almacenamiento, portapapeles ni red.
- El repositorio no incluye material de firma (keystores, credenciales de Play);
  el `.gitignore` los excluye.
