// The notes page: puts the editor where the plain text box is, and saves as
// you type. Searching is htmx's job, in templates/notes.html.
(() => {
  const form = document.getElementById("note");
  const status = document.getElementById("status");
  const words = document.getElementById("words");
  const body = form.elements.body;

  let dirty = false;  // there are changes the server doesn't have
  let failed = false; // and the last try to send them failed
  let saving = null;  // the save under way
  let timer;

  const say = (text, bad) => { status.textContent = text; status.classList.toggle("failed", !!bad); };

  function changed() {
    dirty = true;
    if (!failed) say("Saving…");
    clearTimeout(timer);
    timer = setTimeout(save, 500);
  }

  // Sends what has changed. One save at a time, so an old one can't land last.
  async function save() {
    while (saving) await saving;
    if (!dirty) return;
    clearTimeout(timer);
    dirty = false;
    saving = send();
    await saving;
    saving = null;
  }

  async function send() {
    try {
      const res = await fetch(form.action, { method: "POST", body: new URLSearchParams(new FormData(form)) });
      if (res.status === 401) throw new Error("Not saved: Tsuki is locked. Unlock it in another tab.");
      if (res.status === 404) throw new Error("Not saved: this note was deleted.");
      if (!res.ok) throw new Error("Not saved: " + (await res.text()).trim());
      const saved = await res.json();
      failed = false;
      if (!dirty) say("Saved, " + saved.when);
      words.textContent = saved.words + (saved.words === 1 ? " word" : " words");
      htmx.trigger(document.body, "saved"); // redraws the list
    } catch (e) {
      dirty = failed = true;
      say(e instanceof TypeError ? "Not saved: Tsuki isn't running. Trying again…" : e.message, true);
      timer = setTimeout(save, 4000);
    }
  }

  async function upload(file) {
    const res = await fetch("/images", { method: "POST", body: file });
    if (!res.ok) throw new Error((await res.text()).trim());
    return (await res.json()).url;
  }

  // ---------- the editor ----------

  const place = document.createElement("div");
  place.className = "write";
  body.after(place);
  body.hidden = true;
  const editor = TsukiEditor.create(place, {
    doc: body.value,
    onChange: (text) => { body.value = text; changed(); },
    upload,
    onError: (message) => say(message, true),
  });
  // Anything typed before this script loaded.
  if (["title", "tag", "body"].some((n) => form.elements[n].value !== form.elements[n].defaultValue)) changed();

  form.addEventListener("input", (e) => { if (e.target !== body && !place.contains(e.target)) changed(); });
  form.addEventListener("submit", (e) => e.preventDefault());
  form.elements.title.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); editor.focus(); } });

  // ---------- leaving with unsaved changes ----------

  // Links and buttons on the page wait for the save, so the next page shows it.
  document.addEventListener("click", async (e) => {
    const a = e.target.closest("a[href]");
    if (!a || !(dirty || saving) || e.defaultPrevented || e.button || e.ctrlKey || e.metaKey || e.shiftKey) return;
    e.preventDefault();
    await save();
    location.href = a.href;
  });
  document.addEventListener("submit", async (e) => {
    if (e.target === form || !(dirty || saving)) return;
    e.preventDefault();
    await save();
    e.target.submit();
  });
  // Closing or reloading: send what is left, or ask first if it can't be sent.
  // This has to happen in beforeunload: by pagehide, a reload has already
  // fetched the old text. pagehide is for phones, which skip beforeunload.
  function sendLast() {
    if (!dirty || failed) return !dirty;
    if (navigator.sendBeacon(form.action, new URLSearchParams(new FormData(form)))) dirty = false;
    return !dirty; // false: too long for a beacon (browsers allow 64 KB)
  }
  addEventListener("beforeunload", (e) => { if (!sendLast()) e.preventDefault(); });
  addEventListener("pagehide", sendLast);
})();
