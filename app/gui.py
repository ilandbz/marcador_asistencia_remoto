import threading
import tkinter as tk
from tkinter import ttk, messagebox
from .device_id import build_device_code


from .config import load_settings
from .storage import load_json, save_json, delete_file
from .http_client import HttpClient, ApiError
from .auth_api import AuthApi
from .marcacion_api import MarcacionApi


class App(ttk.Frame):
    def __init__(self, master: tk.Tk):
        super().__init__(master, padding=12)
        self.master = master

        self.settings = load_settings()
        self.http = HttpClient(self.settings)
        self.auth_api = AuthApi(self.http)
        self.marc_api = MarcacionApi(self.http)

        # estado
        self.user_info = None

        # UI
        self._build_ui()
        self._load_saved_token_and_refresh()

    def copy_device_code(self):
        code = self.ent_device.get().strip()
        if not code:
            return
        self.master.clipboard_clear()
        self.master.clipboard_append(code)
        self._ui_message("✅ Código de dispositivo copiado.")


    def show_device_not_authorized(self, message: str):
        code = self.ent_device.get().strip()

        win = tk.Toplevel(self.master)
        win.title("Dispositivo no autorizado")
        win.transient(self.master)
        win.grab_set()
        win.resizable(False, False)

        frm = ttk.Frame(win, padding=14)
        frm.grid(row=0, column=0, sticky="nsew")
        frm.columnconfigure(0, weight=1)

        ttk.Label(frm, text="Dispositivo no autorizado", font=("Segoe UI", 12, "bold")).grid(row=0, column=0, sticky="w")
        ttk.Label(frm, text=message, wraplength=520).grid(row=1, column=0, sticky="w", pady=(6, 10))

        ttk.Label(frm, text="Código del dispositivo (enviar al administrador):").grid(row=2, column=0, sticky="w")

        box = ttk.Frame(frm)
        box.grid(row=3, column=0, sticky="ew", pady=(6, 12))
        box.columnconfigure(0, weight=1)

        ent = ttk.Entry(box)
        ent.grid(row=0, column=0, sticky="ew")
        ent.insert(0, code)
        ent.config(state="readonly")

        def copy():
            self.master.clipboard_clear()
            self.master.clipboard_append(code)
            self._ui_message("✅ Código copiado para enviar al administrador.")

        ttk.Button(box, text="Copiar", command=copy).grid(row=0, column=1, padx=(8, 0))

        btns = ttk.Frame(frm)
        btns.grid(row=4, column=0, sticky="e")
        ttk.Button(btns, text="Aceptar", command=win.destroy).grid(row=0, column=0)

        # centrar
        win.update_idletasks()
        x = self.master.winfo_x() + (self.master.winfo_width() // 2) - (win.winfo_width() // 2)
        y = self.master.winfo_y() + (self.master.winfo_height() // 2) - (win.winfo_height() // 2)
        win.geometry(f"+{x}+{y}")


    # ---------------- UI ----------------
    def _build_ui(self):
        self.master.title("Marcador de Asistencia (Cliente Windows)")
        self.master.minsize(860, 540)

        self.columnconfigure(0, weight=1)
        self.rowconfigure(2, weight=1)

        # ====== Header ======
        header = ttk.Frame(self)
        header.grid(row=0, column=0, sticky="ew")
        header.columnconfigure(1, weight=1)

        self.lbl_status = ttk.Label(header, text="Estado: No autenticado", font=("Segoe UI", 11, "bold"))
        self.lbl_status.grid(row=0, column=0, sticky="w")

        self.btn_refresh = ttk.Button(header, text="Actualizar Hoy", command=self.on_refresh_hoy)
        self.btn_refresh.grid(row=0, column=2, sticky="e", padx=(8, 0))

        # ====== Auth / Actions ======
        top = ttk.Frame(self)
        top.grid(row=1, column=0, sticky="ew", pady=(10, 8))
        top.columnconfigure(0, weight=1)
        top.columnconfigure(1, weight=1)

        # Login card
        card_login = ttk.LabelFrame(top, text="Autenticación", padding=10)
        card_login.grid(row=0, column=0, sticky="ew", padx=(0, 8))
        card_login.columnconfigure(1, weight=1)

        ttk.Label(card_login, text="Usuario (name):").grid(row=0, column=0, sticky="w")
        self.ent_name = ttk.Entry(card_login)
        self.ent_name.grid(row=0, column=1, sticky="ew", padx=(8, 0))

        ttk.Label(card_login, text="Password:").grid(row=1, column=0, sticky="w", pady=(6, 0))
        self.ent_pass = ttk.Entry(card_login, show="•")
        self.ent_pass.grid(row=1, column=1, sticky="ew", padx=(8, 0), pady=(6, 0))

        btns_login = ttk.Frame(card_login)
        btns_login.grid(row=2, column=0, columnspan=2, sticky="ew", pady=(10, 0))
        btns_login.columnconfigure(0, weight=1)
        btns_login.columnconfigure(1, weight=1)

        self.btn_login = ttk.Button(btns_login, text="Iniciar sesión", command=self.on_login)
        self.btn_login.grid(row=0, column=0, sticky="ew", padx=(0, 6))

        self.btn_logout = ttk.Button(btns_login, text="Cerrar sesión", command=self.on_logout)
        self.btn_logout.grid(row=0, column=1, sticky="ew", padx=(6, 0))

        # Marcación card
        card_mark = ttk.LabelFrame(top, text="Marcación", padding=10)
        card_mark.grid(row=0, column=1, sticky="ew", padx=(8, 0))
        card_mark.columnconfigure(1, weight=1)
        card_mark.columnconfigure(2, weight=0)

        ttk.Label(card_mark, text="Código dispositivo:").grid(row=0, column=0, sticky="w")

        self.ent_device = ttk.Entry(card_mark)
        self.ent_device.grid(row=0, column=1, sticky="ew", padx=(8, 0))

        self.btn_copy_device = ttk.Button(card_mark, text="Copiar", command=self.copy_device_code)
        self.btn_copy_device.grid(row=0, column=2, sticky="e")

        auto_code = build_device_code()
        self.ent_device.config(state="normal")
        self.ent_device.delete(0, "end")
        self.ent_device.insert(0, auto_code)
        self.ent_device.config(state="readonly")

        btns_mark = ttk.Frame(card_mark)
        btns_mark.grid(row=1, column=0, columnspan=2, sticky="ew", pady=(10, 0))
        btns_mark.columnconfigure(0, weight=1)
        btns_mark.columnconfigure(1, weight=1)

        self.btn_entrada = ttk.Button(btns_mark, text="Marcar ENTRADA", command=lambda: self.on_marcar("ENTRADA"))
        self.btn_entrada.grid(row=0, column=0, sticky="ew", padx=(0, 6))

        self.btn_salida = ttk.Button(btns_mark, text="Marcar SALIDA", command=lambda: self.on_marcar("SALIDA"))
        self.btn_salida.grid(row=0, column=1, sticky="ew", padx=(6, 0))

        # ====== Body (Personal + Marcaciones) ======
        body = ttk.Frame(self)
        body.grid(row=2, column=0, sticky="nsew")
        body.columnconfigure(0, weight=1)
        body.columnconfigure(1, weight=2)
        body.rowconfigure(0, weight=1)

        # Personal
        left = ttk.LabelFrame(body, text="Personal", padding=10)
        left.grid(row=0, column=0, sticky="nsew", padx=(0, 8))
        left.columnconfigure(0, weight=1)

        self.txt_personal = tk.Text(left, height=12, wrap="word")
        self.txt_personal.grid(row=0, column=0, sticky="nsew")
        left.rowconfigure(0, weight=1)

        # Marcaciones list
        right = ttk.LabelFrame(body, text="Marcaciones de hoy", padding=10)
        right.grid(row=0, column=1, sticky="nsew", padx=(8, 0))
        right.columnconfigure(0, weight=1)
        right.rowconfigure(0, weight=1)

        cols = ("hora", "tipo", "serial")
        self.tree = ttk.Treeview(right, columns=cols, show="headings", height=14)
        self.tree.heading("hora", text="Hora")
        self.tree.heading("tipo", text="Tipo")
        self.tree.heading("serial", text="Serial")
        self.tree.column("hora", width=90, anchor="w")
        self.tree.column("tipo", width=110, anchor="w")
        self.tree.column("serial", width=220, anchor="w")
        self.tree.grid(row=0, column=0, sticky="nsew")

        scroll = ttk.Scrollbar(right, orient="vertical", command=self.tree.yview)
        self.tree.configure(yscrollcommand=scroll.set)
        scroll.grid(row=0, column=1, sticky="ns")

        # Footer
        footer = ttk.Frame(self)
        footer.grid(row=3, column=0, sticky="ew", pady=(10, 0))
        footer.columnconfigure(0, weight=1)

        self.lbl_msg = ttk.Label(footer, text="Listo.", foreground="#555")
        self.lbl_msg.grid(row=0, column=0, sticky="w")

        self.pack(fill="both", expand=True)

        self._set_authenticated(False)

    # ---------------- Helpers ----------------
    def _set_authenticated(self, yes: bool):
        state_auth = "normal" if yes else "disabled"
        state_login = "disabled" if yes else "normal"

        self.btn_login.config(state=state_login)
        self.btn_logout.config(state=state_auth)

        self.btn_entrada.config(state=state_auth)
        self.btn_salida.config(state=state_auth)
        self.btn_refresh.config(state=state_auth)

        self.ent_name.config(state=state_login)
        self.ent_pass.config(state=state_login)

        self.lbl_status.config(text=f"Estado: {'Autenticado' if yes else 'No autenticado'}")

    def _ui_message(self, msg: str):
        self.lbl_msg.config(text=msg)

    def _clear_tree(self):
        for item in self.tree.get_children():
            self.tree.delete(item)

    def _set_personal_text(self, data: dict | None):
        self.txt_personal.delete("1.0", "end")
        if not data:
            self.txt_personal.insert("1.0", "—")
            return

        # mostrar campos relevantes sin romper si faltan
        lines = []
        lines.append(f"DNI: {data.get('numero_dni') or data.get('dni') or ''}")
        ap = data.get("apellido_paterno") or ""
        am = data.get("apellido_materno") or ""
        no = data.get("nombres") or ""
        if ap or am or no:
            lines.append(f"Nombre: {ap} {am} {no}".strip())
        est = (data.get("establecimiento") or {}).get("nombre") if isinstance(data.get("establecimiento"), dict) else ""
        if est:
            lines.append(f"Establecimiento: {est}")
        cargo = (data.get("cargo") or {}).get("nombre") if isinstance(data.get("cargo"), dict) else ""
        if cargo:
            lines.append(f"Cargo: {cargo}")

        self.txt_personal.insert("1.0", "\n".join(lines) if lines else str(data))

    def _load_saved_token_and_refresh(self):
        saved = load_json(self.settings.token_path) or {}
        token = saved.get("token")
        if token:
            self.http.set_token(token)
            self.user_info = saved.get("user")
            self._set_authenticated(True)
            self._ui_message("Token cargado. Consultando marcaciones...")
            self.on_refresh_hoy()
        else:
            self._set_authenticated(False)
            self._ui_message("Sin token. Inicia sesión.")

    def _save_token(self, token: str, user: dict | None):
        save_json(self.settings.token_path, {"token": token, "user": user})
        self.http.set_token(token)
        self.user_info = user

    # ---------------- Actions (threaded) ----------------
    def on_login(self):
        name = self.ent_name.get().strip()
        password = self.ent_pass.get().strip()
        if not name or not password:
            messagebox.showwarning("Falta datos", "Ingrese usuario y password.")
            return

        self._ui_message("Iniciando sesión...")
        self.btn_login.config(state="disabled")

        def task():
            try:
                data = self.auth_api.login(name=name, password=password)
                token = data.get("token")
                if not token:
                    raise RuntimeError(f"Login sin token: {data}")

                self.master.after(0, lambda: self._after_login_ok(token, data.get("user")))
            except ApiError as e:
                self.master.after(0, lambda: self._after_login_err(str(e)))
            except Exception as e:
                self.master.after(0, lambda: self._after_login_err(str(e)))

        threading.Thread(target=task, daemon=True).start()

    def _after_login_ok(self, token: str, user: dict | None):
        self._save_token(token, user)
        self._set_authenticated(True)
        self.ent_pass.delete(0, "end")
        self._ui_message("✅ Login correcto. Token guardado.")
        self.on_refresh_hoy()

    def _after_login_err(self, msg: str):
        self._set_authenticated(False)
        self.btn_login.config(state="normal")
        self._ui_message("❌ Error de login.")
        messagebox.showerror("Login", msg)

    def on_logout(self):
        if not self.http.token:
            self._ui_message("No hay sesión activa.")
            return

        if not messagebox.askyesno("Cerrar sesión", "¿Deseas cerrar sesión en el servidor y borrar el token local?"):
            return

        self._ui_message("Cerrando sesión...")

        def task():
            try:
                data = self.auth_api.logout()
                # borra token local siempre
                delete_file(self.settings.token_path)
                self.http.set_token(None)
                self.user_info = None
                self.master.after(0, lambda: self._after_logout_ok(data.get("message") or "Sesión cerrada"))
            except Exception as e:
                # igual borra local, para forzar re-login
                delete_file(self.settings.token_path)
                self.http.set_token(None)
                self.user_info = None
                self.master.after(0, lambda: self._after_logout_ok(f"Token local eliminado. (Servidor: {e})"))

        threading.Thread(target=task, daemon=True).start()

    def _after_logout_ok(self, msg: str):
        self._set_authenticated(False)
        self._set_personal_text(None)
        self._clear_tree()
        self._ui_message(f"🔒 {msg}")

    def on_marcar(self, tipo: str):
        if not self.http.token:
            messagebox.showinfo("Sesión", "Primero inicia sesión.")
            return

        codigo = self.ent_device.get().strip()
        if not codigo:
            messagebox.showwarning("Falta datos", "Ingrese código de dispositivo.")
            return

        self._ui_message(f"Enviando marcación {tipo}...")

        def task():
            try:
                data = self.marc_api.registrar_marcacion(tipo=tipo, codigo_dispositivo=codigo)
                ok = data.get("ok") == 1
                msg = data.get("mensaje") or str(data)
                self.master.after(0, lambda: self._after_marcar(ok, msg))
            except ApiError as e:
                # e.data normalmente contiene tu JSON
                data = getattr(e, "data", {}) or {}
                server_msg = data.get("mensaje") or data.get("message") or str(e)

                if e.status_code == 403:
                    # Mostramos diálogo específico
                    self.master.after(0, lambda: self.show_device_not_authorized(server_msg))
                else:
                    self.master.after(0, lambda: self._after_marcar(False, server_msg))

        threading.Thread(target=task, daemon=True).start()

    def _after_marcar(self, ok: bool, msg: str):
        if ok:
            self._ui_message(f"✅ {msg}")
            self.on_refresh_hoy()
        else:
            self._ui_message("❌ Error al marcar.")
            messagebox.showerror("Marcación", msg)

    def on_refresh_hoy(self):
        if not self.http.token:
            return

        self._ui_message("Consultando marcaciones de hoy...")

        def task():
            try:
                data = self.marc_api.mis_marcaciones_hoy()
                self.master.after(0, lambda: self._render_hoy(data))
            except ApiError as e:
                if e.status_code == 401:
                    delete_file(self.settings.token_path)
                    self.http.set_token(None)
                    self.master.after(0, lambda: self._after_logout_ok("Token vencido. Inicia sesión nuevamente."))
                else:
                    self.master.after(0, lambda: messagebox.showerror("Hoy", str(e)))
            except Exception as e:
                self.master.after(0, lambda: messagebox.showerror("Hoy", str(e)))

        threading.Thread(target=task, daemon=True).start()

    def _render_hoy(self, data: dict):
        if data.get("ok") != 1:
            self._ui_message("Sin datos.")
            self._set_personal_text(None)
            self._clear_tree()
            return

        self._set_personal_text(data.get("personal"))
        self._clear_tree()

        marcaciones = data.get("marcaciones") or []
        for m in marcaciones:
            self.tree.insert("", "end", values=(m.get("hora"), m.get("tipo"), m.get("serial")))

        self._ui_message("Listo.")


def main():
    root = tk.Tk()

    # mejor look en Windows (ttk)
    try:
        style = ttk.Style()
        if "vista" in style.theme_names():
            style.theme_use("vista")
    except Exception:
        pass

    App(root)
    root.mainloop()


if __name__ == "__main__":
    main()