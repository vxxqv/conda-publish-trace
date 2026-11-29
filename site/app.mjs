import historical from "./historical-case.mjs";

const MAX_BYTES = 1024 * 1024;
const targetKeys = ["channel", "package", "version", "subdir", "filename", "label"];
const component = /^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$/;
const version = /^[A-Za-z0-9][A-Za-z0-9_.+!-]{0,127}$/;
const subdir = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
const archive = /^[A-Za-z0-9_][A-Za-z0-9_.]{0,127}\.(?:conda|tar\.bz2)$/;
const digest = /^[a-f0-9]{64}$/;
const timestamp = /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?Z$/;
const stageText = ["url", "detail", "snapshot", "cacheStatus"];
const stagePatterns = { observedAt: timestamp, uploadedAt: timestamp, sha256: digest, snapshotSHA256: digest };
const stageKeys = ["status", "httpStatus", "cacheAgeSeconds", "labels", ...stageText, ...Object.keys(stagePatterns)];
const statuses = {
  observed: "Observed",
  not_seen: "Not seen",
  unavailable: "Unavailable",
  unchecked: "Unchecked",
};
const stageSources = {
  registry: ["Registry record", "Anaconda.org metadata for this build file."],
  channel: ["Canonical channel", "The download endpoint without a label."],
  labelChannel: ["Label channel", "The download endpoint under the requested label."],
  index: ["Local index snapshot", "A filename lookup in one local repodata snapshot."],
};
const target = {
  channel: "example-channel",
  package: "matrix-audit",
  version: "0.4.1",
  subdir: "linux-64",
  filename: "matrix-audit-0.4.1-py313_0.conda",
};
const observedAt = "2026-11-29T10:14:20Z";
const channelBase = "https://conda.anaconda.org/example-channel";
const archivePath = "/linux-64/" + target.filename;
const registryUrl = "https://api.anaconda.org/dist/example-channel/matrix-audit/0.4.1" + archivePath;
const registryRecord = {
  status: "observed",
  url: registryUrl,
  httpStatus: 200,
  observedAt,
  detail: "A file record matched the requested platform and filename.",
  labels: ["main"],
  uploadedAt: "2026-11-29T10:09:07Z",
};
const examples = {
  historical,
  registry: {
    schemaVersion: 1,
    target,
    registry: registryRecord,
    channel: {
      status: "not_seen",
      url: channelBase + archivePath,
      httpStatus: 404,
      observedAt: "2026-11-29T10:14:21Z",
      detail: "The canonical package endpoint returned HTTP 404.",
    },
    index: {
      status: "not_seen",
      snapshot: "repodata.json",
      detail: "The filename did not appear in this local copy.",
    },
  },
  ready: {
    schemaVersion: 1,
    target: { ...target, label: "preview" },
    registry: {
      ...registryRecord,
      observedAt: "2026-11-29T10:22:00Z",
      labels: ["main", "preview"],
      sha256: "9f1e8b0d62fa95b7a4c6ec6d90381aafb44a3c2119be4957ff6871ca5ea01097",
    },
    channel: {
      status: "observed",
      url: channelBase + archivePath,
      httpStatus: 200,
      observedAt: "2026-11-29T10:22:02Z",
      detail: "The canonical package endpoint returned HTTP 200 to HEAD.",
    },
    labelChannel: {
      status: "observed",
      url: channelBase + "/label/preview" + archivePath,
      httpStatus: 200,
      observedAt: "2026-11-29T10:22:03Z",
      detail: "The package endpoint under the preview label returned HTTP 200 to HEAD.",
    },
    index: {
      status: "observed",
      snapshot: "repodata.json",
      detail: "The filename appeared in the packages.conda section of this snapshot.",
    },
  },
};

const id = (value) => document.getElementById(value);
const exampleButtons = [...document.querySelectorAll("[data-example]")];
const pasteForm = id("paste-form");
const pasteToggle = id("paste-toggle");
const jsonInput = id("json-input");
const fileInput = id("file-input");
const historicalProvenance = `Historical capture · ${id("capture-date").textContent}`;
const encoder = new TextEncoder();
let inputRevision = 0;
let shown = null;
let comparing = false;

function isRecord(value) {
  return value !== null && typeof value === "object" && !Array.isArray(value);
}

function checkKeys(record, keys, name) {
  if (Object.keys(record).some((key) => !keys.includes(key))) {
    throw new Error(`${name} has unrecognized fields for schema version 1.`);
  }
}

function checkTarget(target) {
  if (!isRecord(target)
    || targetKeys.slice(0, -1).some((key) => typeof target[key] !== "string")) {
    throw new Error("The receipt target is missing required build information.");
  }
  checkKeys(target, targetKeys, "The target");
  const prefix = `${target.package}-${target.version}-`;
  if (!component.test(target.channel) || !component.test(target.package) || !version.test(target.version)
    || !subdir.test(target.subdir) || target.subdir.length > 128
    || !target.filename.startsWith(prefix) || !archive.test(target.filename.slice(prefix.length))) {
    throw new Error("The target identifiers or archive filename do not match a Conda build.");
  }
  if (target.label !== undefined && (typeof target.label !== "string" || !component.test(target.label))) {
    throw new Error("The requested label is invalid.");
  }
}

function checkStage(stage, name) {
  if (!isRecord(stage) || typeof stage.status !== "string" || !Object.hasOwn(statuses, stage.status)) {
    throw new Error(`The receipt has a missing or invalid status for ${name}.`);
  }
  checkKeys(stage, stageKeys, `The ${name}`);
  for (const field of stageText) {
    if (stage[field] !== undefined && typeof stage[field] !== "string") {
      throw new Error(`The ${name} has an invalid ${field} field.`);
    }
  }
  for (const [field, pattern] of Object.entries(stagePatterns)) {
    if (stage[field] !== undefined && (typeof stage[field] !== "string" || !pattern.test(stage[field]))) {
      throw new Error(`The ${name} has an invalid ${field} field.`);
    }
  }
  if (stage.httpStatus !== undefined && (!Number.isInteger(stage.httpStatus)
    || stage.httpStatus < 100 || stage.httpStatus > 599)) {
    throw new Error(`The ${name} has an invalid HTTP status.`);
  }
  if (stage.cacheAgeSeconds !== undefined && (!Number.isSafeInteger(stage.cacheAgeSeconds) || stage.cacheAgeSeconds < 0)) {
    throw new Error(`The ${name} has an invalid cache age.`);
  }
  if (stage.labels !== undefined && (!Array.isArray(stage.labels)
    || stage.labels.some((label) => typeof label !== "string" || !component.test(label)))) {
    throw new Error(`The ${name} has invalid labels.`);
  }
}

function readReceipt(input) {
  if (input.length > MAX_BYTES || encoder.encode(input).length > MAX_BYTES) {
    throw new Error("The receipt exceeds 1 MiB. Open the JSON receipt instead of the full index file.");
  }
  if (!input.trim()) throw new Error("Paste a JSON receipt emitted by the CLI.");
  let receipt;
  try {
    receipt = JSON.parse(input.trim());
  } catch {
    throw new Error("This text is not valid JSON. Copy the complete CLI receipt.");
  }
  if (!isRecord(receipt) || receipt.schemaVersion !== 1) {
    throw new Error("This viewer expects a Conda Publish Trace receipt with schemaVersion 1.");
  }
  checkKeys(receipt, ["schemaVersion", "target", ...Object.keys(stageSources)], "The receipt");
  checkTarget(receipt.target);
  if (Boolean(receipt.target.label) !== Object.hasOwn(receipt, "labelChannel")) {
    throw new Error("A label observation is required exactly when the target has a requested label.");
  }
  for (const [key, [name]] of Object.entries(stageSources)) {
    if (key !== "labelChannel" || receipt.target.label) checkStage(receipt[key], name.toLowerCase());
  }
  return receipt;
}

function make(tag, content, className) {
  const element = document.createElement(tag);
  if (content !== undefined) element.textContent = content;
  if (className) element.className = className;
  return element;
}

function addField(list, field, value, timestamp = false) {
  if (value == null || value === "") return;
  const description = make("dd");
  if (timestamp) {
    const time = make("time", value);
    time.dateTime = value;
    description.append(time);
  } else {
    description.textContent = value;
  }
  const group = make("div");
  group.append(make("dt", field), description);
  list.append(group);
}

function stageCard(key, observation) {
  const [title, description] = stageSources[key];
  const card = make("article", undefined, "stage");
  card.dataset.stage = key;
  const about = make("div", undefined, "stage-about");
  about.append(make("h4", title), make("p", description));
  const result = make("div");
  result.append(statusBadge(observation));
  const detail = observation.detail || (key === "index" && observation.status === "unchecked"
    ? "The CLI receipt has no local index observation." : "");
  if (detail) result.append(make("p", detail, "stage-detail"));
  const fields = make("dl", undefined, "stage-fields");
  addField(fields, "Observed at", observation.observedAt, true);
  addField(fields, "HTTP status", observation.httpStatus);
  addField(fields, "Cache headers", cacheHeaders(observation));
  addField(fields, "Endpoint", observation.url);
  addField(fields, "Labels", observation.labels?.join(", "));
  addField(fields, "Uploaded at", observation.uploadedAt, true);
  addField(fields, "Package SHA-256", observation.sha256);
  addField(fields, "Snapshot", observation.snapshot);
  addField(fields, "Snapshot SHA-256", observation.snapshotSHA256);
  card.append(about, result);
  if (fields.children.length) card.append(fields);
  return card;
}

function statusBadge(observation) {
  const status = make("p", statuses[observation.status], "status");
  status.dataset.status = observation.status;
  return status;
}

function cacheHeaders(observation) {
  const parts = [];
  if (observation.cacheStatus) parts.push(`CF-Cache-Status ${observation.cacheStatus}`);
  if (observation.cacheAgeSeconds !== undefined) parts.push(`Age ${observation.cacheAgeSeconds} s`);
  return parts.join(" · ");
}

function comparisonCell(observation) {
  const cell = make("td");
  cell.append(statusBadge(observation));
  if (observation.httpStatus) cell.append(make("span", `HTTP ${observation.httpStatus}`));
  if (observation.observedAt) {
    const time = make("time", observation.observedAt);
    time.dateTime = observation.observedAt;
    cell.append(time);
  }
  const headers = cacheHeaders(observation);
  if (headers) cell.append(make("span", headers));
  if (observation.labels?.length) cell.append(make("span", `Labels ${observation.labels.join(", ")}`));
  if (observation.snapshot) cell.append(make("span", observation.snapshot));
  for (const [label, digest] of [["Package SHA-256", observation.sha256], ["Snapshot SHA-256", observation.snapshotSHA256]]) {
    if (digest) {
      const fields = make("details");
      fields.append(make("summary", label), make("code", digest));
      cell.append(fields);
    }
  }
  return cell;
}

function showComparison(receipt) {
  if (targetKeys.some((key) => shown.target[key] !== receipt.target[key])) {
    throw new Error("The second receipt has a different build or requested label. Open two receipts for the same target.");
  }
  const rows = Object.entries(stageSources).filter(([key]) => shown[key]).map(([key, [title]]) => {
    const row = make("tr");
    const heading = make("th", title);
    heading.scope = "row";
    row.append(heading, comparisonCell(shown[key]), comparisonCell(receipt[key]));
    return row;
  });
  id("comparison-rows").replaceChildren(...rows);
  id("comparison").hidden = false;
  setComparisonInput(false);
  setPaste(false);
  id("comparison-title").focus();
}

function showReceipt(receipt, provenance, example = "", { focus = false } = {}) {
  shown = receipt;
  setComparisonInput(false);
  id("comparison").hidden = true;
  id("empty").hidden = true;
  id("copy-fallback").hidden = true;
  id("copy-text").value = "";
  id("copy-status").textContent = "";
  for (const button of exampleButtons) {
    button.setAttribute("aria-pressed", String(example === button.dataset.example));
  }
  id("provenance").textContent = provenance;
  id("capture-source").hidden = example !== "historical";
  id("receipt-heading").textContent = receipt.target.package;
  id("target-version").textContent = receipt.target.version;
  const targetFields = id("target-fields");
  targetFields.replaceChildren();
  addField(targetFields, "Channel", receipt.target.channel);
  addField(targetFields, "Platform", receipt.target.subdir);
  addField(targetFields, "Requested label", receipt.target.label);
  addField(targetFields, "Filename", receipt.target.filename);

  const cards = Object.keys(stageSources).filter((key) => receipt[key]).map((key) => stageCard(key, receipt[key]));
  id("observations").replaceChildren(...cards);
  id("receipt").hidden = false;
  if (focus) id("receipt-heading").focus();
  else id("announcement").textContent = "Showing " + provenance.toLowerCase() + ".";
}

function acceptReceipt(receipt, provenance) {
  if (comparing) showComparison(receipt);
  else showReceipt(receipt, provenance, "", { focus: true });
}

function setError(message = "", invalidPaste = false) {
  const error = id("input-error");
  if (message) message += shown ? " The previously opened evidence is still shown." : " No receipt was opened.";
  error.textContent = message;
  error.hidden = !message;
  if (invalidPaste) jsonInput.setAttribute("aria-invalid", "true");
  else jsonInput.removeAttribute("aria-invalid");
  jsonInput.setAttribute("aria-describedby", invalidPaste ? "receipt-limit input-error" : "receipt-limit");
}

function setPaste(open) {
  pasteForm.hidden = !open;
  pasteToggle.setAttribute("aria-expanded", String(open));
}

function setComparisonInput(open) {
  comparing = open;
  id("compare-prompt").hidden = !open;
  id("start-compare").setAttribute("aria-expanded", String(open));
  id("import-title").textContent = open ? "Second receipt" : "Your receipt";
}

id("start-compare").addEventListener("click", () => {
  inputRevision += 1;
  setError();
  setPaste(false);
  jsonInput.value = "";
  setComparisonInput(true);
  pasteToggle.focus();
});

id("cancel-compare").addEventListener("click", () => {
  inputRevision += 1;
  setError();
  setPaste(false);
  setComparisonInput(false);
  id("start-compare").focus();
});

id("dismiss-comparison").addEventListener("click", () => {
  id("comparison").hidden = true;
  id("comparison-rows").replaceChildren();
  id("start-compare").focus();
});

id("copy-receipt").addEventListener("click", async () => {
  const receipt = shown;
  const json = JSON.stringify(receipt, null, 2) + "\n";
  id("copy-status").textContent = "";
  try {
    await navigator.clipboard.writeText(json);
    if (receipt === shown) {
      id("copy-fallback").hidden = true;
      id("copy-status").textContent = "Receipt JSON copied.";
    }
  } catch {
    if (receipt !== shown) return;
    const copyText = id("copy-text");
    id("copy-fallback").hidden = false;
    copyText.value = json;
    copyText.focus();
    copyText.select();
  }
});

for (const button of exampleButtons) {
  button.addEventListener("click", () => {
    inputRevision += 1;
    const name = button.dataset.example;
    setError();
    setPaste(false);
    const provenance = name === "historical" ? historicalProvenance
      : `Synthetic example · ${button.textContent}`;
    showReceipt(examples[name], provenance, name);
  });
}

pasteToggle.addEventListener("click", () => {
  setError();
  const open = pasteForm.hidden;
  setPaste(open);
  if (open) jsonInput.focus();
});

jsonInput.addEventListener("input", () => {
  inputRevision += 1;
  setError();
});

pasteForm.addEventListener("submit", (event) => {
  event.preventDefault();
  inputRevision += 1;
  setError();
  try {
    acceptReceipt(readReceipt(jsonInput.value), "Pasted receipt");
  } catch (error) {
    setError(error.message, true);
    jsonInput.focus();
  }
});

id("open-file").addEventListener("click", () => fileInput.click());
fileInput.addEventListener("change", async () => {
  const file = fileInput.files[0];
  fileInput.value = "";
  if (!file) return;
  const revision = ++inputRevision;
  setError();
  if (file.size > MAX_BYTES) {
    setError("The file exceeds 1 MiB. Open the JSON receipt instead of the full index file.");
    return;
  }
  let contents;
  try {
    contents = new TextDecoder("utf-8", { fatal: true }).decode(await file.arrayBuffer());
  } catch {
    if (revision === inputRevision) setError("The file could not be read as UTF-8 JSON.");
    return;
  }
  if (revision !== inputRevision) return;
  try {
    const receipt = readReceipt(contents);
    acceptReceipt(receipt, "Local file receipt");
    setPaste(false);
  } catch (error) {
    setError(error.message);
  }
});

if (location.hash === "#table-contract-check") {
  showReceipt(historical, historicalProvenance, "historical", { focus: true });
}
