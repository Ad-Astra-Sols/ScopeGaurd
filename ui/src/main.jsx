import React, { useState as state, useEffect as effect } from "react";
import { createRoot } from "react-dom/client";
import { MarkGithubIcon as GitHub } from "@primer/octicons-react";
import {
  ShieldCheck,
  LayoutDashboard,
  Blocks,
  Workflow,
  Radio,
  Settings2,
  LogOut,
  ChevronRight,
  LockKeyhole,
  ArrowUpRight,
  UploadCloud,
  KeyRound,
  Check,
  ScanLine,
  ChevronDown,
  Search,
  X,
  Plus,
  Download,
  RefreshCw,
  BookOpen,
  CalendarClock,
  ArrowRight,
  PanelLeft,
  Copy,
  Link2,
  Server,
  TriangleAlert,
  Shield,
  Eye,
  UserRound,
} from "lucide-react";
import "@fontsource-variable/inter/index.css";
import "./style.css";
const pages = {
  overview: ["Overview", LayoutDashboard],
  inventory: ["Apps & tokens", Blocks],
  actions: ["GitHub Actions", Workflow],
  drift: ["Drift feed", Radio],
  settings: ["Settings", Settings2],
};
const date = (x) => (x ? new Date(x).toLocaleString() : "—");
const today = () => new Date().toISOString().slice(0, 10);
async function api(path, body) {
  const r = await fetch(
    "/api/" + path,
    body === undefined
      ? {}
      : {
          method: "POST",
          headers: { "Content-Type": "application/json", "X-Audit": "1" },
          body: JSON.stringify(body),
        },
  );
  if (r.status === 401) {
    return null;
  }
  if (!r.ok) throw Error(await r.text());
  return r.json();
}
const Brand = () => (
  <div className="brand">
    <span>
      <ShieldCheck size={24} />
    </span>
    ScopeGaurd
  </div>
);
function Art() {
  return (
    <div className="art" aria-hidden>
      <svg viewBox="0 0 300 108">
        <defs>
          <pattern
            id="grid"
            width="14"
            height="14"
            patternUnits="userSpaceOnUse"
          >
            <circle cx="7" cy="7" r="1" fill="#303d4d" />
          </pattern>
        </defs>
        <rect width="300" height="108" fill="url(#grid)" />
        <path
          d="M0 32 H44 Q54 32 54 42 V48 Q54 54 64 54 H236 Q246 54 246 64 V68 Q246 78 256 78 H300 M0 78 H38 Q48 78 48 68 V64 Q48 54 58 54 M242 54 Q252 54 252 44 V42 Q252 32 262 32 H300"
          fill="none"
          stroke="#316dca"
          strokeWidth="1.5"
        />
        {[36, 125, 175, 265].map((x, i) => (
          <circle
            key={x}
            cx={x}
            cy={[32, 54, 54, 78][i]}
            r="3.4"
            fill="#58a6ff"
          />
        ))}
      </svg>
      <b>
        <GitHub size={30} />
      </b>
      <i>
        <LockKeyhole size={14} />
      </i>
      <b>
        <ShieldCheck size={33} />
      </b>
    </div>
  );
}
function Login({ run, error }) {
  return (
    <div className="login">
      <section>
        <Brand />
        <Art />
        <h1>Sign in to your workspace</h1>
        <p>Use your local admin password to continue.</p>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            run("login", e.target.password.value);
          }}
        >
          <label>
            Admin password
            <input
              autoFocus
              type="password"
              required
              name="password"
              autoComplete="current-password"
            />
          </label>
          {error && <div className="warning">{error}</div>}
          <button className="primary w-full">
            Sign in <ArrowRight />
          </button>
        </form>
        <small>
          For local installs, find the generated password in{" "}
          <code>data/admin.password</code>.
        </small>
      </section>
    </div>
  );
}
const repo = [
  "administration",
  "actions",
  "contents",
  "secrets",
  "checks",
  "deployments",
  "pull_requests",
  "issues",
];
const org = [
  "organization_administration",
  "organization_personal_access_tokens",
  "organization_personal_access_token_requests",
  "organization_secrets",
];
function Setup({ s, run, busy }) {
  const [id, setID] = state(s.ID),
    [key, setKey] = state(""),
    [file, setFile] = state(""),
    [secret, setSecret] = state(""),
    [hours, setHours] = state(s.Hours || 24),
    [owner, setOwner] = state(""),
    [creating, setCreating] = state(false);
  async function upload(f) {
    if (!f) return;
    setFile(f.name);
    setKey(await f.text());
  }
  async function create(e) {
    e.preventDefault();
    const nonce = await run("manifest", {});
    if (!nonce) return;
    const form = document.createElement("form"),
      input = document.createElement("input");
    form.method = "POST";
    form.action =
      "https://github.com/" +
      (owner ? "organizations/" + encodeURIComponent(owner) + "/" : "") +
      "settings/apps/new?state=" +
      nonce;
    input.name = "manifest";
    input.type = "hidden";
    input.value = JSON.stringify({
      name: "ScopeGaurd-" + nonce.slice(0, 8),
      url: location.origin,
      redirect_url: location.origin + "/callback",
      public: false,
      // GitHub requires a webhook URL whenever hook_attributes is present.
      // Webhooks are opt-in and a tailnet address cannot receive GitHub deliveries.
      default_permissions: Object.fromEntries(
        [...repo, ...(owner ? org : [])].map((p) => [p, "read"]),
      ),
    });
    form.append(input);
    document.body.append(form);
    form.submit();
  }
  const connected = !!s.ID;
  return (
    <>
      <Heading
        title="Settings"
        sub="Manage your GitHub App connection and scan preferences."
      />
      <div className="setup">
        <section className="connection">
          <div className="cardtitle">
            <GitHub size={29} />
            <h2>GitHub App</h2>
            <span
              className={"pill ml-auto " + (connected ? "good" : "waiting")}
            >
              ●　{connected ? "Connected" : "Not connected"}
            </span>
          </div>
          <div className="pad">
            {connected ? (
              <div className="banner">
                <div>
                  <strong>{s.Slug}</strong>
                  <p>
                    {s.Data.Accounts?.join(", ") ||
                      "Install this app on GitHub, then scan again."}
                  </p>
                </div>
                <a
                  href={
                    "https://github.com/apps/" + s.Slug + "/installations/new"
                  }
                  target="_blank"
                >
                  Install app <ArrowUpRight />
                </a>
              </div>
            ) : (
              <div className="banner">
                <div>
                  <strong>Need a GitHub App?</strong>
                  <p>Start with read-only permissions preselected.</p>
                </div>
                <button onClick={() => setCreating(!creating)}>
                  Create app <ArrowUpRight />
                </button>
              </div>
            )}
            {creating && (
              <form onSubmit={create} className="mt-4">
                <label>
                  Organization login (leave blank for personal)
                  <input
                    pattern="[A-Za-z0-9\-]+"
                    value={owner}
                    onChange={(e) => setOwner(e.target.value)}
                    placeholder="octocat-labs"
                  />
                </label>
                <button>
                  Continue to GitHub <ArrowUpRight />
                </button>
              </form>
            )}
            {!connected && (
              <div className="divider">or connect an existing app</div>
            )}
            <form
              onSubmit={async (e) => {
                e.preventDefault();
                if (
                  await run("settings", {
                    ID: id,
                    Key: key,
                    Hours: +hours,
                    Secret: secret,
                  })
                ) {
                  setKey("");
                  setFile("");
                  setSecret("");
                }
              }}
            >
              <label>
                App ID
                <input
                  value={id}
                  onChange={(e) => setID(e.target.value.trim())}
                  required
                  inputMode="numeric"
                  pattern="[0-9]+"
                  placeholder="e.g. 1234567"
                />
              </label>
              <small>
                Find this under General in your GitHub App settings.
              </small>
              <div className="row mt-6 mb-2">
                <strong>Private key</strong>
                <span className="tiny">.pem</span>
              </div>
              <label
                className="upload"
                onDragOver={(e) => e.preventDefault()}
                onDrop={(e) => {
                  e.preventDefault();
                  upload(e.dataTransfer.files[0]);
                }}
              >
                <input
                  key={file}
                  type="file"
                  aria-label="Upload private key"
                  accept=".pem"
                  onChange={(e) => upload(e.target.files[0])}
                />
                <UploadCloud size={24} />
                {file ? (
                  <strong>{file}</strong>
                ) : (
                  <span>
                    <b>Click to upload</b> or drag and drop
                  </span>
                )}
                <small>
                  {s.Fingerprint
                    ? "Stored key · SHA-256 " + s.Fingerprint
                    : "GitHub App private key (.pem)"}
                </small>
              </label>
              <details>
                <summary>
                  Paste private key instead <ChevronDown />
                </summary>
                <textarea
                  aria-label="Private key"
                  autoComplete="off"
                  value={key}
                  onChange={(e) => {
                    setFile("");
                    setKey(e.target.value);
                  }}
                  placeholder="-----BEGIN RSA PRIVATE KEY-----"
                />
              </details>
              <details className="advanced">
                <summary>
                  <CalendarClock /> Scan schedule & webhooks <ChevronDown />
                </summary>
                <label>
                  Scan every (hours)
                  <input
                    type="number"
                    required
                    min="1"
                    max="720"
                    value={hours}
                    onChange={(e) => setHours(e.target.value)}
                  />
                </label>
                <label>
                  Webhook URL
                  <input
                    readOnly
                    value={location.origin + "/webhooks/github"}
                  />
                </label>
                <label>
                  Webhook secret
                  <input
                    type="password"
                    autoComplete="new-password"
                    value={secret}
                    onChange={(e) => setSecret(e.target.value)}
                    placeholder={
                      s.Webhook ? "Saved · enter - to disable" : "Optional"
                    }
                  />
                </label>
                <div className="row">
                  <button
                    type="button"
                    onClick={() =>
                      setSecret(crypto.randomUUID() + crypto.randomUUID())
                    }
                  >
                    Generate
                  </button>
                  <button
                    type="button"
                    disabled={!secret}
                    onClick={() => navigator.clipboard.writeText(secret)}
                  >
                    <Copy /> Copy
                  </button>
                </div>
                <small>
                  Use a public HTTPS endpoint and JSON payloads. Last delivery{" "}
                  {date(s.Data.Delivery)}
                </small>
              </details>
              <div className="foot">
                <span>
                  <LockKeyhole /> Encrypted at rest
                </span>
                <button
                  className="primary"
                  disabled={
                    busy || s.Running || (!key && (!connected || id !== s.ID))
                  }
                >
                  <Link2 />
                  {busy
                    ? "Verifying…"
                    : connected
                      ? "Verify & save"
                      : "Test & connect"}
                </button>
              </div>
            </form>
          </div>
        </section>
        <aside>
          <section className="guide">
            <Art />
            <div className="pad">
              <h2>Connection guide</h2>
              {[
                [
                  "Create a GitHub App",
                  "Use the guided setup or open your developer settings.",
                ],
                [
                  "Add your credentials",
                  "Copy the App ID and generate a private key under General.",
                ],
                [
                  "Install & scan",
                  "Install on your account or organization, then select Scan now. Installations are discovered automatically.",
                ],
              ].map(([title, sub], i) => (
                <div className="step" key={title}>
                  <b>{i + 1}</b>
                  <div>
                    <strong>{title}</strong>
                    <p>{sub}</p>
                  </div>
                </div>
              ))}
              <a target="_blank" href="https://github.com/settings/apps">
                <BookOpen /> GitHub developer settings <ArrowUpRight />
              </a>
            </div>
          </section>
          <section className="pad info">
            <h3>
              <ShieldCheck /> Read-only access
            </h3>
            <p>
              ScopeGaurd reads metadata and workflow files. It cannot change
              repositories or read Actions secret values. Record other personal
              apps manually under Apps & tokens.
            </p>
            <details>
              <summary>
                Required permissions <ChevronDown />
              </summary>
              {[repo, org].map((list, i) => (
                <p key={i}>
                  <strong>{i ? "Organization" : "Repository"}</strong>
                  <br />
                  {list.join(", ").replaceAll("_", " ")} · Read
                </p>
              ))}
            </details>
          </section>
        </aside>
      </div>
    </>
  );
}
function Heading({ title, sub, children }) {
  return (
    <header>
      <div>
        <h1>{title}</h1>
        <p>{sub}</p>
      </div>
      {children}
    </header>
  );
}
const levels = ["Critical", "High", "Medium", "Low"];
const Risk = ({ item }) => (
  <span className={"pill " + item.Risk}>{item.Risk}</span>
);
function Select({ options, value, set, title }) {
  return (
    <select
      aria-label={title}
      value={value}
      onChange={(e) => set(e.target.value)}
    >
      <option value="">{title}</option>
      {options.map((x) => (
        <option key={x}>{x}</option>
      ))}
    </select>
  );
}
function Feed({ rows, run, open, short = false }) {
  const [risk, R] = state(""),
    [account, A] = state(""),
    [status, S] = state("");
  const filtered = rows.filter(
    (e) =>
      (!risk || e.After.Risk === risk) &&
      (!account || account === e.After.Account) &&
      (!status || status === (e.Ack ? "Acknowledged" : "Open")),
  );
  return (
    <section>
      {short ? (
        <h2 className="pad">Recent changes</h2>
      ) : (
        <div className="tools">
          <Select
            title="All severities"
            options={levels}
            value={risk}
            set={R}
          />
          <Select
            title="All accounts"
            options={[...new Set(rows.map((e) => e.After.Account))]}
            value={account}
            set={A}
          />
          <Select
            title="All statuses"
            options={["Open", "Acknowledged"]}
            value={status}
            set={S}
          />
        </div>
      )}
      {filtered.map((e) => (
        <div className="event" key={e.ID}>
          <Risk item={e.After} />
          <div className="grow">
            <button className="link" onClick={() => open(e.After)}>
              {e.After.Name}
            </button>{" "}
            · {e.Change}
            <small>
              {e.After.Account} · {date(e.At)}
            </small>
          </div>
          {e.Ack ? (
            <small>Reviewed</small>
          ) : (
            <button onClick={() => run("update", { Action: "ack", ID: e.ID })}>
              <Check /> Acknowledge
            </button>
          )}
        </div>
      ))}
      {!filtered.length && <Empty text="No changes to show" />}
    </section>
  );
}
function Empty({ text }) {
  return (
    <div className="empty">
      <ScanLine size={30} />
      {text}
    </div>
  );
}
function Overview({ items, events, run, open }) {
  return (
    <>
      <Heading
        title="Overview"
        sub="Access, automation and review activity across your installations."
      />
      <div className="stats">
        {[
          ["Identities", items.filter(identity).length],
          ["High & critical", items.filter((i) => i.Score >= 80).length],
          ["Stale", items.filter((i) => i.Flags?.includes("Stale")).length],
          ["Unreviewed", items.filter((i) => !i.Note.Reviewed).length],
          [
            "Changes · 7d",
            events.filter((e) => Date.now() - Date.parse(e.At) < 604800000)
              .length,
          ],
        ].map(([label, n]) => (
          <section key={label}>
            {label}
            <h1>{n}</h1>
          </section>
        ))}
      </div>
      <section className="pad mb-5">
        <h2>Risk distribution</h2>
        {levels.map((l) => {
          let n = items.filter((i) => i.Risk === l).length;
          return (
            <div className={"bar " + l} key={l}>
              {l}
              <progress max={items.length || 1} value={n} />
              {n}
            </div>
          );
        })}
      </section>
      <Feed rows={events.slice(0, 6)} run={run} open={open} short />
    </>
  );
}
const identity = (i) => !["Actions", "Secret", "Workflow"].includes(i.Kind);
function download(rows, format) {
  let data = JSON.stringify(rows, null, 2);
  if (format === "csv") {
    const fields = [
      "Account",
      "Name",
      "Kind",
      "Scope",
      "Permissions",
      "Repos",
      "Risk",
      "Score",
      "Flags",
      "Last",
      "Source",
      "Updated",
      "Expires",
      "Note",
      "URL",
    ];
    data = [
      fields,
      ...rows.map((i) =>
        fields.map((k) =>
          typeof i[k] === "object" ? JSON.stringify(i[k]) : i[k],
        ),
      ),
    ]
      .map((row) =>
        row
          .map(
            (v) =>
              '"' +
              String(v ?? "")
                .replace(/^[=+@\-\s]/, "'$&")
                .replaceAll('"', '""') +
              '"',
          )
          .join(","),
      )
      .join("\r\n");
  }
  const a = document.createElement("a");
  a.href = URL.createObjectURL(new Blob([data]));
  a.download = "scopegaurd-" + today() + "." + format;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 1000);
}
function Inventory({ items, open, actions }) {
  const [q, Q] = state(""),
    [risk, R] = state(""),
    [kind, K] = state("");
  const rows = items.filter(
    (i) =>
      (!kind || kind === i.Kind) &&
      (!risk || risk === i.Risk) &&
      JSON.stringify(i).toLowerCase().includes(q.toLowerCase()),
  );
  return (
    <>
      <Heading
        title={actions ? "GitHub Actions" : "Apps & tokens"}
        sub={
          actions
            ? "Workflow permissions, dependencies and secret rotation."
            : "Review identities and manually record access GitHub cannot list."
        }
      >
        {!actions && (
          <button className="primary" onClick={() => open({})}>
            <Plus /> Add record
          </button>
        )}
      </Heading>
      <section>
        <div className="tools">
          <div className="search">
            <Search />
            <input
              placeholder="Search inventory"
              value={q}
              onChange={(e) => Q(e.target.value)}
            />
          </div>
          <Select
            title="All types"
            options={[...new Set(items.map((i) => i.Kind))]}
            value={kind}
            set={K}
          />
          <Select title="All risks" options={levels} value={risk} set={R} />
          {["csv", "json"].map((f) => (
            <button key={f} onClick={() => download(rows, f)}>
              <Download />
              {f.toUpperCase()}
            </button>
          ))}
        </div>
        <div className="overflow-auto">
          <table>
            <thead>
              <tr>
                {[
                  "Name",
                  "Scope",
                  "Permissions",
                  "Risk",
                  actions ? "Updated / run" : "Last used",
                  "",
                ].map((x) => (
                  <th key={x}>{x}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((i) => (
                <tr key={i.ID} onClick={() => open(i)}>
                  <td>
                    <button className="link">{i.Name}</button>
                    <small>
                      {i.Account} · {i.Kind} {i.Status}
                    </small>
                  </td>
                  <td>
                    {i.Scope === "all"
                      ? "All repos"
                      : i.Repos?.length
                        ? i.Repos.length + " repos"
                        : i.Scope || "—"}
                  </td>
                  <td>
                    {[...new Set(Object.values(i.Permissions || {}))]
                      .filter(Boolean)
                      .map((p) => (
                        <span className={"pill " + p} key={p}>
                          {p}
                        </span>
                      ))}
                  </td>
                  <td>
                    <Risk item={i} />
                    <small>{i.Flags?.[0]}</small>
                  </td>
                  <td title={i.Source || "None observed"}>
                    {(i.Last || i.Updated)?.slice(0, 10) || "—"}
                    <small>{i.Source}</small>
                  </td>
                  <td>
                    <a
                      aria-label="Open in GitHub"
                      target="_blank"
                      href={i.URL}
                      onClick={(e) => e.stopPropagation()}
                    >
                      <ArrowUpRight />
                    </a>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {!rows.length && <Empty text="No matching records" />}
      </section>
    </>
  );
}
function Drawer({ item: i, close, events, run, s }) {
  const [note, N] = state(i.Note || { Days: 90 });
  const change = (k, v) => N({ ...note, [k]: v });
  return (
    <div className="shade" onClick={close}>
      <section className="drawer" onClick={(e) => e.stopPropagation()}>
        <div className="row justify-between">
          <h2>{i.Name || "Add manual record"}</h2>
          <button aria-label="Close" onClick={close}>
            <X />
          </button>
        </div>
        {i.ID && (
          <>
            <p>
              {i.Account} · {i.Kind} · {i.Status}
            </p>
            <div className="row my-4">
              <Risk item={i} />
              <a href={i.URL} target="_blank">
                Open in GitHub <ArrowUpRight />
              </a>
            </div>
            {i.Flags?.map((x) => (
              <p key={x}>{x}</p>
            ))}
            <h3>Access</h3>
            {Object.entries(i.Permissions || {}).map(([k, v]) => (
              <p key={k}>
                {k} · {v || "Unknown"}
              </p>
            ))}
            <p>
              {i.Scope} {i.Repos?.join(", ")}
            </p>
            <h3>Activity</h3>
            <p>
              First seen · {date(i.First)}
              <br />
              Last used · {date(i.Last)} ({i.Source || "None observed"})<br />
              Updated · {date(i.Updated)}
              <br />
              Expires · {date(i.Expires)}
            </p>
            {s.Data.Activity?.[i.ID]?.map((o, n) => (
              <small key={n}>
                {date(o.At)} · {o.Source}
              </small>
            ))}
          </>
        )}
        <form
          onSubmit={async (e) => {
            e.preventDefault();
            if (
              await run("update", {
                ...Object.fromEntries(new FormData(e.target)),
                ID: i.ID,
                Action: i.ID ? "edit" : "add",
                Note: note,
              })
            )
              close();
          }}
        >
          {!i.ID && (
            <>
              <label>
                Type
                <select name="Kind">
                  <option>OAuth app</option>
                  <option>Classic PAT</option>
                  <option>Personal app</option>
                </select>
              </label>
              <label>
                Account
                <input name="Account" required />
              </label>
              <label>
                Display name only · never enter a token
                <input name="Name" required />
              </label>
            </>
          )}
          <h3>Governance</h3>
          {Object.entries({
            Owner: "Owner or team",
            Reason: "Business justification",
            Days: "Review interval in days (manual records default to 90)",
            Reviewed: "Last reviewed",
            Exemption: "Exemption reason",
            Until: "Exemption ends",
          }).map(([k, v]) => (
            <label key={k}>
              {v}
              <input
                type={
                  k === "Days"
                    ? "number"
                    : ["Until", "Reviewed"].includes(k)
                      ? "date"
                      : "text"
                }
                min={k === "Days" ? 0 : undefined}
                max={
                  k === "Days" ? 3650 : k === "Reviewed" ? today() : undefined
                }
                value={note[k] ?? ""}
                onChange={(e) =>
                  change(k, k === "Days" ? +e.target.value : e.target.value)
                }
              />
            </label>
          ))}
          <div className="tools">
            <button className="primary">Save record</button>
            <button type="button" onClick={() => change("Reviewed", today())}>
              Reviewed today
            </button>
            {i.Source === "Manual" && (
              <button
                type="button"
                onClick={async () => {
                  if (
                    confirm("Remove this record?") &&
                    (await run("update", { ID: i.ID, Action: "remove" }))
                  )
                    close();
                }}
              >
                Remove
              </button>
            )}
          </div>
        </form>
        {i.ID && (
          <>
            <h3>Drift history</h3>
            {events
              .filter((e) => e.After.ID === i.ID)
              .map((e) => (
                <p key={e.ID}>
                  {date(e.At)} · {e.Change}
                </p>
              ))}
          </>
        )}
      </section>
    </div>
  );
}
function App() {
  const [s, set] = state(),
    [page, go] = state(location.hash.slice(1)),
    [error, E] = state(""),
    [busy, B] = state(false),
    [drawer, open] = state(),
    [menu, M] = state(false);
  async function reload() {
    try {
      const result = await api("state");
      if (result && !result.ID && location.hash !== "#settings")
        location.replace("#settings");
      if (!result) open(null);
      set(result);
    } catch (e) {
      E(e.message);
    }
  }
  async function run(p, b) {
    B(true);
    E("");
    try {
      let ok = await api(p, b);
      await reload();
      return ok;
    } catch (e) {
      E(e.message);
    } finally {
      B(false);
    }
  }
  effect(() => {
    reload();
    window.onhashchange = () => {
      go(location.hash.slice(1));
      E("");
      open(null);
      M(false);
    };
    window.onkeydown = (e) => {
      if (e.key === "Escape") {
        open(null);
        M(false);
      }
    };
  }, []);
  effect(() => {
    if (s) {
      const t = setInterval(reload, s.Running ? 1800 : 30000);
      return () => clearInterval(t);
    }
  }, [s?.Running, !!s]);
  if (s === undefined)
    return <div className="empty">{error || "Loading…"}</div>;
  if (!s) return <Login run={run} error={error} />;
  let current = !s.ID
    ? "settings"
    : Object.hasOwn(pages, page)
      ? page
      : "overview";
  const d = s.Data,
    items = Object.values(d.Items).sort((a, b) => b.Score - a.Score),
    events = [...(d.Events || [])].reverse(),
    props = {
      s,
      items,
      events,
      open: (i) => open(d.Items[i.ID] || i),
      run,
      busy,
    };
  return (
    <div className={menu ? "menu" : ""}>
      <nav>
        <Brand />
        <small>WORKSPACE</small>
        {Object.entries(pages).map(([k, [title, Icon]]) => (
          <a
            key={k}
            className={current === k ? "active" : ""}
            href={"#" + k}
            aria-disabled={!s.ID && k !== "settings"}
            onClick={(e) => {
              if (!s.ID) e.preventDefault();
              M(false);
            }}
          >
            <Icon />
            {title}
            {!s.ID && k !== "settings" && (
              <LockKeyhole className="ml-auto" size={13} />
            )}
          </a>
        ))}
        <div className="mt-auto">
          <div className="local">
            <Server /> Self-hosted <span className="dot" />
          </div>
          {s.Budget.Limit && (
            <small>
              API budget {s.Budget.Remaining} / {s.Budget.Limit}
            </small>
          )}
          <div className="admin">
            <b>LA</b>
            <div>
              Local admin<small>Administrator</small>
            </div>
            <button aria-label="Sign out" onClick={() => run("logout", {})}>
              <LogOut />
            </button>
          </div>
        </div>
      </nav>
      <main>
        <div className="top">
          <button className="mobile" onClick={() => M(!menu)}>
            <PanelLeft />
          </button>
          Workspace <ChevronRight />
          <strong>{pages[current][0]}</strong>
          {s.ID ? (
            <button
              className="ml-auto"
              disabled={s.Running}
              onClick={() => run("scan", {})}
            >
              <RefreshCw className={s.Running ? "animate-spin" : ""} />
              {s.Running ? "Scanning…" : "Scan now"}
            </button>
          ) : (
            <span className="ml-auto row">
              <ShieldCheck /> Read-only mode
            </span>
          )}
        </div>
        <article>
          {s.ID && (
            <small>
              Last scan · {date(d.Last)}　
              {d.Accounts?.join(", ") || "No installations discovered"}
            </small>
          )}
          {current === "overview" &&
            d.Last &&
            !d.Error &&
            !s.Running &&
            !d.Accounts?.length && (
              <div className="banner">
                <GitHub size={26} />
                <div className="grow">
                  <strong>Choose repositories to audit</strong>
                  <p>
                    Install ScopeGaurd on GitHub, then return here and select
                    Scan now.
                  </p>
                </div>
                <a
                  target="_blank"
                  href={
                    "https://github.com/apps/" + s.Slug + "/installations/new"
                  }
                >
                  Install app <ArrowUpRight />
                </a>
              </div>
            )}
          {d.Error && <div className="warning">{d.Error}</div>}
          {d.Warnings?.length > 0 && (
            <details className="warning">
              <summary>
                Partial scan · {d.WarningCount || d.Warnings.length} collection
                warnings
                {d.WarningCount > d.Warnings.length
                  ? " (first 30 shown)"
                  : !d.WarningCount && d.Warnings.length === 30
                    ? " shown (total unknown)"
                    : ""}
              </summary>
              {d.Warnings.map((w, i) => (
                <p key={i}>{w}</p>
              ))}
            </details>
          )}
          {current === "settings" ? (
            <Setup {...props} />
          ) : current === "overview" ? (
            <Overview {...props} />
          ) : current === "drift" ? (
            <>
              <Heading title="Drift feed" sub="Review changes between scans." />
              <Feed {...props} rows={events} />
            </>
          ) : (
            <Inventory
              key={current}
              {...props}
              items={items.filter(
                (i) => identity(i) === (current === "inventory"),
              )}
              actions={current === "actions"}
            />
          )}
        </article>
      </main>
      {drawer && <Drawer {...props} item={drawer} close={() => open(null)} />}
      {error && (
        <div className="toast" role="alert">
          {error}
          <button onClick={() => E("")}>
            <X />
          </button>
        </div>
      )}
    </div>
  );
}
createRoot(document.getElementById("root")).render(<App />);
