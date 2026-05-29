import argparse
from getpass import getpass
from rich.console import Console
from rich import print

from .config import load_settings
from .storage import load_json, save_json, delete_file
from .http_client import HttpClient, ApiError
from .auth_api import AuthApi
from .marcacion_api import MarcacionApi

console = Console()


def build_http():
    settings = load_settings()
    http = HttpClient(settings)

    saved = load_json(settings.token_path) or {}
    token = saved.get("token")
    if token:
        http.set_token(token)

    return settings, http


def cmd_login(args):
    settings, http = build_http()

    name = args.name or input("Usuario (name): ").strip()
    password = args.password or getpass("Password: ")

    auth = AuthApi(http)
    data = auth.login(name=name, password=password)

    token = data.get("token")
    if not token:
        console.print("[red]❌ No llegó token[/red]")
        print(data)
        return 2

    http.set_token(token)
    save_json(settings.token_path, {"token": token, "user": data.get("user")})
    console.print("[green]✅ Token guardado correctamente.[/green]")
    return 0


def require_token(settings, http: HttpClient):
    if http.token:
        return True
    console.print("[yellow]No hay token guardado. Ejecuta: python -m app.cli login[/yellow]")
    return False


def cmd_marcar(args):
    settings, http = build_http()
    if not require_token(settings, http):
        return 2

    try:
        api = MarcacionApi(http)
        data = api.registrar_marcacion(tipo=args.tipo, codigo_dispositivo=args.codigo_dispositivo)

        if data.get("ok") == 1:
            console.print(f"[green]✅ {data.get('mensaje')}[/green]")
        else:
            print(data)
        return 0

    except ApiError as e:
        if e.status_code == 401:
            console.print("[yellow]Token inválido o vencido. Re-login.[/yellow]")
            delete_file(settings.token_path)
        console.print(f"[red]API Error:[/red] {e}")
        return 2


def cmd_hoy(args):
    settings, http = build_http()
    if not require_token(settings, http):
        return 2

    try:
        api = MarcacionApi(http)
        data = api.mis_marcaciones_hoy()

        if data.get("ok") != 1:
            print(data)
            return 0

        console.print(f"[cyan]Fecha:[/cyan] {data.get('fecha')}")
        console.print("[cyan]Personal:[/cyan]")
        print(data.get("personal"))

        console.print("\n[cyan]Marcaciones:[/cyan]")
        for m in data.get("marcaciones", []):
            console.print(f"- {m.get('hora')} | {m.get('tipo')} | {m.get('serial')}")
        return 0

    except ApiError as e:
        if e.status_code == 401:
            console.print("[yellow]Token inválido o vencido. Re-login.[/yellow]")
            delete_file(settings.token_path)
        console.print(f"[red]API Error:[/red] {e}")
        return 2


def cmd_logout(args):
    settings, http = build_http()
    if not http.token:
        console.print("[yellow]No hay sesión activa.[/yellow]")
        return 0

    try:
        auth = AuthApi(http)
        data = auth.logout()
        console.print(f"[green]🔒 Logout servidor:[/green] {data.get('message')}")
    except Exception as e:
        console.print(f"[red]Error logout servidor:[/red] {e}")

    delete_file(settings.token_path)
    console.print("[green]✅ Token local eliminado.[/green]")
    return 0


def build_parser():
    p = argparse.ArgumentParser(prog="python -m app.cli", description="Cliente Marcación (Sanctum)")
    sub = p.add_subparsers(dest="cmd", required=True)

    p_login = sub.add_parser("login", help="Iniciar sesión y guardar token")
    p_login.add_argument("--name", help="Usuario (name)")
    p_login.add_argument("--password", help="Password (si no se pone, lo pide oculto)")

    p_marcar = sub.add_parser("marcar", help="Enviar marcación")
    p_marcar.add_argument("--tipo", required=True, help="ENTRADA / SALIDA (según tu StoreMarcacionRequest)")
    p_marcar.add_argument("--codigo-dispositivo", dest="codigo_dispositivo", required=True, help="Serial/fingerprint del equipo")

    sub.add_parser("hoy", help="Ver mis marcaciones de hoy")

    sub.add_parser("logout", help="Logout servidor + borrar token local")

    return p


def main():
    parser = build_parser()
    args = parser.parse_args()

    if args.cmd == "login":
        raise SystemExit(cmd_login(args))
    if args.cmd == "marcar":
        raise SystemExit(cmd_marcar(args))
    if args.cmd == "hoy":
        raise SystemExit(cmd_hoy(args))
    if args.cmd == "logout":
        raise SystemExit(cmd_logout(args))


if __name__ == "__main__":
    main()