# Arquitectura de la app

## Forma

La app embebe la webapp de votación de ÁGORA Lite y agrega en nativo solo lo que
la web no puede hacer: leer la cédula por NFC y verificar su PIN en el chip.

```
┌──────────────────────────── App ÁGORA (iOS / Android) ───────────────────────────┐
│                                                                                    │
│  Pantallas nativas            Capa de cédula                 WebView               │
│  (cédula, MRZ, PIN,   ──▶    PACE + comandos IAS     ──▶     webapp de votación    │
│   lectura NFC)               intentos, PIN, firma            de ÁGORA Lite         │
│                              del desafío                     (papeleta, cifrado,   │
│                                                              comprobante FARO)     │
└────────────────────────────────────────────────────────────────────────────────────┘
                                   │ firma del desafío
                                   ▼
                     Backend de ÁGORA: verifica firma, cadena hasta la ACRN,
                     vigencia y revocación, y emite el acceso de un solo uso
```

- La papeleta, el cifrado y las pruebas corren en la webapp, con el mismo
  `crypto/` de felicabrera/agora compilado a WebAssembly. Hay una sola
  implementación del cifrado.
- La capa de cédula es la misma en las dos plataformas. La propuesta es
  escribirla en Go (gmrtd para PACE más los comandos IAS de cedula-uy-auth-poc)
  y compilarla con gomobile. En ese caso vive en este repositorio en su propia
  carpeta y suma su CI como en felicabrera/agora.
- iOS suma una App Clip, target del mismo proyecto de Xcode.
- Quien no puede usar NFC vota por la web con la verificación de documento y
  selfie.

## Decisiones de repositorio

1. **Un solo repositorio con `ios/` y `android/`.** La parte nativa es chica y
   hace lo mismo en las dos plataformas. Un solo repositorio deja una versión, un
   CHANGELOG, un juego de reglas de ramas y una configuración de revisión y de
   code scanning.
2. **El mismo flujo que felicabrera/agora.** `development` para trabajar, `main`
   para releases, versionado SemVer con CHANGELOG en inglés y Release automático
   al hacer push a `main`. Todos los componentes de ÁGORA se trabajan igual.
3. **CI por plataforma que compila solo cuando cambia su carpeta, sin filtros de
   `paths:`.** Un workflow filtrado por rutas no reporta resultado en los pull
   requests que no tocan esa carpeta, y si es un check obligatorio el pull request
   no se puede mergear nunca. Por eso cada workflow siempre corre, decide adentro
   si compila y siempre reporta un resultado (ver [ci.md](ci.md)). Así un cambio
   de Android no espera una compilación de iOS en macOS.
4. **Los proyectos de Xcode y Gradle se crean junto con el primer código de la
   app.** Así no se fijan antes de tiempo nombres, identificadores de paquete ni
   versiones mínimas. Los workflows ya detectan cada proyecto cuando aparece.
5. **Compilación sin firmar en CI.** Los pull requests compilan sin firma, así
   ninguna credencial de tienda tiene que estar en GitHub para revisar código.
   La publicación en App Store y Google Play va en workflows propios, con
   entornos protegidos.
6. **Objetos SHA-256.** El repositorio usa el formato SHA-256 de Git, que en
   GitHub está en vista previa pública y no se puede cambiar después de crear el
   repositorio. El checkout de GitHub Actions, CodeQL, Trivy, zizmor, Scorecard,
   la revisión de dependencias y Dependabot funcionan con él, y los scripts del
   repositorio aceptan identificadores de commit SHA-1 y SHA-256. GitHub todavía
   no garantiza el soporte de integraciones de terceros ni el de clientes de Git
   distintos de la línea de comandos. Se necesita Git 2.30 o posterior.
