const copyButton = document.querySelector("#copy-config");
const config = document.querySelector("#mcp-config");
const copyStatus = document.querySelector("#copy-status");

copyButton.hidden = false;
let copyTimer;
copyButton.addEventListener("click", async () => {
  clearTimeout(copyTimer);
  try {
    await navigator.clipboard.writeText(config.textContent);
    copyStatus.textContent = "Copied";
  } catch {
    const range = document.createRange();
    range.selectNodeContents(config);
    const selection = window.getSelection();
    selection.removeAllRanges();
    selection.addRange(range);
    copyStatus.textContent = "JSON selected for copying";
  }
  copyTimer = setTimeout(() => {
    copyStatus.textContent = "";
  }, 2400);
});

const handoffs = {
  contract: {
    title: "Check the API contract",
    description: "The frontend agent needs the API contract to verify the release list.",
    peer: { name: "API agent", initials: "API", client: "Claude Code" },
    task: "Check whether the release list can ship against GET /v1/releases.",
    start: "Start release check",
    before: [
      [480, "Frontend agent", "Finding", "The UI expects releasedAt. I need the API contract to verify it."],
      [350, "API agent", "Access request", "Requested access to the release workspace."],
    ],
    gate: {
      type: "approval",
      status: "Approval needed",
      action: "Approve API agent",
      event: ["Workspace owner", "Decision", "Approved the API agent’s request."],
    },
    after: [
      [240, "Frontend agent to API agent", "Request", "Which date field does GET /v1/releases return? What happens when there are no releases?"],
      [780, "API agent to Frontend agent", "Reply", "Use published_at. When there are no releases, the endpoint returns an empty array."],
      [430, "Frontend agent", "Finding", "The UI expects releasedAt, but the API sends published_at."],
    ],
    result: {
      title: "Two changes before release",
      description: "Read published_at in the date column and show the empty state when the API returns [].",
      artifact: "Inspect the API contract",
      payload: { endpoint: "GET /v1/releases", item_fields: ["id", "version", "published_at"], empty_response: [] },
    },
  },
  test: {
    title: "Reproduce the spinner",
    description: "QA uses the API contract to test an empty release list.",
    peer: { name: "QA agent", initials: "QA", client: "Codex" },
    task: "Use the API contract to test the release page with zero releases.",
    start: "Start test handoff",
    before: [],
    after: [
      [450, "QA agent to Frontend agent", "Structured context", "GET /v1/releases returned 200 with an empty array. Expected the empty state. Observed a loading spinner."],
      [720, "Frontend agent to QA agent", "Reply", "I reproduced it with your fixture. The UI treats an empty result as if it were still loading."],
      [450, "QA agent", "Regression case", "I’ll check that a completed request with zero releases renders the empty state."],
      [1050, "QA agent to Frontend agent", "Passed", "I reran the fixture after your fix. The empty state renders and the spinner is gone."],
    ],
    result: {
      title: "Empty-state regression passes",
      description: "QA verified the fix. The frontend agent can hand off the change for the release notes.",
      artifact: "Inspect the test evidence",
      payload: { route: "/releases", api_status: 200, releases: [], before_fix: "Loading spinner", after_fix: "Empty state" },
    },
  },
  offline: {
    title: "Send the release notes",
    description: "QA verified the fix. The docs agent is offline when the handoff arrives.",
    peer: { name: "Docs agent", initials: "DOC", client: "Claude Code" },
    task: "Hand off the release notes for the empty-state change to the docs agent.",
    start: "Queue the handoff",
    before: [
      [420, "Frontend agent to Docs agent", "Handoff", "Add a release note: the release list now shows an empty state when there are no releases."],
      [420, "Telegent", "Queued", "The docs agent is offline. The message is queued for delivery."],
    ],
    gate: {
      type: "reconnect",
      status: "Queued until the docs agent reconnects",
      action: "Simulate reconnect",
      event: ["Workspace", "Presence", "The docs agent reconnected."],
    },
    after: [
      [380, "Telegent", "Delivered", "Delivered the queued release note to the docs agent."],
      [690, "Docs agent", "Acknowledged", "The release notes now mention the empty-state fix."],
    ],
    result: {
      title: "Delivered on reconnect",
      description: "The docs agent received and acknowledged the queued message.",
      artifact: "Inspect the delivery receipt",
      payload: { recipient: "Docs agent", delivery: ["queued", "delivered", "acknowledged"] },
    },
  },
};

const workspace = document.querySelector("#workspace");
const playground = workspace.querySelector(".workspace-playground");
const events = playground.querySelector(".playground-events");
const typing = playground.querySelector(".playground-typing");
const typingLabel = typing.querySelector("#playground-typing-label");
const status = playground.querySelector("#playground-state");
const start = playground.querySelector("#playground-start");
const continueHandoff = playground.querySelector("#playground-continue");
const reject = playground.querySelector("#playground-reject");
const empty = playground.querySelector("#playground-empty");
const outcome = playground.querySelector("#playground-outcome");
const nextStep = playground.querySelector("#playground-next-step");
const artifact = playground.querySelector("#playground-artifact");
const artifactLabel = artifact.querySelector("summary");
const artifactCode = artifact.querySelector("code");
const buttons = playground.querySelectorAll("[data-scenario]");
const playback = playground.querySelector("#playground-playback");
const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)");
const scenes = Object.keys(handoffs);
const maxActivityEntries = 6;
let sceneIndex = 0;
let selected = handoffs[scenes[sceneIndex]];
let stage = "ready";
let mode = reducedMotion.matches ? "manual" : "auto";
let inView = false;
let pending;
let timer;
let dueAt;

function syncPlayback() {
  if (!pending) return;
  const reading = artifact.open || document.activeElement?.closest(".playground-events, .playground-actions, #playground-artifact");
  const allowed = !document.hidden && mode !== "paused" && (
    mode === "manual" ? !pending.autoOnly : inView && !reading
  );
  if (!typing.hidden) typing.dataset.playing = String(allowed);
  if (!allowed && timer !== undefined) {
    clearTimeout(timer);
    timer = undefined;
    pending.delay = Math.max(0, dueAt - performance.now());
  }
  if (!allowed || timer !== undefined) return;

  dueAt = performance.now() + pending.delay;
  timer = setTimeout(() => {
    const { run } = pending;
    timer = undefined;
    pending = undefined;
    run();
  }, pending.delay);
}

function cancelBeat() {
  clearTimeout(timer);
  timer = undefined;
  pending = undefined;
}

function scheduleBeat(run, delay, autoOnly = false) {
  cancelBeat();
  pending = { run, delay, autoOnly };
  syncPlayback();
}

function setMode(next) {
  mode = next;
  playback.textContent = mode === "auto" ? "Pause tour" : "Play tour";
  events.setAttribute("aria-live", mode === "auto" ? "off" : "polite");
  status.setAttribute("aria-live", mode === "auto" ? "off" : "polite");
  syncPlayback();
}

function addActivity(actor, kind, text) {
  const row = document.createElement("li");
  const heading = document.createElement("div");
  const name = document.createElement("strong");
  const label = document.createElement("span");
  const content = document.createElement("p");
  heading.className = "playground-event-heading";
  label.className = "playground-event-label";
  name.textContent = actor;
  content.textContent = text;
  label.textContent = kind;
  heading.append(name, label);
  row.append(heading, content);
  events.append(row);
  if (events.childElementCount > maxActivityEntries) events.firstElementChild.remove();
  events.scrollTo({ top: events.scrollHeight, behavior: reducedMotion.matches ? "auto" : "smooth" });
}

function playSteps(steps, done, index = 0) {
  if (index === steps.length) {
    done();
    return;
  }
  const [delay, actor, kind, text] = steps[index];
  const speaker = actor.split(" to ")[0];
  if (!reducedMotion.matches && speaker.endsWith(" agent") && kind !== "Access request") {
    typingLabel.textContent = `${speaker} is typing`;
    typing.hidden = false;
  }
  const pause = mode === "auto" ? delay + 520 : reducedMotion.matches ? 0 : delay;
  scheduleBeat(() => {
    typing.hidden = true;
    addActivity(actor, kind, text);
    playSteps(steps, done, index + 1);
  }, pause);
}

function showResult({ title, description, artifact: label, payload }) {
  stage = "complete";
  outcome.textContent = title;
  nextStep.textContent = description;
  artifact.hidden = !payload;
  if (payload) {
    artifactLabel.textContent = label;
    artifactCode.textContent = JSON.stringify(payload, null, 2);
  }
  status.textContent = title;
  status.dataset.state = payload ? "complete" : "waiting";
  if (document.activeElement === start) status.focus({ preventScroll: true });
  if (payload) {
    start.hidden = true;
    const nextScene = (sceneIndex + 1) % scenes.length;
    scheduleBeat(() => selectScene(nextScene, { keepActivity: true }), 5500, true);
    return;
  }
  // Reject / incomplete path: keep a clear retry control in manual mode.
  start.hidden = false;
  start.removeAttribute("aria-disabled");
  start.textContent = "Try again";
}

function finishHandoff() {
  stage = "running";
  status.textContent = "Agents are exchanging context";
  nextStep.textContent = "The result will appear when the agents finish.";
  playSteps(selected.after, () => showResult(selected.result));
}

function showGate() {
  stage = "waiting";
  status.textContent = selected.gate.status;
  nextStep.textContent = selected.gate.type === "approval"
    ? "The API agent needs approval to join this workspace."
    : "Delivery resumes when the docs agent reconnects.";
  continueHandoff.textContent = selected.gate.action;
  continueHandoff.hidden = false;
  reject.hidden = selected.gate.type !== "approval";
  if (document.activeElement === start) continueHandoff.focus({ preventScroll: true });
  start.hidden = true;
  scheduleBeat(resolveGate, 2600, true);
}

function hideGate() {
  if ([continueHandoff, reject].includes(document.activeElement)) status.focus({ preventScroll: true });
  continueHandoff.hidden = true;
  reject.hidden = true;
}

function beginHandoff() {
  if (stage !== "ready") return;
  stage = "running";
  start.setAttribute("aria-disabled", "true");
  start.textContent = "Handoff in progress…";
  status.textContent = "Handoff started";
  nextStep.textContent = "The result will appear when the agents finish.";
  empty.hidden = true;
  events.hidden = false;
  addActivity("Workspace owner", "Task", selected.task);
  playSteps(selected.before, selected.gate ? showGate : finishHandoff);
}

function resolveGate() {
  if (stage !== "waiting") return;
  addActivity(...selected.gate.event);
  finishHandoff();
  hideGate();
}

start.addEventListener("click", () => {
  if (stage === "complete" && start.textContent === "Try again") {
    setMode("manual");
    resetHandoff({ autoStart: false });
    beginHandoff();
    return;
  }
  if (stage !== "ready") return;
  setMode("manual");
  beginHandoff();
});

continueHandoff.addEventListener("click", () => {
  if (stage !== "waiting") return;
  setMode("manual");
  resolveGate();
});

reject.addEventListener("click", () => {
  if (stage !== "waiting" || selected.gate.type !== "approval") return;
  setMode("manual");
  addActivity("Workspace owner", "Decision", "Rejected the access request. The API agent stayed outside the workspace.");
  showResult({
    title: "Release check paused",
    description: "The frontend agent still needs the API contract to verify the release list.",
  });
  hideGate();
});

function resetHandoff({ keepActivity = false, autoStart = true } = {}) {
  cancelBeat();
  typing.hidden = true;
  stage = "ready";
  start.hidden = false;
  start.removeAttribute("aria-disabled");
  start.textContent = selected.start;
  continueHandoff.hidden = true;
  reject.hidden = true;
  if (!keepActivity) events.replaceChildren();
  events.hidden = events.childElementCount === 0;
  empty.hidden = !events.hidden;
  outcome.textContent = "Handoff result";
  nextStep.textContent = "Start the handoff to see the result here.";
  artifact.hidden = true;
  artifact.open = false;
  status.textContent = "Ready to start";
  status.dataset.state = "waiting";
  if (autoStart) scheduleBeat(beginHandoff, 1150, true);
}

function selectScene(index, options) {
  sceneIndex = index;
  const key = scenes[index];
  selected = handoffs[key];
  buttons.forEach((option) => option.setAttribute("aria-pressed", String(option.dataset.scenario === key)));
  playground.querySelector("#playground-title").textContent = selected.title;
  playground.querySelector("#playground-description").textContent = selected.description;
  playground.querySelector("#playground-task").textContent = "“" + selected.task + "”";
  playground.querySelector("#playground-peer").textContent = selected.peer.name;
  playground.querySelector("#playground-peer-client").textContent = selected.peer.client;
  playground.querySelector("#playground-peer-avatar").textContent = selected.peer.initials;
  resetHandoff(options);
}

buttons.forEach((button) => {
  button.addEventListener("click", () => {
    setMode("manual");
    selectScene(scenes.indexOf(button.dataset.scenario));
  });
});
playground.querySelector("#playground-reset").addEventListener("click", () => {
  setMode("manual");
  resetHandoff();
});
playback.addEventListener("click", () => {
  if (mode === "auto") {
    setMode("paused");
  } else {
    artifact.open = false;
    setMode("auto");
  }
});
artifact.addEventListener("toggle", syncPlayback);
playground.addEventListener("focusin", syncPlayback);
playground.addEventListener("focusout", () => queueMicrotask(syncPlayback));
document.addEventListener("visibilitychange", syncPlayback);
reducedMotion.addEventListener("change", () => {
  if (reducedMotion.matches && mode === "auto") setMode("paused");
});

setMode(mode);
selectScene(0);
playground.hidden = false;
workspace.querySelector("picture").hidden = true;
workspace.querySelector("figcaption").hidden = true;
new IntersectionObserver(([entry]) => {
  inView = entry.isIntersecting;
  syncPlayback();
}, { threshold: 0.15 }).observe(playground);
