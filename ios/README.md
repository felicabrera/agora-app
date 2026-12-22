# ios/

App de iOS y App Clip de ÁGORA, en SwiftUI.

Todavía no hay proyecto de Xcode: se crea cuando esté paga la cuenta de Apple
Developer, que hace falta para la capacidad de lectura NFC.

## Qué va acá

- La app: embebe la webapp de votación y agrega la lectura de la cédula por NFC
  con el PIN (Core NFC, `NFCTagReaderSession`, tarjetas ISO 7816).
- La App Clip, como target del mismo proyecto.
- `Info.plist` con `NFCReaderUsageDescription` y los identificadores de
  aplicación ISO 7816 de la cédula.

## CI

El workflow `iOS CI` compila el proyecto en un simulador, sin firmar
(`CODE_SIGNING_ALLOWED=NO`), cada vez que un pull request cambia algo en `ios/`.
Encuentra solo el proyecto (`.xcworkspace` o `.xcodeproj`) y su primer esquema.
Si hay más de un esquema, fijá el que se compila con la variable `IOS_SCHEME` del
workflow. Ver [docs/ci.md](../docs/ci.md).

## Reglas

- El PIN va solo al chip: nunca a logs, almacenamiento, portapapeles ni red.
- Nada de material de firma en el repositorio (certificados, perfiles, claves);
  el `.gitignore` los excluye.
