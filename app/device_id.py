import socket
import hashlib
import winreg


def get_hostname():
    return socket.gethostname()


def get_machine_guid():
    try:
        key = winreg.OpenKey(
            winreg.HKEY_LOCAL_MACHINE,
            r"SOFTWARE\Microsoft\Cryptography",
            0,
            winreg.KEY_READ | winreg.KEY_WOW64_64KEY,
        )
        value, _ = winreg.QueryValueEx(key, "MachineGuid")
        return value
    except Exception:
        return "UNKNOWN_GUID"


def build_device_code():
    host = get_hostname()
    guid = get_machine_guid()

    base = f"{host}|{guid}"

    # hash corto
    h = hashlib.sha256(base.encode()).hexdigest()[:12]

    return f"{base}|{h}"