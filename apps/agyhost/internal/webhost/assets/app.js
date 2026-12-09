// AGY Host Assistant — local-first UI behaviour.
// Every network call is same-origin and loopback-only; no third-party assets.

(function () {
  "use strict";

  function csrfToken() {
    const body = document.body;
    if (!body) {
      return "";
    }
    return body.getAttribute("data-csrf-token") || "";
  }

  function csrfHeaders() {
    const headers = { "Content-Type": "application/json" };
    const token = csrfToken();
    if (token) {
      headers["X-CSRF-Token"] = token;
    }
    return headers;
  }

  async function getJSON(path) {
    const res = await fetch(path, { credentials: "same-origin" });
    if (!res.ok) {
      throw new Error(path + " -> HTTP " + res.status);
    }
    return res.json();
  }

  function textNode(tag, text, className) {
    const el = document.createElement(tag);
    el.textContent = text;
    if (className) {
      el.className = className;
    }
    return el;
  }

  // readStream consumes a streamed response body and invokes onChunk for
  // every decoded piece. It returns false when the browser cannot stream the
  // body (no reader support), in which case the caller falls back to a single
  // buffered text read.
  async function readStream(res, onChunk) {
    if (!res.body || typeof res.body.getReader !== "function") {
      return false;
    }
    const reader = res.body.getReader();
    const decoder = new TextDecoder("utf-8");
    let sawChunk = false;
    try {
      for (;;) {
        const result = await reader.read();
        if (result.done) {
          break;
        }
        if (result.value && result.value.length) {
          sawChunk = true;
          onChunk(decoder.decode(result.value, { stream: true }));
        }
      }
      const tail = decoder.decode();
      if (tail) {
        sawChunk = true;
        onChunk(tail);
      }
    } catch (err) {
      throw err;
    }
    return sawChunk;
  }

  // Normalize DiscoveryState.Services to a flat array. The Go type uses a
  // custom MarshalJSON that emits a name-keyed object {name: ServiceInfo}.
  // The Integrations page expects an array. This helper handles both shapes.
  function normalizeServices(services) {
    if (!services) {
      return [];
    }
    // Already an array? Return as-is.
    if (Array.isArray(services)) {
      return services;
    }
    // Name-keyed object (Go MarshalJSON output)? Convert to array.
    const out = [];
    for (const key of Object.keys(services)) {
      const svc = services[key];
      // Preserve the name in the object for renderServiceCard.
      if (svc && typeof svc === 'object' && !svc.name && !svc.Name) {
        svc.name = key;
      }
      out.push(svc);
    }
    return out;
  }

  function statusLabel(value) {
    const known = {
      healthy: "Healthy",
      ready: "Ready",
      online: "Online",
      degraded: "Degraded",
      offline: "Offline",
      error: "Error",
      unknown: "Unknown",
    };
    return known[String(value || "unknown").toLowerCase()] || String(value || "Unknown");
  }

  function renderServiceCards(container, services) {
    container.textContent = "";
    if (!services || services.length === 0) {
      container.appendChild(textNode("p", "No local services discovered yet.", "muted"));
      return;
    }
    const list = document.createElement("ul");
    list.className = "cards";
    list.setAttribute("role", "list");
    services.forEach(function (svc) {
      const item = document.createElement("li");
      item.className = "card";
      item.setAttribute("role", "listitem");

      const name = svc.name || svc.Name || "service";
      item.appendChild(textNode("h3", name));

      const status = svc.status || svc.Status || "unknown";
      const badge = textNode("span", statusLabel(status), "status status-" + String(status).toLowerCase());
      badge.setAttribute("data-service", name);
      item.appendChild(badge);

      if (svc.port || svc.Port) {
        item.appendChild(textNode("p", "Port " + (svc.port || svc.Port), "muted"));
      }
      if (svc.version || svc.Version) {
        item.appendChild(textNode("p", "Version " + (svc.version || svc.Version), "muted"));
      }
      list.appendChild(item);
    });
    container.appendChild(list);
  }

  function serviceFact(label, value) {
    const dt = document.createElement("dt");
    dt.textContent = label;
    const dd = document.createElement("dd");
    dd.textContent = value === undefined || value === null || value === "" ? "—" : String(value);
    dt.appendChild(dd);
    return dt;
  }

  // latencyLabel renders a probe latency in milliseconds. It never invents a
  // value: an unknown latency stays "unknown" rather than being shown as 0 ms.
  function latencyLabel(latencyMs) {
    if (latencyMs === undefined || latencyMs === null || latencyMs === "") {
      return "unknown";
    }
    const value = Number(latencyMs);
    if (!isFinite(value) || value < 0) {
      return "unknown";
    }
    return Math.round(value) + " ms";
  }

  // renderServiceCard builds one integration service card. It surfaces the
  // advertised metadata: status, port, PID, owner, signature state, models,
  // capabilities, and the observed adapter latency when the capability
  // snapshot knows about this service.
  function renderServiceCard(svc, capabilities) {
    const item = document.createElement("li");
    item.className = "card";
    item.setAttribute("role", "listitem");

    const name = svc.name || svc.Name || "service";
    item.setAttribute("data-service", name);

    const heading = textNode("h3", name);
    item.appendChild(heading);

    const status = svc.status || svc.Status || "unknown";
    const badge = textNode("span", statusLabel(status), "status status-" + String(status).toLowerCase());
    badge.setAttribute("data-service-status", name);
    item.appendChild(badge);

    const capability = capabilities ? capabilities[name] : null;
    const facts = document.createElement("dl");
    facts.className = "approval-facts";
    facts.appendChild(serviceFact("Port", svc.port || svc.Port || "—"));
    facts.appendChild(serviceFact("PID", svc.pid || svc.PID || "—"));
    facts.appendChild(serviceFact("Owner", svc.owner || svc.Owner || "—"));
    facts.appendChild(serviceFact("Signed", svc.signed || svc.Signed ? "Yes" : "No"));
    facts.appendChild(serviceFact("Version", svc.version || svc.Version || "—"));
    facts.appendChild(serviceFact(
      "Latency",
      capability && capability.latency_ms !== undefined && capability.latency_ms !== null
        ? latencyLabel(capability.latency_ms)
        : "unknown"
    ));
    item.appendChild(facts);

    const models = svc.models || svc.Models || (capability && capability.models) || [];
    if (models.length > 0) {
      item.appendChild(textNode("p", "Models: " + models.join(", "), "muted"));
    }
    const capabilitiesList = svc.capabilities || svc.Capabilities || [];
    if (capabilitiesList.length > 0) {
      item.appendChild(textNode("p", "Capabilities: " + capabilitiesList.join(", "), "muted"));
    }
    const endpoints = svc.endpoints || svc.Endpoints || [];
    if (endpoints.length > 0) {
      item.appendChild(textNode("p", "Endpoints: " + endpoints.join(", "), "muted"));
    }
    return item;
  }

  function renderWarnings(list, warnings) {
    list.textContent = "";
    (warnings || []).forEach(function (w) {
      const li = document.createElement("li");
      li.className = "warnings";
      li.textContent = w;
      list.appendChild(li);
    });
    if (!warnings || warnings.length === 0) {
      list.appendChild(textNode("li", "No warnings.", "muted"));
    }
  }

  // ---- Chat history -----------------------------------------------------------

  // renderChatSessions builds the saved-conversation list shared by the chat
  // page and the settings page. It never uses innerHTML: every field comes from
  // the server as text and is inserted with textContent.
  function renderChatSessions(list, sessions, options) {
    const opts = options || {};
    list.textContent = "";
    if (!sessions || sessions.length === 0) {
      const empty = document.createElement("li");
      empty.className = "muted";
      empty.textContent = opts.emptyText || "No saved chat sessions.";
      list.appendChild(empty);
      return;
    }
    sessions.forEach(function (session) {
      const item = document.createElement("li");
      item.className = "card history-item";
      item.setAttribute("role", "listitem");
      item.setAttribute("data-conversation-id", session.conversation_id || "");

      const heading = document.createElement("h3");
      heading.textContent = session.model || "Default local model";
      item.appendChild(heading);

      const meta = document.createElement("p");
      meta.className = "muted history-meta";
      const bits = [];
      bits.push(session.backend ? "backend " + session.backend : "local backend");
      if (session.port) {
        bits.push("port " + session.port);
      }
      bits.push("last used " + (session.last_accessed || session.created_at || "recently"));
      meta.textContent = bits.join(" · ");
      item.appendChild(meta);

      if (opts.deletable) {
        const del = document.createElement("button");
        del.type = "button";
        del.className = "history-delete";
        del.textContent = "Delete";
        del.setAttribute("aria-label", "Delete conversation " + (session.conversation_id || "unknown"));
        del.addEventListener("click", function () {
          opts.onDelete(session, del);
        });
        item.appendChild(del);
      }
      list.appendChild(item);
    });
  }

  async function deleteChatSession(conversationId) {
    const res = await fetch("/api/chat/history", {
      method: "DELETE",
      credentials: "same-origin",
      headers: csrfHeaders(),
      body: JSON.stringify({ conversation_id: conversationId }),
    });
    if (!res.ok) {
      throw new Error("HTTP " + res.status);
    }
  }

  function newConversationId() {
    if (window.crypto && typeof window.crypto.randomUUID === "function") {
      return window.crypto.randomUUID();
    }
    if (window.crypto && typeof window.crypto.getRandomValues === "function") {
      const bytes = new Uint8Array(16);
      window.crypto.getRandomValues(bytes);
      return Array.prototype.map.call(bytes, function (b) {
        return ("0" + b.toString(16)).slice(-2);
      }).join("");
    }
    return "session-" + Date.now().toString(36) + "-" + Math.random().toString(36).slice(2, 10);
  }

  function initChat() {
    const form = document.getElementById("chat-form");
    const input = document.getElementById("chat-input");
    const output = document.getElementById("chat-output");
    const transcript = document.getElementById("chat-transcript");
    const picker = document.getElementById("model-picker");
    const modelStatus = document.getElementById("model-status");
    const feedback = document.getElementById("chat-feedback");
    const sendButton = document.getElementById("chat-send");
    const stopButton = document.getElementById("chat-stop");
    const newButton = document.getElementById("chat-new");
    const sessionsList = document.getElementById("chat-sessions");
    const sessionsFeedback = document.getElementById("chat-sessions-feedback");
    if (!form || !input || !output) {
      return;
    }

    let controller = null;
    let conversationId = newConversationId();

    function setSessionsFeedback(message, isError) {
      if (sessionsFeedback) {
        sessionsFeedback.textContent = message;
        sessionsFeedback.className = isError ? "error" : "muted";
      }
    }

    async function loadSessions() {
      if (!sessionsList) {
        return;
      }
      try {
        const data = await getJSON("/api/chat/history");
        const sessions = data.sessions || [];
        renderChatSessions(sessionsList, sessions, {
          emptyText: "No saved conversations yet. Send a message to start one.",
          deletable: true,
          onDelete: function (session, button) {
            button.disabled = true;
            deleteChatSession(session.conversation_id).then(function () {
              setSessionsFeedback("Conversation deleted.", false);
              loadSessions();
            }).catch(function (err) {
              button.disabled = false;
              setSessionsFeedback("Could not delete conversation: " + err.message, true);
            });
          },
        });
        setSessionsFeedback(sessions.length === 0 ? "No saved conversations yet." : sessions.length + " saved conversation(s).", false);
      } catch (err) {
        setSessionsFeedback("Could not load saved conversations: " + err.message, true);
      }
    }

    function setFeedback(message, isError) {
      if (feedback) {
        feedback.textContent = message;
        feedback.className = isError ? "error" : "muted";
      }
    }

    function appendTurn(role, text) {
      if (!transcript) {
        return null;
      }
      const item = document.createElement("li");
      item.className = "card chat-turn";
      item.setAttribute("role", "listitem");
      item.setAttribute("data-role", role);
      item.appendChild(textNode("h3", role === "user" ? "You" : "Assistant"));
      const body = document.createElement("p");
      body.className = "chat-turn-body";
      body.textContent = text;
      item.appendChild(body);
      transcript.appendChild(item);
      return body;
    }

    async function loadModels() {
      if (!picker) {
        return;
      }
      try {
        const catalogue = await getJSON("/api/chat/models");
        const models = (catalogue && catalogue.models) || [];
        const warnings = (catalogue && catalogue.warnings) || [];
        picker.textContent = "";
        const fallback = document.createElement("option");
        fallback.value = "";
        fallback.textContent = catalogue && catalogue.selected
          ? "Default (" + catalogue.selected + ")"
          : "Default local model";
        picker.appendChild(fallback);
        models.forEach(function (model) {
          const option = document.createElement("option");
          option.value = model.id;
          option.textContent = model.name ? model.name + " — " + model.id : model.id;
          picker.appendChild(option);
        });
        if (modelStatus) {
          const provider = catalogue && catalogue.provider ? catalogue.provider + " · " : "";
          modelStatus.textContent =
            provider +
            models.length +
            " model(s) available" +
            (warnings.length ? " · " + warnings.join("; ") : "");
        }
      } catch (err) {
        if (modelStatus) {
          modelStatus.textContent = "Model catalogue unavailable: " + err.message;
        }
      }
    }

    form.addEventListener("submit", async function (ev) {
      ev.preventDefault();
      const message = input.value.trim();
      if (!message) {
        input.focus();
        return;
      }
      const selectedModel = picker ? picker.value : "";
      appendTurn("user", message);
      input.value = "";
      setFeedback("Waiting for the local model…", false);
      if (sendButton) {
        sendButton.disabled = true;
      }
      if (stopButton) {
        stopButton.hidden = false;
      }
      const assistantBody = appendTurn("assistant", "");
      output.textContent = "";

      controller = typeof AbortController === "function" ? new AbortController() : null;
      try {
        const res = await fetch("/api/chat", {
          method: "POST",
          credentials: "same-origin",
          headers: csrfHeaders(),
          body: JSON.stringify({ message: message, model: selectedModel, conversation_id: conversationId }),
          signal: controller ? controller.signal : undefined,
        });
        if (!res.ok) {
          throw new Error("HTTP " + res.status);
        }
        const streamed = await readStream(res, function (chunk) {
          output.textContent += chunk;
          if (assistantBody) {
            assistantBody.textContent += chunk;
          }
        });
        if (!streamed) {
          const body = await res.text();
          output.textContent = body;
          if (assistantBody) {
            assistantBody.textContent = body;
          }
        }
        setFeedback("Response complete.", false);
        loadSessions();
      } catch (err) {
        const aborted = err && (err.name === "AbortError" || err.message === "aborted");
        setFeedback(aborted ? "Generation stopped." : "Chat unavailable: " + err.message, !aborted);
      } finally {
        controller = null;
        if (sendButton) {
          sendButton.disabled = false;
        }
        if (stopButton) {
          stopButton.hidden = true;
        }
      }
    });

    if (stopButton) {
      stopButton.addEventListener("click", function () {
        if (controller) {
          controller.abort();
        }
      });
    }

    if (newButton) {
      newButton.addEventListener("click", function () {
        conversationId = newConversationId();
        if (transcript) {
          transcript.textContent = "";
        }
        output.textContent = "";
        input.value = "";
        setFeedback("New conversation started.", false);
        input.focus();
      });
    }

    loadModels();
    loadSessions();
  }

  function initIntegrations() {
    const cards = document.getElementById("service-cards");
    const summary = document.getElementById("integrations-summary");
    const warnings = document.getElementById("integrations-warnings");
    const feedback = document.getElementById("integrations-feedback");
    const taskosFacts = document.getElementById("taskos-facts");
    const refreshButton = document.getElementById("integrations-refresh");
    const reloadButton = document.getElementById("integrations-reload");
    if (!cards) {
      return;
    }

    function setFeedback(message, isError) {
      if (feedback) {
        feedback.textContent = message;
        feedback.className = isError ? "error" : "muted";
      }
    }

    function renderTaskOS(status) {
      if (!taskosFacts) {
        return;
      }
      taskosFacts.textContent = "";
      if (!status) {
        taskosFacts.appendChild(serviceFact("Status", "unavailable"));
        return;
      }
      const online = !!status.online;
      taskosFacts.appendChild(serviceFact("Status", online ? "Online" : "Offline"));
      taskosFacts.appendChild(serviceFact("Endpoint", status.endpoint || "—"));
      taskosFacts.appendChild(serviceFact("Port", status.port || "—"));
      taskosFacts.appendChild(serviceFact("PID file", status.pid_file || "—"));
      taskosFacts.appendChild(serviceFact("Stale PID", status.stale_pid ? "Yes" : "No"));
      const checks = status.checks || {};
      Object.keys(checks).forEach(function (name) {
        taskosFacts.appendChild(serviceFact("Check " + name, checks[name]));
      });
    }

    async function refreshCapabilities() {
      if (!refreshButton) {
        return;
      }
      refreshButton.disabled = true;
      setFeedback("Refreshing local adapter capabilities…", false);
      try {
        const res = await fetch("/api/integrations/refresh", {
          method: "POST",
          credentials: "same-origin",
          headers: csrfHeaders(),
        });
        const body = await res.json().catch(function () {
          return {};
        });
        if (!res.ok) {
          throw new Error(body.error ? body.error : "HTTP " + res.status);
        }
        setFeedback("Capabilities refreshed at " + (body.updated || "now") + ".", false);
        await load();
      } catch (err) {
        setFeedback("Capability refresh failed: " + err.message, true);
      } finally {
        refreshButton.disabled = false;
      }
    }

    async function load() {
      try {
        const results = await Promise.all([
          getJSON("/api/discovery"),
          getJSON("/api/integrations"),
          getJSON("/api/taskos"),
          getJSON("/api/integrations/capabilities").catch(function () {
            return {};
          }),
        ]);
        const discovery = results[0] || {};
        const integrations = results[1] || {};
        const taskosStatus = results[2] || null;
        const capabilityPayload = results[3] || {};
        // Normalize: Go MarshalJSON emits a name-keyed object; we need an array.
        const services = normalizeServices(discovery.services || discovery.Services);
        const capabilities = capabilityPayload.capabilities || {};

        cards.textContent = "";
        if (!services || services.length === 0) {
          cards.appendChild(textNode("p", "No local services discovered yet.", "muted"));
        } else {
          const list = document.createElement("ul");
          list.className = "cards";
          list.setAttribute("role", "list");
          services.forEach(function (svc) {
            list.appendChild(renderServiceCard(svc, capabilities));
          });
          cards.appendChild(list);
        }

        if (summary) {
          summary.textContent =
            services.length + " local service(s) discovered; " +
            (integrations.adapters || []).length + " adapter(s) registered.";
        }

        const allWarnings = []
          .concat(discovery.warnings || discovery.Warnings || [])
          .concat((taskosStatus && taskosStatus.warnings) || []);
        renderWarnings(warnings, allWarnings);
        renderTaskOS(taskosStatus);
        if (!feedback.textContent) {
          setFeedback("Loaded.", false);
        }
      } catch (err) {
        if (summary) {
          summary.textContent = "Could not load integration status: " + err.message;
        }
        renderWarnings(warnings, [String(err.message)]);
        setFeedback("Could not load integration status: " + err.message, true);
      }
    }

    if (refreshButton) {
      refreshButton.addEventListener("click", refreshCapabilities);
    }
    if (reloadButton) {
      reloadButton.addEventListener("click", function () {
        setFeedback("Reloading discovered services…", false);
        load();
      });
    }

    load();
  }

  // ---- Daily report rendering -----------------------------------------------
  // The report is generated locally, but section text can contain service
  // names, task titles and warnings that originate outside this process.
  // Rendering therefore never uses innerHTML: every value is created with
  // textContent, and inline markup is limited to `code` and **strong**.

  const REPORT_SYNTAX = {
    go: {
      comments: ["//"],
      keywords: ["break", "case", "chan", "const", "continue", "default", "defer", "else", "fallthrough", "for", "func", "go", "goto", "if", "import", "interface", "map", "package", "range", "return", "select", "struct", "switch", "type", "var", "nil", "true", "false", "string", "int", "int64", "bool", "byte", "error", "any", "err"],
    },
    javascript: {
      comments: ["//"],
      keywords: ["async", "await", "break", "case", "catch", "class", "const", "continue", "default", "delete", "do", "else", "export", "extends", "finally", "for", "function", "if", "import", "in", "instanceof", "let", "new", "of", "return", "static", "super", "switch", "this", "throw", "try", "typeof", "var", "void", "while", "yield", "null", "undefined", "true", "false"],
    },
    json: {
      comments: [],
      keywords: ["true", "false", "null"],
    },
    shell: {
      comments: ["#"],
      keywords: ["case", "do", "done", "elif", "else", "esac", "fi", "for", "function", "if", "in", "then", "until", "while", "export", "local", "readonly", "set", "shift", "echo", "printf", "cd"],
    },
    powershell: {
      comments: ["#"],
      keywords: ["begin", "break", "catch", "class", "continue", "data", "do", "else", "elseif", "end", "exit", "filter", "finally", "for", "foreach", "from", "function", "if", "in", "param", "process", "return", "switch", "throw", "trap", "try", "until", "using", "while", "true", "false", "null"],
    },
    yaml: {
      comments: ["#"],
      keywords: ["true", "false", "null", "yes", "no", "on", "off"],
    },
  };
  REPORT_SYNTAX.js = REPORT_SYNTAX.javascript;
  REPORT_SYNTAX.ts = REPORT_SYNTAX.javascript;
  REPORT_SYNTAX.typescript = REPORT_SYNTAX.javascript;
  REPORT_SYNTAX.bash = REPORT_SYNTAX.shell;
  REPORT_SYNTAX.sh = REPORT_SYNTAX.shell;
  REPORT_SYNTAX.ps1 = REPORT_SYNTAX.powershell;

  function appendInlineMarkdown(parent, text) {
    const parts = String(text).split(/(`[^`]*`|\*\*[^*]+\*\*)/g);
    parts.forEach(function (part) {
      if (!part) {
        return;
      }
      if (part.length > 2 && part.charAt(0) === "`" && part.charAt(part.length - 1) === "`") {
        parent.appendChild(textNode("code", part.slice(1, -1)));
        return;
      }
      if (part.length > 4 && part.slice(0, 2) === "**" && part.slice(-2) === "**") {
        parent.appendChild(textNode("strong", part.slice(2, -2)));
        return;
      }
      parent.appendChild(document.createTextNode(part));
    });
  }

  // highlightCodeInto appends one fenced code block's tokens. It is a
  // deliberately small highlighter: strings, comments, numbers and language
  // keywords only. Unknown languages stay as plain text.
  function highlightCodeInto(fragment, language, code) {
    const cfg = REPORT_SYNTAX[String(language || "").toLowerCase()];
    if (!cfg) {
      fragment.appendChild(document.createTextNode(code));
      return;
    }
    let buffer = "";
    function flush() {
      if (buffer) {
        fragment.appendChild(document.createTextNode(buffer));
        buffer = "";
      }
    }
    function span(className, value) {
      flush();
      fragment.appendChild(textNode("span", value, className));
    }
    let i = 0;
    while (i < code.length) {
      let isComment = false;
      for (let c = 0; c < cfg.comments.length; c++) {
        const marker = cfg.comments[c];
        if (code.startsWith(marker, i)) {
          const newline = code.indexOf("\n", i);
          const stop = newline === -1 ? code.length : newline;
          span("tok-comment", code.slice(i, stop));
          i = stop;
          isComment = true;
          break;
        }
      }
      if (isComment) {
        continue;
      }
      const ch = code.charAt(i);
      if (ch === '"' || ch === "'" || ch === "`") {
        let j = i + 1;
        while (j < code.length) {
          if (code.charAt(j) === "\\") {
            j += 2;
            continue;
          }
          if (code.charAt(j) === ch) {
            j += 1;
            break;
          }
          j += 1;
        }
        span("tok-string", code.slice(i, j));
        i = j;
        continue;
      }
      if (/[0-9]/.test(ch) && !/[A-Za-z0-9_$]/.test(code.charAt(i - 1))) {
        let j = i;
        while (j < code.length && /[0-9a-fA-FxX._]/.test(code.charAt(j))) {
          j += 1;
        }
        span("tok-number", code.slice(i, j));
        i = j;
        continue;
      }
      if (/[A-Za-z_$]/.test(ch)) {
        let j = i;
        while (j < code.length && /[A-Za-z0-9_$]/.test(code.charAt(j))) {
          j += 1;
        }
        const word = code.slice(i, j);
        if (cfg.keywords.indexOf(word) !== -1) {
          span("tok-keyword", word);
        } else {
          buffer += word;
        }
        i = j;
        continue;
      }
      buffer += ch;
      i += 1;
    }
    flush();
  }

  function appendCodeBlock(parent, language, lines) {
    const pre = document.createElement("pre");
    pre.className = "report-code";
    const code = document.createElement("code");
    if (language) {
      code.setAttribute("data-language", language);
    }
    highlightCodeInto(code, language, lines.join("\n"));
    pre.appendChild(code);
    parent.appendChild(pre);
  }

  // renderReportBlocks renders one section body: paragraphs, bullet lists,
  // fenced code blocks and nested headings. Every node is built with DOM APIs,
  // so report text can never inject markup.
  function renderReportBlocks(container, lines) {
    let list = null;
    let paragraph = [];
    let fence = null;
    let codeLines = [];

    function flushParagraph() {
      if (paragraph.length === 0) {
        return;
      }
      const p = document.createElement("p");
      appendInlineMarkdown(p, paragraph.join(" "));
      container.appendChild(p);
      paragraph = [];
    }
    function flushList() {
      if (list) {
        container.appendChild(list);
        list = null;
      }
    }

    lines.forEach(function (line) {
      if (fence !== null) {
        if (/^\s*```/.test(line)) {
          appendCodeBlock(container, fence, codeLines);
          fence = null;
          codeLines = [];
          return;
        }
        codeLines.push(line);
        return;
      }
      const opening = /^\s*```([A-Za-z0-9_+-]*)\s*$/.exec(line);
      if (opening) {
        flushParagraph();
        flushList();
        fence = opening[1];
        return;
      }
      const bullet = /^\s*[-*]\s+(.*)$/.exec(line);
      if (bullet) {
        flushParagraph();
        if (!list) {
          list = document.createElement("ul");
        }
        const item = document.createElement("li");
        appendInlineMarkdown(item, bullet[1]);
        list.appendChild(item);
        return;
      }
      const heading = /^(#{1,6})\s+(.*)$/.exec(line);
      if (heading) {
        flushParagraph();
        flushList();
        const el = document.createElement("h" + Math.min(6, heading[1].length + 2));
        appendInlineMarkdown(el, heading[2]);
        container.appendChild(el);
        return;
      }
      if (line.trim() === "") {
        flushParagraph();
        flushList();
        return;
      }
      paragraph.push(line.trim());
    });

    if (fence !== null) {
      appendCodeBlock(container, fence, codeLines);
    }
    flushParagraph();
    flushList();
  }

  // reportSections splits the daily report markdown into its nine numbered
  // sections. The generated report always uses "## N. Title" headings; a
  // report without them is still rendered as a single unnamed section rather
  // than being silently dropped.
  function reportSections(markdown) {
    const lines = String(markdown || "").split(/\r?\n/);
    const sections = [];
    let current = null;
    lines.forEach(function (line) {
      const heading = /^##\s+(\d+)\.\s*(.+)$/.exec(line);
      if (heading) {
        current = { number: heading[1], title: heading[2].trim(), lines: [] };
        sections.push(current);
        return;
      }
      if (current) {
        current.lines.push(line);
      } else if (line.trim() !== "") {
        current = { number: "", title: "Overview", lines: [] };
        sections.push(current);
        current.lines.push(line);
      }
    });
    return sections;
  }

  function renderReportSections(container, markdown, tocList) {
    container.textContent = "";
    if (tocList) {
      tocList.textContent = "";
    }
    const sections = reportSections(markdown);
    if (sections.length === 0) {
      container.appendChild(textNode("p", "The report has no sections yet.", "muted"));
      return;
    }
    sections.forEach(function (section, index) {
      const label = section.number ? section.number + ". " + section.title : section.title;
      const id = "report-section-" + (section.number ? "n" + section.number : "overview") + "-" + index;
      const card = document.createElement("article");
      card.className = "card report-section";
      card.id = id;
      card.setAttribute("role", "listitem");
      card.setAttribute("data-report-section", section.number || "overview");

      const details = document.createElement("details");
      details.className = "report-section-details";
      details.open = index === 0;
      const summary = document.createElement("summary");
      const heading = document.createElement("h3");
      heading.textContent = label;
      summary.appendChild(heading);
      details.appendChild(summary);

      const body = document.createElement("div");
      body.className = "report-section-body";
      renderReportBlocks(body, section.lines);
      details.appendChild(body);
      card.appendChild(details);
      container.appendChild(card);

      if (tocList) {
        const item = document.createElement("li");
        const link = document.createElement("a");
        link.href = "#" + id;
        link.textContent = label;
        item.appendChild(link);
        tocList.appendChild(item);
      }
    });
  }

  function initReport() {
    const out = document.getElementById("report-output");
    const container = document.getElementById("report-sections");
    const toc = document.getElementById("report-toc");
    const tocList = document.getElementById("report-toc-list");
    const feedback = document.getElementById("report-feedback");
    const copyButton = document.getElementById("report-copy");
    const downloadButton = document.getElementById("report-download");
    const refreshButton = document.getElementById("report-refresh");
    const expandButton = document.getElementById("report-expand");
    const collapseButton = document.getElementById("report-collapse");
    if (!out) {
      return;
    }

    let markdown = "";

    function setFeedback(message, isError) {
      if (feedback) {
        feedback.textContent = message;
        feedback.className = isError ? "error" : "muted";
      }
    }

    function setAllSectionsOpen(open) {
      if (!container) {
        return;
      }
      container.querySelectorAll("details.report-section-details").forEach(function (details) {
        details.open = open;
      });
    }

    async function load() {
      setFeedback("Loading report…", false);
      try {
        const res = await fetch("/api/report", { credentials: "same-origin" });
        if (!res.ok) {
          throw new Error("HTTP " + res.status);
        }
        markdown = await res.text();
        out.textContent = markdown;
        if (container) {
          renderReportSections(container, markdown, tocList);
        }
        if (toc) {
          toc.hidden = !tocList || tocList.children.length === 0;
        }
        setFeedback("Report loaded.", false);
      } catch (err) {
        markdown = "";
        out.textContent = "No report available: " + err.message;
        if (tocList) {
          tocList.textContent = "";
        }
        if (toc) {
          toc.hidden = true;
        }
        if (container) {
          container.textContent = "";
          container.appendChild(textNode("p", "No report available: " + err.message, "error"));
        }
        setFeedback("No report available: " + err.message, true);
      }
    }

    if (copyButton) {
      copyButton.addEventListener("click", async function () {
        if (!markdown) {
          setFeedback("There is no report to copy.", true);
          return;
        }
        try {
          if (navigator.clipboard && navigator.clipboard.writeText) {
            await navigator.clipboard.writeText(markdown);
          } else {
            const scratch = document.createElement("textarea");
            scratch.value = markdown;
            scratch.setAttribute("aria-hidden", "true");
            document.body.appendChild(scratch);
            scratch.select();
            document.execCommand("copy");
            document.body.removeChild(scratch);
          }
          setFeedback("Report copied to the clipboard.", false);
        } catch (err) {
          setFeedback("Could not copy the report: " + err.message, true);
        }
      });
    }

    if (downloadButton) {
      downloadButton.addEventListener("click", function () {
        if (!markdown) {
          setFeedback("There is no report to export.", true);
          return;
        }
        const blob = new Blob([markdown], { type: "text/markdown;charset=utf-8" });
        const url = URL.createObjectURL(blob);
        const link = document.createElement("a");
        link.href = url;
        link.download = "agy-host-daily-report.md";
        document.body.appendChild(link);
        link.click();
        document.body.removeChild(link);
        URL.revokeObjectURL(url);
        setFeedback("Report exported as Markdown.", false);
      });
    }

    if (refreshButton) {
      refreshButton.addEventListener("click", load);
    }
    if (tocList) {
      // A table-of-contents link scrolls to a collapsed section, so open the
      // target first; otherwise the jump lands on a closed summary row.
      tocList.addEventListener("click", function (ev) {
        const link = ev.target && typeof ev.target.closest === "function" ? ev.target.closest("a") : null;
        if (!link) {
          return;
        }
        const id = (link.getAttribute("href") || "").replace(/^#/, "");
        const target = id ? document.getElementById(id) : null;
        const details = target ? target.querySelector("details.report-section-details") : null;
        if (details) {
          details.open = true;
        }
      });
    }
    if (expandButton) {
      expandButton.addEventListener("click", function () {
        setAllSectionsOpen(true);
        setFeedback("All report sections expanded.", false);
      });
    }
    if (collapseButton) {
      collapseButton.addEventListener("click", function () {
        setAllSectionsOpen(false);
        setFeedback("All report sections collapsed.", false);
      });
    }

    load();
  }

  // ---- Approvals decision UI -------------------------------------------------

  function approvalField(label, value) {
    const dt = document.createElement("dt");
    dt.textContent = label;
    const dd = document.createElement("dd");
    dd.textContent = value === undefined || value === null || value === "" ? "—" : String(value);
    dt.appendChild(dd);
    return dt;
  }

  function approvalDiffSummary(item) {
    if (!item) {
      return "—";
    }
    const action = item.action || "approval";
    if (action === "kill-switch" && item.active !== undefined && item.active !== null) {
      return "kill-switch: " + (item.active ? "Released -> Engaged" : "Engaged -> Released");
    }
    return action + " (" + (item.tier || "unknown tier") + ")";
  }

  function renderApprovalCard(item, onDecision) {
    const card = document.createElement("li");
    card.className = "card approval-card";
    card.setAttribute("role", "listitem");
    card.setAttribute("data-request-id", item.id || "");

    card.appendChild(textNode("h4", item.action || "approval"));

    const badge = textNode("span", item.tier || "unknown tier", "status status-degraded");
    badge.setAttribute("data-approval-tier", item.tier || "");
    card.appendChild(badge);

    const status = textNode("span", item.status || "pending", "status status-" + String(item.status || "pending"));
    status.setAttribute("data-approval-status", item.status || "");
    card.appendChild(status);

    const facts = document.createElement("dl");
    facts.className = "approval-facts";
    facts.appendChild(approvalField("Plan", item.id || "—"));
    facts.appendChild(approvalField("Diff summary", approvalDiffSummary(item)));
    facts.appendChild(approvalField("Risk tier", item.tier || "—"));
    facts.appendChild(approvalField("Requested state", item.active === undefined || item.active === null ? "—" : item.active ? "Engaged" : "Released"));
    facts.appendChild(approvalField("Rollback ID", item.rollback_id || "—"));
    facts.appendChild(approvalField("Plan hash", item.plan_hash || "—"));
    facts.appendChild(approvalField("Expires", item.expires || "—"));
    card.appendChild(facts);

    const actions = document.createElement("div");
    actions.className = "approval-actions";

    const approve = document.createElement("button");
    approve.type = "button";
    approve.className = "approval-approve";
    approve.textContent = "Approve";
    approve.setAttribute("aria-label", "Approve " + (item.action || "approval"));

    const defer = document.createElement("button");
    defer.type = "button";
    defer.className = "approval-defer";
    defer.textContent = "Defer";
    defer.setAttribute("aria-label", "Defer " + (item.action || "approval"));

    const confirmLabel = document.createElement("label");
    confirmLabel.className = "approval-confirm-label";
    confirmLabel.htmlFor = "confirm-" + item.id;
    confirmLabel.textContent = "Type CONFIRM";
    const confirmInput = document.createElement("input");
    confirmInput.type = "text";
    confirmInput.id = "confirm-" + item.id;
    confirmInput.className = "approval-confirm";
    confirmInput.autocomplete = "off";
    confirmInput.spellcheck = false;
    confirmInput.setAttribute("aria-label", "Typed confirmation for " + (item.action || "approval"));

    function submitApprove() {
      const confirm = confirmInput.value.trim();
      if (confirm !== "CONFIRM") {
        setApprovalFeedback("Type CONFIRM to approve this request.", true);
        confirmInput.focus();
        return;
      }
      onDecision(item, "approve", confirm);
    }

    approve.addEventListener("click", submitApprove);
    confirmInput.addEventListener("keydown", function (ev) {
      if (ev.key === "Enter") {
        ev.preventDefault();
        submitApprove();
      }
    });
    defer.addEventListener("click", function () {
      onDecision(item, "defer", "");
    });

    actions.appendChild(approve);
    actions.appendChild(defer);
    actions.appendChild(confirmLabel);
    actions.appendChild(confirmInput);
    card.appendChild(actions);
    return card;
  }

  function setApprovalFeedback(message, isError) {
    const feedback = document.getElementById("approvals-feedback");
    if (!feedback) {
      return;
    }
    feedback.textContent = message;
    feedback.className = isError ? "error" : "muted";
  }

  function initApprovals() {
    const list = document.getElementById("approvals-list");
    if (!list) {
      return;
    }

    async function refresh() {
      try {
        const items = (await getJSON("/api/approvals")) || [];
        list.textContent = "";
        const pending = items.filter(function (item) {
          return item.status === "pending";
        });
        if (pending.length === 0) {
          list.appendChild(textNode("li", "No pending approvals.", "muted"));
          setApprovalFeedback("No pending approvals.", false);
          return;
        }
        pending.forEach(function (item) {
          list.appendChild(renderApprovalCard(item, decide));
        });
        setApprovalFeedback(pending.length + " pending approval(s).", false);
      } catch (err) {
        list.textContent = "";
        list.appendChild(textNode("li", "Approvals unavailable: " + err.message, "error"));
        setApprovalFeedback("Approvals unavailable: " + err.message, true);
      }
    }

    async function decide(item, decision, confirm) {
      setApprovalFeedback("Recording " + decision + " decision…", false);
      try {
        const res = await fetch("/api/approvals/decision", {
          method: "POST",
          credentials: "same-origin",
          headers: csrfHeaders(),
          body: JSON.stringify({
            decision: decision,
            request_id: item.id,
            nonce: item.nonce,
            confirm: confirm,
          }),
        });
        if (!res.ok) {
          const body = await res.text();
          throw new Error("HTTP " + res.status + " " + body.trim());
        }
        setApprovalFeedback("Decision recorded: " + decision + ".", false);
        await refresh();
      } catch (err) {
        setApprovalFeedback("Decision failed: " + err.message, true);
      }
    }

    refresh();
  }

  // ---- Settings kill-switch UI ----------------------------------------------

  function setKillSwitchState(active) {
    const state = document.getElementById("kill-switch-state");
    const input = document.getElementById("kill-switch-input");
    if (state) {
      state.textContent = "Kill Switch: " + (active ? "Engaged" : "Released");
      state.setAttribute("data-state", active ? "active" : "inactive");
      state.className = "status status-" + (active ? "error" : "healthy");
    }
    if (input) {
      input.checked = !!active;
    }
  }

  function setKillSwitchFeedback(message, isError) {
    const feedback = document.getElementById("kill-switch-feedback");
    if (!feedback) {
      return;
    }
    feedback.textContent = message;
    feedback.className = isError ? "error" : "muted";
  }

  // ---- Theme preference -------------------------------------------------------
  // The theme is a per-device UI preference: it is stored in localStorage and
  // applied as a data-theme attribute, which the stylesheet uses to override
  // the OS colour scheme. No host configuration is written.

  const THEME_STORAGE_KEY = "agy-theme";

  function storedTheme() {
    try {
      const value = window.localStorage ? window.localStorage.getItem(THEME_STORAGE_KEY) : null;
      return value === "light" || value === "dark" ? value : "system";
    } catch (err) {
      return "system";
    }
  }

  function applyTheme(theme) {
    if (theme === "light" || theme === "dark") {
      document.documentElement.setAttribute("data-theme", theme);
      return;
    }
    document.documentElement.removeAttribute("data-theme");
  }

  function initThemePreference() {
    const radios = document.querySelectorAll('input[name="theme"]');
    if (radios.length === 0) {
      return;
    }
    const feedback = document.getElementById("theme-feedback");
    function setThemeFeedback(message) {
      if (feedback) {
        feedback.textContent = message;
        feedback.className = "muted";
      }
    }

    let current = storedTheme();
    applyTheme(current);
    Array.prototype.forEach.call(radios, function (radio) {
      radio.checked = radio.value === current;
      radio.addEventListener("change", function () {
        if (!radio.checked) {
          return;
        }
        current = radio.value;
        applyTheme(current);
        try {
          if (window.localStorage) {
            window.localStorage.setItem(THEME_STORAGE_KEY, current);
          }
        } catch (err) {
          // Storage can be unavailable (for example in private mode). The theme
          // still applies for this page view.
        }
        setThemeFeedback("Theme set to " + current + " on this device.");
        // Keep the Settings "Theme preference" fact in sync with the choice.
        setSettingsFact("settings-theme", current);
      });
    });

    const saveButton = document.getElementById("theme-save");
    if (saveButton) {
      saveButton.addEventListener("click", function () {
        setThemeFeedback("Theme saved on this device.");
        setSettingsFact("settings-theme", current);
      });
    }
  }

  // ---- Settings facts hydration ------------------------------------------------
  // The /api/config endpoint is read-only and returns display fields only:
  // safety tier, egress, data directory, report schedule and chat backend. No
  // API keys, tokens, passwords or credential-bearing URLs are ever rendered.
  // Every value is inserted with textContent, so a hostile configuration value
  // can never inject markup.

  function setSettingsFact(id, value) {
    const el = document.getElementById(id);
    if (!el) {
      return;
    }
    el.textContent = value === undefined || value === null || value === "" ? "—" : String(value);
  }

  function setSettingsConfigStatus(message, isError) {
    const status = document.getElementById("settings-config-status");
    if (!status) {
      return;
    }
    status.textContent = message;
    status.className = isError ? "error" : "muted";
  }

  // egressLabel renders the egress posture without overstating it.
  function egressLabel(egress, loopbackOnly) {
    const value = String(egress || "").toLowerCase();
    if (value === "deny") {
      return loopbackOnly ? "Deny (loopback-only listeners)" : "Deny";
    }
    if (value === "allow") {
      return "Allow";
    }
    return "Unknown";
  }

  // reportScheduleLabel describes the configured schedule and whether the
  // reporting job is actually switched on.
  function reportScheduleLabel(schedule, enabled) {
    const time = String(schedule || "").trim();
    if (!time) {
      return enabled ? "Enabled (no schedule configured)" : "Disabled";
    }
    return enabled ? "Daily at " + time + " (local time)" : "Disabled (schedule " + time + ")";
  }

  // applyChatBackend selects the backend radio that matches the running
  // configuration. The fieldset stays disabled: the backend is read at
  // startup, so the control is informational and must not look editable.
  function applyChatBackend(backend) {
    const name = String(backend || "").trim().toLowerCase();
    if (!name) {
      return;
    }
    const radios = document.querySelectorAll('input[name="chat-backend"]');
    Array.prototype.forEach.call(radios, function (radio) {
      radio.checked = radio.value === name;
    });
  }

  async function initSettingsFacts() {
    const tier = document.getElementById("settings-safety-tier");
    if (!tier) {
      return;
    }
    try {
      const cfg = (await getJSON("/api/config")) || {};
      setSettingsFact("settings-safety-tier", cfg.safety_tier);
      setSettingsFact("settings-egress", egressLabel(cfg.egress, cfg.loopback_only));
      setSettingsFact("settings-data-dir", cfg.data_dir);
      setSettingsFact("settings-report-schedule", reportScheduleLabel(cfg.report_schedule, cfg.report_enabled));
      setSettingsFact("settings-chat-backend", cfg.chat_backend);
      // The theme is a per-device preference held in localStorage, not in the
      // host configuration, so it is read from the browser and never requested
      // from the server.
      setSettingsFact("settings-theme", storedTheme());
      applyChatBackend(cfg.chat_backend);
      setSettingsConfigStatus("Host configuration loaded (read-only).", false);
    } catch (err) {
      // Fail honestly: say the configuration could not be read instead of
      // leaving stale placeholder text that looks like a real value.
      ["settings-safety-tier", "settings-egress", "settings-data-dir", "settings-report-schedule", "settings-chat-backend"].forEach(function (id) {
        setSettingsFact(id, "Unavailable");
      });
      setSettingsFact("settings-theme", storedTheme());
      setSettingsConfigStatus("Could not load host configuration: " + err.message, true);
    }
  }

  function initSettings() {
    const form = document.getElementById("kill-switch-form");
    const input = document.getElementById("kill-switch-input");
    const approveButton = document.getElementById("kill-switch-approve");
    const confirmInput = document.getElementById("kill-switch-confirm");
    const confirmLabel = document.getElementById("kill-switch-confirm-label");
    const approvalText = document.getElementById("kill-switch-approval");
    if (!form || !input) {
      return;
    }

    let pendingPlan = null;

    function showPending(plan) {
      pendingPlan = plan;
      if (approvalText) {
        approvalText.textContent = plan
          ? "Plan " + plan.id + " requests " + (plan.active ? "engaging" : "releasing") + " the kill switch. Tier 2 — explicit confirmation required. Expires " + plan.expires + "."
          : "No pending kill switch plan.";
      }
      if (approveButton && confirmInput && confirmLabel) {
        approveButton.hidden = !plan;
        confirmInput.hidden = !plan;
        confirmLabel.hidden = !plan;
        if (!plan) {
          confirmInput.value = "";
        }
      }
    }

    async function refreshStatus() {
      try {
        const status = await getJSON("/api/status");
        setKillSwitchState(!!status.kill_switch);
      } catch (err) {
        setKillSwitchFeedback("Could not read host status: " + err.message, true);
      }
      try {
        const items = (await getJSON("/api/approvals")) || [];
        const pending = items.find(function (item) {
          return item.action === "kill-switch" && item.status === "pending";
        });
        showPending(pending || null);
      } catch (err) {
        showPending(null);
      }
    }

    form.addEventListener("submit", async function (ev) {
      ev.preventDefault();
      const submit = document.getElementById("kill-switch-submit");
      if (submit) {
        submit.disabled = true;
      }
      setKillSwitchFeedback("Requesting a typed kill-switch plan…", false);
      try {
        const res = await fetch("/api/settings/kill-switch/plan", {
          method: "POST",
          credentials: "same-origin",
          headers: csrfHeaders(),
          body: JSON.stringify({ active: input.checked }),
        });
        const body = await res.json().catch(function () {
          return {};
        });
        if (!res.ok) {
          throw new Error("HTTP " + res.status);
        }
        showPending(body);
        setKillSwitchFeedback("Plan created. Type CONFIRM and approve to apply it.", false);
      } catch (err) {
        setKillSwitchFeedback("Could not create kill-switch plan: " + err.message, true);
      } finally {
        if (submit) {
          submit.disabled = false;
        }
      }
    });

    if (approveButton) {
      approveButton.addEventListener("click", async function () {
        if (!pendingPlan) {
          setKillSwitchFeedback("No pending kill-switch plan.", true);
          return;
        }
        const confirm = confirmInput ? confirmInput.value.trim() : "";
        if (confirm !== "CONFIRM") {
          setKillSwitchFeedback("Type CONFIRM to approve this plan.", true);
          if (confirmInput) {
            confirmInput.focus();
          }
          return;
        }
        approveButton.disabled = true;
        setKillSwitchFeedback("Applying approved kill-switch plan…", false);
        try {
          const res = await fetch("/api/settings/kill-switch", {
            method: "POST",
            credentials: "same-origin",
            headers: csrfHeaders(),
            body: JSON.stringify({
              active: pendingPlan.active,
              request_id: pendingPlan.id,
              nonce: pendingPlan.nonce,
              confirm: confirm,
            }),
          });
          const body = await res.json().catch(function () {
            return {};
          });
          if (!res.ok) {
            throw new Error("HTTP " + res.status);
          }
          setKillSwitchState(!!body.kill_switch);
          setKillSwitchFeedback("Kill switch " + (body.kill_switch ? "engaged" : "released") + ".", false);
          showPending(null);
        } catch (err) {
          setKillSwitchFeedback("Kill switch change failed: " + err.message, true);
        } finally {
          approveButton.disabled = false;
        }
      });
    }

    refreshStatus();
    initChatHistory();
    initSettingsFacts();
  }

  function initChatHistory() {
    const list = document.getElementById("chat-history-list");
    const feedback = document.getElementById("chat-history-feedback");
    if (!list) return;

    function setFeedback(message, isError) {
      if (feedback) {
        feedback.textContent = message;
        feedback.className = isError ? "error" : "muted";
      }
    }

    async function loadHistory() {
      try {
        const data = await getJSON("/api/chat/history");
        renderChatSessions(list, data.sessions || [], {
          emptyText: "No saved chat sessions yet.",
          deletable: true,
          onDelete: function (session, button) {
            button.disabled = true;
            setFeedback("Deleting conversation…", false);
            deleteChatSession(session.conversation_id).then(function () {
              setFeedback("Conversation deleted.", false);
              loadHistory();
            }).catch(function (err) {
              button.disabled = false;
              setFeedback("Failed to delete session: " + err.message, true);
            });
          },
        });
      } catch (err) {
        setFeedback("Could not load chat history: " + err.message, true);
      }
    }
    loadHistory();
  }

  // There is no mesh endpoint in this build. Keep the page honest: it is a
  // reserved, read-only place-holder and must not claim to have loaded state.
  function initMesh() {
    const out = document.getElementById("mesh-output");
    if (!out) {
      return;
    }
    out.textContent = "Reserved; no local mesh data is available.";
    out.className = "";
  }

  function initDoctor() {
    const status = document.getElementById("doctor-status");
    const discovery = document.getElementById("doctor-discovery");
    const taskos = document.getElementById("doctor-taskos");
    const sweeperEl = document.getElementById("doctor-sweeper");
    if (!status || !discovery || !taskos) return;

    function show(el, value) {
      el.textContent = JSON.stringify(value, null, 2);
    }
    function fail(el, err) {
      el.textContent = "Unavailable: " + err.message;
    }
    getJSON("/api/status").then(function (v) { show(status, v); }).catch(function (e) { fail(status, e); });
    getJSON("/api/discovery").then(function (v) { show(discovery, v); }).catch(function (e) { fail(discovery, e); });
    getJSON("/api/taskos").then(function (v) { show(taskos, v); }).catch(function (e) { fail(taskos, e); });
    if (sweeperEl) {
      Promise.all([getJSON("/api/sweeper/watchdog"), getJSON("/api/sweeper/empire")])
        .then(function (res) { show(sweeperEl, { watchdog: res[0], empire: res[1] }); })
        .catch(function (e) { fail(sweeperEl, e); });
    }
  }

  // Observatory is a local-only, read-only informational action. Confirming
  // the consent dialog only asks the server to record a local audit entry;
  // no service is started and no state is mutated. The UI says so explicitly
  // and every response is rendered with textContent (no innerHTML anywhere).
  function initObservatory() {
    const startButton = document.getElementById("observatory-start");
    const confirmButton = document.getElementById("observatory-confirm");
    const cancelButton = document.getElementById("observatory-cancel");
    const modal = document.getElementById("observatory-modal");
    const feedback = document.getElementById("observatory-feedback");
    if (!startButton || !confirmButton || !cancelButton || !modal) {
      return;
    }

    function setFeedback(message, isError) {
      if (feedback) {
        feedback.textContent = message;
        feedback.className = isError ? "error" : "muted";
      }
    }

    function setBusy(busy) {
      startButton.disabled = busy;
      confirmButton.disabled = busy;
      if (!busy) {
        startButton.removeAttribute("aria-busy");
        confirmButton.removeAttribute("aria-busy");
      } else {
        startButton.setAttribute("aria-busy", "true");
        confirmButton.setAttribute("aria-busy", "true");
      }
    }

    async function recordStart() {
      setBusy(true);
      setFeedback("Recording local Observatory entry…", false);
      try {
        const res = await fetch("/api/integrations/observatory/start", {
          method: "POST",
          credentials: "same-origin",
          headers: csrfHeaders(),
        });
        const body = await res.json().catch(function () {
          return {};
        });
        if (!res.ok) {
          throw new Error(body.error ? body.error : "HTTP " + res.status);
        }
        setFeedback("Observatory start recorded locally (no service was started or changed).", false);
      } catch (err) {
        setFeedback("Could not record Observatory start: " + err.message, true);
      } finally {
        setBusy(false);
      }
    }

    startButton.addEventListener("click", function () {
      setFeedback("", false);
      if (typeof modal.showModal === "function") {
        modal.showModal();
      } else {
        // Fallback for environments without <dialog> support.
        modal.setAttribute("open", "");
      }
    });

    cancelButton.addEventListener("click", function () {
      if (typeof modal.close === "function") {
        modal.close();
      } else {
        modal.removeAttribute("open");
      }
      setFeedback("Observatory start cancelled. Nothing was recorded.", false);
    });

    confirmButton.addEventListener("click", function () {
      if (typeof modal.close === "function") {
        modal.close();
      } else {
        modal.removeAttribute("open");
      }
      recordStart();
    });

    modal.addEventListener("cancel", function (ev) {
      // Escape key: treat as explicit cancellation, nothing recorded.
      ev.preventDefault();
      if (typeof modal.close === "function") {
        modal.close();
      } else {
        modal.removeAttribute("open");
      }
      setFeedback("Observatory start cancelled. Nothing was recorded.", false);
    });
  }

  document.addEventListener("DOMContentLoaded", function () {
    initThemePreference();
    initChat();
    initIntegrations();
    initReport();
    initApprovals();
    initSettings();
    initMesh();
    initDoctor();
    initObservatory();
  });
})();
