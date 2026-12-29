import { afterEach, describe, expect, it } from "bun:test";
import { Window } from "happy-dom";
import { act } from "react";

import type { SimulationDraft } from "@/api/simulation";
import { http } from "@/utils/requests";

const originalPost = http.post.bind(http);
const DOM_GLOBAL_NAMES = [
  "window",
  "document",
  "navigator",
  "Node",
  "Element",
  "HTMLElement",
  "HTMLInputElement",
  "Event",
  "MouseEvent",
  "MutationObserver",
  "getComputedStyle",
  "IS_REACT_ACT_ENVIRONMENT",
] as const;
const originalDomGlobals = new Map<string, PropertyDescriptor | undefined>(
  DOM_GLOBAL_NAMES.map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]),
);

/** 构造组件测试所需的最小完整草稿。 */
function createDraft(): SimulationDraft {
  return {
    initialState: {
      startDate: "2027-03-01",
      pricingStartDate: "2027-03-01",
      pricingDeadline: "2027-03-30",
      deliveryDeadline: "2027-04-30",
      saleTons: "10000",
      contractBasis: "30",
      purchasedTons: "3000",
      purchasedUnitCost: "2350",
      spotStart: { amount: "2380", usage: "reference", source: "example" },
      futuresStart: { amount: "2300", usage: "reference", source: "example" },
      futuresContractCode: "C2705",
      contractMultiplier: "10",
    },
    scenarios: [
      {
        id: "base",
        name: "基准",
        pricingDate: "2027-03-30",
        futureSpotPrices: [
          {
            date: "2027-03-30",
            price: { amount: "2400", usage: "assumption", source: "manual" },
          },
        ],
        pricingFutures: { amount: "2350", usage: "assumption", source: "manual" },
        selected: true,
      },
    ],
    strategies: [],
    baselineStrategyId: null,
    switchPoint: null,
  };
}

/** 把 happy-dom 的最小浏览器对象挂到 Bun 全局，供 React DOM 真实挂载组件。 */
function installDom(window: Window): void {
  const globals = {
    window,
    document: window.document,
    navigator: window.navigator,
    Node: window.Node,
    Element: window.Element,
    HTMLElement: window.HTMLElement,
    HTMLInputElement: window.HTMLInputElement,
    Event: window.Event,
    MouseEvent: window.MouseEvent,
    MutationObserver: window.MutationObserver,
    getComputedStyle: window.getComputedStyle.bind(window),
  };
  for (const [name, value] of Object.entries(globals)) {
    Reflect.set(globalThis, name, value);
  }
  Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
}

/** 恢复测试进程原有全局对象，避免 happy-dom 污染其它 Bun 测试。 */
function restoreDom(): void {
  for (const name of DOM_GLOBAL_NAMES) {
    const descriptor = originalDomGlobals.get(name);
    if (descriptor) {
      Object.defineProperty(globalThis, name, descriptor);
    } else {
      Reflect.deleteProperty(globalThis, name);
    }
  }
}

/** React 受控输入需要通过原生 value setter 再派发 input 事件。 */
function enterValue(window: Window, input: HTMLInputElement, value: string): void {
  const inputPrototype = window.HTMLInputElement.prototype as unknown as HTMLInputElement;
  const setter = Object.getOwnPropertyDescriptor(inputPrototype, "value")?.set;
  setter?.call(input, value);
  input.dispatchEvent(new window.Event("input", { bubbles: true }) as unknown as Event);
}

afterEach(() => {
  http.post = originalPost;
  restoreDom();
});

describe("ScenarioSection 展开情景", () => {
  it("父层在请求期间修改初始状态后，旧响应不写入草稿并在组件中提示重新展开", async () => {
    const window = new Window({ url: "http://localhost/" });
    installDom(window);
    const { createRoot } = await import("react-dom/client");
    const { ScenarioSection } = await import("@/components/simulation/scenario-section");

    const happyContainer = window.document.createElement("div");
    window.document.body.append(happyContainer);
    const container = happyContainer as unknown as HTMLDivElement;
    const root = createRoot(container);
    const originalDraft = createDraft();
    const onChangeCalls: SimulationDraft[] = [];
    let resolvePost: ((response: object) => void) | undefined;
    let requestBody: unknown;

    http.post = ((url: string, data?: unknown) => {
      expect(url).toBe("/simulations/scenarios");
      requestBody = data;
      const pending = new Promise<object>((resolve) => {
        resolvePost = resolve;
      });
      return pending;
    }) as typeof http.post;

    await act(async () => {
      root.render(
        <ScenarioSection draft={originalDraft} onChange={(next) => onChangeCalls.push(next)} />,
      );
    });

    const variationName = container.querySelector(
      "#sim-variation-name-0",
    ) as HTMLInputElement | null;
    const changeDate = container.querySelector("#sim-change-date-0-0") as HTMLInputElement | null;
    const changeDelta = container.querySelector("#sim-change-delta-0-0") as HTMLInputElement | null;
    expect(variationName).not.toBeNull();
    expect(changeDate).not.toBeNull();
    expect(changeDelta).not.toBeNull();

    await act(async () => {
      enterValue(window, variationName!, "上涨");
      enterValue(window, changeDate!, "2027-03-30");
      enterValue(window, changeDelta!, "50");
    });

    const expandButton = [...container.querySelectorAll("button")].find(
      (button) => button.textContent?.trim() === "展开情景",
    );
    expect(expandButton).not.toBeUndefined();
    await act(async () => {
      expandButton?.click();
    });

    expect(requestBody).toMatchObject({
      schema_version: 1,
      case_type: "corn_basis_sale",
      initial_state: { sale_tons: 10000 },
      base_scenario: { id: "base", pricing_date: "2027-03-30" },
      variations: [
        {
          name: "上涨",
          changes: [{ field: "future_spot", date: "2027-03-30", delta: "50" }],
        },
      ],
    });

    const changedDraft: SimulationDraft = {
      ...originalDraft,
      initialState: { ...originalDraft.initialState, saleTons: "12000" },
    };
    await act(async () => {
      root.render(
        <ScenarioSection draft={changedDraft} onChange={(next) => onChangeCalls.push(next)} />,
      );
    });

    await act(async () => {
      resolvePost?.({
        data: {
          code: 0,
          msg: "ok",
          data: {
            scenarios: [
              {
                id: "rise",
                name: "上涨",
                pricing_date: "2027-03-30",
                future_spot_prices: {
                  "2027-03-30": {
                    amount: "2450",
                    business_date: "2027-03-30",
                    price_type: "spot_reference",
                    usage: "assumption",
                    source: "manual",
                  },
                },
                pricing_futures: {
                  amount: "2350",
                  business_date: "2027-03-30",
                  price_type: "futures_reference",
                  usage: "assumption",
                  source: "manual",
                },
              },
            ],
            applied_changes: 1,
          },
        },
      });
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(onChangeCalls).toHaveLength(0);
    expect(container.querySelectorAll('[id^="sim-scenario-name-"]')).toHaveLength(1);
    expect(container.querySelector('[role="alert"]')?.textContent).toBe(
      "展开所用的初始状态、基准情景或变体在请求期间已变化，请重新展开",
    );

    await act(async () => {
      root.unmount();
    });
    window.close();
  });
});
