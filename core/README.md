# core/

Núcleo en Go de la app: lee la cédula y le hace firmar un desafío de ÁGORA
después de que la persona escribe su PIN. Las apps de iOS y Android lo usan
compilado con gomobile; en una computadora se prueba con `cedula-test`.

> **English (short version).** Go core of the app: opens the Uruguayan identity
> card (over NFC with PACE, or in a contact reader), and has it sign an ÁGORA
> authentication challenge after the PIN. Bound into the mobile apps with
> gomobile.

## Qué hace

1. **Abre la cédula.** Por NFC, abre el canal PACE con los datos del dorso
   (número, fecha de nacimiento y vencimiento) con
   [gmrtd](https://github.com/gmrtd/gmrtd) (licencia MIT). En un lector con
   contacto no hay PACE.
2. **Elige la aplicación de identificación (IAS)** y lee el certificado.
3. **Consulta los intentos de PIN** sin mandar el PIN.
4. **Manda el PIN una sola vez** y hace firmar el desafío.
5. **Comprueba la firma** contra el certificado. La cadena hasta la ACRN, la
   vigencia y la revocación las verifica el servidor.

## Reglas sobre el PIN

- Con menos de dos intentos no se manda: uno equivocado bloquearía la cédula.
- Cada sesión presenta el PIN como máximo una vez y nunca reintenta.
- La tarjeta se toma en exclusiva desde antes de leer los intentos hasta tener
  la firma, y dentro de un mismo proceso se firma de a una sesión por vez. Así
  otra conexión no puede gastar un intento en el medio. Si no se puede tomar en
  exclusiva, el PIN no se manda.
- Si al terminar no se puede liberar la tarjeta, `Sign` devuelve ese error y no
  la firma.
- Por NFC viaja solo dentro del canal cifrado con el chip, y una respuesta sin
  protección se rechaza: no se toma de ella el contador de intentos ni el
  bloqueo. La única excepción es `6700` (longitud no admitida), con la que se
  vuelve a pedir en partes más chicas.
- No se escribe en disco ni en logs. La biblioteca de PACE registra los comandos
  cuando el log está en nivel debug, así que en ese caso el núcleo no manda el
  PIN.
- `Sign` borra el PIN que recibe. En iOS hay que pasarlo como `NSMutableData`
  para que borre el original, y la app borra cualquier otra copia.

## El desafío

Solo se firma un texto con este formato, una línea por campo y todas terminadas
en `\n`:

```
AGORA-AUTH/v1
purpose=authentication
election=<hexadecimal>
channel=remoto | mesa:<id>
verifier=servidor | <id de la urna>
issued=<fecha UTC, RFC 3339>
nonce=<32 bytes en hexadecimal>
```

`channel=remoto` va siempre con `verifier=servidor`. Que la fecha sea reciente y
que el nonce no se haya usado lo comprueba quien lo emitió.

## Errores

Todos los mensajes empiezan con un código: `card`, `bad_challenge`, `bad_pin`,
`wrong_pin`, `pin_blocked`, `few_tries` o `session_used`.

## Probarlo en una Mac

Hace falta Go (`brew install go`) y las herramientas de Xcode.

```sh
git clone https://github.com/felicabrera/agora-app.git
cd agora-app/core
```

1. **Sin cédula**, con la tarjeta simulada (su PIN es `1357`):

   ```sh
   go run ./cmd/cedula-test sign -simulate -nfc
   ```

2. **Con la cédula en el lector USB**, primero sin PIN:

   ```sh
   go run ./cmd/cedula-test info
   ```

   Termina en `RESULT: PASS` y muestra cuántos intentos de PIN quedan.

3. **Con el PIN.** Un PIN equivocado gasta un intento, así que solo si lo sabés:

   ```sh
   go run ./cmd/cedula-test sign
   ```

El nombre y el número salen enmascarados (`-show-id` los muestra).

## Qué prueba cada cosa

| Prueba | PACE y canal cifrado | PIN, intentos y firma |
|---|---|---|
| Lector con contacto y cédula real | No | Sí |
| `-simulate -nfc` | Sí, contra una tarjeta simulada | Sí, simulados |
| `-nfc` con un lector sin contacto | Sí, con la cédula real | Sí |
| iPhone o Android | Sí, con la cédula real | Sí |

Un lector con contacto no llega a PACE, que solo existe en el chip sin contacto.
Hasta probar con un celular o un lector sin contacto, la lectura por NFC de una
cédula real está sin verificar.

## Compilar para las apps

```sh
go install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
gomobile bind -target=ios,iossimulator -o Cedula.xcframework ./cedula
gomobile bind -target=android -androidapi 24 -o cedula.aar ./cedula
```

La app implementa `Transport` con `NFCTagReaderSession` en iOS e `IsoDep` en
Android:

| Método | Qué hace |
|---|---|
| `Transceive` | Manda un comando a la tarjeta y devuelve la respuesta |
| `BeginExclusive` | Garantiza que nadie más use la tarjeta. Con PC/SC es `SCardBeginTransaction`; en un celular, la sesión NFC conectada ya es dueña de la tarjeta, así que comprueba que siga abierta y la app mantiene una sola conexión |
| `EndExclusive` | La libera. Si falla, `Sign` devuelve ese error |

## Desarrollo

```sh
go test -race ./...
golangci-lint run ./...
```

En Linux hace falta `libpcsclite-dev` para la herramienta de prueba.
