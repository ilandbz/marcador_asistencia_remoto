# Marcador de Asistencia Remoto — Red de Salud Huánuco

Cliente de escritorio para Windows (con mini servidor HTTP local e interfaz web embebida en Go) orientado al personal en **teletrabajo** de la Red de Salud Huánuco. Permite autenticar al trabajador, vincular de forma única su equipo físico mediante huella de hardware/registro, registrar marcaciones de **ENTRADA** y **SALIDA**, y consultar sus marcaciones del día contra la API REST en Laravel.

> **Nota sobre versiones:** El proyecto nació como cliente Python (`app/`) y fue migrado a **Go (`go-client/`)** para generar un único ejecutable portable compatible desde **Windows 7 hasta Windows 11** (32 y 64 bits), sin depender de Python instalado ni archivos `.env` externos, e incorporando firma criptográfica **HMAC-SHA256** exigida por el backend.

---

## Arquitectura y cómo funciona

Al abrir `MarcadorAsistencia.exe`, no se conecta directamente desde el navegador hacia el servidor remoto (lo cual impediría leer el hardware de Windows y generaría bloqueos CORS); en su lugar opera como un **puente local seguro**:

```text
┌─────────────────────────────── PC del Trabajador (Windows 7–11) ──────────────────────────────┐
│                                                                                               │
│  [Navegador Web]  <── HTTP (127.0.0.1:8765) ──>  [MarcadorAsistencia.exe (Go)]                │
│  UI HTML/CSS/JS                                   ├─ Lee Hostname + MachineGuid (Registro)    │
│  embebida en .exe                                 ├─ Lee/Guarda sesión en %AppData%           │
│                                                   └─ Firma cada petición con HMAC-SHA256      │
└───────────────────────────────────────────────────────────────┬───────────────────────────────┘
                                                                │ HTTPS + Bearer + HMAC
                                                                ▼
                                           [API Laravel — VPS Producción]
                                           asistencia.macrocompany.net.pe/api
```

1. **Instancia única**: Al ejecutar el `.exe`, verifica `GET http://127.0.0.1:8765/local/status`. Si el agente local ya está corriendo, solo abre el navegador en esa URL y cierra la segunda instancia.
2. **Interfaz web embebida (`embed.FS`)**: Todo el frontend (`web/`) va empaquetado dentro del binario. Al iniciar, abre automáticamente el navegador predeterminado.
3. **Huella única del dispositivo (`device/device.go`)**: Construye exactamente el mismo identificador que el cliente Python original para conservar los equipos ya autorizados en `dispositivos_autorizados`:
   ```text
   {hostname}|{MachineGuid}|{sha256(hostname + "|" + MachineGuid)[:12]}
   ```
   El `MachineGuid` se lee desde `HKLM\SOFTWARE\Microsoft\Cryptography` (vista de 64 bits mediante `KEY_WOW64_64KEY`).

---

## Seguridad, Cabeceras y Firma HMAC-SHA256

El middleware `EnsureValidMobileAppVersion` en Laravel valida la identidad de la aplicación de escritorio, versión mínima y protección anti-tamper / anti-replay.

### Cabeceras enviadas en cada petición a la API
| Cabecera | Valor por defecto | Descripción |
| :--- | :--- | :--- |
| `X-App-Client` | `rshco_desktop_v1` | Identificador oficial del cliente de escritorio Go |
| `X-App-Version` | `1.0.0` | Versión semver validada por Laravel (`MIN_DESKTOP_VERSION`) |
| `X-Timestamp` | Unix timestamp (s) | Control anti-replay (ventana máxima de ±300 segundos) |
| `X-Nonce` | 16 bytes hex aleatorios | Token único por cada intento HTTP (generado con `crypto/rand`) |
| `X-Signature` | HMAC-SHA256 hex | Firma criptográfica calculada con `DESKTOP_API_SECRET` |
| `Authorization` | `Bearer <token>` | Token Sanctum (en rutas protegidas) |
| `Accept` / `Content-Type` | `application/json` | Negociación JSON |

### Cálculo de la firma (`X-Signature`)
Cada petición (y cada reintento ante fallos de red) genera un `X-Nonce` y `X-Timestamp` nuevos y firma la siguiente cadena canónica:

```text
METHOD\n/api/ruta\nTIMESTAMP\nNONCE\nBODY
```

- `METHOD`: en mayúsculas (`GET`, `POST`).
- `PATH`: ruta completa incluyendo `/api/...` (ej. `/api/login`).
- `BODY`: cuerpo JSON exacto enviado (o cadena vacía `""` en `GET` o `POST` sin cuerpo).
- Algoritmo: `HMAC-SHA256` en hexadecimal minúsculas usando el secreto configurado (`rshco_teletrabajo_secret_sign_2026_key` por defecto).

> **Requisito operativo:** El reloj de la PC del trabajador debe mantenerse sincronizado (diferencia menor a 5 minutos respecto al servidor) para que `X-Timestamp` no sea rechazado.

### Manejo de respuestas del servidor
- **HTTP `401`**: Token vencido/inválido o firma rechazada; limpia la sesión local si corresponde y vuelve a la vista de login.
- **HTTP `403`**: Equipo no registrado en `dispositivos_autorizados`; abre un modal con el `codigo_dispositivo` listo para copiar y enviar al administrador.
- **HTTP `426`**: Versión obsoleta (`upgrade_required`); abre modal indicando actualización requerida con botón de descarga/actualización.

---

## Sesión persistente y ciclo de vida

- **Login una sola vez**: En `POST /login` se envían `name` (DNI), `dni` y `password`. El token Bearer devuelto se guarda en:
  ```text
  %AppData%\MarcadorAsistencia\token.json
  ```
  Al abrir la app en días posteriores, entra directamente al panel del trabajador sin volver a pedir contraseña. Además, como el archivo vive fuera de la carpeta del `.exe`, reemplazar el ejecutable por una versión nueva **no cierra la sesión**.
- **Cerrar sesión** (`POST /local/logout`): Revoca el token en Laravel (si hay conexión) y elimina `token.json`.
- **Apagar programa (mantener sesión)** (`POST /local/shutdown`): Detiene limpiamente el servidor en segundo plano (`127.0.0.1:8765`) conservando `token.json`.

---

## Endpoints del servidor local (`127.0.0.1:8765`)

| Método y Ruta | Función |
| :--- | :--- |
| `GET /local/status` | Estado de autenticación local, `device_code` y URL de API configurada |
| `POST /local/login` | Autentica contra `/api/login` y persiste el token en `%AppData%` |
| `POST /local/logout` | Cierra sesión en `/api/logout` y borra `token.json` |
| `GET /local/hoy` | Consulta `/api/mis-marcaciones-hoy` (ficha de personal y marcaciones del día) |
| `POST /local/marcar` | Envía `ENTRADA` o `SALIDA` + `codigo_dispositivo` a `/api/registrar-marcacion` |
| `POST /local/shutdown` | Apaga el servidor local limpiamente sin borrar la sesión |
| `GET /local/update/check` | Consulta GitHub Releases para verificar si existe una versión superior |
| `POST /local/update/apply` | Descarga el nuevo `.exe`, valida cabecera PE (`MZ`), reemplaza y reinicia |

---

## Estructura del repositorio

```text
marcador_asistencia_remoto/
├── go-client/                      # Cliente principal en Go + Web embebida (Windows 7–11)
│   ├── main.go                     # Punto de entrada, instancia única, servidor HTTP y apertura de navegador
│   ├── go.mod                      # Módulo Go (go 1.20, sin dependencias externas en runtime)
│   ├── logo.ico                    # Ícono multi-resolución (16x16 a 256x256)
│   ├── rsrc_windows_386.syso       # Recurso Windows 32-bit con ícono embebido
│   ├── rsrc_windows_amd64.syso     # Recurso Windows 64-bit con ícono embebido
│   ├── config/
│   │   └── config.go               # Defaults y variables de entorno (URL, cliente, versión, secreto, repo)
│   ├── device/
│   │   ├── device.go               # Lectura de hostname + MachineGuid desde advapi32.dll
│   │   └── device_test.go
│   ├── storage/
│   │   └── token.go                # Persistencia thread-safe de token.json en %AppData%
│   ├── api/
│   │   ├── client.go               # Cliente HTTP con reintentos (3x) y firma HMAC-SHA256
│   │   └── client_test.go          # Verifica cabeceras y firma HMAC idéntica a Laravel
│   ├── server/
│   │   ├── server.go               # Endpoints /local/* y servidor de archivos estáticos embebidos
│   │   └── server_test.go
│   ├── updater/
│   │   ├── updater.go              # Verificación en GitHub Releases y auto-reemplazo seguro en Windows
│   │   └── updater_test.go
│   ├── web/                        # Frontend embebido dentro del binario
│   │   ├── index.html              # Login (con logo y ver contraseña), dashboard, modales 403/426/logout
│   │   ├── styles.css              # Paleta institucional sobria, toasts animados y diseño responsivo
│   │   ├── app.js                  # Reloj en vivo, estado, marcaciones, toasts y flujo de actualización
│   │   └── logo.png                # Escudo Red de Salud Huánuco
│   └── dist/
│       └── MarcadorAsistencia.exe  # Ejecutable compilado para distribución (32-bit, compatible Win 7–11)
│
├── app/                            # Cliente legado en Python (Tkinter + CLI, mantenido como respaldo)
│   ├── auth_api.py
│   ├── cli.py
│   ├── config.py
│   ├── device_id.py
│   ├── gui.py
│   ├── http_client.py
│   ├── marcacion_api.py
│   └── storage.py
├── run_gui.py                      # Lanzador GUI Python legado
├── MarcadorAsistencia.spec         # Spec PyInstaller legado
├── requirements.txt                # Dependencias Python legado
└── .env.example                    # Ejemplo de configuración para cliente Python
```

---

## Desarrollo, pruebas y compilación (Go)

### Requisitos
- **Go 1.20.x** (específicamente **Go 1.20.14** si se requiere compatibilidad oficial con **Windows 7**, ya que Go 1.21+ eliminó el soporte para Win7).

### Variables de entorno opcionales (desarrollo/pruebas)
Si no se definen, el binario usa los valores embebidos en `go-client/config/config.go`:
- `API_BASE_URL` (default: `https://asistencia.macrocompany.net.pe/api`)
- `APP_CLIENT` (default: `rshco_desktop_v1`)
- `APP_VERSION` (default: `1.0.0`)
- `DESKTOP_API_SECRET` (default: `rshco_teletrabajo_secret_sign_2026_key`)
- `GITHUB_REPO` (default: `ilandbz/marcador_asistencia_remoto`)
- `LISTEN_ADDR` (default: `127.0.0.1:8765`)

### Ejecutar en modo desarrollo
```powershell
cd go-client
$env:GOROOT = "$env:LOCALAPPDATA\Programs\go1.20.14\go"
& "$env:GOROOT\bin\go.exe" run .
```

### Ejecutar todas las pruebas unitarias
```powershell
cd go-client
$env:GOROOT = "$env:LOCALAPPDATA\Programs\go1.20.14\go"
& "$env:GOROOT\bin\go.exe" test -v -count=1 ./...
```

### Compilar el ejecutable final (Windows 7–11)
Se compila con `GOARCH=386` (corre en Windows de 32 y 64 bits) y `-H=windowsgui` (sin ventana de consola negra):

```powershell
cd go-client
$env:GOROOT = "$env:LOCALAPPDATA\Programs\go1.20.14\go"
$env:GOOS = "windows"
$env:GOARCH = "386"
& "$env:GOROOT\bin\go.exe" build -ldflags="-H=windowsgui -s -w" -o "dist\MarcadorAsistencia.exe" .
```

*(Si se cambia `web/logo.png`, regenerar `logo.ico` y los `.syso` usando `github.com/akavel/rsrc` antes de compilar).*

---

## Distribución y actualizaciones

1. **Entrega directa**: Basta con enviar el único archivo `go-client/dist/MarcadorAsistencia.exe` al trabajador. No requiere instalador ni archivos adicionales.
   - En Windows 10/11, al no contar con firma digital comercial (Code Signing), la primera ejecución tras descargarlo puede mostrar Windows SmartScreen (*"Más información → Ejecutar de todas formas"*).
2. **Actualizaciones futuras vía GitHub Releases (opcional)**:
   - Incrementar `DefaultAppVersion` en `go-client/config/config.go` (ej. `1.0.1`).
   - Recompilar `dist\MarcadorAsistencia.exe`.
   - Publicar un Release en GitHub con el tag `v1.0.1` adjuntando `MarcadorAsistencia.exe`. Las instalaciones existentes detectarán la nueva versión al abrirse y permitirán actualizar con un clic.

---

## Cliente legado en Python (`app/`)

Se conserva como referencia histórica. Fue reemplazado porque las compilaciones con Python 3.9+ (ej. Python 3.14) no arrancan en Windows 7 y porque requería un `.env` externo junto al ejecutable.

```powershell
pip install -r requirements.txt
copy .env.example .env
python run_gui.py
# o por consola:
python -m app.cli login
python -m app.cli hoy
```
