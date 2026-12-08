# RoDTEP & Drawback Incentive Vault

A free, single-binary tool for Indian exporters that estimates **RoDTEP** and **duty drawback** on every shipping bill, watches the **RoDTEP claim window** from the let export order (LEO) date, and keeps a **ledger of ICEGATE e-scrips** so that no balance is allowed to expire unused.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/) — open-source tools for micro and small businesses in India and the Philippines. Explainer: <https://sreenivas-sadhu-prabhakara.github.io/rodtep-drawback-incentive-vault/>

## What it does

Export incentives are real money, and small exporters lose it in three quiet ways: they never claim it, they claim it and the scrip sits unused, or the scrip expires before anyone sells it. The vault keeps every shipping bill and every scrip in one place and:

- **Estimates per shipping bill.** For each line, RoDTEP and All Industry Rate drawback as the smaller of *rate × FOB* and *cap per unit × quantity*, using the rates you look up for your tariff item. Totals per shipment, with the minimum-drawback threshold applied. All money is integer paise; rates are integer thousandths of a percent.
- **Tracks the RoDTEP claim.** Claim deadline = LEO date + the claim window (a setting). Reminders at 60, 30 and 7 days by default; a shipping bill whose window closed unclaimed is flagged red with the amount forgone. Records the claim date, the scrip number and the amount credited, and shows the variance against the estimate.
- **Reconciles drawback.** Estimated drawback against what was credited: awaiting credit (chase after 30 days, a convention), received, or short-paid with the shortfall.
- **Keeps the scrip ledger.** Each e-scrip with its generation date, expiry (the date ICEGATE shows, or computed from a setting), every utilisation against a bill of entry and every transfer with its sale proceeds. Refuses a debit larger than the balance or dated after expiry. Shows balance, days left, and the realisation on sales.
- **Leads with the money.** The dashboard totals unclaimed RoDTEP, lapsed claims, drawback pending and short-paid, usable scrip balance, balance expiring inside your reminder tiers, balance already lost, and the discount given on scrip sales — then lists what to act on, red first.
- **Exports CSV** of shipping bill lines with estimates, and of scrips with balances, as of any date.

### Worked example

Rates here are **illustrative, not taken from Appendix 4R or the drawback schedule**.

```
Shipping bill INNSA1/1234567   SB date 2026-03-10   LEO 2026-03-12
line 1  62034200  1,200 PCS  FOB ₹8,40,000   RoDTEP 4.3% = ₹36,120, cap ₹30/PCS = ₹36,000 → ₹36,000
                                             drawback 1.5%                             → ₹12,600
line 2  62052000    400 PCS  FOB ₹1,60,000   RoDTEP 0.9% → ₹1,440    drawback 0.15% → ₹240
FOB ₹10,00,000  RoDTEP ₹37,440  drawback ₹12,840  total ₹50,280  claim by 2027-03-12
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
| RoDTEP claim to be filed within a period after LEO | Handbook of Procedures / DGFT notifications | Default 365 days, editable — **check current rules** |
| E-scrip validity from generation | CBIC / DGFT | Default 12 months, editable; the expiry ICEGATE shows always wins — **check current rules** |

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
- **Claim window, scrip validity and the minimum-drawback threshold are editable settings marked "check current rules".** We did not hard-code them because they have changed and may change again. When you have the expiry date ICEGATE shows for a scrip, type it on the scrip — it overrides the computed date.
- **Eligibility is yours to decide.** Some export routes (for example advance authorisation, EOU and SEZ exports) have been excluded from RoDTEP at various times. Set the RoDTEP rate to zero on a line that does not qualify.
- **The 30-day drawback follow-up is this tool's convention**, not a statutory period.
- **Not covered:** filing claims, reading ICEGATE, brand-rate drawback, re-export drawback under s. 74, RoSCTL, GST refunds, foreign-currency conversion (enter FOB in rupees as on the shipping bill), and the s. 76 market-value check.
- It is a planning aid, not legal or customs advice. Confirm every figure with ICEGATE, your customs broker or DGFT before you act on it.

MIT licensed.
