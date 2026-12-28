# Quién va

Dos personas, un timbre. Abrí la campana y tocá **Voy yo** o **No puedo**. Quién va conecta dos computadoras en la misma red local, sin cuentas ni servicios externos. El aviso es manual. La app no escucha el micrófono ni se conecta al timbre físico.

<p>
  <img src="docs/images/online.png" width="270" alt="Panel para elegir Voy yo o No puedo">
  <img src="docs/images/busy.png" width="270" alt="Juan pide que atiendas el timbre">
  <img src="docs/images/going.png" width="270" alt="Nota opcional al cerrar el aviso">
</p>

| Sistema | Dónde abrirlo | Atajo inicial |
| --- | --- | --- |
| macOS 14 o posterior | Campana de la barra de menús | ⌥ ⇧ T |
| Windows 10/11 x64 | Campana del área de notificación | Ctrl + Alt + T |

El atajo abre o cierra el panel sin mandar avisos. Si está ocupado, usá el ícono. En Mac, si la barra se queda sin espacio, el atajo y volver a abrir la app muestran una ventana flotante.

## Cambiar el atajo

Abrí **··· → Cambiar atajo…** y presioná la combinación nueva. Se guarda al instante, solo en ese equipo. **Esc** cancela y **Restaurar** recupera el atajo inicial. Si el sistema rechaza la combinación, se conserva la anterior.

- En Mac probá **Control + Opción + J**. Usá ⌘, ⌥ o ⌃ con una letra o un número.
- En Windows probá **Ctrl + Alt + J**. Usá Ctrl o Alt con una letra o un número.

También podés sumar Mayús. Evitá combinaciones que ya usás en otras aplicaciones. Algunos atajos reservados por el sistema no llegan al panel.

## Inicio automático e idioma

La primera vez que abrís la app, queda configurada para iniciarse con tu sesión. En **··· → Abrir al iniciar sesión** podés activarlo o desactivarlo. En Mac, si hay una aprobación pendiente, el menú te lleva a Ajustes del Sistema. En Windows, guardá el ejecutable en una ubicación permanente antes de abrirlo. Desactivá el inicio automático antes de borrar la app.

En **··· → Idioma** elegí **Sistema**, **Español** o **English**. La opción inicial, **Sistema**, usa el idioma de la interfaz del equipo. Si ese idioma no es español o inglés, la app usa inglés. El cambio manual se aplica al instante y cada equipo recuerda su preferencia. Las notificaciones se muestran en el idioma de quien las recibe. Los nombres y las notas conservan el texto original.

## Primer uso

1. Abran la aplicación en los dos equipos y escriban sus nombres. En Mac copiá `dist/QuienVa.app` a Aplicaciones y abrila desde ahí. En Windows ejecutá `dist/QuienVa.exe`.
2. En un equipo tocá **Crear código**. En el otro escribí los seis dígitos y tocá **Conectar**. El código vale cinco minutos, se usa una vez y se invalida tras cinco intentos fallidos.
3. Si el sistema lo pide, permití el acceso a la red local de confianza y activá los avisos. En Windows el equipo que crea el código debe poder recibir conexiones en la red privada.
4. Si no se encuentran, abrí **Conexión manual** e ingresá la IP que muestra el otro equipo junto al código. Usá esta opción también si hay más de una invitación al mismo tiempo. Las redes de invitados que aíslan dispositivos pueden impedir la conexión.

## Cuando suena el timbre

- **Voy yo** avisa que te ocupás. Si los dos se ofrecen a la vez, el equipo que creó el código acepta la primera respuesta que procesa y comunica el mismo resultado a ambos.
- **No puedo** le pide al otro que atienda. Si nadie puede ir, ambos pueden cambiar de idea. Si te habías ofrecido, podés tocar **No puedo** para dejar el timbre libre.
- **Listo** cierra el aviso. Antes podés escribir hasta 96 caracteres en **¿Qué era? (opcional)**. Por ejemplo, «Era un paquete 📦». La otra persona recibe la nota en una notificación y puede leerla en el panel hasta el próximo aviso o la desconexión. Si dejás el campo vacío, el cierre es silencioso. La app no guarda las notas en disco.
- El aviso también se cierra solo a los 60 segundos de la primera acción. Los borradores se descartan al vencer. Los avisos del sistema dependen de los permisos y del modo de concentración.
- Ambos necesitan la app abierta. Si se pierde la conexión se descarta el aviso en curso. La app vuelve a conectar automáticamente al encontrar el otro equipo y nunca reenvía avisos viejos.
- En **···** podés salir o desvincular. Si se desvinculan sin conexión, hay que hacerlo también en el otro equipo antes de crear una pareja nueva.

## Datos y red

Hacé el primer vínculo en una **red privada de confianza**. La búsqueda automática usa difusión UDP en IPv4 y responde el primer equipo disponible. Durante el alta inicial se confía en la identidad presentada por el equipo encontrado. El código viaja dentro de TLS y no se transmite por difusión. El canal de datos usa TLS 1.3 y las reconexiones verifican las claves de ambos equipos. Se usa el puerto 43827 para UDP y TCP. No hace falta abrir puertos del router a Internet.

El archivo privado `pair.json` guarda los dos nombres, la última IP del par, su huella de clave pública y la identidad criptográfica local. No lo compartas. No se guarda un historial de avisos. Si el archivo está dañado, la app lo conserva con el sufijo `.invalid-…` y vuelve al emparejamiento.

- macOS guarda los datos en `~/Library/Application Support/QuienVa/`.
- Windows usa `%AppData%\QuienVa\`.
- Para pruebas, `QUIENVA_HOME` permite usar un directorio aislado por proceso y omite el alta automática al iniciar sesión.

## Desarrollo

Se necesita Go 1.24.1 o superior. Para macOS se necesita Xcode con Swift 6. Los scripts se ejecutan desde la raíz del repositorio en una terminal con Bash.

```sh
macos/build.sh
open dist/QuienVa.app
cmd/windows/build.sh
```

El script de Mac compila para Apple Silicon e Intel y firma la aplicación de forma ad hoc. El de Windows compila de forma cruzada para x64 y usa `rsrc` v0.10.2 al compilar para incluir el manifiesto y los íconos. Ningún cliente requiere instalar Go para ejecutarlo. Son compilaciones locales, sin notarización de Apple ni firma de distribución de Microsoft.

`internal/pair` es el núcleo compartido. El cliente SwiftUI/AppKit usa `cmd/helper` por tuberías locales. El de Windows llama al mismo núcleo desde Win32. El [contrato de los clientes](docs/client.md) describe comandos y estados.

```sh
go test -race ./...
go vet ./...
GOOS=windows GOARCH=amd64 go vet ./cmd/windows

# Opcional en una red privada que permita difusión UDP
QUIENVA_TEST_LAN=1 go test -count=1 -run TestLANDiscovery ./internal/pair
```

Las pruebas abren dos clientes con datos temporales y conexiones TLS locales. Para verificar una instalación mixta, creá el código en un Mac, conectá Windows, probá las dos respuestas y cerrá un aviso. Reiniciá ambas aplicaciones y comprobá la reconexión. Después desvinculá y repetí invirtiendo quién crea el código.
