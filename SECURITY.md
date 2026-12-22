# Política de Seguridad, app de ÁGORA

La app de ÁGORA lee la cédula de identidad por NFC y recibe el PIN del votante
para que el chip lo verifique. Cualquier falla que exponga el PIN, permita usar
la cédula de otra persona, saltear la verificación del chip o vincular un voto
con su votante se trata como crítica.

## Reportar una vulnerabilidad

Si encontrás una vulnerabilidad, reportala **de forma privada** con la función
de reporte privado de GitHub:

> Pestaña **Security** → **Report a vulnerability**, o directamente en
> <https://github.com/felicabrera/agora-app/security/advisories/new>

No abras un issue público ni lo divulgues antes de que exista un arreglo.

- **Acuse de recibo:** dentro de las 72 horas.
- **Plan de resolución:** dentro de los 7 días desde el acuse de recibo.
- **Divulgación coordinada:** esperamos que nos permitas publicar el arreglo
  antes de cualquier divulgación pública. Si el reporte es válido, damos crédito
  público al reportante salvo que prefiera permanecer anónimo.

## Alcance

**Dentro de alcance**

- Manejo del PIN: que salga del canal seguro hacia el chip, quede en memoria,
  en logs, en capturas o en almacenamiento del celular.
- Canal PACE y comandos de la aplicación de identificación: errores que debiliten
  el canal, reutilicen desafíos o acepten una firma que no viene del chip.
- Agotamiento de los intentos de PIN por la app.
- WebView que embebe la webapp de votación: carga de orígenes no permitidos,
  puentes JavaScript expuestos, manejo de enlaces y de la App Clip.
- Configuración de CI/CD y del repositorio.

**Fuera de alcance**

- Vulnerabilidades en dependencias de terceros sin un vector de explotación
  demostrable en este proyecto (reportalas upstream).
- La webapp de votación y la criptografía: se reportan en
  [felicabrera/agora](https://github.com/felicabrera/agora/security/advisories/new).
- Hallazgos automatizados de escáneres sin análisis de impacto.
- Ingeniería social contra el equipo, la institución o votantes reales.

## Versiones soportadas

| Versión         | Soportada |
| --------------- | --------- |
| `main` (última) | ✅        |

Proyecto académico en desarrollo activo (Proyecto Final de Grado, Ingeniería en
Informática, Uruguay). No hay versiones estables anteriores con soporte.

---

# Security Policy (English)

The ÁGORA app reads the Uruguayan identity card over NFC and takes the voter's
PIN so that the card's chip can verify it. Any flaw that exposes the PIN, lets
someone use another person's card, skips the chip's verification or links a vote
to its voter is treated as critical.

Report vulnerabilities **privately** through GitHub's private vulnerability
reporting (**Security** tab → **Report a vulnerability**). Acknowledgement within
72 hours, resolution plan within 7 days, coordinated disclosure expected. Issues
in the voting webapp or its cryptography belong to
[felicabrera/agora](https://github.com/felicabrera/agora).
