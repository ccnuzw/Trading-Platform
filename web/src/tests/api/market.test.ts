import { afterEach, describe, expect, it } from "bun:test";

import { listMarketSources, queryMarketQuotes } from "@/api/market";
import { http } from "@/utils/requests";

const originalGet = http.get.bind(http);
const originalPost = http.post.bind(http);

afterEach(() => {
  http.get = originalGet;
  http.post = originalPost;
});

describe("listMarketSources", () => {
  it("读取来源列表并映射字段", async () => {
    let requestedUrl = "";
    http.get = (async (url: string) => {
      requestedUrl = url;
      return {
        data: {
          code: 0,
          msg: "ok",
          data: {
            sources: [{ id: "local-corn", name: "本地固定响应", adapter: "fixture" }],
          },
        },
      };
    }) as typeof http.get;

    const sources = await listMarketSources();

    expect(requestedUrl).toBe("/market/sources");
    expect(sources).toEqual([{ id: "local-corn", name: "本地固定响应", adapter: "fixture" }]);
  });
});

describe("queryMarketQuotes", () => {
  it("组装查询请求并映射报价状态与元数据", async () => {
    const bodies: unknown[] = [];
    http.post = (async (_url: string, data?: unknown) => {
      bodies.push(data);
      return {
        data: {
          code: 0,
          msg: "ok",
          data: {
            data_source_id: "local-corn",
            source_name: "本地固定响应",
            as_of: "2027-03-01T16:00:00+08:00",
            business_date: "2027-03-01",
            fallback_reason: "timeout",
            quotes: [
              {
                query_index: 0,
                instrument: "corn",
                price_type: "spot_quote",
                region: "吉林",
                quote_basis: "含税到厂",
                status: "available",
                amount: "2380.00",
                currency: "CNY",
                unit: "元/吨",
                provider_symbol: "CORN-JL-DELIVERED",
                provider_quote_id: "q-1",
                observed_at: "2027-03-01T14:30:00+08:00",
                available_at: "2027-03-01T14:35:00+08:00",
                received_at: "2027-03-01T16:10:00+08:00",
                revision: "spot-20270301-r1",
                from_cache: true,
                fallback_reason: "timeout",
              },
              { query_index: 1, status: "unexpected" },
            ],
          },
        },
      };
    }) as typeof http.post;

    const result = await queryMarketQuotes({
      dataSourceId: "local-corn",
      businessDate: "2027-03-01",
      asOf: "2027-03-01T16:00:00+08:00",
      items: [
        {
          instrument: "corn",
          priceType: "spot_quote",
          region: "吉林",
          quoteBasis: "含税到厂",
        },
        { instrument: "C2705", priceType: "futures_close" },
      ],
    });

    expect(bodies[0]).toEqual({
      data_source_id: "local-corn",
      business_date: "2027-03-01",
      as_of: "2027-03-01T16:00:00+08:00",
      items: [
        {
          instrument: "corn",
          price_type: "spot_quote",
          region: "吉林",
          quote_basis: "含税到厂",
        },
        { instrument: "C2705", price_type: "futures_close" },
      ],
    });
    expect(result.dataSourceId).toBe("local-corn");
    expect(result.fallbackReason).toBe("timeout");
    expect(result.quotes[0]).toMatchObject({
      queryIndex: 0,
      status: "available",
      amount: "2380.00",
      revision: "spot-20270301-r1",
      providerQuoteId: "q-1",
      fromCache: true,
      fallbackReason: "timeout",
    });
    // 未知状态按缺价处理，不把无法识别的值当成可用报价。
    expect(result.quotes[1]?.status).toBe("missing");
    expect(result.quotes[1]?.amount).toBe("");
  });

  it("未填时间与地区口径时不发送空字段", async () => {
    const bodies: unknown[] = [];
    http.post = (async (_url: string, data?: unknown) => {
      bodies.push(data);
      return { data: { code: 0, msg: "ok", data: { quotes: [] } } };
    }) as typeof http.post;

    await queryMarketQuotes({
      dataSourceId: "local-corn",
      businessDate: "2027-03-01",
      items: [{ instrument: "C2705", priceType: "futures_close", region: "", quoteBasis: "" }],
    });

    expect(bodies[0]).toEqual({
      data_source_id: "local-corn",
      business_date: "2027-03-01",
      items: [{ instrument: "C2705", price_type: "futures_close" }],
    });
  });
});
