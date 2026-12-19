(function () {
  "use strict";
  var script = document.currentScript;
  if (!script || script.dataset.chichiLoaded === "1") return;
  script.dataset.chichiLoaded = "1";
  var apiBase = (script.dataset.api || window.location.origin).replace(/\/+$/, "");
  var title = script.dataset.title || "Chat with us";
  var color = script.dataset.color || "#1d4ed8";
  var subject = script.dataset.subject || "";
  var signature = script.dataset.signature || "";
  var visitorKey = "chichi_webchat_visitor_" + apiBase;
  var tokenKey = "chichi_webchat_session_" + apiBase;
  var visitorId = localStorage.getItem(visitorKey);
  if (!visitorId) {
    visitorId = (window.crypto && crypto.randomUUID) ? crypto.randomUUID() : String(Date.now()) + Math.random().toString(16).slice(2);
    localStorage.setItem(visitorKey, visitorId);
  }
  var host = document.createElement("div");
  host.id = "chichi-webchat-widget";
  var root = host.attachShadow ? host.attachShadow({ mode: "open" }) : host;
  document.body.appendChild(host);
  var style = document.createElement("style");
  style.textContent = [
    ":host{all:initial}",
    ".bubble{position:fixed;right:20px;bottom:20px;width:56px;height:56px;border-radius:50%;border:0;background:" + color + ";color:#fff;font:600 22px system-ui,sans-serif;cursor:pointer;box-shadow:0 6px 24px rgba(0,0,0,.25);z-index:2147483000}",
    ".panel{position:fixed;right:20px;bottom:88px;width:min(360px,calc(100vw - 32px));height:min(540px,calc(100vh - 120px));background:#fff;color:#111827;border:1px solid #e5e7eb;border-radius:16px;box-shadow:0 16px 48px rgba(0,0,0,.24);display:none;flex-direction:column;overflow:hidden;z-index:2147483000;font:14px/1.4 system-ui,sans-serif}",
    ".panel.open{display:flex}",
    ".head{padding:12px 14px;background:" + color + ";color:#fff;font-weight:600;display:flex;justify-content:space-between;align-items:center}",
    ".close{background:transparent;border:0;color:#fff;font-size:20px;cursor:pointer}",
    ".log{flex:1;overflow:auto;padding:12px;background:#f9fafb}",
    ".msg{max-width:85%;margin:0 0 10px;padding:8px 10px;border-radius:12px;white-space:pre-wrap;word-break:break-word}",
    ".visitor{margin-left:auto;background:" + color + ";color:#fff}",
    ".agent,.operator{background:#fff;border:1px solid #e5e7eb}",
    ".system{margin:0 auto;background:#fef3c7;color:#78350f;font-size:12px;text-align:center}",
    ".foot{border-top:1px solid #e5e7eb;padding:8px;display:flex;gap:6px;align-items:flex-end;background:#fff}",
    "textarea{flex:1;resize:none;min-height:38px;max-height:100px;border:1px solid #d1d5db;border-radius:10px;padding:8px;font:inherit}",
    "button.send{background:" + color + ";color:#fff;border:0;border-radius:10px;padding:9px 12px;cursor:pointer}",
    "button.send:disabled{opacity:.5;cursor:default}",
    ".tools{display:flex;justify-content:space-between;font-size:11px;color:#6b7280;padding:4px 10px 8px;background:#fff}",
    ".status{font-size:11px;color:#6b7280;padding:0 10px 6px;background:#fff;min-height:14px}",
    "label.file{cursor:pointer;color:" + color + "}",
    "input[type=file]{display:none}"
  ].join("");
  root.appendChild(style);
  var bubble = document.createElement("button");
  bubble.className = "bubble";
  bubble.type = "button";
  bubble.setAttribute("aria-label", "Open live chat");
  bubble.textContent = "?";
  var panel = document.createElement("div");
  panel.className = "panel";
  panel.setAttribute("role", "dialog");
  panel.setAttribute("aria-label", title);
  var head = document.createElement("div");
  head.className = "head";
  var titleEl = document.createElement("span");
  titleEl.textContent = title;
  var close = document.createElement("button");
  close.className = "close";
  close.type = "button";
  close.setAttribute("aria-label", "Close chat");
  close.textContent = "×";
  head.appendChild(titleEl);
  head.appendChild(close);
  var log = document.createElement("div");
  log.className = "log";
  log.setAttribute("aria-live", "polite");
  var tools = document.createElement("div");
  tools.className = "tools";
  var fileLabel = document.createElement("label");
  fileLabel.className = "file";
  fileLabel.textContent = "Attach image / PDF / audio";
  var fileInput = document.createElement("input");
  fileInput.type = "file";
  fileInput.accept = "image/jpeg,image/png,image/webp,application/pdf,audio/mpeg,audio/ogg,audio/wav,audio/mp4";
  fileLabel.appendChild(fileInput);
  var fileInfo = document.createElement("span");
  tools.appendChild(fileLabel);
  tools.appendChild(fileInfo);
  var status = document.createElement("div");
  status.className = "status";
  status.setAttribute("role", "status");
  var foot = document.createElement("div");
  foot.className = "foot";
  var input = document.createElement("textarea");
  input.placeholder = "Write a message…";
  input.maxLength = 4000;
  input.setAttribute("aria-label", "Message");
  var send = document.createElement("button");
  send.className = "send";
  send.type = "button";
  send.textContent = "Send";
  foot.appendChild(input);
  foot.appendChild(send);
  panel.appendChild(head);
  panel.appendChild(log);
  panel.appendChild(tools);
  panel.appendChild(status);
  panel.appendChild(foot);
  root.appendChild(bubble);
  root.appendChild(panel);

  var token = sessionStorage.getItem(tokenKey) || localStorage.getItem(tokenKey) || "";
  var lastId = 0;
  var open = false;
  var streamAbort = null;
  var selectedAttachment = null;

  function setStatus(text) { status.textContent = text || ""; }
  function rememberToken(value) {
    token = value || "";
    if (token) { sessionStorage.setItem(tokenKey, token); localStorage.setItem(tokenKey, token); }
    else { sessionStorage.removeItem(tokenKey); localStorage.removeItem(tokenKey); }
  }
  function addMessage(message) {
    if (!message || typeof message.id !== "number" || message.id <= lastId) return;
    lastId = message.id;
    var item = document.createElement("div");
    item.className = "msg " + (message.role || "system");
    item.textContent = (message.content || "") + (message.attachment ? "\n[Attachment: " + message.attachment.name + " · " + message.attachment.kind + "]" : "");
    log.appendChild(item);
    log.scrollTop = log.scrollHeight;
  }
  function addMessages(messages) {
    if (!Array.isArray(messages)) return;
    messages.forEach(addMessage);
  }
  async function readJSON(res) {
    var value = await res.json().catch(function () { return {}; });
    if (!res.ok) throw new Error(value.error || ("Request failed (" + res.status + ")"));
    return value;
  }
  async function createSession() {
    setStatus("Connecting…");
    var res = await fetch(apiBase + "/api/webchat/session", {
      method: "POST",
      headers: { "Content-Type": "application/json", "Accept": "application/json" },
      body: JSON.stringify({ visitor_id: visitorId, subject: subject, signature: signature })
    });
    var value = await readJSON(res);
    rememberToken(value.token);
    setStatus("");
    return value;
  }
  async function authed(path, options) {
    if (!token) await createSession();
    options = options || {};
    options.headers = Object.assign({ "Accept": "application/json" }, options.headers || {}, { "Authorization": "Bearer " + token });
    var res = await fetch(apiBase + path, options);
    if (res.status === 401 || res.status === 403) {
      rememberToken("");
      await createSession();
      options.headers.Authorization = "Bearer " + token;
      res = await fetch(apiBase + path, options);
    }
    return res;
  }
  async function connectStream() {
    if (!open || !token) return;
    if (streamAbort) streamAbort.abort();
    streamAbort = new AbortController();
    setStatus("Connected");
    try {
      var res = await fetch(apiBase + "/api/webchat/stream?after_id=" + lastId, {
        headers: { "Authorization": "Bearer " + token, "Accept": "text/event-stream" },
        signal: streamAbort.signal
      });
      if (!res.ok || !res.body) throw new Error("stream failed");
      var reader = res.body.getReader();
      var decoder = new TextDecoder();
      var buffer = "";
      var dataLines = [];
      while (open) {
        var chunk = await reader.read();
        if (chunk.done) break;
        buffer += decoder.decode(chunk.value, { stream: true });
        var lines = buffer.split("\n");
        buffer = lines.pop() || "";
        lines.forEach(function (line) {
          if (line === "") {
            if (dataLines.length) {
              try { addMessage(JSON.parse(dataLines.join("\n"))); } catch (e) {}
              dataLines = [];
            }
          } else if (line.indexOf("data:") === 0) {
            dataLines.push(line.slice(5).trimStart());
          }
        });
      }
    } catch (e) {
      if (!open || (e && e.name === "AbortError")) return;
    }
    if (open) setTimeout(connectStream, 1200);
  }
  async function openChat() {
    open = true;
    panel.classList.add("open");
    bubble.setAttribute("aria-expanded", "true");
    try {
      if (!token) await createSession();
      var res = await authed("/api/webchat/messages?after_id=" + lastId, { method: "GET" });
      var value = await readJSON(res);
      addMessages(value.messages);
      setStatus(value.status === "human_pending" ? "A human operator will assist you." : "");
      connectStream();
      input.focus();
    } catch (e) {
      setStatus(e && e.message ? e.message : "Chat unavailable");
    }
  }
  function closeChat() {
    open = false;
    panel.classList.remove("open");
    bubble.setAttribute("aria-expanded", "false");
    if (streamAbort) streamAbort.abort();
    streamAbort = null;
  }
  async function sendMessage() {
    var text = input.value.trim();
    if (!text && !selectedAttachment) return;
    send.disabled = true;
    setStatus("Sending…");
    try {
      var attachment = selectedAttachment;
      var res = await authed("/api/webchat/messages", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ text: text, attachment: attachment || undefined })
      });
      var value = await readJSON(res);
      input.value = "";
      selectedAttachment = null;
      fileInput.value = "";
      fileInfo.textContent = "";
      addMessages(value.messages);
      setStatus(value.status === "human_pending" ? "A human operator will assist you." : "");
      if (value.status === "human_pending") connectStream();
    } catch (e) {
      setStatus(e && e.message ? e.message : "Message not sent");
    } finally {
      send.disabled = false;
    }
  }
  fileInput.addEventListener("change", function () {
    var file = fileInput.files && fileInput.files[0];
    selectedAttachment = null;
    if (!file) { fileInfo.textContent = ""; return; }
    if (file.size > 5 * 1024 * 1024) { fileInfo.textContent = "File exceeds 5 MiB"; fileInput.value = ""; return; }
    var kind = file.type.indexOf("image/") === 0 ? "image" : file.type === "application/pdf" ? "document" : file.type.indexOf("audio/") === 0 ? "audio" : "";
    if (!kind) { fileInfo.textContent = "Unsupported file type"; fileInput.value = ""; return; }
    var reader = new FileReader();
    reader.onload = function () {
      var result = String(reader.result || "");
      var comma = result.indexOf(",");
      if (comma < 0) { fileInfo.textContent = "Unable to read file"; return; }
      selectedAttachment = { name: file.name, mime: file.type, kind: kind, data_base64: result.slice(comma + 1) };
      fileInfo.textContent = file.name + " (" + kind + ")";
    };
    reader.readAsDataURL(file);
  });
  bubble.addEventListener("click", open ? closeChat : openChat);
  close.addEventListener("click", closeChat);
  send.addEventListener("click", sendMessage);
  input.addEventListener("keydown", function (event) {
    if (event.key === "Enter" && !event.shiftKey) { event.preventDefault(); sendMessage(); }
  });
  bubble.setAttribute("aria-expanded", "false");
})();
