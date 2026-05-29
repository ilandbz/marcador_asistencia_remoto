from __future__ import annotations
from .http_client import HttpClient


class MarcacionApi:
    def __init__(self, http: HttpClient):
        self.http = http

    def registrar_marcacion(self, *, tipo: str, codigo_dispositivo: str) -> dict:
        return self.http.request(
            "POST",
            "/registrar-marcacion",
            json={"tipo": tipo, "codigo_dispositivo": codigo_dispositivo},
        )

    def mis_marcaciones_hoy(self) -> dict:
        return self.http.request("GET", "/mis-marcaciones-hoy")