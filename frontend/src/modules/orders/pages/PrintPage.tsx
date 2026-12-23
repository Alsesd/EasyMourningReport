/**
 * The filled contract for printing (`/print/order/:id`, without the app's menu): the owner's form «Договір-замовлення
 * на організацію та проведення поховання» with the order's fields, its lines and the sum in words. Blank lines stay
 * where the order has nothing (to fill in by hand). Times and addresses left empty in the order come from the booking.
 * A draft prints with a «ЧЕРНЕТКА» mark.
 */

import type { ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link, useParams } from "react-router-dom";
import { FileSpreadsheet, Printer } from "lucide-react";
import { Button, buttonClass } from "@/ui/Button";
import { QueryError } from "@/ui/QueryError";
import { SkeletonRows } from "@/ui/Skeleton";
import { ordersApi } from "../api";
import { formatCurrency, uk } from "../i18n";
import type { Order } from "../types";
import { amountInWords } from "../words";

const t = uk.orders;

/** The form's own wording, printed when the order leaves the grave size or the kind of burial empty. */
export const GRAVE_SIZE = "стандартний";
export const BURIAL_KIND = "закопування в могилі труни з тілом померлого";

/** Numbered lines of the services table: the order's lines, then empty ones to fill by hand. */
const BLANK_ROWS = 5;

/** The executor named in the owner's form. */
export const EXECUTOR = "Комунальним підприємством «Комбінат комунальних підприємств»";

const MONTHS = ["січня", "лютого", "березня", "квітня", "травня", "червня", "липня", "серпня", "вересня", "жовтня", "листопада", "грудня"];

/** A blank to fill in by hand when the value is empty; the value underlined otherwise. */
function Blank({ value, width = "10rem" }: { value?: string | null; width?: string }) {
  if (value) return <span className="border-b border-black px-1 font-medium">{value}</span>;
  return (
    <span className="inline-block max-w-full border-b border-black align-baseline" style={{ width }}>
      &nbsp;
    </span>
  );
}

/** «20» грудня 2026 року, or blanks. */
function DateText({ iso, suffix = "року" }: { iso?: string; suffix?: string }) {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(iso ?? "");
  if (!m) {
    return (
      <>
        «<Blank width="2rem" />» <Blank width="7rem" /> 20
        <Blank width="2rem" /> {suffix}
      </>
    );
  }
  return (
    <>
      «<Blank value={String(Number(m[3]))} />» <Blank value={MONTHS[Number(m[2]) - 1]} /> {m[1]} {suffix}
    </>
  );
}

const isoOf = (unix: number) => {
  const d = new Date(unix * 1000);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
};

function P({ children, indent = true }: { children: ReactNode; indent?: boolean }) {
  return <p className={indent ? "indent-8" : undefined}>{children}</p>;
}

export function Contract({ order }: { order: Order }) {
  const d = order.details;
  const tr = order.transport;
  const b = order.booking;
  const cemetery = d.cemetery || tr?.carriers?.to || "";
  const bodyAddress = d.body_address || tr?.delivery?.from || b.delivery?.departure || "";
  const bodyTime = d.body_time || b.delivery?.time || "";
  const serviceAddress = d.service_address || tr?.ritual?.name || "";
  const serviceTime = d.service_time || tr?.ritual?.start || b.ritual?.start || (serviceAddress ? d.burial_time : "");
  const signed = order.placed_at ? isoOf(order.placed_at) : "";

  return (
    <article className="contract relative mx-auto max-w-[180mm] print:max-w-none space-y-2 bg-white font-serif text-[12pt] leading-snug text-black">
      {order.status === "draft" && (
        <p className="pointer-events-none absolute right-0 top-8 rotate-[-8deg] border-2 border-red-600 px-2 text-sm font-bold text-red-600">{t.printDraft}</p>
      )}
      {d.provider && <p className="text-center text-[14pt] font-bold uppercase">{d.provider}</p>}
      <p className="text-right">Стіл замовлень{order.id ? ` · №${order.id}` : ""}</p>
      <h1 className="pt-2 text-center font-bold">
        ДОГОВІР-ЗАМОВЛЕННЯ № <Blank value={d.contract_no} width="5rem" />
        <br />
        на організацію та проведення поховання
      </h1>
      <P>
        Цей договір-замовлення відповідно до положень Закону України «Про поховання та похоронну справу» укладено між <b>Замовником</b>{" "}
        <Blank value={d.customer} width="20rem" /> та <b>Виконавцем</b> {EXECUTOR}.
      </P>
      <P>
        Предметом укладання договору-замовлення є: організація та проведення поховання померлого <Blank value={order.deceased} width="24rem" /> (прізвище, ім’я
        та по батькові), свідоцтво про смерть: <Blank value={[d.certificate, d.certificate_issuer].filter(Boolean).join(", ")} width="24rem" /> (номер та дата видачі, ким видано)
      </P>
      <P>
        на кладовищі <Blank value={cemetery} width="22rem" /> (назва населеного пункту) на вул. <Blank value={d.street || d.cemetery_address} width="8rem" />,
        ряд <Blank value={d.row} width="3rem" />, сектор <Blank value={d.sector} width="4rem" />, місце <Blank value={d.plot} width="4rem" />, о{" "}
        <Blank value={d.burial_time} width="3rem" /> годині дня <DateText iso={order.service_date} />.
      </P>
      <P>Розмір могили: {d.grave_size || GRAVE_SIZE}.</P>
      <P>Вид поховання: {d.burial_kind || BURIAL_KIND}.</P>
      <P>Комбінат зобов’язаний:</P>
      <P>1. Організовувати у визначені Замовником терміни надання у зазначених ним обсягах таких послуг з поховання:</P>
      <div className="overflow-x-auto print:overflow-visible">
      <table className="w-full border-collapse text-[10.5pt]">
        <thead>
          <tr>
            {["№ з/п", "Найменування послуги", "Кількість", "Ціна однієї послуги", "ПДВ", "Загальна сума", "Примітка"].map((h) => (
              <th key={h} className="border border-black px-1 py-0.5 font-normal">
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {order.items.map((it, i) => (
            <tr key={it.id}>
              <td className="border border-black px-1 text-center">{i + 1}</td>
              <td className="border border-black px-1">{it.name}</td>
              <td className="border border-black px-1 text-center">{it.quantity}</td>
              <td className="border border-black px-1 text-right">{formatCurrency(it.unit_price_cents)}</td>
              <td className="border border-black px-1 text-center">—</td>
              <td className="border border-black px-1 text-right">{formatCurrency(it.sum_cents)}</td>
              <td className="border border-black px-1" />
            </tr>
          ))}
          {Array.from({ length: Math.max(0, BLANK_ROWS - order.items.length) }, (_, i) => (
            <tr key={`blank${i}`}>
              <td className="h-6 border border-black px-1 text-center">{order.items.length + i + 1}</td>
              {Array.from({ length: 6 }, (_, j) => (
                <td key={j} className="h-6 border border-black" />
              ))}
            </tr>
          ))}
          <tr>
            <td colSpan={5} className="border border-black px-1 text-right font-bold">
              Всього:
            </td>
            <td className="border border-black px-1 text-right font-bold">{formatCurrency(order.sum_cents)}</td>
            <td className="border border-black" />
          </tr>
        </tbody>
      </table>
      </div>
      <P>
        2. Ознайомити <b>Замовника</b> з порядком організації поховання, надання пільг при організації поховання та отримання необхідних послуг, з інформацією
        про захист прав споживачів.
      </P>
      <P>
        3. Забезпечити доставку предметів похоронної належності (додому, до моргу, лікарні, залу прощання тощо) <Blank value={d.goods_address} width="20rem" />{" "}
        о <Blank value={d.goods_time} width="3rem" /> годині <DateText iso={d.goods_address || d.goods_time ? order.service_date : ""} />.
      </P>
      <P>
        4. Подати транспортні засоби для перевезення труни з тілом померлого за такою адресою: <Blank value={bodyAddress} width="20rem" /> о{" "}
        <Blank value={bodyTime} width="3rem" /> годині <DateText iso={bodyAddress || bodyTime ? order.service_date : ""} />.
      </P>
      <P>
        5. Забезпечити прибуття транспорту для обслуговування та організатора обряду за адресою: <Blank value={serviceAddress} width="20rem" /> о{" "}
        <Blank value={serviceTime} width="3rem" /> годині <DateText iso={serviceAddress || serviceTime ? order.service_date : ""} />.
      </P>
      <P>
        6. Забезпечити напис тексту на намогильній (тимчасовій) споруді такого змісту: <Blank value={d.marker} width="24rem" />
      </P>
      <P>7. Забезпечити напис тексту на траурній стрічці до похоронного вінка такого змісту:</P>
      {d.ribbons.length > 0 ? (
        <ol className="list-decimal pl-14">
          {d.ribbons.map((r, i) => (
            <li key={i} className="whitespace-pre-line border-b border-black">
              {r}
            </li>
          ))}
        </ol>
      ) : (
        <p>
          <Blank width="100%" />
        </p>
      )}
      <P>
        8. Інші зобов’язання <Blank value={d.other} width="28rem" />
      </P>
      <P>
        Відповідно до замовлених послуг <b>Замовник</b> зобов’язаний:
      </P>
      <P>вчасно забезпечити оплату послуг та надати комбінату необхідні документи для організації поховання.</P>
      <P>
        Відповідальність <b>Виконавця:</b>
      </P>
      <P>
        якщо <b>Виконавець</b> не виконує, прострочує надання послуги згідно з договором-замовленням, відповідно до Закону України «Про захист прав споживачів»
        за кожний день (годину, якщо тривалість виконання визначена в годинах), він сплачує <b>Замовникові</b> пеню в розмірі <Blank width="6rem" />.
      </P>
      <P>
        За порушення термінів та неякісне надання послуг, установлених договором-замовленням, <b>Виконавець</b> несе відповідальність згідно з вимогами Закону
        України «Про захист прав споживачів».
      </P>
      <P>Порядок вирішення спорів:</P>
      <P>
        спори і розбіжності, які виникають внаслідок виконання цього договору-замовлення, вирішуються шляхом переговорів між учасниками. У разі неурегулювання
        спорів і розбіжностей шляхом переговорів їх розв’язання здійснюється в судовому порядку.
      </P>
      <P>
        З інформацією щодо надання пільг при оформленні поховання та отримання допомоги на поховання <b>Замовник</b> ознайомлений <Blank width="8rem" /> (підпис
        замовника)
      </P>
      <P>
        Вартість послуг становить <Blank value={`${formatCurrency(order.sum_cents)} (${amountInWords(order.sum_cents)})`} width="24rem" />.
      </P>
      <P>
        Кошти отримано:{" "}
        <span className={d.payment === "cash" ? "font-bold underline" : undefined}>
          готівкою чек № <Blank value={d.payment === "cash" ? d.receipt_no : ""} width="5rem" /> від{" "}
          <DateText iso={d.payment === "cash" ? d.receipt_date || order.service_date : ""} suffix="р." />
        </span>
        ; <span className={d.payment === "cashless" ? "font-bold underline" : undefined}>безготівковим перерахунком</span>
        {d.payment === "" && <i> (необхідне підкреслити)</i>}.
      </P>
      <P>
        Договір-замовлення укладено <DateText iso={signed} suffix="р." />
      </P>
      <P>
        Договір-замовлення набирає чинності з моменту його укладання і діє до моменту завершення надання всіх послуг, оплачених <b>Замовником</b>.
      </P>
      <P>Договір підписали:</P>
      <div className="grid grid-cols-2 gap-8 pt-4">
        <p>
          <b>Замовник</b> <Blank width="9rem" />
          <br />
          <span className="text-[10pt]">{d.customer}</span>
        </p>
        <p>
          <b>Виконавець</b> <Blank width="9rem" />
          <br />
          <span className="text-[10pt]">{d.signer}</span>
        </p>
      </div>
    </article>
  );
}

export default function PrintPage() {
  const { id = "" } = useParams();
  const order = useQuery({
    queryKey: ["orders", "order", Number(id)],
    queryFn: () => ordersApi.order(Number(id)),
  });
  return (
    <div className="min-h-screen bg-white px-4 py-6 print:p-0">
      <style>{"@page { size: A4; margin: 15mm 15mm 15mm 20mm; } @media print { body { background: #fff; } }"}</style>
      <div className="mx-auto mb-6 flex max-w-[180mm] flex-wrap items-center gap-3 print:hidden">
        <Button type="button" onClick={() => window.print()} disabled={!order.data}>
          <Printer className="h-4 w-4" aria-hidden="true" />
          {t.printNow}
        </Button>
        <a href={ordersApi.contractXlsxUrl(Number(id))} download className={buttonClass("outline")}>
          <FileSpreadsheet className="h-4 w-4" aria-hidden="true" />
          {t.downloadXlsx}
        </a>
        <Link to={`/admin/orders/${id}`} className="inline-flex min-h-touch items-center px-3 text-sm text-text-main hover:underline">
          {t.printBack}
        </Link>
        <p className="text-sm text-text-muted">{t.printHint}</p>
      </div>
      {order.isPending ? (
        <SkeletonRows rows={8} />
      ) : order.isError ? (
        <QueryError error={order.error} onRetry={() => void order.refetch()} />
      ) : (
        <Contract order={order.data} />
      )}
    </div>
  );
}
