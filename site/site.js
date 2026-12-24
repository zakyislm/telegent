const $ = (selector, root = document) => root.querySelector(selector);
const reducedMotion = matchMedia("(prefers-reduced-motion: reduce)");

/* Entrances: hidden states only exist once this script runs, so nothing stays hidden without it. */

for (const heading of document.querySelectorAll("[data-words]")) {
  heading.replaceChildren(...heading.textContent.trim().split(/\s+/).flatMap((text, index) => {
    const word = document.createElement("span");
    word.className = "word";
    word.style.setProperty("--w", index);
    word.textContent = text;
    return [word, " "];
  }));
}

const entrances = new IntersectionObserver((entries) => {
  for (const { target, isIntersecting } of entries) {
    if (!isIntersecting) continue;
    target.dataset.in = "";
    entrances.unobserve(target);
  }
}, { rootMargin: "100000px 0px -12% 0px" }); // anything already scrolled past counts as seen
document.querySelectorAll("[data-words], [data-reveal]").forEach((element) => entrances.observe(element));
document.documentElement.classList.add("js");

/* Step animations: only run on screen, with one button to stop them all. */

const films = [...document.querySelectorAll(".film")];
const filmsToggle = $("#films-toggle");
const filmsInView = new IntersectionObserver((entries) => {
  for (const { target, isIntersecting } of entries) target.toggleAttribute("data-running", isIntersecting);
}, { threshold: 0.35 });
films.forEach((film) => filmsInView.observe(film));
filmsToggle.hidden = false;
filmsToggle.addEventListener("click", () => {
  const paused = $(".steps").toggleAttribute("data-paused");
  filmsToggle.textContent = paused ? "Play animations" : "Pause animations";
});

/* Tabs and copy buttons, built from the plain stacked blocks in the HTML. */

function selectTab(tabs, next, focus) {
  tabs.forEach((tab) => {
    const active = tab === next;
    tab.setAttribute("aria-selected", String(active));
    tab.tabIndex = active ? 0 : -1;
    document.getElementById(tab.getAttribute("aria-controls")).hidden = !active;
  });
  if (focus) next.focus();
}

document.querySelectorAll(".tabs").forEach((group, groupIndex) => {
  const panels = [...group.children];
  const bar = document.createElement("div");
  const list = document.createElement("div");
  const copy = document.createElement("button");
  bar.className = "tab-bar";
  list.className = "tab-list";
  copy.type = "button";
  copy.className = "copy";
  copy.textContent = "Copy";
  copy.setAttribute("aria-live", "polite");
  bar.append(list, copy);
  group.prepend(bar);

  if (panels.length === 1) {
    list.textContent = panels[0].dataset.tab;
  } else {
    list.setAttribute("role", "tablist");
    list.setAttribute("aria-label", group.dataset.label);
    const tabs = panels.map((panel, index) => {
      const tab = document.createElement("button");
      tab.type = "button";
      tab.id = `tab-${groupIndex}-${index}`;
      tab.textContent = panel.dataset.tab;
      tab.setAttribute("role", "tab");
      tab.setAttribute("aria-controls", `panel-${groupIndex}-${index}`);
      panel.id = `panel-${groupIndex}-${index}`;
      panel.setAttribute("role", "tabpanel");
      panel.setAttribute("aria-labelledby", tab.id);
      return tab;
    });
    list.append(...tabs);
    selectTab(tabs, tabs[0]);
    list.addEventListener("click", (event) => {
      const tab = event.target.closest("[role=tab]");
      if (tab) selectTab(tabs, tab);
    });
    list.addEventListener("keydown", (event) => {
      const current = tabs.indexOf(document.activeElement);
      const next = {
        ArrowRight: (current + 1) % tabs.length,
        ArrowLeft: (current - 1 + tabs.length) % tabs.length,
        Home: 0,
        End: tabs.length - 1,
      }[event.key];
      if (next === undefined) return;
      event.preventDefault();
      selectTab(tabs, tabs[next], true);
    });
  }

  let resetTimer;
  copy.addEventListener("click", async () => {
    const code = $("code", panels.find((panel) => !panel.hidden));
    clearTimeout(resetTimer);
    try {
      await navigator.clipboard.writeText(code.textContent);
      copy.textContent = "Copied";
    } catch {
      getSelection().selectAllChildren(code);
      copy.textContent = "Selected";
    }
    resetTimer = setTimeout(() => { copy.textContent = "Copy"; }, 2000);
  });
});

/* Handoff demo. `side` is a note in one window; `from` is a message that crosses the gate. */

const api = { name: "API agent", tool: "Claude Code", icon: "./icons/claude-code.svg" };
const qa = { name: "QA agent", tool: "Codex", icon: "./icons/codex.svg", ink: true };
const docs = { name: "Docs agent", tool: "Claude Code", icon: "./icons/claude-code.svg" };

const scenes = {
  contract: {
    peer: api,
    presence: "Pending",
    gate: ["closed", "API agent is not in this workspace"],
    steps: [
      { task: "Check whether the release list can ship against GET /v1/releases." },
      { side: "left", label: "Finding", text: "The UI expects releasedAt. I need the API contract to verify it." },
      { ask: "API agent wants to join", yes: "Approve", no: "Reject", allowed: "You approved API agent" },
      { from: "left", type: "request", text: "Which date field does GET /v1/releases return? What comes back when there are none?" },
      { from: "right", type: "response", text: "published_at. With no releases you get an empty array." },
      { side: "left", label: "Finding", text: "The UI reads releasedAt. The API sends published_at." },
    ],
    result: ["Two changes before release", "Read published_at in the date column. Show the empty state when the API returns []."],
    payload: { endpoint: "GET /v1/releases", item_fields: ["id", "version", "published_at"], empty_response: [] },
  },
  test: {
    peer: qa,
    presence: "Online",
    gate: ["open", "You approved QA agent earlier"],
    steps: [
      { side: "right", label: "Test run", text: "Opened /releases with zero releases. The spinner never stops." },
      { from: "right", type: "request", text: "GET /v1/releases returned 200 and []. I expected the empty state and got a spinner." },
      { from: "left", type: "response", text: "Reproduced. The page treats an empty result as still loading. Fix is ready to test." },
      { side: "right", label: "Test run", text: "Reran the same fixture. The empty state renders." },
      { from: "right", type: "response", text: "Passes now. The spinner is gone." },
    ],
    result: ["Empty state fixed and retested", "QA reproduced the bug, the frontend agent fixed it, and the same test now passes."],
    payload: { route: "/releases", api_status: 200, releases: [], before_fix: "spinner", after_fix: "empty state" },
  },
  offline: {
    peer: docs,
    presence: "Offline",
    gate: ["closed", "Docs agent is offline"],
    steps: [
      { from: "left", type: "request", text: "Add a release note: the release list shows an empty state when there are no releases.", held: true },
      { ask: "1 message queued for Docs agent", yes: "Reconnect docs agent", allowed: "Docs agent reconnected", deliver: true },
      { side: "right", label: "Edit", text: "Added the empty-state fix to the release notes." },
      { from: "right", type: "ack", text: "Handled. The release notes are updated." },
    ],
    result: ["Delivered after reconnect", "The message waited in the queue until the docs agent came back and acknowledged it."],
    payload: { recipient: "docs", delivery: ["queued", "delivered", "acknowledged"] },
  },
};

const order = Object.keys(scenes);
const maxRows = 5;
const stage = $("#workspace");
const body = $(".stage-body", stage);
const gate = $(".gate", stage);
const gateState = $("#gate-state");
const yes = $("#gate-yes");
const no = $("#gate-no");
const packet = $(".packet", stage);
const live = $("#stage-live");
const artifact = $("#artifact");
const playback = $("#playback");
const panes = { left: $("#pane-left"), right: $("#pane-right") };

let current = 0;
let mode = reducedMotion.matches ? "paused" : "auto"; // auto | manual | paused
let started = false;
let finished = false;
let inView = false;
let beat; // the one pending wait: { left, resolve, timer, due }
let answer; // resolves the open gate question
let flight;
let queued;

const nameOf = (side) => $("h3", panes[side]).textContent;
const other = (side) => (side === "left" ? "right" : "left");

function sync() {
  const reading = artifact.open || (answer && gate.matches(":hover, :focus-within"));
  const running = !document.hidden && mode !== "paused" && (mode === "manual" || (inView && !reading));
  stage.toggleAttribute("data-running", running);
  if (flight) running ? flight.play() : flight.pause();
  if (!beat) return;
  if (running && !beat.timer) {
    beat.due = performance.now() + beat.left;
    beat.timer = setTimeout(() => {
      const { resolve } = beat;
      beat = undefined;
      resolve();
    }, beat.left);
  } else if (!running && beat.timer) {
    clearTimeout(beat.timer);
    beat.timer = undefined;
    beat.left = Math.max(0, beat.due - performance.now());
  }
}

function wait(ms) {
  return new Promise((resolve) => {
    beat = { left: reducedMotion.matches ? Math.min(ms, 250) : ms, resolve };
    sync();
  });
}

// A cancelled wait or question is never resolved, so the scene awaiting it simply stops there.
function cancel() {
  clearTimeout(beat?.timer);
  beat = undefined;
  answer = undefined;
  queued = undefined;
  flight?.cancel();
  flight = undefined;
  packet.hidden = true;
  Object.values(panes).forEach((pane) => { $(".typing", pane).textContent = ""; });
}

function setMode(next) {
  mode = next;
  playback.textContent = mode === "auto" ? "Pause" : "Play tour";
  sync();
}

function setGate(state, text) {
  gate.dataset.state = state;
  gateState.textContent = text;
}

function setPresence(text) {
  const badge = $(".presence", panes.right);
  badge.textContent = text;
  badge.dataset.presence = text.toLowerCase();
}

function addRow(side, label, type, text, stream) {
  const row = document.createElement("li");
  const inner = document.createElement("div");
  const meta = document.createElement("p");
  const content = document.createElement("p");
  meta.className = "row-meta";
  meta.textContent = `${label} `;
  if (type) {
    const tag = document.createElement("code");
    tag.textContent = type;
    meta.append(tag);
  }
  if (stream) {
    content.className = "stream";
    text.split(" ").forEach((word, index) => {
      const span = document.createElement("span");
      span.style.setProperty("--i", index);
      span.textContent = word;
      content.append(span, " ");
    });
  } else {
    content.textContent = text;
  }
  inner.append(meta, content);
  row.append(inner);
  const log = $(".log", panes[side]);
  log.append(row);
  while (log.childElementCount > maxRows) log.firstElementChild.remove();
  if (mode === "manual") live.textContent = `${nameOf(side)}. ${label}: ${text}`;
}

async function compose(side, label, type, text) {
  const typing = $(".typing", panes[side]);
  typing.textContent = `${nameOf(side)} is typing`;
  await wait(750);
  typing.textContent = "";
  addRow(side, label, type, text, true);
  await wait(text.split(" ").length * 45 + 350);
}

// Moves the packet between the facing edges of the windows; the layout may be a row or a column.
async function fly(from, to) {
  if (reducedMotion.matches) return;
  const box = body.getBoundingClientRect();
  const card = $(".gate-card", gate).getBoundingClientRect();
  const stacked = panes.right.getBoundingClientRect().top >= card.bottom;
  const point = (place) => {
    const middle = { x: card.left + card.width / 2, y: card.top + card.height / 2 };
    if (place !== "gate") {
      const rect = panes[place].getBoundingClientRect();
      const near = place === "left";
      if (stacked) middle.y = near ? rect.bottom : rect.top;
      else middle.x = near ? rect.right : rect.left;
    }
    return `translate(${middle.x - box.left}px, ${middle.y - box.top}px) translate(-50%, -50%)`;
  };
  packet.hidden = false;
  flight = packet.animate({ transform: [point(from), point(to)] }, { duration: 520, easing: "cubic-bezier(0.65, 0, 0.35, 1)", fill: "both" });
  await wait(520);
  flight.cancel();
  flight = undefined;
  packet.hidden = true;
}

async function deliver(from, type, text) {
  await fly("gate", other(from));
  addRow(other(from), `From ${nameOf(from)}`, type, text);
  await wait(500);
}

async function ask(step) {
  const { peer } = scenes[order[current]];
  if (!step.deliver) {
    addRow("right", "Access request", "", "Asked to join Release workspace.");
    await fly("right", "gate");
  }
  setGate("asking", step.ask);
  if (mode === "manual") live.textContent = step.ask;
  yes.textContent = step.yes;
  yes.hidden = false;
  no.hidden = !step.no;

  const choice = await new Promise((resolve) => {
    answer = resolve;
    armAutoAnswer();
  });
  hideQuestion();

  if (choice === "no") {
    setGate("closed", `You rejected ${peer.name}`);
    showResult("Release check paused", `${peer.name} stayed outside the workspace, so the frontend agent still has no contract to check against.`);
    offerReplay("Ask again");
    return false;
  }
  setGate("open", step.allowed);
  setPresence("Online");
  await wait(650);
  if (step.deliver) await deliver(...queued);
  return true;
}

// The tour answers for you after a pause. Hovering or focusing the gate stops that clock.
function armAutoAnswer() {
  if (mode === "manual") return;
  wait(3000).then(async () => {
    yes.dataset.pressed = "";
    await wait(220);
    answer?.("yes");
  });
}

function hideQuestion() {
  const hadFocus = gate.contains(document.activeElement);
  answer = undefined;
  delete yes.dataset.pressed;
  yes.hidden = true;
  no.hidden = true;
  if (hadFocus) gateState.focus({ preventScroll: true });
}

function reply(choice) {
  if (finished) {
    play(current, "manual");
    return;
  }
  if (!answer) return;
  clearTimeout(beat?.timer);
  beat = undefined;
  if (choice === "no" || mode === "paused") setMode("manual");
  answer(choice);
}

function offerReplay(label) {
  finished = true;
  yes.textContent = label;
  yes.hidden = false;
}

function showResult(title, text, payload) {
  $("#result-title").textContent = title;
  $("#result-text").textContent = text;
  artifact.hidden = !payload;
  if (payload) $("code", artifact).textContent = JSON.stringify(payload, null, 2);
  if (mode === "manual") live.textContent = `${title}. ${text}`;
}

function setPeer({ name, tool, icon, ink }) {
  const pane = panes.right;
  if (started && $("h3", pane).textContent === name) return;
  const image = $("header img", pane);
  image.src = icon;
  image.classList.toggle("ink", Boolean(ink));
  $("h3", pane).textContent = name;
  $("header div span", pane).textContent = tool;
  $(".log", pane).replaceChildren();
  if (!reducedMotion.matches) pane.animate({ opacity: [0, 1], translate: ["0 8px", "0 0"] }, { duration: 420, easing: "cubic-bezier(0.23, 1, 0.32, 1)" });
}

async function play(index, nextMode, keep = false) {
  cancel();
  hideQuestion();
  current = index;
  finished = false;
  const scene = scenes[order[index]];
  setPeer(scene.peer);
  if (!keep) stage.querySelectorAll(".log").forEach((log) => log.replaceChildren());
  started = true;
  setPresence(scene.presence);
  setGate(...scene.gate);
  artifact.open = false;
  showResult("Handoff in progress", "The outcome lands here when the agents finish.");
  document.querySelectorAll("[data-scene]").forEach((button) => {
    button.setAttribute("aria-pressed", String(button.dataset.scene === order[index]));
  });
  setMode(nextMode);

  for (const step of scene.steps) {
    if (step.task) {
      addRow("left", "Task from you", "", step.task);
      await wait(1100);
    } else if (step.ask) {
      if (!await ask(step)) return;
    } else if (step.side) {
      await compose(step.side, step.label, "", step.text);
    } else {
      await compose(step.from, `To ${nameOf(other(step.from))}`, step.type, step.text);
      await fly(step.from, "gate");
      if (step.held) queued = [step.from, step.type, step.text];
      else await deliver(step.from, step.type, step.text);
    }
  }
  showResult(...scene.result, scene.payload);
  if (mode === "manual") {
    offerReplay("Replay");
    return;
  }
  await wait(4500);
  play((index + 1) % order.length, "auto", true);
}

document.querySelectorAll("[data-scene]").forEach((button) => {
  button.addEventListener("click", () => play(order.indexOf(button.dataset.scene), "manual"));
});
yes.addEventListener("click", () => reply("yes"));
no.addEventListener("click", () => reply("no"));
playback.addEventListener("click", () => {
  if (mode === "auto") {
    setMode("paused");
  } else if (!started) {
    play(0, "auto");
  } else if (finished) {
    play((current + 1) % order.length, "auto", true);
  } else {
    const wasManual = mode === "manual";
    artifact.open = false;
    setMode("auto");
    if (wasManual && answer) armAutoAnswer();
  }
});
["pointerenter", "pointerleave", "focusin"].forEach((type) => gate.addEventListener(type, sync));
gate.addEventListener("focusout", () => queueMicrotask(sync));
artifact.addEventListener("toggle", sync);
document.addEventListener("visibilitychange", sync);
reducedMotion.addEventListener("change", () => {
  if (reducedMotion.matches && mode === "auto") setMode("paused");
});

$(".stage-controls", stage).hidden = false;
setMode(mode);
new IntersectionObserver(([entry]) => {
  inView = entry.isIntersecting;
  if (inView && !started && mode === "auto") play(0, "auto");
  sync();
}, { threshold: 0.15 }).observe(stage);
