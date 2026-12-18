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
import {ExternalLink, FlaskConical, Loader2, Play, RefreshCw, Send, Square, Wallet} from "lucide-react";
import {Link, useParams} from "react-router-dom";
import * as BountyBackend from "@/backend/BountyBackend";
import {Badge} from "@/components/ui/badge";
import {Button} from "@/components/ui/button";
import {Card, CardContent, CardHeader, CardTitle} from "@/components/ui/card";
import {Checkbox} from "@/components/ui/checkbox";
import {Input} from "@/components/ui/input";
import {Textarea} from "@/components/ui/textarea";
import {SimpleEditPage, type EditField} from "@/components/crud/SimpleEditPage";
import {useStoreOptions} from "@/hooks/use-stores";
import * as Setting from "@/lib/setting";
import {BountyStateBadge, BountyStates, formatMoney} from "@/pages/BountyListPage";

type Ctx = {record: any; reload: () => void};

function useAction() {
  const [running, setRunning] = React.useState("");
  const run = (name: string, action: () => Promise<any>, onOk?: (res: any) => void) => {
    setRunning(name);
    action().then((res: any) => {
      if (res.status === "ok") {
        onOk?.(res);
      } else {
        Setting.showMessage("error", res.msg);
      }
    }).catch((error: any) => {
      Setting.showMessage("error", String(error));
    }).finally(() => setRunning(""));
  };
  return {running, run};
}

function Pre({text, className = "max-h-96"}: {text: string; className?: string}) {
  if (!text) {
    return null;
  }
  return <pre className={`overflow-auto whitespace-pre-wrap break-words rounded-md bg-muted p-3 text-xs ${className}`}>{text}</pre>;
}

function DiffView({diff}: {diff: string}) {
  if (!diff) {
    return <div className="text-sm text-muted-foreground">{i18next.t("bounty:No change yet")}</div>;
  }
  return (
    <pre className="max-h-[600px] overflow-auto rounded-md bg-muted p-3 text-xs">
      {diff.split("\n").map((line, index) => {
        let className = "";
        if (line.startsWith("+") && !line.startsWith("+++")) {
          className = "text-green-700 dark:text-green-400";
        } else if (line.startsWith("-") && !line.startsWith("---")) {
          className = "text-red-700 dark:text-red-400";
        } else if (line.startsWith("@@")) {
          className = "text-blue-700 dark:text-blue-400";
        } else if (line.startsWith("diff --git")) {
          className = "font-semibold";
        }
        return <div key={index} className={className}>{line || " "}</div>;
      })}
    </pre>
  );
}

function EvaluationCard({record, reload}: Ctx) {
  const {running, run} = useAction();
  return (
    <Card>
      <CardHeader className="flex flex-row items-center justify-between pb-3">
        <CardTitle className="text-base">{i18next.t("bounty:Evaluation")}</CardTitle>
        <Button size="sm" variant="outline" disabled={running !== "" || record.state === "Working"} onClick={() => run("evaluate", () => BountyBackend.evaluateBounty(record.owner, record.name), reload)}>
          {running ? <Loader2 className="h-4 w-4 animate-spin" /> : <RefreshCw className="h-4 w-4" />}
          {i18next.t("bounty:Evaluate again")}
        </Button>
      </CardHeader>
      <CardContent className="space-y-3 text-sm">
        <div className="grid grid-cols-2 gap-3 md:grid-cols-5">
          <div><div className="text-muted-foreground">{i18next.t("bounty:AI policy")}</div><div>{record.aiPolicy ? i18next.t(`bounty:AI policy - ${record.aiPolicy}`) : "-"}</div></div>
          <div><div className="text-muted-foreground">{i18next.t("bounty:Others trying")}</div><div>{record.attempts}</div></div>
          <div><div className="text-muted-foreground">{i18next.t("bounty:Has tests")}</div><div>{record.hasTests ? i18next.t("bounty:Yes") : i18next.t("bounty:No")}</div></div>
          <div><div className="text-muted-foreground">{i18next.t("bounty:Success rate")}</div><div>{Math.round((record.successRate ?? 0) * 100)}%</div></div>
          <div><div className="text-muted-foreground">{i18next.t("bounty:Expected value")}</div><div>{formatMoney(record.expectedValue)}</div></div>
        </div>
        {record.aiPolicyNote ? <div className="text-muted-foreground">{record.aiPolicyNote}</div> : null}
        <Pre text={record.evaluationText} className="max-h-60" />
      </CardContent>
    </Card>
  );
}

function WorkCard({record, reload}: Ctx) {
  const {running, run} = useAction();
  const [instruction, setInstruction] = React.useState("");
  const working = record.state === "Working";
  const canStart = ["Found", "Evaluated", "Skipped", "Ready", "Failed"].includes(record.state) && record.aiPolicy !== "Forbidden";
  const continuing = record.summary !== "" && record.summary !== undefined;

  return (
    <Card>
      <CardHeader className="flex flex-row items-center justify-between pb-3">
        <CardTitle className="text-base">{i18next.t("bounty:Work")}</CardTitle>
        <div className="flex items-center gap-2">
          {record.chat ? (
            <Button size="sm" variant="ghost" asChild>
              <Link to={`/chat/${record.chat}`}><ExternalLink className="h-4 w-4" />{i18next.t("bounty:Open the chat")}</Link>
            </Button>
          ) : null}
          {working ? (
            <Button size="sm" variant="destructive" disabled={running !== ""} onClick={() => run("cancel", () => BountyBackend.cancelBountyWork(record.owner, record.name), reload)}>
              <Square className="h-4 w-4" />{i18next.t("general:Cancel")}
            </Button>
          ) : null}
        </div>
      </CardHeader>
      <CardContent className="space-y-3 text-sm">
        <div className="flex flex-wrap items-center gap-3 text-muted-foreground">
          <BountyStateBadge state={record.state} />
          {working ? <span className="inline-flex items-center gap-1"><Loader2 className="h-4 w-4 animate-spin" />{i18next.t("bounty:The agent is working")}</span> : null}
          <span>{i18next.t("store:Cost")}: {formatMoney(record.cost, record.costCurrency)}</span>
          {record.workdir ? <span className="break-all">{record.workdir} ({record.branch})</span> : null}
        </div>
        {record.errorText ? <div className="whitespace-pre-wrap text-destructive">{record.errorText}</div> : null}
        {canStart ? (
          <div className="space-y-2">
            {continuing ? <Textarea rows={3} placeholder={i18next.t("bounty:Instruction placeholder")} value={instruction} onChange={(e) => setInstruction(e.target.value)} /> : null}
            <Button size="sm" disabled={running !== ""} onClick={() => run("start", () => BountyBackend.startBountyWork(record.owner, record.name, instruction), () => {
              setInstruction("");
              reload();
            })}>
              {running === "start" ? <Loader2 className="h-4 w-4 animate-spin" /> : <Play className="h-4 w-4" />}
              {continuing ? i18next.t("bounty:Continue work") : i18next.t("bounty:Start work")}
            </Button>
          </div>
        ) : null}
        {record.summary ? (
          <div className="space-y-1">
            <div className="font-medium">{i18next.t("bounty:Agent summary")}</div>
            <Pre text={record.summary} />
          </div>
        ) : null}
      </CardContent>
    </Card>
  );
}

function ReviewCard({record, reload}: Ctx) {
  const {running, run} = useAction();
  const [testCommand, setTestCommand] = React.useState(record.testCommand ?? "");
  React.useEffect(() => setTestCommand(record.testCommand ?? ""), [record.testCommand]);

  return (
    <Card>
      <CardHeader className="pb-3"><CardTitle className="text-base">{i18next.t("bounty:Review")}</CardTitle></CardHeader>
      <CardContent className="space-y-4 text-sm">
        <DiffView diff={record.diff} />
        <div className="space-y-2">
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-medium">{i18next.t("bounty:Tests")}</span>
            {record.testOutput ? <Badge variant={record.testPassed ? "success" : "destructive"}>{record.testPassed ? i18next.t("store:Passed") : i18next.t("bounty:Not passed")}</Badge> : null}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Input className="h-8 max-w-xl font-mono" value={testCommand} onChange={(e) => setTestCommand(e.target.value)} placeholder="go test ./..." />
            <Button size="sm" variant="outline" disabled={running !== "" || !record.workdir || record.state === "Working"} onClick={() => run("test", () => BountyBackend.runBountyTests(record.owner, record.name, testCommand), reload)}>
              {running ? <Loader2 className="h-4 w-4 animate-spin" /> : <FlaskConical className="h-4 w-4" />}
              {i18next.t("bounty:Run tests")}
            </Button>
          </div>
          <Pre text={record.testOutput} />
        </div>
      </CardContent>
    </Card>
  );
}

function SubmitCard({record, reload}: Ctx) {
  const {running, run} = useAction();
  const [prTitle, setPrTitle] = React.useState(record.prTitle ?? "");
  const [prBody, setPrBody] = React.useState(record.prBody ?? "");
  const [postAttempt, setPostAttempt] = React.useState(true);
  const [income, setIncome] = React.useState<string>(record.amount ? String(record.amount) : "");
  React.useEffect(() => {
    setPrTitle(record.prTitle ?? "");
    setPrBody(record.prBody ?? "");
  }, [record.prTitle, record.prBody]);

  const problems: string[] = [];
  if (record.state !== "Ready") {
    problems.push(i18next.t("bounty:Not ready to submit"));
  }
  if (!record.testPassed) {
    problems.push(i18next.t("bounty:Tests must pass"));
  }
  if (record.aiPolicy === "Forbidden") {
    problems.push(i18next.t("bounty:AI not accepted"));
  }

  return (
    <Card>
      <CardHeader className="pb-3"><CardTitle className="text-base">{i18next.t("bounty:Submit")}</CardTitle></CardHeader>
      <CardContent className="space-y-3 text-sm">
        {record.prUrl ? (
          <div className="flex flex-wrap items-center gap-3">
            <a className="inline-flex items-center gap-1 text-primary underline-offset-4 hover:underline" href={record.prUrl} target="_blank" rel="noreferrer">
              <ExternalLink className="h-4 w-4" />{record.prUrl}
            </a>
            <BountyStateBadge state={record.state} />
          </div>
        ) : (
          <>
            <div className="text-muted-foreground">{i18next.t("bounty:Submit - Description")}</div>
            <Input value={prTitle} onChange={(e) => setPrTitle(e.target.value)} placeholder={i18next.t("bounty:Pull request title")} />
            <Textarea rows={10} value={prBody} onChange={(e) => setPrBody(e.target.value)} placeholder={i18next.t("bounty:Pull request description")} />
            {record.source === "Algora" ? (
              <label className="flex items-center gap-2">
                <Checkbox checked={postAttempt} onCheckedChange={(checked) => setPostAttempt(checked === true)} />
                {i18next.t("bounty:Post /attempt on the issue")}
              </label>
            ) : null}
            {problems.length > 0 ? <ul className="list-disc pl-5 text-muted-foreground">{problems.map((problem) => <li key={problem}>{problem}</li>)}</ul> : null}
            <Button disabled={running !== "" || problems.length > 0} onClick={() => {
              if (!window.confirm(i18next.t("bounty:Submit - Confirm"))) {
                return;
              }
              run("submit", () => BountyBackend.submitBounty(record.owner, record.name, prTitle, prBody, postAttempt), reload);
            }}>
              {running === "submit" ? <Loader2 className="h-4 w-4 animate-spin" /> : <Send className="h-4 w-4" />}
              {i18next.t("bounty:Open pull request")}
            </Button>
          </>
        )}
        {record.state === "Merged" || record.state === "Submitted" || record.state === "Paid" ? (
          <div className="flex flex-wrap items-center gap-2 border-t pt-3">
            <span>{i18next.t("bounty:Income")}</span>
            <Input className="h-8 w-32" type="number" step="0.01" value={income} onChange={(e) => setIncome(e.target.value)} />
            <span className="text-muted-foreground">USD</span>
            <Button size="sm" variant="outline" disabled={running !== ""} onClick={() => run("paid", () => BountyBackend.markBountyPaid(record.owner, record.name, Number(income)), reload)}>
              <Wallet className="h-4 w-4" />{i18next.t("bounty:Mark as paid")}
            </Button>
          </div>
        ) : null}
      </CardContent>
    </Card>
  );
}

function AutoReload({record, reload}: Ctx) {
  React.useEffect(() => {
    if (record.state !== "Working") {
      return;
    }
    const timer = window.setInterval(reload, 5000);
    return () => window.clearInterval(timer);
  }, [record.state, reload]);
  return null;
}

export default function BountyEditPage() {
  const {bountyName = ""} = useParams();
  const storeOptions = useStoreOptions();

  const fields: EditField[] = [
    {type: "text", name: "name", labelKey: "general:Name", disabled: () => true},
    {type: "text", name: "title", labelKey: "general:Title"},
    {type: "url", name: "url", labelKey: "bounty:Issue", disabled: () => true},
    {type: "text", name: "repo", labelKey: "bounty:Repository", disabled: () => true},
    {type: "number", name: "amount", labelKey: "bounty:Bounty", step: "1", suffix: "USD"},
    {
      type: "select",
      name: "state",
      labelKey: "general:State",
      options: () => BountyStates.filter((state) => state !== "Working").map((value) => ({value, label: i18next.t(`bounty:State - ${value}`)})),
      disabled: (ctx) => ctx.record.state === "Working",
    },
    {type: "select", name: "store", labelKey: "bounty:Agent", options: () => storeOptions},
    {type: "text", name: "testCommand", labelKey: "bounty:Test command"},
    {type: "url", name: "prUrl", labelKey: "bounty:Pull request"},
    {type: "number", name: "income", labelKey: "bounty:Income", step: "0.01", suffix: "USD"},
    {type: "switch", name: "isPublic", labelKey: "bounty:Show in ledger"},
    {type: "textarea", name: "note", labelKey: "migration:Note", rows: 3},
  ];

  return (
    <SimpleEditPage
      titleKey="bounty:Edit Bounty"
      backTo="/bounties"
      deps={[bountyName]}
      fields={fields}
      fetch={() => BountyBackend.getBounty("admin", bountyName)}
      add={(record) => BountyBackend.addBounty(record)}
      update={(record) => BountyBackend.updateBounty("admin", bountyName, record)}
    >
      {(ctx) => ctx.mode === "add" ? null : (
        <div className="mt-6 space-y-4">
          <AutoReload record={ctx.record} reload={ctx.reload} />
          <Card>
            <CardContent className="space-y-2 pt-6 text-sm">
              <a className="inline-flex items-center gap-1 font-medium text-primary underline-offset-4 hover:underline" href={ctx.record.url} target="_blank" rel="noreferrer">
                <ExternalLink className="h-4 w-4" />{ctx.record.repo} #{ctx.record.issueNumber}: {ctx.record.title}
              </a>
              <div className="flex flex-wrap gap-2">
                <Badge variant="outline">{ctx.record.source}</Badge>
                <Badge variant="outline">{formatMoney(ctx.record.amount)}</Badge>
                <Badge variant="outline">★ {ctx.record.repoStars}</Badge>
                {(ctx.record.labels ?? []).map((label: string) => <Badge key={label} variant="secondary">{label}</Badge>)}
              </div>
              <Pre text={ctx.record.body} className="max-h-60" />
            </CardContent>
          </Card>
          <EvaluationCard record={ctx.record} reload={ctx.reload} />
          <WorkCard record={ctx.record} reload={ctx.reload} />
          <ReviewCard record={ctx.record} reload={ctx.reload} />
          <SubmitCard record={ctx.record} reload={ctx.reload} />
        </div>
      )}
    </SimpleEditPage>
  );
}
