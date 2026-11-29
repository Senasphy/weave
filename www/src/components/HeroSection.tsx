"use client";

import React, { useState } from "react";
import { ArrowRight, Check } from "lucide-react";

const stackItems = [
  { name: "Google Gemini 3.8", sub: "Flash & Pro Reasoning" },
  { name: "Anthropic Opus 5.5", sub: "Agentic Tool Calling" },
  { name: "OpenAI GPT-6.1 Sol", sub: "Structured Outputs & Reasoning" },
  { name: "PostgreSQL 15+", sub: "Durable Event Store" },
  { name: "Google CEL", sub: "Type-Safe Conditions" },
  { name: "React Flow", sub: "Visual Graph Canvas" },
];

export function HeroSection() {
  const [gateApproved, setGateApproved] = useState<boolean>(false);

  return (
    <div className="relative pt-24 md:pt-28 pb-8 lg:pb-10 overflow-hidden border-b border-cloud-200 dark:border-cloud-50/10 lg:min-h-screen lg:flex lg:flex-col lg:justify-between">
      <div className="mx-auto max-w-[1240px] px-4 sm:px-6 w-full lg:flex-1 lg:flex lg:flex-col lg:justify-between">
        {/* Main Hero Split */}
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-8 lg:gap-12 items-center lg:flex-1 lg:my-auto py-6 lg:py-8">
          {/* Copy Column */}
          <div className="lg:col-span-5 flex flex-col justify-center">
            <h1 className="font-display font-medium text-[38px] sm:text-[48px] lg:text-[56px] leading-[1.05] tracking-[-0.03em] text-umber-800 dark:text-cloud-50">
              <span className="block">Reliable AI workflows.</span>
              <span className="block text-mid-brown dark:text-cloud-300">Zero setup.</span>
            </h1>

            <p className="mt-4 text-[15px] sm:text-[16px] leading-relaxed text-mid-brown dark:text-cloud-300 max-w-md">
              Design, test, and run multi-agent workflows in the cloud. Guard against runaway costs with hard budget caps and human approval gates.
            </p>

            <div className="mt-7 flex flex-wrap items-center gap-3">
              <a
                href="https://weave-orchestrator-main.vercel.app"
                className="inline-flex h-10 items-center justify-center gap-1.5 rounded-[4px] bg-umber-800 px-5 text-[13px] font-medium text-cloud-50 hover:bg-umber-700 dark:bg-cloud-100 dark:text-umber-900 dark:hover:bg-cloud-50 transition-colors"
              >
                <span>Launch Studio</span>
                <ArrowRight className="size-3.5" />
              </a>

              <a
                href="https://weave-documentation.vercel.app"
                target="_blank"
                rel="noreferrer"
                className="inline-flex h-10 items-center justify-center rounded-[4px] border border-cloud-300 bg-transparent px-5 text-[13px] font-medium text-umber-800 hover:bg-cloud-100/60 dark:border-cloud-50/20 dark:text-cloud-200 dark:hover:bg-cloud-50/5 transition-colors"
              >
                Documentation
              </a>
            </div>
          </div>

          {/* Right Architectural Workflow Dossier */}
          <div className="lg:col-span-7">
            <div className="border border-cloud-200 dark:border-cloud-50/15 bg-cloud-100/70 dark:bg-umber-800/80">
              {/* Top Specification Bar */}
              <div className="flex items-center justify-between px-5 py-3 border-b border-cloud-200 dark:border-cloud-50/15 bg-cloud-50 dark:bg-umber-900 text-[12px]">
                <div className="flex items-center gap-3">
                  <span className="font-medium text-umber-800 dark:text-cloud-100">
                    support_triage.json
                  </span>
                  <span className="text-cloud-400 dark:text-cloud-500">/</span>
                  <span className="text-mid-brown dark:text-cloud-300">
                    run_8412
                  </span>
                </div>
                <div className="text-[11px] font-medium text-mid-brown dark:text-cloud-300 border border-cloud-200 dark:border-cloud-50/15 px-2 py-0.5 rounded-[2px] bg-cloud-100/60 dark:bg-umber-800">
                  {gateApproved ? "Resumed" : "Awaiting Gate"}
                </div>
              </div>

              {/* CAD Grid Execution Canvas */}
              <div className="relative p-5 sm:p-6">
                <div className="absolute inset-0 cad-grid opacity-30 pointer-events-none" />

                <div className="relative space-y-0">
                  {/* Step 01 */}
                  <div className="border border-cloud-200 dark:border-cloud-50/15 bg-cloud-50 dark:bg-umber-900 p-4 flex items-center justify-between gap-4">
                    <div className="flex items-start gap-3 min-w-0">
                      <span className="flex size-6 shrink-0 items-center justify-center border border-cloud-300 dark:border-cloud-50/25 text-[10px] font-medium text-umber-800 dark:text-cloud-100 tabular-nums mt-0.5">
                        01
                      </span>
                      <div className="min-w-0">
                        <div className="flex items-center gap-2">
                          <span className="text-[13px] font-medium text-umber-800 dark:text-cloud-50">
                            extract_ticket
                          </span>
                          <span className="text-[11px] text-mid-brown dark:text-cloud-400 border border-cloud-200 dark:border-cloud-50/15 px-1.5 py-0.5 rounded-[2px]">
                            Agent
                          </span>
                        </div>
                        <div className="text-[12.5px] text-mid-brown dark:text-cloud-300 mt-1 truncate">
                          Gemini 3.8 Flash &middot; parsed amount_usd: 150.00
                        </div>
                      </div>
                    </div>
                    <span className="text-[11px] font-medium text-mid-brown dark:text-cloud-300 shrink-0">
                      Checkpointed
                    </span>
                  </div>

                  {/* Connector */}
                  <div className="flex items-center justify-between px-7 h-6">
                    <div className="w-px h-full bg-cloud-300 dark:bg-cloud-50/20" />
                    <span className="text-[11px] text-mid-brown dark:text-cloud-400 bg-cloud-100/90 dark:bg-umber-800/90 px-2 py-0.5 border border-cloud-200 dark:border-cloud-50/15 rounded-[2px]">
                      CEL: out.amount_usd &gt; 100
                    </span>
                  </div>

                  {/* Step 02: Human Gate */}
                  <div
                    className={`border p-4 transition-colors ${
                      gateApproved
                        ? "border-cloud-200 dark:border-cloud-50/15 bg-cloud-50 dark:bg-umber-900"
                        : "border-umber-800/40 dark:border-lilac-400/50 bg-cloud-50 dark:bg-umber-900"
                    }`}
                  >
                    <div className="flex items-start justify-between gap-4">
                      <div className="flex items-start gap-3 min-w-0">
                        <span
                          className={`flex size-6 shrink-0 items-center justify-center border text-[10px] font-medium tabular-nums mt-0.5 ${
                            gateApproved
                              ? "border-cloud-300 dark:border-cloud-50/25 text-umber-800 dark:text-cloud-100"
                              : "border-umber-800 dark:border-lilac-400 bg-umber-800 dark:bg-lilac-400 text-cloud-50 dark:text-umber-900"
                          }`}
                        >
                          02
                        </span>
                        <div className="min-w-0">
                          <div className="flex items-center gap-2">
                            <span className="text-[13px] font-medium text-umber-800 dark:text-cloud-50">
                              manager_approval_gate
                            </span>
                            <span className="text-[11px] text-mid-brown dark:text-cloud-400 border border-cloud-200 dark:border-cloud-50/15 px-1.5 py-0.5 rounded-[2px]">
                              Human Gate
                            </span>
                          </div>
                          <div className="text-[12.5px] text-mid-brown dark:text-cloud-300 mt-1">
                            {gateApproved
                              ? "Signed off by manager. Thread resumed from checkpoint."
                              : "Execution paused. Compute lease released while awaiting sign-off."}
                          </div>
                        </div>
                      </div>

                      {gateApproved && (
                        <button
                          type="button"
                          onClick={() => setGateApproved(false)}
                          className="text-[11px] font-medium text-mid-brown dark:text-cloud-300 hover:text-umber-800 dark:hover:text-cloud-50 border border-cloud-200 dark:border-cloud-50/15 px-2 py-0.5 rounded-[2px] shrink-0 cursor-pointer"
                        >
                          Reset
                        </button>
                      )}
                    </div>

                    {!gateApproved && (
                      <div className="mt-3.5 pt-3 border-t border-cloud-200 dark:border-cloud-50/10 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
                        <span className="text-[11.5px] text-mid-brown dark:text-cloud-400">
                          0ms idle compute billed
                        </span>
                        <button
                          type="button"
                          onClick={() => setGateApproved(true)}
                          className="inline-flex items-center justify-center gap-1.5 px-3 py-1.5 rounded-[4px] bg-umber-800 dark:bg-cloud-100 text-cloud-50 dark:text-umber-900 text-[12px] font-medium hover:bg-umber-700 dark:hover:bg-cloud-50 transition-colors cursor-pointer shrink-0"
                        >
                          <Check className="size-3.5" />
                          <span>Approve $150 Refund</span>
                        </button>
                      </div>
                    )}
                  </div>

                  {/* Connector */}
                  <div className="px-7 h-5">
                    <div className="w-px h-full bg-cloud-300 dark:bg-cloud-50/20" />
                  </div>

                  {/* Step 03 */}
                  <div
                    className={`border border-cloud-200 dark:border-cloud-50/15 bg-cloud-50 dark:bg-umber-900 p-4 flex items-center justify-between gap-4 transition-opacity ${
                      gateApproved ? "opacity-100" : "opacity-55"
                    }`}
                  >
                    <div className="flex items-start gap-3 min-w-0">
                      <span className="flex size-6 shrink-0 items-center justify-center border border-cloud-300 dark:border-cloud-50/25 text-[10px] font-medium text-umber-800 dark:text-cloud-100 tabular-nums mt-0.5">
                        03
                      </span>
                      <div className="min-w-0">
                        <div className="flex items-center gap-2">
                          <span className="text-[13px] font-medium text-umber-800 dark:text-cloud-50">
                            stripe_refund_tool
                          </span>
                          <span className="text-[11px] text-mid-brown dark:text-cloud-400 border border-cloud-200 dark:border-cloud-50/15 px-1.5 py-0.5 rounded-[2px]">
                            Tool
                          </span>
                        </div>
                        <div className="text-[12.5px] text-mid-brown dark:text-cloud-300 mt-1 truncate">
                          {gateApproved
                            ? "Refund $150.00 executed (ch_3N8x7)"
                            : "Queued behind manager_approval_gate"}
                        </div>
                      </div>
                    </div>
                    <span className="text-[11px] font-medium text-mid-brown dark:text-cloud-300 shrink-0">
                      {gateApproved ? "Executed" : "Queued"}
                    </span>
                  </div>
                </div>
              </div>

              {/* Bottom Telemetry Strip */}
              <div className="px-5 py-3 border-t border-cloud-200 dark:border-cloud-50/15 bg-cloud-50 dark:bg-umber-900 flex flex-wrap items-center justify-between gap-3 text-[12px] text-mid-brown dark:text-cloud-400">
                <div className="flex items-center gap-1.5">
                  <span>Spend:</span>
                  <span className="font-medium text-umber-800 dark:text-cloud-100 tabular-nums">$0.013 / $0.50 cap</span>
                </div>
                <div className="hidden sm:flex items-center gap-1.5">
                  <span>Latency:</span>
                  <span className="font-medium text-umber-800 dark:text-cloud-100 tabular-nums">1.2s</span>
                </div>
                <div className="flex items-center gap-1.5">
                  <span>Store:</span>
                  <span className="font-medium text-umber-800 dark:text-cloud-100">Postgres checkpoint</span>
                </div>
              </div>
            </div>
          </div>
        </div>

        {/* Multi-Provider Support */}
        <div className="mt-8 lg:mt-12 pt-6 border-t border-cloud-200 dark:border-cloud-50/10">
          <span className="block text-[12px] font-medium text-cloud-500 dark:text-cloud-400 mb-3">
            Built for multi-provider reliability
          </span>
          <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-2">
            {stackItems.map((item, idx) => (
              <div
                key={idx}
                className="flex h-[56px] flex-col justify-center px-3 rounded-[4px] border border-dashed border-cloud-200 dark:border-cloud-50/18 hover:border-cloud-400 dark:hover:border-cloud-50/40 transition-colors"
              >
                <span className="font-display text-[13px] font-medium tracking-tight text-umber-800 dark:text-cloud-100">
                  {item.name}
                </span>
                <span className="text-[11px] text-cloud-500 dark:text-cloud-400">
                  {item.sub}
                </span>
              </div>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
}
