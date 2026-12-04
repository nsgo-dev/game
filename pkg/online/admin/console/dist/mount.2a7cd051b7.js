// Written by nsgo: the page runs the app.
import { mount } from "./nsgo.e6c24819eb.js";
document.addEventListener("gesturestart", (e) => e.preventDefault());
mount(null, null, { config: {"version":"0.1.0","release":true,"base":"/admin/","wasm":"app.633336c961.wasm","wasmSize":24513526,"exec":"wasm_exec.0c949f4996.js","worker":"nsgo-worker.1ccbddb1a2.js","loader":"nsgo.e6c24819eb.js","resources":{"THIRD_PARTY_NOTICES.txt":"THIRD_PARTY_NOTICES.a9e973cfb9.txt"}} }).catch((e) => {
  console.error(e);
  const message = document.createElement("pre");
  message.textContent = "The app could not be loaded: " + e.message;
  message.style.cssText = "margin:20px;white-space:pre-wrap;font:13px ui-monospace,monospace;color:var(--nsgo-launch-ink)";
  document.body.append(message);
});
