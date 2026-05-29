from __future__ import annotations
import requests
from tenacity import retry, stop_after_attempt, wait_exponential, retry_if_exception_type
from .config import Settings


class ApiError(RuntimeError):
    def __init__(self, status_code: int, data: dict):
        super().__init__(f"HTTP {status_code} -> {data}")
        self.status_code = status_code
        self.data = data


class HttpClient:
    def __init__(self, settings: Settings):
        self.s = settings
        self.session = requests.Session()
        self.token: str | None = None

    def set_token(self, token: str | None):
        self.token = token

    def _headers(self) -> dict:
        h = {"Accept": "application/json"}
        if self.token:
            h["Authorization"] = f"Bearer {self.token}"
        return h

    @retry(
        reraise=True,
        stop=stop_after_attempt(3),
        wait=wait_exponential(multiplier=0.7, min=0.7, max=4),
        retry=retry_if_exception_type((requests.Timeout, requests.ConnectionError)),
    )
    def request(self, method: str, path: str, *, params=None, json=None) -> dict:
        url = f"{self.s.api_base_url}{path}"

        resp = self.session.request(
            method=method.upper(),
            url=url,
            headers=self._headers(),
            params=params,
            json=json,
            timeout=self.s.http_timeout,
            verify=self.s.verify_ssl,
        )

        try:
            data = resp.json()
        except Exception:
            data = {"raw": resp.text}

        if resp.status_code >= 400:
            raise ApiError(resp.status_code, data)

        return data