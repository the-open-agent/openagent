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

import * as Setting from "@/lib/setting";

function get(path: string) {
  return fetch(`${Setting.ServerUrl}/api/${path}`, {
    method: "GET",
    credentials: "include",
    headers: {
      "Accept-Language": Setting.getAcceptLanguage(),
    },
  }).then(res => Setting.handleFetchResponse(res));
}

function post(path: string, body?: any) {
  return fetch(`${Setting.ServerUrl}/api/${path}`, {
    method: "POST",
    credentials: "include",
    headers: {
      "Accept-Language": Setting.getAcceptLanguage(),
    },
    body: body === undefined ? undefined : JSON.stringify(Setting.deepCopy(body)),
  }).then(res => Setting.handleFetchResponse(res));
}

function id(owner: string, name: string) {
  return `${owner}/${encodeURIComponent(name)}`;
}

export function getBounties(owner: string) {
  return get(`get-bounties?owner=${owner}`);
}

export function getBounty(owner: string, name: string) {
  return get(`get-bounty?id=${id(owner, name)}`);
}

export function updateBounty(owner: string, name: string, bounty: any) {
  return post(`update-bounty?id=${id(owner, name)}`, bounty);
}

export function addBounty(bounty: any) {
  return post("add-bounty", bounty);
}

export function deleteBounty(bounty: any) {
  return post("delete-bounty", bounty);
}

export function scanBounties() {
  return post("scan-bounties");
}

export function evaluateBounty(owner: string, name: string) {
  return post(`evaluate-bounty?id=${id(owner, name)}`);
}

export function startBountyWork(owner: string, name: string, instruction: string) {
  return post(`start-bounty-work?id=${id(owner, name)}`, {instruction});
}

export function cancelBountyWork(owner: string, name: string) {
  return post(`cancel-bounty-work?id=${id(owner, name)}`);
}

export function runBountyTests(owner: string, name: string, testCommand: string) {
  return post(`run-bounty-tests?id=${id(owner, name)}`, {testCommand});
}

export function submitBounty(owner: string, name: string, prTitle: string, prBody: string, postAttempt: boolean) {
  return post(`submit-bounty?id=${id(owner, name)}`, {prTitle, prBody, postAttempt});
}

export function markBountyPaid(owner: string, name: string, income: number) {
  return post(`mark-bounty-paid?id=${id(owner, name)}`, {income});
}

export function getBountySetting() {
  return get("get-bounty-setting");
}

export function updateBountySetting(setting: any) {
  return post("update-bounty-setting", setting);
}

export function getBountyLedger() {
  return get("get-bounty-ledger");
}
