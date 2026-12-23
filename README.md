# ÁGORA app

App de ÁGORA para iOS y Android. ÁGORA es una plataforma de votación electrónica
auditable para organizaciones uruguayas que votan sin la Corte Electoral
(sindicatos, clubes y organizaciones privadas), con [FARO](https://github.com/felicabrera/faro)
como log público de transparencia.

> **English (short version).** The ÁGORA mobile app embeds the ÁGORA voting webapp
> and adds one native piece: reading the Uruguayan identity card (cédula) over NFC
> and checking its PIN, so a voter can be authorised remotely with the card itself.
> iOS also gets an App Clip. Documentation is in Spanish, the language of its
> primary audience.

---

## Qué hace la app

- Embebe la webapp de votación de ÁGORA Lite (vive en
  [felicabrera/agora](https://github.com/felicabrera/agora)). La papeleta, el
  cifrado y las pruebas corren dentro de esa webapp, con el mismo `crypto/` que
  usa la web, así que hay una sola implementación del cifrado.
- Lo único nativo es la lectura de la cédula por NFC con su PIN (cédulas
  emitidas desde agosto de 2022): abre el canal PACE, el chip verifica el PIN y
  firma un desafío de ÁGORA, y el backend verifica la firma y la cadena hasta la
  ACRN.
- En iOS suma una App Clip para votar sin instalar la app.
- Quien no puede usar NFC (cédula anterior, PIN olvidado o celular sin NFC) sigue
  por la web con la verificación de documento y selfie.

La app forma parte de ÁGORA v1.0 Lite. La prueba de concepto de lectura por NFC
se hace antes en [cedula-uy-auth-poc](https://github.com/felicabrera/cedula-uy-auth-poc).
El alcance, las decisiones y su justificación están en el documento "App nativa
con NFC y App Clip, propuesta de alcance para ÁGORA" de la carpeta del proyecto.

## Estado actual

| Componente | Estado |
|---|---|
| `ios/` | Vacío. El proyecto de Xcode (app y App Clip) se crea cuando esté paga la cuenta de Apple |
| `android/` | Vacío. El proyecto de Gradle se crea cuando esté paga la cuenta de Google Play |
| CI | Listo. Cada plataforma compila solo cuando cambian sus archivos |
| Seguridad | CodeQL, zizmor, Trivy, OpenSSF Scorecard, revisión de dependencias y Dependabot |

## Estructura

```
.
├── core/           Núcleo en Go: lectura de la cédula, PIN y firma (gomobile)
├── ios/            App de iOS y App Clip (SwiftUI)
├── android/        App de Android (Kotlin, Jetpack Compose)
├── docs/           Documentación común: arquitectura, CI, versionado
├── .github/        Workflows, plantillas, CODEOWNERS y Dependabot
├── CHANGELOG.md    Cambios por versión (en inglés)
└── VERSION         Versión vigente (SemVer); 0.0.0 hasta el primer release
```

## Ramas y versiones

- `development` es la rama de trabajo: todo cambio entra por pull request.
- `main` es la rama de releases: recibe lo que se promueve desde `development`.
- Versionado SemVer desde 0.1.0. Cada promoción a `main` sube `VERSION` y mueve
  `[Unreleased]` del CHANGELOG a la versión nueva. Un workflow crea la etiqueta
  `vX.Y.Z` y el Release de GitHub al hacer push a `main`.

Detalle en [docs/versionado.md](docs/versionado.md) y [docs/ci.md](docs/ci.md).

## Seguridad

Ver [SECURITY.md](SECURITY.md) para reportar vulnerabilidades en privado.
