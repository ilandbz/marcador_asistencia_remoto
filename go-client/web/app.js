const $ = (id) => document.getElementById(id);

let currentDeviceCode = "";
let pendingUpdate = null;

function showAlert(msg, isError = false) {
  const container = $("toast-container");
  const toast = document.createElement("div");
  toast.className = "toast " + (isError ? "toast-err" : "toast-ok");

  const iconSvg = isError
    ? '<svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>'
    : '<svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 11.08V12a10 10 0 1 1-5.93-9.14"/><polyline points="22 4 12 14.01 9 11.01"/></svg>';

  toast.innerHTML = `
    <span class="toast-icon">${iconSvg}</span>
    <span class="toast-msg">${escapeHtml(msg)}</span>
    <button type="button" class="toast-close" aria-label="Cerrar">&times;</button>
  `;

  const dismiss = () => {
    if (toast.classList.contains("toast-leave")) return;
    toast.classList.add("toast-leave");
    setTimeout(() => toast.remove(), 260);
  };

  toast.querySelector(".toast-close").addEventListener("click", dismiss);
  container.appendChild(toast);

  const duration = isError ? 4800 : 2600;
  setTimeout(dismiss, duration);
}

function hideAlert() {
  // Los toasts se auto-ocultan con animación
}

function setAuthUI(authenticated) {
  $("view-login").hidden = authenticated;
  $("view-main").hidden = !authenticated;
  $("topbar").hidden = !authenticated;
}

function startClock() {
  const update = () => {
    const now = new Date();
    $("live-clock").textContent = now.toLocaleTimeString("es-PE", {
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
      hour12: false,
    });
    $("live-date").textContent = now.toLocaleDateString("es-PE", {
      weekday: "long",
      day: "2-digit",
      month: "long",
    });
  };
  update();
  setInterval(update, 1000);
}

async function copyText(text) {
  if (!text) return;
  try {
    await navigator.clipboard.writeText(text);
    showAlert("Código de dispositivo copiado al portapapeles.");
  } catch {
    const tmp = document.createElement("input");
    tmp.value = text;
    document.body.appendChild(tmp);
    tmp.select();
    document.execCommand("copy");
    document.body.removeChild(tmp);
    showAlert("Código de dispositivo copiado.");
  }
}

async function apiFetch(url, options = {}) {
  const res = await fetch(url, {
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
    ...options,
  });
  const data = await res.json().catch(() => ({}));
  return { status: res.status, ok: res.ok, data };
}

function renderPersonal(p) {
  if (!p || typeof p !== "object") {
    $("p-dni").textContent = "—";
    $("p-nombre").textContent = "—";
    $("p-establecimiento").textContent = "—";
    $("p-cargo").textContent = "—";
    return;
  }
  $("p-dni").textContent = p.numero_dni || p.dni || "—";
  const nombre = [p.apellido_paterno, p.apellido_materno, p.nombres].filter(Boolean).join(" ").trim();
  $("p-nombre").textContent = nombre || "—";
  $("p-establecimiento").textContent = (p.establecimiento && p.establecimiento.nombre) || "—";
  $("p-cargo").textContent = (p.cargo && p.cargo.nombre) || "—";
}

function renderMarcaciones(list) {
  const tbody = $("marks-body");
  tbody.innerHTML = "";
  const items = Array.isArray(list) ? list : [];
  $("marks-count").textContent = String(items.length);

  if (items.length === 0) {
    tbody.innerHTML = '<tr><td colspan="3" class="empty">Sin marcaciones registradas hoy.</td></tr>';
    return;
  }

  for (const m of items) {
    const tr = document.createElement("tr");
    const rawTipo = String(m.tipo ?? "").trim();
    const upper = rawTipo.toUpperCase();
    let badgeClass = "badge";
    if (upper === "ENTRADA") badgeClass += " badge-entrada";
    else if (upper === "SALIDA") badgeClass += " badge-salida";

    tr.innerHTML = `
      <td>${escapeHtml(m.hora || "")}</td>
      <td><span class="${badgeClass}">${escapeHtml(upper || "REGISTRO")}</span></td>
      <td><code>${escapeHtml(m.serial || "")}</code></td>
    `;
    tbody.appendChild(tr);
  }
}

function escapeHtml(str) {
  return String(str)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function open403Modal(msg, code) {
  $("modal-403-msg").textContent = msg || "Este equipo aún no está autorizado en el sistema.";
  $("modal-device-code").value = code || currentDeviceCode;
  $("modal-403").hidden = false;
}

function open426Modal(msg, downloadUrl) {
  $("modal-426-msg").textContent = msg || "Hay una nueva versión disponible. Actualiza para continuar.";
  const link = $("btn-426-link");
  const url = downloadUrl || (pendingUpdate && (pendingUpdate.download_url || pendingUpdate.release_url)) || "";
  if (url) {
    link.href = url;
    link.hidden = false;
  } else {
    link.hidden = true;
  }
  $("modal-426").hidden = false;
}

async function checkForUpdates() {
  try {
    const res = await apiFetch("/local/update/check");
    if (res.ok && res.data && res.data.available) {
      pendingUpdate = res.data;
      $("update-banner-text").textContent = `Nueva versión v${res.data.latest_version} disponible (actual: v${res.data.current_version}).`;
      $("update-banner").hidden = false;
    }
  } catch {
    // Silencioso si no hay conexión a GitHub
  }
}

async function applyUpdate(triggerBtn, customDownloadUrl = "") {
  const originalText = triggerBtn.textContent;
  triggerBtn.disabled = true;
  triggerBtn.textContent = "Descargando actualización...";

  try {
    const dlUrl = customDownloadUrl || (pendingUpdate && pendingUpdate.download_url) || "";
    const res = await apiFetch("/local/update/apply", {
      method: "POST",
      body: JSON.stringify({ download_url: dlUrl }),
    });
    if (!res.ok || res.data.ok !== 1) {
      showAlert(res.data.mensaje || "No se pudo actualizar automáticamente.", true);
      if (res.data.release_url) {
        window.open(res.data.release_url, "_blank", "noopener");
      }
      return;
    }

    showAlert("Actualización instalada. Reiniciando...");
    setTimeout(() => {
      window.location.reload();
    }, 2200);
  } finally {
    triggerBtn.disabled = false;
    triggerBtn.textContent = originalText;
  }
}

async function loadHoy() {
  const res = await apiFetch("/local/hoy");
  if (res.status === 401) {
    setAuthUI(false);
    showAlert("Tu sesión venció. Inicia sesión nuevamente.", true);
    return;
  }
  if (res.status === 426) {
    open426Modal(res.data.mensaje, res.data.detalle && res.data.detalle.download_url);
    return;
  }
  if (!res.ok || res.data.ok !== 1) {
    showAlert(res.data.mensaje || "No se pudieron consultar las marcaciones de hoy.", true);
    return;
  }
  $("fecha-hoy").textContent = res.data.fecha ? `Fecha: ${res.data.fecha}` : "";
  renderPersonal(res.data.personal);
  renderMarcaciones(res.data.marcaciones);
}

async function init() {
  startClock();

  const status = await apiFetch("/local/status");
  if (status.ok) {
    currentDeviceCode = status.data.device_code || "";
    $("main-device-code").value = currentDeviceCode;
    $("modal-device-code").value = currentDeviceCode;
  }

  if (status.ok && status.data.authenticated) {
    setAuthUI(true);
    await loadHoy();
  } else {
    setAuthUI(false);
  }

  checkForUpdates();
}

$("btn-toggle-pass").addEventListener("click", () => {
  const inp = $("inp-pass");
  const isPass = inp.type === "password";
  inp.type = isPass ? "text" : "password";
  $("eye-open").hidden = isPass;
  $("eye-closed").hidden = !isPass;
});

$("login-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  hideAlert();

  const dni = $("inp-dni").value.trim();
  const password = $("inp-pass").value;
  if (!dni || !password) return;

  const btn = $("btn-login");
  btn.disabled = true;
  btn.textContent = "Ingresando...";

  try {
    const res = await apiFetch("/local/login", {
      method: "POST",
      body: JSON.stringify({ dni, password }),
    });
    if (!res.ok) {
      if (res.status === 426) {
        open426Modal(res.data.mensaje, res.data.detalle && res.data.detalle.download_url);
        return;
      }
      showAlert(res.data.mensaje || "Credenciales incorrectas.", true);
      return;
    }
    $("inp-pass").value = "";
    $("inp-pass").type = "password";
    $("eye-open").hidden = false;
    $("eye-closed").hidden = true;
    setAuthUI(true);
    showAlert("Sesión iniciada correctamente.");
    await loadHoy();
  } finally {
    btn.disabled = false;
    btn.textContent = "Ingresar al sistema";
  }
});

async function handleMarcar(tipo) {
  hideAlert();
  const btnE = $("btn-entrada");
  const btnS = $("btn-salida");
  btnE.disabled = true;
  btnS.disabled = true;

  try {
    const res = await apiFetch("/local/marcar", {
      method: "POST",
      body: JSON.stringify({ tipo }),
    });

    if (res.status === 401) {
      setAuthUI(false);
      showAlert("Tu sesión venció. Inicia sesión nuevamente.", true);
      return;
    }
    if (res.status === 403) {
      open403Modal(res.data.mensaje, res.data.device_code);
      return;
    }
    if (res.status === 426) {
      open426Modal(res.data.mensaje, res.data.detalle && res.data.detalle.download_url);
      return;
    }
    if (!res.ok || res.data.ok !== 1) {
      showAlert(res.data.mensaje || "No se pudo registrar la marcación.", true);
      return;
    }

    showAlert(res.data.mensaje || `Marcación ${tipo} registrada.`);
    await loadHoy();
  } finally {
    btnE.disabled = false;
    btnS.disabled = false;
  }
}

$("btn-entrada").addEventListener("click", () => handleMarcar("ENTRADA"));
$("btn-salida").addEventListener("click", () => handleMarcar("SALIDA"));
$("btn-refresh").addEventListener("click", async () => {
  hideAlert();
  await loadHoy();
  showAlert("Marcaciones actualizadas.");
});

$("btn-logout").addEventListener("click", () => {
  $("modal-logout").hidden = false;
});

$("btn-cancel-logout").addEventListener("click", () => {
  $("modal-logout").hidden = true;
});

$("btn-confirm-logout").addEventListener("click", async () => {
  const btn = $("btn-confirm-logout");
  btn.disabled = true;
  try {
    await apiFetch("/local/logout", { method: "POST" });
    $("modal-logout").hidden = true;
    renderPersonal(null);
    renderMarcaciones([]);
    setAuthUI(false);
    showAlert("Sesión cerrada.");
  } finally {
    btn.disabled = false;
  }
});

$("btn-copy-main").addEventListener("click", () => copyText(currentDeviceCode));
$("btn-copy-modal").addEventListener("click", () => copyText(currentDeviceCode));
$("btn-close-modal").addEventListener("click", () => { $("modal-403").hidden = true; });
$("btn-update-now").addEventListener("click", () => applyUpdate($("btn-update-now")));
$("btn-426-update").addEventListener("click", () => {
  const link = $("btn-426-link");
  const url = (!link.hidden && link.href.endsWith(".exe")) ? link.href : "";
  applyUpdate($("btn-426-update"), url);
});

$("btn-shutdown").addEventListener("click", async () => {
  const btn = $("btn-shutdown");
  btn.disabled = true;
  const res = await apiFetch("/local/shutdown", { method: "POST" });
  if (res.ok) {
    showAlert("Programa cerrado. Tu sesión sigue guardada para cuando lo abras de nuevo.");
  } else {
    btn.disabled = false;
    showAlert("No se pudo detener el programa.", true);
  }
});

init();
