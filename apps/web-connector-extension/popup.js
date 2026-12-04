// HyperNexus Web Connector — popup: configuration + live status.
const fields = ["kernelUrl", "connectorId", "token"];

async function load() {
  const stored = await chrome.storage.local.get({
    kernelUrl: "http://127.0.0.1:7778",
    connectorId: "",
    token: "",
    enabled: true,
  });
  document.getElementById("kernelUrl").value = stored.kernelUrl;
  document.getElementById("connectorId").value = stored.connectorId;
  document.getElementById("token").value = stored.token;
  document.getElementById("enabled").checked = stored.enabled;
  await refreshStatus();
}

async function refreshStatus() {
  const status = document.getElementById("status");
  try {
    const reply = await chrome.runtime.sendMessage({ type: "hn-get-status" });
    const sessions = (reply?.sessions ?? [])
      .map((s) => `• ${s.platform}: ${s.connectorId || "(registering…)"}`)
      .join("\n");
    status.textContent =
      `kernel: ${reply?.kernelUrl}\nenabled: ${reply?.enabled}\nsessions:\n${sessions || "(open a muse.ai thread)"}`;
  } catch (err) {
    status.textContent = `background worker unreachable: ${err?.message || err}`;
  }
}

document.getElementById("save").addEventListener("click", async () => {
  const values = {};
  for (const field of fields) values[field] = document.getElementById(field).value.trim();
  values.enabled = document.getElementById("enabled").checked;
  await chrome.storage.local.set(values);
  await refreshStatus();
});

document.getElementById("register").addEventListener("click", async () => {
  await chrome.runtime.sendMessage({ type: "hn-register-now" });
  await refreshStatus();
});

void load();
