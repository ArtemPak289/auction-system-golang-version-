const $ = (id) => document.getElementById(id);
const money = (n) =>
  new Intl.NumberFormat("en-US", { style: "currency", currency: "USD" }).format(
    n / 100,
  );
const cents = (n) => Math.round(Number(n) * 100);
const node = (tag, text) => {
  let n = document.createElement(tag);
  n.textContent = text;
  return n;
};
let key = "",
  user,
  lots = [],
  filter = "",
  current,
  epoch = 0,
  deadline,
  detailID = "",
  mine;
const state = {
  scheduled: "Upcoming",
  running: "● Live",
  ended: "Closed",
  cancelled: "Cancelled",
};
function notice(message = "") {
  (
    document.querySelector("dialog[open] [role=alert]") || $("alert")
  ).textContent = message;
}
async function api(url, body, account = false) {
  let res = await fetch(url, {
    method: body ? "POST" : "GET",
    body: body ? JSON.stringify(body) : undefined,
    headers: {
      "Content-Type": "application/json",
      ...(key && (body || account) ? { Authorization: "Bearer " + key } : {}),
    },
  });
  const data = await res.json();
  if (!res.ok) throw Error(data.error || "Request failed");
  return data;
}
function row(parent, a, b) {
  let div = node("div", "");
  div.className = "line";
  div.append(node("span", a), node("strong", b));
  parent.append(div);
}
function art(a) {
  const ix = parseInt(a.id.slice(-4), 16);
  const [bg, ink, light] = [
    ["#ff7447", "#531910", "#fff0c0"],
    ["#b7adf4", "#2c185c", "#ffebd8"],
    ["#d8e984", "#174535", "#fdffc9"],
    ["#9bdded", "#102d60", "#ffe3b3"],
    ["#ffd4cb", "#9c2522", "#ffffce"],
  ][ix % 5];
  const box = node("div", "");
  box.className = "art";
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 400 318");
  svg.style.background = bg;
  svg.setAttribute("aria-hidden", "true");
  for (let i = 0; i < 68; i++) {
    let el = document.createElementNS(svg.namespaceURI, "ellipse"),
      t = (i * Math.PI) / 34;
    const attrs = {
      cx: 200 + 54 * Math.cos(t),
      cy: 159 + 32 * Math.sin(2 * t),
      rx: 93 + 12 * Math.sin(3 * t),
      ry: 36 + 13 * Math.cos(2 * t),
      fill: "none",
      stroke: i % 8 === 0 ? light : ink,
      "stroke-width": 1.7,
      transform: "rotate(" + ((ix % 180) + i * (1 + (ix % 4))) + " 200 159)",
    };
    for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, v);
    svg.append(el);
  }
  let badge = node("b", state[a.status]);
  badge.className = a.status === "running" ? "live" : "";
  box.append(svg, badge);
  return box;
}
function renderGrid() {
  $("grid").replaceChildren();
  for (let a of lots) {
    if (
      (filter && a.status !== filter) ||
      !a.title.toLowerCase().includes($("search").value.trim().toLowerCase())
    )
      continue;
    const link = node("a", "");
    link.className = "card";
    link.href = "#" + a.id;
    link.append(art(a), node("h3", a.title));
    row(
      link,
      a.totalItems - a.mintedCount + " of " + a.totalItems + " left",
      "Base " + money(a.basePrice),
    );
    $("grid").append(link);
  }
  if (!$("grid").childElementCount)
    $("grid").textContent = lots.length
      ? "No editions match these filters."
      : "No auctions yet. Sign in as an admin to publish the first edition.";
}
function tick() {
  if (!deadline) {
    $("clock").textContent = "";
    return;
  }
  let s = Math.max(0, Math.ceil((Date.parse(deadline) - Date.now()) / 1000));
  $("clock").textContent =
    (current.status === "scheduled" ? "Starts in " : "Round ends in ") +
    [Math.floor(s / 3600), Math.floor(s / 60) % 60, s % 60]
      .map((x) => String(x).padStart(2, "0"))
      .join(":");
}
function detail({ auction: a, activeBids }, events) {
  let bids = activeBids || [];
  if (current?.id !== a.id || current?.status !== a.status)
    $("art").replaceChildren(art(a));
  current = a;
  deadline =
    a.status === "running"
      ? a.rounds.at(-1)?.endAt
      : a.status === "scheduled"
        ? a.startAt
        : null;
  tick();
  $("title").textContent = a.title;
  $("desc").textContent = a.description || "";
  $("status").textContent = state[a.status] + "  /  ROUND " + a.currentRound;
  $("terms").replaceChildren();
  row($("terms"), "Opening bid", money(a.basePrice));
  row(
    $("terms"),
    "Remaining editions",
    a.totalItems - a.mintedCount + " / " + a.totalItems,
  );
  row($("terms"), "Awards per round", a.itemsPerRound);
  $("start").hidden = !(user?.role === "admin" && a.status === "scheduled");
  $("bid").hidden = a.status !== "running";
  mine = bids.find((b) => b.userId === user?.id);
  let min = mine ? mine.amount + a.minIncrement : a.basePrice;
  $("amount").min = min / 100;
  $("amount").placeholder = money(min);
  $("amount").required = !!user;
  $("bidLabel").textContent =
    (mine ? "Raise your bid" : "Your bid") + " · minimum " + money(min);
  $("bid").querySelector("button").textContent = user
    ? mine
      ? "Raise bid"
      : "Place bid"
    : "Sign in";
  $("rank").textContent = bids.length ? "" : "No active bids";
  bids
    .slice(0, 10)
    .forEach((b, i) =>
      row(
        $("rank"),
        i +
          1 +
          ". " +
          (b.userId === user?.id ? "You" : "Bidder " + b.userId.slice(-5)),
        money(b.amount),
      ),
    );
  $("wins").textContent = a.mintedCount ? "" : "No winners yet";
  for (let r of a.rounds || [])
    for (let w of r.winners || [])
      row(
        $("wins"),
        "Edition #" +
          w.giftNumber +
          " · " +
          (user?.id === w.userId ? "You" : "Bidder " + w.userId.slice(-5)),
        money(w.amount),
      );
  $("feed").replaceChildren();
  for (let e of events || [])
    row(
      $("feed"),
      e.message.replace(
        /^Bid (\d+) placed$/,
        (_, n) => "Bid " + money(+n) + " placed",
      ),
      new Date(e.createdAt).toLocaleTimeString(),
    );
}
async function refresh() {
  let v = ++epoch,
    id = detailID;
  if (id) {
    let [data, events] = await Promise.all([
      api("/auctions/" + id),
      api("/auctions/" + id + "/events"),
    ]);
    if (v === epoch) detail(data, events);
  } else {
    let data = await api("/auctions/");
    if (v === epoch && JSON.stringify(data) !== JSON.stringify(lots)) {
      lots = data;
      renderGrid();
    } else if (!data.length) renderGrid();
  }
}
function route() {
  detailID = location.hash.slice(1);
  if (!/^[a-f0-9]{24}$/.test(detailID)) detailID = "";
  $("catalog").hidden = !!detailID;
  $("detail").hidden = !detailID;
  $("amount").value = "";
  $("bid").hidden = true;
  $("start").hidden = true;
  if (detailID !== current?.id) {
    current = null;
    deadline = null;
    for (let el of [
      "title",
      "desc",
      "clock",
      "wins",
      "rank",
      "feed",
      "terms",
      "art",
      "status",
    ])
      $(el).replaceChildren();
  }
  notice();
  window.scrollTo(0, 0);
  refresh().catch((e) => {
    notice(e.message);
    $("bid").hidden = true;
  });
}
$("back").onclick = () => (location.hash = "");
window.onhashchange = route;
$("search").oninput = renderGrid;
for (let b of $("filters").children)
  b.onclick = () => {
    filter = b.dataset.state;
    for (let n of b.parentNode.children)
      n.setAttribute("aria-pressed", b === n);
    renderGrid();
  };
async function wallet() {
  let data = await api("/account", undefined, true);
  user = data.user;
  $("owner").textContent = user.username;
  $("balance").textContent =
    money(user.balance) + " available · " + money(user.locked) + " locked";
  $("user").textContent = "Wallet · " + money(user.balance);
  $("signedIn").hidden = false;
  $("signedOut").hidden = true;
  $("create").hidden = user.role !== "admin";
}
$("user").onclick = () => {
  $("account").showModal();
  notice();
  if (key) wallet().catch((e) => notice(e.message));
};
$("create").onclick = () => $("new").showModal();
for (let b of document.querySelectorAll(".close"))
  b.onclick = () => b.closest("dialog").close();
$("logout").onclick = () => location.reload();
function submit(id, fn) {
  $(id).onsubmit = async (e) => {
    e.preventDefault();
    notice();
    let b = e.target.querySelector("button");
    b.disabled = true;
    try {
      await fn(e.target);
    } catch (err) {
      notice(err.message);
    } finally {
      b.disabled = false;
    }
  };
}
submit("signup", async () => {
  let r = await api("/account", { username: $("name").value });
  key = r.apiKey;
  $("issued").value = key;
  $("save").hidden = false;
  await wallet();
  await refresh();
});
submit("signin", async () => {
  key = $("key").value.trim();
  try {
    await wallet();
  } catch (e) {
    key = "";
    throw e;
  }
  $("key").value = "";
  $("account").close();
  await refresh();
});
submit("deposit", async (f) => {
  await api("/account/deposit", { amount: cents($("funds").value) });
  f.reset();
  await wallet();
});
submit("bid", async (f) => {
  if (!user) {
    $("user").click();
    return;
  }
  await api("/auctions/" + detailID + "/bids", {
    amount: cents($("amount").value),
    bidId: mine?.id,
  });
  f.reset();
  await Promise.all([refresh(), wallet()]);
});
$("start").onclick = async () => {
  try {
    await api("/auctions/" + detailID + "/start", {});
    await refresh();
  } catch (e) {
    notice(e.message);
  }
};
submit("publish", async (f) => {
  let d = Object.fromEntries(new FormData(f));
  for (let k of ["itemsPerRound", "totalItems", "roundDurationSeconds"])
    d[k] = Number(d[k]);
  for (let k of ["basePrice", "minIncrement"]) d[k] = cents(d[k]);
  d.startAt = (d.startAt ? new Date(d.startAt) : new Date()).toISOString();
  let a = await api("/auctions/", d);
  $("new").close();
  f.reset();
  location.hash = a.id;
});
route();
setInterval(tick, 1000);
setInterval(() => {
  if (!document.hidden && !document.querySelector("dialog[open]"))
    refresh().catch((e) => notice(e.message));
}, 5000);
