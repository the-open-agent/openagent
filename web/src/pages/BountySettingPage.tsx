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
import * as BountyBackend from "@/backend/BountyBackend";
import * as ProviderBackend from "@/backend/ProviderBackend";
import {SimpleEditPage, type EditField} from "@/components/crud/SimpleEditPage";
import {useStoreOptions} from "@/hooks/use-stores";

export default function BountySettingPage() {
  const storeOptions = useStoreOptions();
  const [providers, setProviders] = React.useState<any[]>([]);

  React.useEffect(() => {
    ProviderBackend.getProviders("admin").then((res: any) => {
      if (res.status === "ok") {
        setProviders((res.data ?? []).filter((provider: any) => provider.category === "Model"));
      }
    });
  }, []);

  const fields: EditField[] = [
    {type: "switch", name: "isEnabled", labelKey: "bounty:Scan automatically"},
    {type: "password", name: "githubToken", labelKey: "bounty:GitHub token"},
    {type: "text", name: "githubUser", labelKey: "bounty:GitHub user", disabled: () => true},
    {type: "select", name: "store", labelKey: "bounty:Agent", options: () => storeOptions},
    {
      type: "select",
      name: "modelProvider",
      labelKey: "bounty:Evaluation model",
      options: () => [{value: "", label: i18next.t("bounty:Same as the agent")}, ...providers.map((provider) => ({value: provider.name, label: provider.displayName ? `${provider.displayName} (${provider.name})` : provider.name}))],
    },
    {type: "tags", name: "queries", labelKey: "bounty:Search queries"},
    {type: "tags", name: "excludedRepos", labelKey: "bounty:Excluded repositories", placeholder: "owner/repo, owner/*"},
    {type: "number", name: "minAmount", labelKey: "bounty:Minimum bounty", step: "1", suffix: "USD"},
    {type: "number", name: "minStars", labelKey: "bounty:Minimum stars", step: "1"},
    {type: "number", name: "maxAttempts", labelKey: "bounty:Skip when others trying", step: "1"},
    {type: "number", name: "radarIntervalHours", labelKey: "bounty:Scan interval", step: "1", suffix: "h"},
    {type: "switch", name: "autoEvaluate", labelKey: "bounty:Evaluate automatically"},
    {type: "select", name: "costCurrency", labelKey: "bounty:Cost currency", options: () => [{value: "CNY", label: "CNY"}, {value: "USD", label: "USD"}]},
    {type: "number", name: "cnyPerUsd", labelKey: "bounty:CNY per USD", step: "0.01"},
    {type: "number", name: "monthlyBudget", labelKey: "bounty:Monthly budget", step: "1"},
    {type: "number", name: "maxCostPerBounty", labelKey: "bounty:Cost cap per bounty", step: "1"},
    {type: "number", name: "testTimeout", labelKey: "bounty:Test timeout", step: "1", suffix: "min"},
    {type: "switch", name: "isLedgerPublic", labelKey: "bounty:Public ledger"},
    {type: "text", name: "ledgerTitle", labelKey: "bounty:Ledger title"},
    {type: "textarea", name: "ledgerDescription", labelKey: "bounty:Ledger description", rows: 3},
    {type: "text", name: "lastScanTime", labelKey: "bounty:Last scan", disabled: () => true},
    {type: "textarea", name: "lastScanResult", labelKey: "bounty:Last scan result", rows: 2, disabled: () => true},
  ];

  return (
    <SimpleEditPage
      titleKey="bounty:Bounty Settings"
      backTo="/bounties"
      fields={fields}
      fetch={() => BountyBackend.getBountySetting()}
      add={(record) => BountyBackend.updateBountySetting(record)}
      update={(record) => BountyBackend.updateBountySetting(record)}
    />
  );
}
