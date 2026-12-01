// Written by nsgo: the page runs the app.
import { mount } from "./nsgo.455f930283.js";
document.addEventListener("gesturestart", (e) => e.preventDefault());
mount(null, null, { config: {"version":"0.1.0","release":true,"base":"/admin/","wasm":"app.6963ee8e58.wasm","wasmSize":24367571,"exec":"wasm_exec.0c949f4996.js","worker":"nsgo-worker.1ccbddb1a2.js","loader":"nsgo.455f930283.js","resources":{"THIRD_PARTY_NOTICES.txt":"THIRD_PARTY_NOTICES.35d6e4f5ba.txt"}} }).catch((e) => {
  console.error(e);
  const message = document.createElement("pre");
  message.textContent = "The app could not be loaded: " + e.message;
  message.style.cssText = "margin:20px;white-space:pre-wrap;font:13px ui-monospace,monospace";
  document.body.append(message);
});
