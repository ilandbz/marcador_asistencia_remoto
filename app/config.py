from dataclasses import dataclass
from dotenv import load_dotenv
import os


@dataclass(frozen=True)
class Settings:
    api_base_url: str
    http_timeout: int
    verify_ssl: bool
    token_path: str


def load_settings() -> Settings:
    load_dotenv()
    base_url = (os.getenv("API_BASE_URL", "") or "").strip().rstrip("/")
    if not base_url:
        raise RuntimeError("Falta API_BASE_URL en .env")

    timeout = int(os.getenv("HTTP_TIMEOUT", "15"))
    verify_ssl = (os.getenv("VERIFY_SSL", "true") or "").strip().lower() in ("1", "true", "yes", "y")
    token_path = (os.getenv("TOKEN_PATH", ".token.json") or "").strip()

    return Settings(
        api_base_url=base_url,
        http_timeout=timeout,
        verify_ssl=verify_ssl,
        token_path=token_path,
    )