from __future__ import annotations
from .http_client import HttpClient


class AuthApi:
    def __init__(self, http: HttpClient):
        self.http = http

    def login(self, *, name: str, password: str) -> dict:
        # POST /api/login
        return self.http.request("POST", "/login", json={"name": name, "password": password})


    def logout(self):
        return self.http.request("POST", "/logout")