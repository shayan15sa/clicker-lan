# Clicker LAN

[فارسی (Persian README)](README.fa.md)

A lightweight, zero-dependency Go client and server for forwarding USB wireless presenter / clicker events (key presses, mouse clicks, and scroll wheel) from one computer to another over a local network (LAN), with automatic UDP LAN discovery.

Works seamlessly across **Linux** (X11, Wayland, and TTY via `evdev` / `uinput`) and **Windows** (Raw Input + `SendInput`) in any combination (Linux → Windows, Windows → Linux, Linux → Linux, Windows → Windows).

---

## Features

- **Cross-platform (Linux & Windows):** Pure Go (`CGO_ENABLED=0`) static binaries with zero external runtime dependencies.
- **LAN Auto-Discovery:** Clients automatically find `clicker-server` on the local network over UDP (`41720`) without needing to type IP addresses.
- **Device-Specific Capture (`--device`):** Filter exclusively to your USB receiver (by name like `"USB Receiver"`, `"Wireless Receiver"`, or `VID:PID` like `25a7:fa70`) so typing on your laptop keyboard is not forwarded.
- **Exclusive Grab on Linux (`--grab`):** Prevents the client machine from reacting locally to the clicker while forwarding events to the server.
- **Reliable Low-Latency Transport:** Uses `TCP_NODELAY` with keepalives, automatic reconnect, and automatic stuck-key release if a client disconnects mid-press.
- **Optional Authentication (`--secret`):** Challenge-response HMAC-SHA256 authentication so only authorized clients can control the server.
- **Hot-Plug Support (Linux & Windows):** Plugging in the USB receiver after starting the client works automatically.

---

## Prebuilt Static Binaries

Static binaries are generated in [`dist/`](dist/):

| Platform | Server Binary | Client Binary |
| --- | --- | --- |
| Linux x86_64 | `dist/clicker-server-linux-amd64` | `dist/clicker-client-linux-amd64` |
| Linux ARM64 | `dist/clicker-server-linux-arm64` | `dist/clicker-client-linux-arm64` |
| Windows x86_64 | `dist/clicker-server-windows-amd64.exe` | `dist/clicker-client-windows-amd64.exe` |
| Windows ARM64 | `dist/clicker-server-windows-arm64.exe` | `dist/clicker-client-windows-arm64.exe` |

---

## Quick Start

### 1. Start the Server (Presentation PC)

On the machine running your slides/presentation:

**Linux:**
```bash
sudo ./dist/clicker-server-linux-amd64
```
*(Or without `sudo` after configuring `/dev/uinput` permissions — see [Linux Permissions](#linux-permissions).)*

**Windows (PowerShell / CMD):**
```powershell
.\dist\clicker-server-windows-amd64.exe
```

Optional flags:
```bash
# Advertise a custom name and require a shared PIN/secret
./clicker-server-linux-amd64 --name "Stage-PC" --secret "my-pin-1234"
```

---

### 2. Find Your USB Receiver Device (Client PC)

Plug your USB receiver into the client machine and list detected input devices:

**Linux:**
```bash
./dist/clicker-client-linux-amd64 --list-devices
```

**Windows:**
```powershell
.\dist\clicker-client-windows-amd64.exe --list-devices
```

Example output:
```text
- Compx 2.4G Wireless Receiver         [25a7:fa70]  type=input  id=/dev/input/event19
- Compx 2.4G Wireless Receiver Mouse   [25a7:fa70]  type=input  id=/dev/input/event20
- Compx 2.4G Wireless Receiver Keyboard[25a7:fa70]  type=input  id=/dev/input/event22
```

---

### 3. Start the Client (Clicker Receiver PC)

Point `--device` to a substring of the device name or its `VID:PID`. The client will auto-discover the server on the LAN and start forwarding clicks:

**Linux:**
```bash
sudo ./dist/clicker-client-linux-amd64 --device "Wireless Receiver" --grab
```

**Windows:**
```powershell
.\dist\clicker-client-windows-amd64.exe --device "USB Receiver"
```

If your server uses `--secret`:
```bash
./clicker-client-linux-amd64 --device "25a7:fa70" --secret "my-pin-1234"
```

To test without hardware:
```bash
# On server:
./dist/clicker-server-linux-amd64 --dry-run --verbose

# On client:
./dist/clicker-client-linux-amd64 --stdin --verbose
```

---

## CLI Reference

### `clicker-server`

| Flag | Default | Description |
| --- | --- | --- |
| `--port` | `41721` | TCP port to listen on (`0` for ephemeral port) |
| `--bind` | `""` | Bind IP address (empty listens on all interfaces) |
| `--discovery-port` | `41720` | UDP port for LAN auto-discovery (`<=0` disables) |
| `--name` | hostname | Server name advertised in LAN discovery |
| `--secret` | `""` | Optional shared secret/PIN required from clients |
| `--dry-run` | `false` | Log received events without injecting OS input |
| `--verbose` | `false` | Print every received event |
| `--version` | `false` | Print version and exit |

### `clicker-client`

| Flag | Default | Description |
| --- | --- | --- |
| `--connect` | `""` | Explicit server `host` or `host:port` (skips auto-discovery) |
| `--server` | `""` | Filter auto-discovered servers by name substring |
| `--discovery-port` | `41720` | UDP port used for LAN auto-discovery |
| `--discovery-timeout` | `3s` | Timeout per discovery scan |
| `--list-servers` | `false` | Scan LAN for servers and exit |
| `--list-devices` | `false` | List local input devices and exit |
| `--device` | `""` | Filter input device by name substring, `VID:PID`, or path |
| `--grab` | `false` | Linux only: exclusively grab matched device (`EVIOCGRAB`) |
| `--presenter-only` | `false` | Forward only presenter keys & mouse buttons |
| `--scroll` | `false` | Also forward mouse wheel scroll events |
| `--repeat` | `false` | Also forward key auto-repeat events |
| `--stdin` | `false` | Interactive terminal command mode for testing |
| `--secret` | `""` | Shared secret/PIN matching the server |
| `--name` | hostname | Client name reported to the server |
| `--verbose` | `false` | Print every forwarded event |
| `--version` | `false` | Print version and exit |

---

## Linux Permissions (Running Without `sudo`)

If you prefer not to run with `sudo`:

1. **Client (`/dev/input/event*`):** Add your user to the `input` group and re-login:
   ```bash
   sudo usermod -aG input "$USER"
   ```
2. **Server (`/dev/uinput`):** Create a udev rule so the `input` group can access `/dev/uinput`:
   ```bash
   echo 'KERNEL=="uinput", GROUP="input", MODE="0660"' | sudo tee /etc/udev/rules.d/99-clicker-uinput.rules
   sudo udevadm control --reload-rules && sudo udevadm trigger
   sudo modprobe uinput
   ```

---

## Firewall Ports

Make sure your LAN firewall allows:
- **UDP `41720`** — Auto-discovery probes and responses
- **TCP `41721`** — Input event stream

On Windows, allow `clicker-server-windows-amd64.exe` through Windows Defender Firewall for **Private** networks when prompted.

On Linux (`ufw`):
```bash
sudo ufw allow 41720/udp
sudo ufw allow 41721/tcp
```

---

## Building from Source

Requires Go 1.22+ (zero external modules):

```bash
# Run unit & integration tests + Windows vet checks
make test

# Build all static Linux & Windows binaries into dist/
./build.sh
```
