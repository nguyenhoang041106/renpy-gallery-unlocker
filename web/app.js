"use strict";
const $ = (id) => document.getElementById(id);
const headers = { "X-Unlocker": "1" };
let path = "";

function problem(text) {
  $("error").textContent = text;
  $("error").hidden = !text;
}

async function call(url, body) {
  problem("");
  document.body.setAttribute("aria-busy", "true");
  try {
    const res = await fetch(url, body ? { method: "POST", headers, body: JSON.stringify(body) } : { headers });
    const value = await res.json();
    if (!res.ok) throw new Error(value.Error);
    return value;
  } catch (e) {
    problem(e instanceof TypeError ? "The app has stopped. Close this window and start it again." : e.message);
    return null;
  } finally {
    document.body.removeAttribute("aria-busy");
  }
}

function button(text, small, run) {
  const li = document.createElement("li"), b = document.createElement("button");
  b.type = "button";
  b.textContent = text;
  if (small) {
    const s = document.createElement("small");
    s.textContent = small;
    b.append(s);
  }
  b.onclick = run;
  li.append(b);
  return li;
}

const say = (n, word, locked) =>
  n === 0 ? "None found" : `${n} ${word}${n === 1 ? "" : "s"}, ${locked ? locked + " locked" : "all open"}`;

function show(v) {
  path = v.Path;
  $("choose").hidden = true;
  $("game").hidden = false;
  $("name").textContent = v.Name;
  $("where").textContent = v.Path;
  $("done").textContent = v.Done;
  $("done").hidden = !v.Done;
  $("problem").textContent = v.Problem;
  $("problem").hidden = !v.Problem;
  $("work").hidden = v.Pictures + v.Scenes + v.Locks === 0;
  const unknown = v.Files.length === 0; // no progress file yet
  const text = (n, word, locked) => unknown && n ? `${n} ${word}${n === 1 ? "" : "s"}` : say(n, word, locked);
  const card = (box, count, word, n, locked) => {
    $(count).textContent = text(n, word, locked);
    $(box).disabled = !locked;
    $(box).checked = locked > 0;
  };
  card("pictures", "picture-count", "picture", v.Pictures, v.LockedPictures);
  card("scenes", "scene-count", "scene", v.Scenes, v.LockedScenes);
  card("locks", "lock-count", "mark", v.Locks, v.LockedLocks);
  $("lock-card").hidden = !v.Locks;
  $("notes").replaceChildren(...v.Notes.map((n) => {
    const li = document.createElement("li");
    li.textContent = n;
    return li;
  }));
  $("undo").disabled = !v.CanUndo;
  $("full").disabled = false;
  $("full").hidden = $("undo-hint").hidden = !(v.CanUndo && v.PlayedSince);
  $("names").open = $("files").open = false;
  $("names").hidden = !v.Names.length;
  $("names").querySelector("p").textContent = v.Names.join(", ");
  $("files").hidden = unknown;
  $("files").querySelector("ul").replaceChildren(...v.Files.map((f) => {
    const li = document.createElement("li");
    li.textContent = f;
    return li;
  }));
  ready();
}

function ready() {
  $("unlock").disabled = !boxes.some((b) => $(b).checked);
}
const boxes = ["pictures", "scenes", "locks"];
boxes.forEach((b) => ($(b).onchange = ready));

async function open(p) {
  const v = await call("api/open", { Path: p });
  if (v) show(v);
}

async function change(url, body) {
  const buttons = [...$("buttons").children];
  const before = buttons.map((b) => b.disabled);
  buttons.forEach((b) => (b.disabled = true));
  $("done").hidden = true;
  const v = await call(url, { Path: path, ...body });
  if (v) show(v);
  else buttons.forEach((b, i) => (b.disabled = before[i]));
}

$("unlock").onclick = () => change("api/unlock", {
  Pictures: $("pictures").checked, Scenes: $("scenes").checked, Locks: $("locks").checked,
});
$("undo").onclick = () => change("api/undo", {});
$("full").onclick = () => change("api/undo", { Full: true });
$("backups").onclick = () => call("api/backups", {});
$("back").onclick = () => {
  problem("");
  $("game").hidden = true;
  $("choose").hidden = false;
};
$("by-path").onsubmit = (e) => {
  e.preventDefault();
  open($("path").value);
};

async function browse(p) {
  const l = await call("api/folder?path=" + encodeURIComponent(p));
  if (!l) return;
  $("browser").hidden = false;
  $("here").textContent = l.Path;
  const list = [];
  if (l.Path) list.push(button("Up one folder", "", () => browse(l.Parent)));
  for (const f of l.Folders) {
    const li = button(f.Game ? f.Name + " (open this game)" : f.Name, "", () => (f.Game ? open(f.Path) : browse(f.Path)));
    if (f.Game) li.firstChild.className = "is-game";
    list.push(li);
  }
  $("folders").replaceChildren(...list);
}
$("browse").onclick = () => browse("");

(async () => {
  const list = await call("api/games");
  if (!list) return;
  $("looking").textContent = "None found in Steam, itch, Downloads, Desktop, Documents or Games.";
  $("looking").hidden = list.Games.length > 0;
  $("games").replaceChildren(...list.Games.map((g) => button(g.Name, g.Path, () => open(g.Path))));
})();

// The app stops when this connection has been gone for a while.
(async () => {
  for (;;) {
    try {
      const reader = (await fetch("api/stay", { headers })).body.getReader();
      while (!(await reader.read()).done);
    } catch { /* try again: the computer may have been asleep */ }
    await new Promise((done) => setTimeout(done, 2000));
  }
})();
