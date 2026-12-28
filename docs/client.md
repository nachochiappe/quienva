# Contrato de los clientes

Los tipos compartidos son [Command y Snapshot](../internal/pair/api.go). El núcleo publica un estado inicial y luego un estado completo por cada cambio. La interfaz conserva el último estado y actualiza los controles en el hilo principal.

- **macOS** ejecuta una instancia de `quienva-core` durante la vida de la app. Escribe un comando JSON por línea en la entrada estándar y lee un estado JSON por línea en la salida estándar. Los campos vacíos del comando son opcionales. Cerrar la entrada finaliza el proceso.
- **Windows** llama a `pair.Open()` en el mismo proceso. Lee `client.Updates()` desde una goroutine, publica los cambios en la cola de mensajes de la ventana, envía comandos con `client.Send(cmd)` y llama a `client.Close()` al salir.

## Estados

| Estado | Contenido | Comandos |
| --- | --- | --- |
| `setup` | Nombre de 1 a 24 caracteres, código de seis dígitos e IP opcional | `create` con nombre o `join` con nombre, código y opcionalmente IP |
| `inviting` | Código, IP local y vencimiento a los cinco minutos | `cancel` |
| `joining` | Búsqueda del otro equipo | `cancel` |
| `offline` | Esperando al otro equipo | `unlink` con confirmación |
| `online` | Nombre del otro equipo, estado del aviso y respuestas disponibles | `going`, `busy`, `clear`, `unlink` con confirmación |

Cada cliente traduce las claves de `error` y las notificaciones de una ronda activa (`notice.going` y `notice.busy`) con el [catálogo común](../internal/i18n/messages.json). La clave `{name}` se sustituye por el nombre del par. El build de Mac copia el catálogo al paquete de la aplicación y Windows lo incorpora al ejecutable. La preferencia de idioma es local a cada usuario y se mantiene al desvincular.

El núcleo emite una sola notificación por respuesta remota que modifica la ronda. El comando `clear` admite una nota opcional en `note` de hasta 96 caracteres. Si se incluye texto, el otro equipo recibe en `notice` el nombre y el mensaje del remitente. Cuando ambos estados son `idle`, el panel muestra ese mensaje hasta el próximo aviso o la desconexión. Las acciones locales, los cierres sin texto y el vencimiento no generan notificaciones.

## Avisos

El equipo que crea la invitación ordena los cambios. El invitado envía la generación de la ronda que está viendo. Cerrar o vencer la ronda cambia esa generación e invalida respuestas atrasadas. La primera acción inicia el plazo de 60 segundos y las siguientes mantienen el vencimiento original.

| Mi estado | Su estado | Mensaje | Acciones |
| --- | --- | --- | --- |
| `idle` | `idle` | ¿Quién atiende? | Voy yo, No puedo |
| `idle` | `busy` | La otra persona no puede ir | Voy yo, No puedo, cerrar |
| `busy` | `idle` | Avisaste que no podés | Voy yo, cerrar |
| `busy` | `busy` | Nadie puede ir | Voy yo, cerrar |
| `going` | `idle` o `busy` | Vas vos | Listo, No puedo |
| `idle` o `busy` | `going` | Va la otra persona | Listo |

Cuando se corta el enlace, ambos vuelven a reposo y esperan la reconexión. El ícono y el atajo global permiten abrir el panel sin cambiar el estado compartido.
