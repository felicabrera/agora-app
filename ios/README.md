# ÁGORA para iOS

App de iOS y App Clip de ÁGORA, en SwiftUI. En desarrollo: el proyecto de Xcode
todavía no está en el repositorio.

## Funcionalidad prevista

- La app embebe la webapp de votación y lee la cédula de identidad por NFC con
  su PIN (Core NFC, `NFCTagReaderSession`, tarjetas ISO 7816).
- La App Clip permite votar sin instalar la app.

## Requisitos

- La capacidad de lectura NFC del Apple Developer Program.
- `NFCReaderUsageDescription` y los identificadores de aplicación ISO 7816 de la
  cédula en `Info.plist`.

## Compilación

El workflow `iOS CI` compila en un simulador, sin firmar
(`CODE_SIGNING_ALLOWED=NO`), cuando existe el proyecto y un pull request cambia
algo en `ios/`. Usa el proyecto (`.xcworkspace` o `.xcodeproj`) y su primer
esquema; con más de un esquema, la variable `IOS_SCHEME` del workflow indica
cuál. Ver [docs/ci.md](../docs/ci.md).

## Seguridad

- El PIN va solo al chip: nunca a logs, almacenamiento, portapapeles ni red.
- El repositorio no incluye material de firma (certificados, perfiles, claves);
  el `.gitignore` los excluye.
