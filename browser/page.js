(() => {
  const installMarker = "__DOUYIN_AUTO_BROWSER_RELAY_INSTALLED__";
  if (globalThis[installMarker]) {
    return;
  }

  const script = document.currentScript;
  const relayUrl = script?.dataset.relayUrl || "ws://127.0.0.1:18765/relay";
  const relayToken = script?.dataset.relayToken || "";
  const NativeWebSocket = globalThis.WebSocket;
  if (typeof NativeWebSocket !== "function") {
    return;
  }

  globalThis[installMarker] = true;
  let relaySocket = null;
  let reconnectTimer = null;
  let forwardedDouyinSocket = null;
  const pendingFrames = [];
  const maxPendingFrames = 64;

  const buildRelayURL = () => {
    const url = new URL(relayUrl, globalThis.location.href);
    if (relayToken) {
      url.searchParams.set("token", relayToken);
    }
    return url.toString();
  };

  const scheduleRelayReconnect = () => {
    if (reconnectTimer !== null) {
      return;
    }
    reconnectTimer = globalThis.setTimeout(() => {
      reconnectTimer = null;
      connectRelay();
    }, 1000);
  };

  const flushPendingFrames = () => {
    while (relaySocket?.readyState === NativeWebSocket.OPEN && pendingFrames.length > 0) {
      relaySocket.send(pendingFrames.shift());
    }
  };

  const forwardFrame = (data) => {
    if (relaySocket?.readyState === NativeWebSocket.OPEN) {
      relaySocket.send(data);
      return;
    }
    if (pendingFrames.length >= maxPendingFrames) {
      pendingFrames.shift();
    }
    pendingFrames.push(data);
  };

  const connectRelay = () => {
    if (relaySocket && (relaySocket.readyState === NativeWebSocket.OPEN || relaySocket.readyState === NativeWebSocket.CONNECTING)) {
      return;
    }
    let socket;
    try {
      socket = new NativeWebSocket(buildRelayURL());
      socket.binaryType = "arraybuffer";
    } catch (_error) {
      scheduleRelayReconnect();
      return;
    }
    relaySocket = socket;
    socket.addEventListener("open", () => {
      socket.send(JSON.stringify({
        type: "hello",
        protocol: 1,
        origin: globalThis.location.origin,
      }));
      flushPendingFrames();
    });
    socket.addEventListener("close", () => {
      if (relaySocket === socket) {
        relaySocket = null;
      }
      scheduleRelayReconnect();
    });
    socket.addEventListener("error", () => {
      // close will schedule the reconnect; do not log relay credentials.
    });
  };

  const isDouyinMessageSocket = (value) => {
    try {
      const url = new URL(String(value), globalThis.location.href);
      return url.hostname === "frontier-im.douyin.com" && url.pathname === "/ws/v2";
    } catch (_error) {
      return false;
    }
  };

  const forwardMessage = (event) => {
    if (event.data instanceof ArrayBuffer) {
      forwardFrame(event.data);
      return;
    }
    if (ArrayBuffer.isView(event.data)) {
      forwardFrame(event.data.buffer.slice(event.data.byteOffset, event.data.byteOffset + event.data.byteLength));
      return;
    }
    if (event.data instanceof Blob) {
      event.data.arrayBuffer().then(forwardFrame).catch(() => {});
    }
  };

  const BrowserRelayWebSocket = function (url, protocols) {
    const socket = protocols === undefined
      ? new NativeWebSocket(url)
      : new NativeWebSocket(url, protocols);
    if (isDouyinMessageSocket(url)) {
      if (forwardedDouyinSocket && forwardedDouyinSocket.readyState !== NativeWebSocket.CLOSING && forwardedDouyinSocket.readyState !== NativeWebSocket.CLOSED) {
        return socket;
      }
      forwardedDouyinSocket = socket;
      try {
        socket.binaryType = "arraybuffer";
      } catch (_error) {
        // The browser may expose a read-only binaryType during construction.
      }
      socket.addEventListener("message", forwardMessage);
      socket.addEventListener("close", () => {
        if (forwardedDouyinSocket === socket) {
          forwardedDouyinSocket = null;
        }
      });
    }
    return socket;
  };

  BrowserRelayWebSocket.prototype = NativeWebSocket.prototype;
  for (const name of ["CONNECTING", "OPEN", "CLOSING", "CLOSED"]) {
    Object.defineProperty(BrowserRelayWebSocket, name, {
      configurable: false,
      enumerable: true,
      value: NativeWebSocket[name],
      writable: false,
    });
  }
  globalThis.WebSocket = BrowserRelayWebSocket;
  connectRelay();
})();
