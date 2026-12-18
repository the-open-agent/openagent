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
import {BookOpen, Loader2, Plus, Radar, Settings} from "lucide-react";
import {Link, useNavigate} from "react-router-dom";
import * as BountyBackend from "@/backend/BountyBackend";
import {Badge} from "@/components/ui/badge";
import {Button} from "@/components/ui/button";
import {Input} from "@/components/ui/input";
import {CrudListPage} from "@/components/crud/CrudListPage";
import {dateColumn, linkColumn, textColumn, valueFilters} from "@/components/crud/columns";
import type {ColumnDef} from "@/components/crud/types";
import {clientPaged} from "@/lib/client-table";
import * as Setting from "@/lib/setting";

export const BountyStates = ["Found", "Evaluated", "Skipped", "Working", "Ready", "Failed", "Submitted", "Merged", "Paid", "Rejected"];

const STATE_VARIANTS: Record<string, "default" | "secondary" | "destructive" | "success" | "warning" | "info" | "outline"> = {
  Found: "outline",
  Evaluated: "secondary",
  Skipped: "secondary",
  Working: "info",
  Ready: "warning",
  Failed: "destructive",
  Submitted: "info",
  Merged: "success",
  Paid: "success",
  Rejected: "destructive",
};

export function BountyStateBadge({state}: {state: string}) {
  if (!state) {
    return null;
  }
  return <Badge variant={STATE_VARIANTS[state] ?? "outline"}>{i18next.t(`bounty:State - ${state}`)}</Badge>;
}

export function formatMoney(value: number | undefined, currency = "USD") {
  const amount = Number(value ?? 0);
  const symbol = currency === "CNY" ? "¥" : "$";
  return `${amount < 0 ? "-" : ""}${symbol}${Math.abs(amount).toFixed(2)}`;
}

function Toolbar({refresh}: {refresh: () => void}) {
  const navigate = useNavigate();
  const [url, setUrl] = React.useState("");
  const [adding, setAdding] = React.useState(false);
  const [scanning, setScanning] = React.useState(false);

  const add = () => {
    setAdding(true);
    BountyBackend.addBounty({url}).then((res: any) => {
      if (res.status === "ok") {
        setUrl("");
        if (res.data2) {
          Setting.showMessage("warning", res.data2);
        } else {
          Setting.showMessage("success", i18next.t("general:Successfully added"));
        }
        navigate(`/bounties/${res.data.name}`);
      } else {
        Setting.showMessage("error", `${i18next.t("general:Failed to add")}: ${res.msg}`);
      }
    }).finally(() => setAdding(false));
  };

  const scan = () => {
    setScanning(true);
    BountyBackend.scanBounties().then((res: any) => {
      if (res.status === "ok") {
        Setting.showMessage("success", res.data);
        refresh();
      } else {
        Setting.showMessage("error", res.msg);
      }
    }).finally(() => setScanning(false));
  };

  return (
    <div className="flex flex-wrap items-center gap-2">
      <Input className="h-8 w-80" placeholder="https://github.com/<owner>/<repo>/issues/<number>" value={url} onChange={(e) => setUrl(e.target.value)} />
      <Button size="sm" variant="outline" onClick={add} disabled={adding || !url}>
        {adding ? <Loader2 className="h-4 w-4 animate-spin" /> : <Plus className="h-4 w-4" />}
        {i18next.t("bounty:Add issue")}
      </Button>
      <Button size="sm" onClick={scan} disabled={scanning}>
        {scanning ? <Loader2 className="h-4 w-4 animate-spin" /> : <Radar className="h-4 w-4" />}
        {i18next.t("bounty:Scan now")}
      </Button>
      <Button size="sm" variant="ghost" asChild>
        <Link to="/bounty-setting"><Settings className="h-4 w-4" />{i18next.t("general:Settings")}</Link>
      </Button>
      <Button size="sm" variant="ghost" asChild>
        <a href="/bounty-ledger" target="_blank" rel="noreferrer"><BookOpen className="h-4 w-4" />{i18next.t("bounty:Ledger")}</a>
      </Button>
    </div>
  );
}

export default function BountyListPage() {
  const columns: ColumnDef<any>[] = [
    linkColumn({dataIndex: "name", to: (r) => `/bounties/${r.name}`, width: 220}),
    textColumn({dataIndex: "title", title: i18next.t("general:Title"), searchable: true, width: 320}),
    textColumn({dataIndex: "repo", title: i18next.t("bounty:Repository"), searchable: true, width: 180}),
    {
      dataIndex: "amount",
      title: i18next.t("bounty:Bounty"),
      width: 100,
      sortable: true,
      render: (value) => formatMoney(value),
    },
    {
      dataIndex: "state",
      title: i18next.t("general:State"),
      width: 110,
      sortable: true,
      filters: valueFilters(BountyStates),
      render: (value) => <BountyStateBadge state={value} />,
    },
    {
      dataIndex: "aiPolicy",
      title: i18next.t("bounty:AI policy"),
      width: 110,
      sortable: true,
      filters: valueFilters(["Allowed", "Unknown", "Forbidden"]),
      render: (value) => value ? i18next.t(`bounty:AI policy - ${value}`) : null,
    },
    {dataIndex: "attempts", title: i18next.t("bounty:Others trying"), width: 100, sortable: true},
    {
      dataIndex: "expectedValue",
      title: i18next.t("bounty:Expected value"),
      width: 120,
      sortable: true,
      render: (value, record) => record.evaluatedTime ? formatMoney(value) : null,
    },
    {
      dataIndex: "cost",
      title: i18next.t("store:Cost"),
      width: 100,
      sortable: true,
      render: (value, record) => formatMoney(value, record.costCurrency),
    },
    {
      dataIndex: "income",
      title: i18next.t("bounty:Income"),
      width: 100,
      sortable: true,
      render: (value) => formatMoney(value),
    },
    dateColumn(),
  ];

  return (
    <CrudListPage
      title={i18next.t("bounty:Bounties")}
      description={i18next.t("bounty:Bounties - Description")}
      columns={columns}
      fetch={(q) => clientPaged(BountyBackend.getBounties("admin"), q)}
      editUrl={(r) => `/bounties/${r.name}`}
      remove={(r) => BountyBackend.deleteBounty(r)}
      toolbar={({refresh}) => <Toolbar refresh={refresh} />}
    />
  );
}
