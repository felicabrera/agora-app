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
- La capa de cédula es la misma en las dos plataformas. El documento de alcance
  propone escribirla en Go (gmrtd para PACE más los comandos IAS de
  cedula-uy-auth-poc) y compilarla con gomobile. Si se hace así, vive en este
  repositorio en su propia carpeta y suma su CI como en felicabrera/agora.
- iOS suma una App Clip, target del mismo proyecto de Xcode.
- Quien no puede usar NFC vota por la web con la verificación de documento y
  selfie.

## Decisiones de repositorio (22/12/2026)

Cada decisión queda documentada con su justificación, también en el documento
de alcance de la carpeta del proyecto.

1. **Un solo repositorio con `ios/` y `android/`.** La parte nativa es chica, hace
   lo mismo en las dos plataformas y la desarrolla una sola persona. Un solo
   repositorio deja una versión, un CHANGELOG, un juego de reglas de ramas, una
   configuración de CodeRabbit y de code scanning, y un solo lugar para las cards
   de la app. Dos repositorios duplicarían ese mantenimiento sin ventaja para el
   producto ni para la empresa.
2. **El mismo flujo que felicabrera/agora.** `development` para trabajar, `main`
   para releases, versionado SemVer con CHANGELOG en inglés y Release automático
   al hacer push a `main`. El equipo ya trabaja así en agora y faro, así que no
   hay reglas nuevas que aprender.
3. **CI por plataforma que compila solo cuando cambia su carpeta, sin filtros de
   `paths:`.** Un workflow filtrado por rutas no reporta resultado en los pull
   requests que no tocan esa carpeta, y si es un check obligatorio el pull request
   no se puede mergear nunca. Por eso cada workflow siempre corre, decide adentro
   si compila y siempre reporta un resultado (ver [ci.md](ci.md)). Así un cambio
   de Android no espera una compilación de iOS en macOS.
4. **Sin proyecto de Xcode ni de Gradle todavía.** La app la escribe Felipe
   Cabrera y arranca cuando estén pagas las cuentas de Apple y Google; crear los
   proyectos ahora fijaría nombres, identificadores de paquete y versiones
   mínimas antes de tiempo. Los workflows ya detectan el proyecto cuando aparezca.
5. **Compilación sin firmar en CI.** Los pull requests compilan sin firma, así
   ninguna credencial de tienda tiene que estar en GitHub para revisar código.
   La publicación en App Store y Google Play va en workflows propios, con
   entornos protegidos, cuando existan las cuentas.
6. **El repositorio queda en formato SHA-256 (decisión de Felipe Cabrera,
   22/12/2026).** GitHub creó el repositorio con objetos SHA-256, que está en
   vista previa pública desde el 03/12/2026 y no se puede cambiar después de
   crear el repositorio. Antes de decidir se verificó en este repositorio que
   funcionan el checkout de GitHub Actions, CodeQL, Trivy, zizmor, Scorecard,
   la revisión de dependencias y Dependabot. Los scripts del repositorio aceptan
   identificadores de commit SHA-1 y SHA-256. Riesgo aceptado: GitHub no
   garantiza todavía el soporte de integraciones de terceros (CodeRabbit,
   herramientas de publicación en las tiendas) ni el de clientes de Git que no
   sean la línea de comandos; si alguna falla, hay que buscarle una alternativa,
   porque el formato no se puede volver a SHA-1. Todas las máquinas que trabajen
   con el repositorio necesitan Git 2.30 o posterior.
