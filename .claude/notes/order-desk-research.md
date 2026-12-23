# Order desk: short orders, advance booking, numbers, provider tag, one schedule, better pickers (2026-12-23)

Owner's request: today the desk works from Excel files that differ from case to case. Wanted: a settable order number; a tag
with the name of a private ritual provider (there are four) at the top; a short order (dates, goods, services, cemetery) with
a reminder about the rest; booking a slot ahead with minimum data; one abstraction for the rites schedule; ergonomic date
and time choosing.

## Evidence (observation; confidence)

1. Calendar beats typing on correctness, and typing and dropdowns on speed, for most date tasks; best for near dates where
   the weekday matters (US Census 2026 working paper; one study). *Probable.* Typing should stay possible (NN/g, EU library).
2. Our own code: the day was a `<select>` of 124 options; hall times were one flat grid of up to 34 buttons, 06:00–23:00. *Fact.*
3. Time slots: group by part of the day, lead with free ones (practitioner articles, Baymard). *Speculative* for a trained desk.
4. Funeral software captures a "first call" (who, where, contact) and completes the case later (Passare). Vendor source. *Probable.*
5. Long work done in several sittings needs a visible list of what is left (GOV.UK "complete multiple tasks"). *Established* pattern.

Gaps: nobody watched the owner's desk work; no source on long tentative holds; the provider names and the scope of numbering
(per division or company-wide) are assumed. What would change the plan: numbering turning out company-wide; providers wanting
their own login; no-shows on advance bookings (then they need an expiry).

## Mental model

One order that ripens: **booked → draft → placed (something still to fill) → complete**. Never a second entity to convert.

## Decisions (option chosen / rejected, tradeoff)

| Question | Chosen | Rejected |
|---|---|---|
| Advance booking | a draft with `reserved` | separate table: needs conversion, two lists |
| What it holds | the hall until the end of the day | cars too: a hold refuses even military orders |
| Short order | same form, «Коротко» shows 4 parts; server flag `short` | second form: two truths |
| Missing parts | server computes the list; card, «Потрібна дія», daily digest | client-only hints |
| Numbers | per division: prefix + next, off until set; typed number wins; duplicates refused | company-wide counter |
| Provider | managed list, id + name kept on the order | hardcoded four names |
| Schedule | `core.Bookings.Rituals`: every hall use whatever its source, orders add details | orders-only list |
| Day | strip of near days + calendar + typing, shared `ui/DayPicker` | native control (browser language) |
| Time | morning/day/evening, rare hours folded; short typing («9» → 09:00) | drum/wheel picker |

Order of work: schema+contract → orders API → pickers → form/quick booking → schedule → settings → docs.

The «Коротко» view was dropped the same day at the owner's word: one form whose required fields are those of their example
contract. The rest was built 2026-12-23 as planned; how it works is in `docs/modules/orders.md`. Sources: census.gov working paper rsm2026-08; nngroup.com
date-input; ec.europa.eu component library (datepicker); baymard.com time-booking-interface; support.passare.com glossary;
design-system.service.gov.uk (complete multiple tasks, task list).
