/* RoDTEP & Drawback Incentive Vault — the local interface.
 *
 * Every rule and every sum lives in the Go package behind /api. Amounts travel
 * as decimal strings of rupees ("1234.50") and this file only formats them for
 * reading; it never does money arithmetic. Everything is built with
 * createElement and textContent, never innerHTML. */
(function () {
  "use strict";

  function byId(id) { return document.getElementById(id); }
  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function flash(msg, level) {
    var box = byId("flash");
    box.textContent = msg || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !msg;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  // "12345678.90" → "₹1,23,45,678.90", by string grouping only.
  function inr(dec) {
    var s = String(dec == null ? "0" : dec), sign = "";
    if (s.charAt(0) === "-") { sign = "-"; s = s.slice(1); }
    var parts = s.split("."), w = parts[0], frac = parts[1] || "00";
    if (w.length > 3) {
      var head = w.slice(0, -3), tail = w.slice(-3), groups = [];
      while (head.length > 2) { groups.unshift(head.slice(-2)); head = head.slice(0, -2); }
      if (head) groups.unshift(head);
      w = groups.join(",") + "," + tail;
    }
    return sign + "₹" + w + "." + frac;
  }
  function isZero(dec) { return !/[1-9]/.test(String(dec || "0")); }
  function blankZero(dec) { return isZero(dec) ? "" : dec; }

  function api(method, path, body) {
    var opt = { method: method, headers: {} };
    if (body !== undefined) { opt.headers["Content-Type"] = "application/json"; opt.body = JSON.stringify(body); }
    return fetch(path, opt).then(function (res) {
      return res.json().then(function (p) {
        if (!res.ok) throw new Error((p && p.error) || ("the tool returned " + res.status));
        return p;
      });
    });
  }
  function q(params) {
    var parts = [];
    Object.keys(params).forEach(function (k) {
      if (params[k] !== undefined && params[k] !== "") parts.push(encodeURIComponent(k) + "=" + encodeURIComponent(params[k]));
    });
    return parts.length ? "?" + parts.join("&") : "";
  }

  var state = null, dash = null, editingBill = "", editingScrip = "", pickedScrip = "";

  function asOf() { return byId("asof").value || undefined; }

  /* ---------- tabs ---------- */
  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  function show(name) {
    tabs.forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
      byId("panel-" + b.getAttribute("data-tab")).hidden = !on;
    });
    flash("");
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.getAttribute("data-tab")); }); });

  /* ---------- loading ---------- */
  function setState(s) {
    state = s;
    byId("data-file").textContent = s.dataFile;
    byId("data-file").title = "Your vault is stored in " + s.dataFile;
    fillSettings(s.business, s.settings);
    drawStale();
    return refresh();
  }
  function load() { return api("GET", "api/state").then(setState); }
  function refresh() {
    var p = q({ asOf: asOf() });
    byId("csv-bills").href = "api/shipping-bills.csv" + p;
    byId("csv-scrips").href = "api/scrips.csv" + p;
    return api("GET", "api/dashboard" + p).then(function (d) {
      dash = d;
      drawTotals(); drawAlerts(); drawBills(); drawScrips(); drawMoves();
    });
  }
  byId("asof").addEventListener("change", function () { refresh().catch(fail); });

  /* ---------- dashboard ---------- */
  function drawTotals() {
    var t = dash.totals, host = byId("totals");
    clear(host);
    [
      ["RoDTEP: declaration not recorded", t.rodtepUnrecorded, "amber"],
      ["RoDTEP not declared on the shipping bill", t.rodtepNotDeclared, "red"],
      ["RoDTEP declared, scrip not yet in the ledger", t.rodtepAwaiting, ""],
      ["RoDTEP with LEO after the notified period (validity not confirmed)", t.rodtepUnconfirmed, "amber"],
      ["Drawback awaiting credit", t.drawbackPending, "amber"],
      ["Drawback short-paid", t.drawbackShortfall, "red"],
      ["Scrip balance usable", t.scripBalance, "green"],
      ["Scrip balance expiring soon", t.scripAtRisk, "amber"],
      ["Scrip balance lost to expiry", t.scripLapsed, "red"],
      ["Discount given on scrip sales", t.saleDiscount, ""]
    ].forEach(function (c) {
      var box = el("div", "c " + (isZero(c[1]) ? "" : c[2]));
      box.appendChild(el("div", "n", inr(c[1])));
      box.appendChild(el("div", "l", c[0]));
      host.appendChild(box);
    });
  }
  function drawAlerts() {
    var host = byId("alerts");
    clear(host);
    dash.alerts.forEach(function (a) {
      var li = el("li", a.level);
      if (!isZero(a.amount)) li.appendChild(el("span", "amt", inr(a.amount)));
      li.appendChild(document.createTextNode(a.message));
      if (a.kind === "stale-setting") li.appendChild(staleButton(a.ref));
      host.appendChild(li);
    });
    byId("alerts-empty").hidden = dash.alerts.length > 0;
  }

  /* ---------- shipping bills ---------- */
  var claimChip = {
    none: ["no RoDTEP", ""], unconfirmed: ["scheme validity not confirmed", "amber"],
    unrecorded: ["declared? not recorded", "amber"], "not-declared": ["not declared", "red"],
    awaiting: ["awaiting scroll", ""], "to-create": ["create scrip", "green"],
    "auto-scrip": ["ICEGATE creates scrip", "amber"], credited: ["scrip credited", "green"]
  };
  var dbkChip = {
    none: ["no drawback", ""], "below-minimum": ["below minimum", ""], pending: ["awaiting credit", "amber"],
    received: ["received", "green"], short: ["short-paid", "red"]
  };
  function chip(map, key, extra) {
    var m = map[key] || [key, ""];
    var c = el("span", "chip " + m[1], m[0]);
    if (extra) { var w = el("span"); w.appendChild(c); w.appendChild(el("span", "small", extra)); return w; }
    return c;
  }
  function td(text, cls) { return el("td", cls, text); }
  function button(label, fn) { var b = el("button", "btn ghost", label); b.type = "button"; b.addEventListener("click", fn); return b; }

  function drawBills() {
    var body = byId("bills-table").tBodies[0];
    clear(body);
    dash.bills.forEach(function (b) {
      var tr = el("tr");
      var first = td(b.port + "/" + b.number); first.appendChild(el("span", "small", "SB date " + b.date));
      tr.appendChild(first);
      tr.appendChild(td(b.leoDate || "—"));
      tr.appendChild(td(inr(b.estimate.fob), "num"));
      tr.appendChild(td(inr(b.estimate.rodtep), "num"));
      var claimExtra = "";
      if (b.claimState === "to-create") claimExtra = "by " + b.claimDeadline + " (" + b.daysToDeadline + " d)";
      if (b.claimState === "auto-scrip") claimExtra = "since " + b.claimDeadline;
      if (b.claimState === "credited") claimExtra = b.scripNo + (isZero(b.creditVariance) ? "" : ", variance " + inr(b.creditVariance));
      var c = td(); c.appendChild(chip(claimChip, b.claimState, claimExtra)); tr.appendChild(c);
      tr.appendChild(td(inr(b.estimate.drawbackPayable), "num"));
      var d = td(); d.appendChild(chip(dbkChip, b.drawbackState, b.drawbackState === "short" ? "short by " + inr(b.drawbackShortfall) : "")); tr.appendChild(d);
      var act = td();
      act.appendChild(button("Edit", function () { editBill(b.key); }));
      act.appendChild(button("Delete", function () {
        if (!window.confirm("Delete shipping bill " + b.key + "?")) return;
        api("DELETE", "api/bill" + q({ key: b.key })).then(setState).then(function () { flash("Deleted " + b.key, "ok"); }).catch(fail);
      }));
      tr.appendChild(act);
      body.appendChild(tr);
    });
    byId("bills-empty").hidden = dash.bills.length > 0;
  }

  /* ---------- the bill form ---------- */
  var lineFields = ["tariff", "description", "qty", "unit", "fob", "rodtepRate", "rodtepCapPerUnit", "drawbackRate", "drawbackCapPerUnit"];
  var lineLabels = ["Tariff item", "Description", "Quantity", "Unit", "FOB in rupees", "RoDTEP rate %", "RoDTEP cap per unit", "Drawback rate %", "Drawback cap per unit"];
  var linesBody = byId("lines-table").tBodies[0];

  function addLine(line) {
    var tr = el("tr");
    lineFields.forEach(function (f, i) {
      var cell = el("td"), inp = el("input");
      inp.type = "text";
      inp.setAttribute("data-f", f);
      inp.setAttribute("aria-label", lineLabels[i]);
      if (i >= 4 || f === "qty") inp.inputMode = "decimal";
      var v = line ? line[f] : "";
      inp.value = (f === "rodtepCapPerUnit" || f === "drawbackCapPerUnit") ? blankZero(v) : (v || "");
      inp.addEventListener("input", estimateSoon);
      cell.appendChild(inp);
      tr.appendChild(cell);
    });
    tr.appendChild(el("td", "num out-r", ""));
    tr.appendChild(el("td", "num out-d", ""));
    var x = el("td");
    x.appendChild(button("Remove", function () { if (linesBody.rows.length > 1) { tr.remove(); estimateSoon(); } }));
    tr.appendChild(x);
    linesBody.appendChild(tr);
  }
  function readLines() {
    return Array.prototype.map.call(linesBody.rows, function (tr) {
      var l = {};
      tr.querySelectorAll("input[data-f]").forEach(function (i) { l[i.getAttribute("data-f")] = i.value.trim(); });
      ["qty", "fob", "rodtepRate", "rodtepCapPerUnit", "drawbackRate", "drawbackCapPerUnit"].forEach(function (k) { if (!l[k]) l[k] = "0"; });
      return l;
    });
  }

  var timer = null;
  function estimateSoon() { clearTimeout(timer); timer = setTimeout(runEstimate, 250); }
  function runEstimate() {
    var box = byId("estimate");
    api("POST", "api/estimate", { lines: readLines(), date: byId("b-date").value, leoDate: byId("b-leo").value }).then(function (e) {
      Array.prototype.forEach.call(linesBody.rows, function (tr, i) {
        var le = e.lines[i];
        tr.querySelector(".out-r").textContent = inr(le.rodtep) + (le.rodtepCapped ? " (cap)" : "");
        tr.querySelector(".out-d").textContent = inr(le.drawback) + (le.drawbackCapped ? " (cap)" : "");
      });
      clear(box);
      box.appendChild(el("div", "k", "Estimated incentive on this shipping bill"));
      box.appendChild(el("div", "v", inr(e.rodtepUnconfirmed ? e.drawbackPayable : e.total)));
      if (e.rodtepUnconfirmed) {
        box.appendChild(el("div", "sub", "RoDTEP: scheme validity not confirmed. It is notified only for an LEO up to " + e.rodtepNotifiedTo +
          ", so the " + inr(e.rodtep) + " it would come to is not counted. Drawback " + inr(e.drawbackPayable) + " on FOB " + inr(e.fob) + " is not affected."));
      } else {
        box.appendChild(el("div", "sub", "RoDTEP " + inr(e.rodtep) + " + drawback " + inr(e.drawbackPayable) + " on FOB " + inr(e.fob)));
      }
      if (e.drawbackBelowMinimum) {
        box.appendChild(el("div", "sub", "Drawback of " + inr(e.drawback) + " is under the minimum-drawback threshold in Settings, so it is counted as not payable. Check current rules."));
      }
    }).catch(function (err) {
      clear(box);
      box.appendChild(el("div", "sub", "Cannot estimate yet: " + err.message));
    });
  }

  function setVal(id, v) { byId(id).value = v || ""; }
  function newBill() {
    editingBill = "";
    byId("bill-title").textContent = "Add a shipping bill";
    ["b-number", "b-port", "b-date", "b-leo", "b-buyer", "b-declared", "b-scroll", "b-scrip", "b-credited", "b-dbk-on", "b-dbk-amt", "b-notes"].forEach(function (id) { setVal(id, ""); });
    oldClaimedOn("");
    clear(linesBody);
    addLine();
    runEstimate();
  }
  function editBill(key) {
    var b = state.shippingBills.filter(function (x) { return x.port + "/" + x.number === key; })[0];
    if (!b) return;
    editingBill = key;
    byId("bill-title").textContent = "Edit shipping bill " + key;
    setVal("b-number", b.number); setVal("b-port", b.port); setVal("b-date", b.date); setVal("b-leo", b.leoDate);
    setVal("b-buyer", b.buyer); setVal("b-notes", b.notes);
    setVal("b-declared", b.rodtep.declared); setVal("b-scroll", b.rodtep.scrollOn); oldClaimedOn(b.rodtep.claimedOn); setVal("b-scrip", b.rodtep.scripNo); setVal("b-credited", blankZero(b.rodtep.credited));
    setVal("b-dbk-on", b.drawback.receivedOn); setVal("b-dbk-amt", blankZero(b.drawback.amount));
    clear(linesBody);
    b.lines.forEach(addLine);
    runEstimate();
    show("bill");
  }
  // A date saved by earlier versions as "RoDTEP claimed on": kept and saved
  // back unchanged, shown so it is not hidden data, and used for nothing.
  var claimedOn = "";
  function oldClaimedOn(v) {
    claimedOn = v || "";
    var note = byId("b-claimed-note");
    note.hidden = !claimedOn;
    note.textContent = claimedOn ? "An earlier version of this tool recorded this RoDTEP as claimed on " + claimedOn + ". That date is kept as you entered it but no longer decides anything: record above whether RoDTEP was declared on the shipping bill." : "";
  }
  ["b-date", "b-leo"].forEach(function (id) { byId(id).addEventListener("change", estimateSoon); });
  byId("add-line").addEventListener("click", function () { addLine(); });
  byId("bill-new").addEventListener("click", newBill);
  byId("bill-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var v = function (id) { return byId(id).value.trim(); };
    var bill = {
      number: v("b-number"), port: v("b-port"), date: v("b-date"), leoDate: v("b-leo"), buyer: v("b-buyer"), notes: v("b-notes"),
      lines: readLines(),
      rodtep: { declared: v("b-declared"), scrollOn: v("b-scroll"), claimedOn: claimedOn, scripNo: v("b-scrip"), credited: v("b-credited") || "0" },
      drawback: { receivedOn: v("b-dbk-on"), amount: v("b-dbk-amt") || "0" }
    };
    api("PUT", "api/bill" + q({ replace: editingBill }), bill).then(setState).then(function () {
      newBill(); show("bills"); flash("Saved shipping bill " + bill.port.toUpperCase() + "/" + bill.number, "ok");
    }).catch(fail);
  });

  /* ---------- scrips ---------- */
  var scripChip = { active: ["active", "green"], expiring: ["expiring", "amber"], expired: ["expired", "red"], exhausted: ["fully used", ""] };
  function drawScrips() {
    var body = byId("scrips-table").tBodies[0];
    clear(body);
    dash.scrips.forEach(function (s) {
      var tr = el("tr", s.number === pickedScrip ? "picked" : "");
      var first = td(s.number);
      if (s.shippingBills.length) first.appendChild(el("span", "small", s.shippingBills.join(" ")));
      tr.appendChild(first);
      tr.appendChild(td(s.generatedOn));
      var exp = td(s.expiresOn); exp.appendChild(el("span", "small", s.expiryTyped ? "from ICEGATE" : "computed")); tr.appendChild(exp);
      tr.appendChild(td(inr(s.amount), "num"));
      tr.appendChild(td(inr(s.utilised), "num"));
      var tf = td(inr(s.transferred), "num");
      if (!isZero(s.transferred)) tf.appendChild(el("span", "small", "realised " + s.realisation + "%"));
      tr.appendChild(tf);
      tr.appendChild(td(inr(s.balance), "num"));
      var extra = s.state === "expired" ? "lost " + inr(s.lapsed) : (s.state === "exhausted" ? "" : s.daysLeft + " days left");
      var c = td(); c.appendChild(chip(scripChip, s.state, extra)); tr.appendChild(c);
      var act = td();
      act.appendChild(button("Movements", function () { pickedScrip = s.number; drawScrips(); drawMoves(); }));
      act.appendChild(button("Edit", function () { editScrip(s.number); }));
      act.appendChild(button("Delete", function () {
        if (!window.confirm("Delete scrip " + s.number + " and its movements?")) return;
        if (pickedScrip === s.number) pickedScrip = "";
        api("DELETE", "api/scrip" + q({ number: s.number })).then(setState).catch(fail);
      }));
      tr.appendChild(act);
      body.appendChild(tr);
    });
    byId("scrips-empty").hidden = dash.scrips.length > 0;
  }
  function drawMoves() {
    var scrip = state.scrips.filter(function (s) { return s.number === pickedScrip; })[0];
    byId("moves").hidden = !scrip;
    if (!scrip) return;
    byId("moves-title").textContent = "Movements on scrip " + scrip.number;
    var body = byId("moves-table").tBodies[0];
    clear(body);
    (scrip.movements || []).forEach(function (m, i) {
      var tr = el("tr");
      tr.appendChild(td(m.date)); tr.appendChild(td(m.kind)); tr.appendChild(td(m.ref));
      tr.appendChild(td(inr(m.amount), "num"));
      tr.appendChild(td(m.kind === "transferred" ? inr(m.proceeds) : "", "num"));
      var act = td();
      act.appendChild(button("Delete", function () {
        api("DELETE", "api/movement" + q({ scrip: scrip.number, index: String(i) })).then(setState).catch(fail);
      }));
      tr.appendChild(act);
      body.appendChild(tr);
    });
  }
  byId("m-kind").addEventListener("change", function () {
    var sold = byId("m-kind").value === "transferred";
    byId("m-proceeds").disabled = !sold;
    if (!sold) byId("m-proceeds").value = "";
  });
  byId("move-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var m = { date: byId("m-date").value, kind: byId("m-kind").value, amount: byId("m-amount").value.trim() || "0",
      proceeds: byId("m-proceeds").value.trim() || "0", ref: byId("m-ref").value.trim() };
    api("POST", "api/movement" + q({ scrip: pickedScrip }), m).then(setState).then(function () {
      ["m-amount", "m-proceeds", "m-ref"].forEach(function (id) { byId(id).value = ""; });
      flash("Recorded on scrip " + pickedScrip, "ok");
    }).catch(fail);
  });

  function newScrip() {
    editingScrip = "";
    byId("scrip-title").textContent = "Add a scrip";
    ["s-number", "s-gen", "s-exp", "s-amount", "s-bills", "s-notes"].forEach(function (id) { setVal(id, ""); });
  }
  function editScrip(no) {
    var s = state.scrips.filter(function (x) { return x.number === no; })[0];
    if (!s) return;
    editingScrip = no;
    byId("scrip-title").textContent = "Edit scrip " + no;
    setVal("s-number", s.number); setVal("s-gen", s.generatedOn); setVal("s-exp", s.expiresOn);
    setVal("s-amount", s.amount); setVal("s-bills", (s.shippingBills || []).join(" ")); setVal("s-notes", s.notes);
    byId("s-number").focus();
  }
  byId("scrip-new").addEventListener("click", newScrip);
  byId("scrip-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var s = {
      number: byId("s-number").value.trim(), generatedOn: byId("s-gen").value, expiresOn: byId("s-exp").value,
      amount: byId("s-amount").value.trim() || "0", notes: byId("s-notes").value.trim(),
      shippingBills: byId("s-bills").value.split(/[\s,]+/).filter(Boolean)
    };
    api("PUT", "api/scrip" + q({ replace: editingScrip }), s).then(setState).then(function () {
      flash("Saved scrip " + s.number, "ok"); newScrip();
    }).catch(fail);
  });

  /* ---------- settings ---------- */
  function fillSettings(business, s) {
    setVal("st-business", business);
    byId("st-validity").value = s.scripValidityMonths;
    byId("st-create").value = s.scripCreateMonths;
    byId("st-notified").value = s.rodtepNotifiedTo;
    byId("st-tiers").value = s.tiers.join(", ");
    byId("st-minrate").value = s.drawbackMinRate;
    byId("st-minamt").value = s.drawbackMinAmount;
    byId("st-follow").value = s.drawbackFollowUpDays;
  }
  byId("settings-defaults").addEventListener("click", function () { fillSettings(byId("st-business").value, state.defaults); });
  byId("settings-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var body = {
      business: byId("st-business").value.trim(),
      settings: {
        scripValidityMonths: parseInt(byId("st-validity").value, 10) || 0,
        scripCreateMonths: parseInt(byId("st-create").value, 10) || 0,
        rodtepNotifiedTo: byId("st-notified").value,
        tiers: byId("st-tiers").value.split(/[\s,]+/).filter(Boolean).map(function (t) { return parseInt(t, 10) || 0; }),
        drawbackMinRate: byId("st-minrate").value.trim() || "0",
        drawbackMinAmount: byId("st-minamt").value.trim() || "0",
        drawbackFollowUpDays: parseInt(byId("st-follow").value, 10) || 0
      }
    };
    api("PUT", "api/settings", body).then(setState).then(function () { flash("Settings saved", "ok"); }).catch(fail);
  });

  /* ---------- a saved figure a later rule has overtaken ---------- */
  // Nothing changes until the owner presses the button; then only that field
  // is replaced, on the settings as saved.
  function staleButton(field) {
    var st = (state.stale || []).filter(function (x) { return x.field === field; })[0];
    var b = button(st ? "Use " + st.current + " months, the current figure" : "Open Settings", function () {
      if (!st) { show("settings"); return; }
      var next = JSON.parse(JSON.stringify(state.settings));
      next[field] = st.current;
      api("PUT", "api/settings", { business: state.business, settings: next }).then(setState).then(function () {
        flash("Saved: " + field + " is now " + st.current + ".", "ok");
      }).catch(fail);
    });
    b.className = "btn primary";
    return b;
  }
  function drawStale() {
    var host = byId("stale");
    clear(host);
    (state.stale || []).forEach(function (st) {
      var box = el("p", "note", st.message + " ");
      box.appendChild(staleButton(st.field));
      host.appendChild(box);
    });
    host.hidden = !(state.stale || []).length;
  }

  newBill();
  load().catch(fail);
})();
