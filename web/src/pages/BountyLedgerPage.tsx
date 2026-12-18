// Copyright 2026 The OpenAgent Authors. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

import * as React from "react";
import i18next from "i18next";
import {Bar, BarChart, CartesianGrid, Legend, ResponsiveContainer, Tooltip, XAxis, YAxis} from "recharts";
import * as BountyBackend from "@/backend/BountyBackend";
import {Card, CardContent, CardHeader, CardTitle} from "@/components/ui/card";
import {Table, TableBody, TableCell, TableHead, TableHeader, TableRow} from "@/components/ui/table";
import {chartColor} from "@/components/charts/TrendChart";
import {Loading} from "@/components/common/Loading";
import {BountyStateBadge, formatMoney} from "@/pages/BountyListPage";

function Stat({label, value, hint}: {label: string; value: React.ReactNode; hint?: React.ReactNode}) {
  return (
    <Card>
      <CardContent className="space-y-1 pt-5">
        <div className="text-xs text-muted-foreground">{label}</div>
        <div className="text-2xl font-semibold tabular-nums">{value}</div>
        {hint ? <div className="text-xs text-muted-foreground">{hint}</div> : null}
      </CardContent>
    </Card>
  );
}

export default function BountyLedgerPage() {
  const [ledger, setLedger] = React.useState<any>(null);
  const [error, setError] = React.useState("");

  React.useEffect(() => {
    BountyBackend.getBountyLedger().then((res: any) => {
      if (res.status === "ok") {
        setLedger(res.data);
        document.title = res.data.title;
      } else {
        setError(res.msg);
      }
    }).catch((e: any) => setError(String(e)));
  }, []);

  if (error) {
    return <div className="mx-auto max-w-3xl p-10 text-center text-muted-foreground">{error}</div>;
  }
  if (!ledger) {
    return <Loading className="min-h-screen" />;
  }

  const income = i18next.t("bounty:Income");
  const cost = i18next.t("store:Cost");
  const months = (ledger.months ?? []).map((month: any) => ({month: month.month, [income]: Number(month.income.toFixed(2)), [cost]: Number(month.costUsd.toFixed(2))}));
  const funnel: [string, number][] = [
    [i18next.t("bounty:State - Found"), ledger.found],
    [i18next.t("bounty:State - Evaluated"), ledger.evaluated],
    [i18next.t("bounty:State - Skipped"), ledger.skipped],
    [i18next.t("bounty:Attempted"), ledger.attempted],
    [i18next.t("bounty:State - Submitted"), ledger.submitted],
    [i18next.t("bounty:State - Merged"), ledger.merged],
    [i18next.t("bounty:State - Paid"), ledger.paid],
    [i18next.t("bounty:State - Rejected"), ledger.rejected],
  ];

  return (
    <div className="mx-auto max-w-6xl space-y-6 px-4 py-10">
      <div className="space-y-2">
        <h1 className="text-3xl font-semibold tracking-tight">{ledger.title}</h1>
        {ledger.description ? <p className="whitespace-pre-wrap text-muted-foreground">{ledger.description}</p> : null}
        <p className="text-xs text-muted-foreground">
          {i18next.t("bounty:Ledger - Note", {rate: ledger.cnyPerUsd})}
          {ledger.updatedTime ? ` ${i18next.t("bounty:Updated")}: ${ledger.updatedTime.slice(0, 16).replace("T", " ")}` : ""}
        </p>
      </div>

      <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
        <Stat label={i18next.t("bounty:Income")} value={formatMoney(ledger.income)} />
        <Stat label={i18next.t("bounty:Model cost")} value={formatMoney(ledger.costUsd)} hint={formatMoney(ledger.costCny, "CNY")} />
        <Stat label={i18next.t("bounty:Net")} value={<span className={ledger.net < 0 ? "text-destructive" : "text-success"}>{formatMoney(ledger.net)}</span>} />
        <Stat label={i18next.t("bounty:Merged / attempted")} value={`${ledger.merged} / ${ledger.attempted}`} />
      </div>

      <Card>
        <CardHeader className="pb-2"><CardTitle className="text-base">{i18next.t("bounty:Funnel")}</CardTitle></CardHeader>
        <CardContent className="grid grid-cols-4 gap-3 text-sm md:grid-cols-8">
          {funnel.map(([label, value]) => (
            <div key={label}>
              <div className="text-muted-foreground">{label}</div>
              <div className="text-lg font-medium tabular-nums">{value}</div>
            </div>
          ))}
        </CardContent>
      </Card>

      {months.length > 0 ? (
        <Card>
          <CardHeader className="pb-2"><CardTitle className="text-base">{i18next.t("bounty:By month")} (USD)</CardTitle></CardHeader>
          <CardContent>
            <div style={{height: 260}}>
              <ResponsiveContainer width="100%" height="100%">
                <BarChart data={months} margin={{top: 8, right: 8, bottom: 0, left: -8}}>
                  <CartesianGrid vertical={false} stroke="hsl(var(--border))" />
                  <XAxis dataKey="month" tickLine={false} axisLine={{stroke: "hsl(var(--border))"}} tick={{fill: "hsl(var(--muted-foreground))", fontSize: 11}} />
                  <YAxis tickLine={false} axisLine={false} tick={{fill: "hsl(var(--muted-foreground))", fontSize: 11}} width={48} />
                  <Tooltip cursor={{fill: "hsl(var(--muted))"}} contentStyle={{background: "hsl(var(--popover))", border: "1px solid hsl(var(--border))", borderRadius: 6, fontSize: 12, color: "hsl(var(--popover-foreground))"}} />
                  <Legend wrapperStyle={{fontSize: 12, color: "hsl(var(--muted-foreground))"}} />
                  <Bar dataKey={income} fill={chartColor(0)} radius={[3, 3, 0, 0]} isAnimationActive={false} />
                  <Bar dataKey={cost} fill={chartColor(1)} radius={[3, 3, 0, 0]} isAnimationActive={false} />
                </BarChart>
              </ResponsiveContainer>
            </div>
          </CardContent>
        </Card>
      ) : null}

      <Card>
        <CardHeader className="pb-2"><CardTitle className="text-base">{i18next.t("bounty:Every bounty the agent worked on")}</CardTitle></CardHeader>
        <CardContent>
          {(ledger.items ?? []).length === 0 ? (
            <div className="py-6 text-center text-sm text-muted-foreground">{i18next.t("bounty:Nothing yet")}</div>
          ) : (
            <div className="overflow-auto">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{i18next.t("migration:Started")}</TableHead>
                    <TableHead>{i18next.t("general:Title")}</TableHead>
                    <TableHead className="text-right">{i18next.t("bounty:Bounty")}</TableHead>
                    <TableHead>{i18next.t("general:State")}</TableHead>
                    <TableHead className="text-right">{i18next.t("store:Cost")}</TableHead>
                    <TableHead className="text-right">{i18next.t("bounty:Income")}</TableHead>
                    <TableHead>{i18next.t("bounty:Pull request")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {ledger.items.map((item: any) => (
                    <TableRow key={item.name}>
                      <TableCell className="whitespace-nowrap tabular-nums">{item.workStartedTime.slice(0, 10)}</TableCell>
                      <TableCell className="min-w-64">
                        <a className="underline-offset-4 hover:underline" href={item.url} target="_blank" rel="noreferrer">{item.repo}: {item.title}</a>
                        {item.note ? <div className="text-xs text-muted-foreground">{item.note}</div> : null}
                      </TableCell>
                      <TableCell className="text-right tabular-nums">{formatMoney(item.amount)}</TableCell>
                      <TableCell><BountyStateBadge state={item.state} /></TableCell>
                      <TableCell className="text-right tabular-nums">{formatMoney(item.cost, item.costCurrency)}</TableCell>
                      <TableCell className="text-right tabular-nums">{item.income ? formatMoney(item.income) : "-"}</TableCell>
                      <TableCell>{item.prUrl ? <a className="text-primary underline-offset-4 hover:underline" href={item.prUrl} target="_blank" rel="noreferrer">#{item.prUrl.split("/").pop()}</a> : "-"}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
        </CardContent>
      </Card>

      <p className="text-center text-xs text-muted-foreground">
        <a className="underline-offset-4 hover:underline" href="https://github.com/the-open-agent/openagent" target="_blank" rel="noreferrer">OpenAgent</a>
      </p>
    </div>
  );
}
