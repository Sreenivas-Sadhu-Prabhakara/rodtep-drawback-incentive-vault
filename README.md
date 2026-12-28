# RoDTEP & Drawback Incentive Vault

A free, single-binary tool for Indian exporters that estimates **RoDTEP** and **duty drawback** on every shipping bill, checks that **RoDTEP was declared on the shipping bill** at export, tracks the **year from the customs scroll to create the e-scrip**, flags shipments whose let export order (LEO) falls after the period RoDTEP is notified for, and keeps a **ledger of ICEGATE e-scrips** so that no balance is allowed to expire unused.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/) — open-source tools for micro and small businesses in India and the Philippines. Explainer: <https://sreenivas-sadhu-prabhakara.github.io/rodtep-drawback-incentive-vault/>

## What it does

Export incentives are real money, and small exporters lose it in three quiet ways: they never claim it, they claim it and the scrip sits unused, or the scrip expires before anyone sells it. The vault keeps every shipping bill and every scrip in one place and:

- **Estimates per shipping bill.** For each line, RoDTEP and All Industry Rate drawback as the smaller of *rate × FOB* and *cap per unit × quantity*, using the rates you look up for your tariff item. Totals per shipment, with the minimum-drawback threshold applied. All money is integer paise; rates are integer thousandths of a percent.
- **Tracks RoDTEP the way it is actually claimed.** RoDTEP is claimed only in the shipping bill, item by item, at export (RODTEPY with the declaration); there is no later claim and no window after the LEO. The tool records whether it was declared (yes / no / not recorded — a bill marked "no" is flagged red: nothing accrues), the date customs generated the scroll, and from it the last day to create the e-scrip on ICEGATE (scroll + 12 months, a setting), with reminders at 60, 30 and 7 days. After that day ICEGATE creates the scrip itself, combined by customs station, and the tool says so rather than calling the money lost. Records the scrip number and the amount credited, and shows the variance against the estimate.
- **Knows when RoDTEP stops.** RoDTEP is notified only for an LEO up to **31 December 2026**. A later LEO (or, with none recorded, a later shipping bill date) shows **"scheme validity not confirmed"** and its RoDTEP is kept out of the money due, until you move the date in Settings for a new notification. Drawback is not affected.
- **Reconciles drawback.** Estimated drawback against what was credited: awaiting credit (chase after 30 days, a convention), received, or short-paid with the shortfall.
- **Keeps the scrip ledger.** Each e-scrip with its creation date, expiry (the date ICEGATE shows, or creation + 24 months — 12 for a scrip created before 15 September 2022; a transfer does not change it), every utilisation against a bill of entry and every transfer with its sale proceeds. Refuses a debit larger than the balance or dated after expiry. Shows balance, days left, and the realisation on sales.
- **Leads with the money.** The dashboard totals RoDTEP whose declaration is not recorded, RoDTEP not declared, RoDTEP declared but not yet in a scrip, RoDTEP with an LEO after the notified period, drawback pending and short-paid, usable scrip balance, balance expiring inside your reminder tiers, balance already lost, and the discount given on scrip sales — then lists what to act on, red first.
- **Exports CSV** of shipping bill lines with estimates, and of scrips with balances, as of any date.

### Worked example

Rates here are **illustrative, not taken from Appendix 4R or the drawback schedule**.

```
Shipping bill INNSA1/1234567   SB date 2026-03-10   LEO 2026-03-12
line 1  62034200  1,200 PCS  FOB ₹8,40,000   RoDTEP 4.3% = ₹36,120, cap ₹30/PCS = ₹36,000 → ₹36,000
                                             drawback 1.5%                             → ₹12,600
line 2  62052000    400 PCS  FOB ₹1,60,000   RoDTEP 0.9% → ₹1,440    drawback 0.15% → ₹240
FOB ₹10,00,000  RoDTEP ₹37,440  drawback ₹12,840  total ₹50,280
RODTEPY declared on the shipping bill; scroll 2026-04-20 → create the e-scrip by 2027-04-20
```

## Who it's for

Small merchant and manufacturer exporters operating on ICEGATE — garments and textiles, engineering goods, handicrafts, spices, leather, chemicals — without a team watching incentives.

## The named rules it implements

| Rule | Source | How the tool uses it |
| --- | --- | --- |
| RoDTEP remission as a % of FOB value, with a per-unit value cap on some tariff lines, issued as a transferable e-scrip | Remission of Duties and Taxes on Exported Products (RoDTEP) scheme, Foreign Trade Policy; rates in Appendix 4R | You type rate and cap per line; benefit = min(rate × FOB, cap × qty) |
| E-scrips held in the ICEGATE electronic duty credit ledger, usable for basic customs duty and transferable | Customs (Electronic Duty Credit Ledger) Regulations, 2021 | Scrip ledger with utilised / transferred debits, balance and expiry |
| Duty drawback at All Industry Rates | Customs Act, 1962, s. 75; Customs and Central Excise Duties Drawback Rules, 2017 | You type rate and cap per line; same min() arithmetic |
| Minimum drawback threshold (a % of FOB, unless the shipment's drawback exceeds a rupee amount) | Drawback Rules, 2017 | Defaults 1% and ₹500, editable — **check current rules** |
| RoDTEP is claimed in the shipping bill, item by item, at the time of export; none accrues if it is not declared there. After the export manifest, customs generates a scroll; the exporter has **one year from the scroll** to create the e-scrip, after which ICEGATE creates it, combined by customs station | Customs (Electronic Duty Credit Ledger) Regulations, 2021; Indian Trade Portal FAQ <https://indiantradeportal.in/vs.jsp?lang=0&id=0,55,23222> (read 22 December 2026) | Declared yes / no / not recorded; scroll date; create-by = scroll + 12 months (editable — **check current rules**). No "lapsed" state |
| E-scrip valid for **two years from creation**, unchanged on transfer (one year before 15 September 2022) | Notification 79/2022-Customs (N.T.), 15 September 2022, amending regulations 6(2) and 7(3) of the 2021 Regulations: <https://taxguru.in/?p=836576>, <https://www.ey.com/en_in/technical/alerts-hub/2022/09/cbic-amends-customs-regulations-pertaining-to-rosctl-and-rodtep-schemes> (read 22 December 2026) | Default 24 months, editable; a scrip created before 15 September 2022 is computed at 12; the expiry ICEGATE shows always wins. A data file saved before 29 December 2026 with that version's default of 12 is read at 24; a 12 typed since is kept, flagged on the dashboard and offered 24 in one click |
| RoDTEP notified only for a **Let Export Order up to 31 December 2026**; the LEO date decides | DGFT Notification 41/2026-27 (30 September 2026); CBIC Circular 55/2026-Customs (10 December 2026): <https://taxguru.in/dgft/rodtep-scheme-extended-december-31-2026-dta-aa-sez-eou-exports.html>, <https://newsonair.gov.in/government-extends-rodtep-scheme-upto-31st-december-2026/>, <https://raspinternational.in/blog/rodtep-extended-december-2026/> (read 22 and 29 December 2026; no later extension found) | A later LEO shows "scheme validity not confirmed" instead of an amount; the date is a setting you move when DGFT notifies an extension |

## Install and run

One binary, Go standard library only. With Go 1.25 or later:

```sh
go build -o rodtep-drawback-incentive-vault .
./rodtep-drawback-incentive-vault                       # http://127.0.0.1:8080/
./rodtep-drawback-incentive-vault -addr 127.0.0.1:8137 -data ~/incentives.json
```

| Flag | Default | Meaning |
| --- | --- | --- |
| `-addr` | `127.0.0.1:8080` | Address to listen on; loopback only. |
| `-data` | `./rodtep-drawback-incentive-vault-data.json` | The local data file. |

Checks: `gofmt -l .` (empty), `go vet ./...`, `go test ./...`.

Data stays in that one JSON file, written atomically with owner-only permissions. The tool makes no outbound network call — no account, no telemetry, no connection to ICEGATE or DGFT. Write requests must be `application/json`, so a web page in another tab cannot post into the vault.

## Scope and accuracy

- **No rate table ships with this tool.** RoDTEP and drawback rates are revised by notification and depend on the tariff item and LEO date. You type the rates; the arithmetic on them is exact (half-up rounding to the paisa per line).
- **Scrip validity, the year to create a scrip, the RoDTEP end date and the minimum-drawback threshold are editable settings marked "check current rules".** Earlier versions had a "claim window, days after LEO" setting; no such window exists, and it is gone. Their default scrip validity of 12 months is read as 24 when such a data file is opened; a 12 typed in this version is kept and flagged. We did not hard-code them because they have changed and may change again. When you have the expiry date ICEGATE shows for a scrip, type it on the scrip — it overrides the computed date.
- **Eligibility is yours to decide.** Some export routes (for example advance authorisation, EOU and SEZ exports) have been excluded from RoDTEP at various times. Set the RoDTEP rate to zero on a line that does not qualify.
- **The 30-day drawback follow-up is this tool's convention**, not a statutory period.
- **Not covered:** filing claims, reading ICEGATE, brand-rate drawback, re-export drawback under s. 74, RoSCTL, GST refunds, foreign-currency conversion (enter FOB in rupees as on the shipping bill), and the s. 76 market-value check.
- It is a planning aid, not legal or customs advice. Confirm every figure with ICEGATE, your customs broker or DGFT before you act on it.

MIT licensed.
