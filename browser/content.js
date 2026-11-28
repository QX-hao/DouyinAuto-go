(() => {
  // Keep the relay on loopback. If browser_relay_token is configured in the
  // Go process, put the same local-only value in relayToken below.
  const relayConfig = {
    relayUrl: "ws://127.0.0.1:18765/relay",
    relayToken: "",
  };

  const inject = () => {
    if (document.documentElement?.dataset.douyinAutoRelayInjected === "1") {
      return;
    }
    const script = document.createElement("script");
    script.src = chrome.runtime.getURL("page.js");
    script.dataset.relayUrl = relayConfig.relayUrl;
    script.dataset.relayToken = relayConfig.relayToken;
    script.dataset.douyinAutoRelay = "1";
    script.onload = () => script.remove();
    (document.documentElement || document.head)?.appendChild(script);
    document.documentElement?.dataset && (document.documentElement.dataset.douyinAutoRelayInjected = "1");
  };

  if (document.documentElement) {
    inject();
  } else {
    document.addEventListener("readystatechange", inject, {once: true});
  }
})();
